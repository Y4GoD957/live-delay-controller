package update

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestVersionOrder(t *testing.T) {
	ordered := []string{"0.1.0-alpha", "0.1.0-alpha.1", "0.1.0-alpha.2", "0.1.0-alpha.10", "0.1.0-alpha.beta",
		"0.1.0-beta", "0.1.0-rc.1", "0.1.0", "0.1.1-alpha.1", "0.2.0", "1.0.0"}
	for i := range len(ordered) - 1 {
		a, errA := ParseVersion(ordered[i])
		b, errB := ParseVersion("v" + ordered[i+1])
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		if Compare(a, b) >= 0 || Compare(b, a) <= 0 || Compare(a, a) != 0 {
			t.Errorf("%s should come before %s", ordered[i], ordered[i+1])
		}
	}
	for _, bad := range []string{"", "dev", "1.2", "1.2.3/..", "v1.2.3 "} {
		if _, err := ParseVersion(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestChannels(t *testing.T) {
	for _, c := range []struct {
		channel, version string
		want             bool
	}{
		{Stable, "1.0.0", true}, {Stable, "1.0.0-beta.1", false}, {Stable, "1.0.0-alpha.1", false},
		{Beta, "1.0.0-rc.1", true}, {Beta, "1.0.0-alpha.1", false}, {Beta, "1.0.0", true},
		{Alpha, "1.0.0-alpha.1", true}, {Alpha, "1.0.0-nightly", true}, {Beta, "1.0.0-nightly", false},
	} {
		v, _ := ParseVersion(c.version)
		if offered(c.channel, v) != c.want {
			t.Errorf("channel %s, version %s: want %v", c.channel, c.version, c.want)
		}
	}
}

// releases is a stand-in for GitHub serving one release per version.
type releases struct {
	server   *httptest.Server
	versions []string
	setup    []byte
	sums     string // overrides the checksum file
	digest   string // overrides the digest in the feed
	status   int
}

func newReleases(t *testing.T, versions ...string) *releases {
	r := &releases{versions: versions, setup: []byte("not really an installer")}
	r.server = httptest.NewServer(http.HandlerFunc(r.serve))
	t.Cleanup(r.server.Close)
	return r
}

func (r *releases) name(v string) string { return "LiveDelayController-" + v + "-setup.exe" }

func (r *releases) serve(w http.ResponseWriter, req *http.Request) {
	if r.status != 0 {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(r.status)
		return
	}
	if req.URL.Path == "/feed" {
		var feed []map[string]any
		for _, v := range r.versions {
			base := r.server.URL + "/dl/v" + v + "/"
			digest := r.digest
			if digest == "" {
				digest = fmt.Sprintf("sha256:%x", sha256.Sum256(r.setup))
			}
			feed = append(feed, map[string]any{"tag_name": "v" + v, "body": "notes of " + v, "assets": []map[string]any{
				{"name": r.name(v), "browser_download_url": base + r.name(v), "size": len(r.setup), "digest": digest},
				{"name": sumsName, "browser_download_url": base + sumsName, "size": 100},
			}})
		}
		_ = json.NewEncoder(w).Encode(feed)
		return
	}
	version := strings.TrimPrefix(strings.Split(req.URL.Path, "/")[2], "v")
	if strings.HasSuffix(req.URL.Path, sumsName) {
		if r.sums != "" {
			fmt.Fprint(w, r.sums)
			return
		}
		fmt.Fprintf(w, "%x  %s\r\n", sha256.Sum256(r.setup), r.name(version))
		return
	}
	_, _ = w.Write(r.setup)
}

type launched struct {
	files []string
	quits int
	busy  bool
}

func (r *releases) updater(t *testing.T, current string, l *launched) *Updater {
	return New(Options{
		Current: current, Dir: t.TempDir() + "/updates", Installable: true,
		Feed: r.server.URL + "/feed", Downloads: r.server.URL + "/dl/", Client: r.server.Client(),
		Busy:   func() bool { return l.busy },
		Launch: func(path string) error { l.files = append(l.files, path); return nil },
		Quit:   func() { l.quits++ },
	})
}

func TestFindsTheNewestOfTheChannel(t *testing.T) {
	r := newReleases(t, "0.1.0-alpha.3", "0.1.0-alpha.5", "0.1.0-alpha.4", "0.1.0-beta.1")
	for channel, want := range map[string]string{Alpha: "0.1.0-beta.1", Beta: "0.1.0-beta.1", Stable: ""} {
		u := r.updater(t, "0.1.0-alpha.3", &launched{})
		if err := u.Check(context.Background(), channel); err != nil {
			t.Fatal(err)
		}
		s := u.State()
		got := ""
		if s.Latest != nil {
			got = s.Latest.Version
		}
		if got != want || (want == "") != (s.Status == UpToDate) {
			t.Errorf("%s: got %q, status %s", channel, got, s.Status)
		}
	}
	// an older release is never offered
	u := r.updater(t, "0.2.0", &launched{})
	if err := u.Check(context.Background(), Alpha); err != nil || u.State().Status != UpToDate {
		t.Errorf("%v %+v", err, u.State())
	}
}

func TestDownloadVerifiesThenInstalls(t *testing.T) {
	r := newReleases(t, "0.1.0-alpha.4")
	l := &launched{busy: true}
	u := r.updater(t, "0.1.0-alpha.3", l)
	ctx := context.Background()
	if err := u.Check(ctx, Alpha); err != nil {
		t.Fatal(err)
	}
	if err := u.Install(); !errors.Is(err, ErrBusy) {
		t.Fatalf("installing while busy: %v", err)
	}
	if err := u.Download(ctx); err != nil {
		t.Fatal(err)
	}
	if s := u.State(); s.Status != Ready || s.Progress != 1 {
		t.Fatalf("%+v", s)
	}
	if err := u.Install(); !errors.Is(err, ErrBusy) || len(l.files) != 0 {
		t.Fatalf("installing while busy: %v, launched %v", err, l.files)
	}
	l.busy = false
	if err := u.Install(); err != nil {
		t.Fatal(err)
	}
	if len(l.files) != 1 || l.quits != 1 {
		t.Fatalf("launched %v, quit %d times", l.files, l.quits)
	}
}

func TestChangedFileIsNeverRun(t *testing.T) {
	r := newReleases(t, "0.1.0-alpha.4")
	l := &launched{}
	u := r.updater(t, "0.1.0-alpha.3", l)
	ctx := context.Background()
	if err := errors.Join(u.Check(ctx, Alpha), u.Download(ctx)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(u.file, []byte("something else"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := u.Install(); !errors.Is(err, ErrChecksum) || len(l.files) != 0 {
		t.Fatalf("%v, launched %v", err, l.files)
	}
}

func TestUntrustedFilesAreRefused(t *testing.T) {
	wrong := strings.Repeat("0", 64)
	for name, change := range map[string]func(*releases){
		"checksum differs":           func(r *releases) { r.sums = wrong + "  " + r.name("0.1.0-alpha.4"); r.digest = "sha256:" + wrong },
		"file not listed":            func(r *releases) { r.sums = wrong + "  other.exe" },
		"list disagrees with GitHub": func(r *releases) { r.digest = "sha256:" + wrong },
	} {
		t.Run(name, func(t *testing.T) {
			r := newReleases(t, "0.1.0-alpha.4")
			change(r)
			u := r.updater(t, "0.1.0-alpha.3", &launched{})
			ctx := context.Background()
			if err := u.Check(ctx, Alpha); err != nil {
				t.Fatal(err)
			}
			if err := u.Download(ctx); !errors.Is(err, ErrChecksum) {
				t.Fatalf("got %v", err)
			}
			if s := u.State(); s.Status != Available || s.Error != "checksum" {
				t.Errorf("%+v", s)
			}
			left, _ := os.ReadDir(u.o.Dir)
			if slices.ContainsFunc(left, func(e os.DirEntry) bool { return true }) {
				t.Errorf("files left behind: %v", left)
			}
		})
	}
}

func TestFilesFromElsewhereAreIgnored(t *testing.T) {
	r := newReleases(t, "0.1.0-alpha.4")
	u := r.updater(t, "0.1.0-alpha.3", &launched{})
	u.o.Downloads = "https://github.com/someone/else/releases/download/"
	if err := u.Check(context.Background(), Alpha); err != nil || u.State().Status != UpToDate {
		t.Errorf("%v %+v", err, u.State())
	}
}

func TestFailuresAreNamed(t *testing.T) {
	r := newReleases(t, "0.1.0-alpha.4")
	u := r.updater(t, "0.1.0-alpha.3", &launched{})
	r.status = http.StatusForbidden
	if err := u.Check(context.Background(), Alpha); !errors.Is(err, ErrRateLimit) || u.State().Error != "rateLimit" {
		t.Errorf("%v %+v", err, u.State())
	}
	r.status = http.StatusInternalServerError
	if err := u.Check(context.Background(), Alpha); !errors.Is(err, ErrResponse) {
		t.Error(err)
	}
	r.server.Close()
	if err := u.Check(context.Background(), Alpha); !errors.Is(err, ErrNetwork) || u.State().Status != Idle {
		t.Errorf("%v %+v", err, u.State())
	}
	if err := r.updater(t, "dev", &launched{}).Check(context.Background(), Alpha); !errors.Is(err, ErrUnsupported) {
		t.Error(err)
	}
}

func TestRedirectsStayOnGitHub(t *testing.T) {
	request := func(address string) *http.Request {
		r, _ := http.NewRequest(http.MethodGet, address, nil)
		return r
	}
	if err := onlyGitHub(request("https://release-assets.githubusercontent.com/x"), nil); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"http://github.com/x", "https://github.com.example.org/x", "https://example.org/x"} {
		if onlyGitHub(request(bad), nil) == nil {
			t.Errorf("%s was followed", bad)
		}
	}
}
