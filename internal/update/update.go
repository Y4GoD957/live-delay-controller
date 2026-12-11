package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Releases of this project, public and read without any credential.
const (
	Feed      = "https://api.github.com/repos/Y4GoD957/live-delay-controller/releases?per_page=20"
	Downloads = "https://github.com/Y4GoD957/live-delay-controller/releases/download/"
	Page      = "https://github.com/Y4GoD957/live-delay-controller/releases"
)

const (
	maxFeed  = 2 << 20
	maxSums  = 64 << 10
	maxSetup = 200 << 20
	maxNotes = 20_000

	checkTimeout    = 20 * time.Second
	downloadTimeout = 15 * time.Minute

	sumsName = "SHA256SUMS.txt"
)

// Status is where the updater is.
type Status string

// The possible statuses.
const (
	Idle        Status = "idle"
	Checking    Status = "checking"
	UpToDate    Status = "upToDate"
	Available   Status = "available"
	Downloading Status = "downloading"
	Ready       Status = "ready" // downloaded and verified
	Installing  Status = "installing"
)

// Errors the interface explains in its own language.
var (
	ErrNetwork     = errors.New("network")     // the releases could not be reached
	ErrRateLimit   = errors.New("rateLimit")   // asked too often from this address
	ErrResponse    = errors.New("response")    // an answer that cannot be trusted
	ErrChecksum    = errors.New("checksum")    // the file is not the published one
	ErrDisk        = errors.New("disk")        // the file could not be saved
	ErrBusy        = errors.New("busy")        // installing now would cut something
	ErrUnsupported = errors.New("unsupported") // this copy cannot update itself
	ErrNotReady    = errors.New("notReady")    // nothing to act on
)

// Release is a newer version that can be installed.
type Release struct {
	Version string `json:"version"`
	Channel string `json:"channel"`
	Notes   string `json:"notes"`
	Page    string `json:"page"`
	Size    int64  `json:"size"`

	setupURL string
	sumsURL  string
	digest   string // SHA-256 GitHub computed for the file, if it reports one
}

// State is what the interface shows.
type State struct {
	Current string `json:"current"`
	// Installable: this copy was installed by the installer and can be replaced
	// by it. A portable copy only gets the link to the release.
	Installable bool      `json:"installable"`
	Status      Status    `json:"status"`
	Latest      *Release  `json:"latest,omitempty"`
	Progress    float64   `json:"progress"`
	Error       string    `json:"error,omitempty"`
	CheckedAt   time.Time `json:"checkedAt,omitzero"`
}

// Options configure an Updater.
type Options struct {
	Current     string
	Dir         string // where downloads are kept
	Installable bool
	// Busy reports whether replacing the application now would cut a stream.
	Busy func() bool
	// Launch starts the verified installer; Quit then closes the application.
	Launch func(path string) error
	Quit   func()
	Log    *slog.Logger

	// Only tests change these.
	Feed      string
	Downloads string
	Client    *http.Client
}

// Updater keeps the state of one check, download and installation.
type Updater struct {
	o Options

	mu    sync.Mutex
	state State
	file  string // the verified installer
	sum   string // its SHA-256
}

// New builds an Updater. Nothing is contacted until Check is called.
func New(o Options) *Updater {
	if o.Feed == "" {
		o.Feed = Feed
	}
	if o.Downloads == "" {
		o.Downloads = Downloads
	}
	if o.Client == nil {
		o.Client = &http.Client{CheckRedirect: onlyGitHub}
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Updater{o: o, state: State{Current: o.Current, Installable: o.Installable, Status: Idle}}
}

// onlyGitHub keeps redirects on HTTPS and on the hosts that serve releases.
func onlyGitHub(r *http.Request, via []*http.Request) error {
	hosts := []string{"api.github.com", "github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com"}
	if len(via) >= 5 || r.URL.Scheme != "https" || !slices.Contains(hosts, r.URL.Host) {
		return fmt.Errorf("redirect to %s://%s refused", r.URL.Scheme, r.URL.Host)
	}
	return nil
}

// State returns a snapshot.
func (u *Updater) State() State {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}

// begin moves to a working status unless something else is in progress.
func (u *Updater) begin(status Status) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch u.state.Status {
	case Checking, Downloading, Installing:
		return false
	}
	u.state.Status, u.state.Error, u.state.Progress = status, "", 0
	return true
}

func (u *Updater) fail(back Status, action string, err error) error {
	code := ErrNetwork
	for _, known := range []error{ErrRateLimit, ErrResponse, ErrChecksum, ErrDisk, ErrBusy} {
		if errors.Is(err, known) {
			code = known
		}
	}
	u.o.Log.Info("update "+action+" did not complete", "error", err)
	u.mu.Lock()
	defer u.mu.Unlock()
	u.state.Status, u.state.Error = back, code.Error()
	return fmt.Errorf("%w: %v", code, err)
}

// Check looks for the newest release the channel accepts.
func (u *Updater) Check(ctx context.Context, channel string) error {
	current, err := ParseVersion(u.o.Current)
	if err != nil {
		return ErrUnsupported // a development build has no place in the order
	}
	if !u.begin(Checking) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	release, err := u.latest(ctx, channel, current)
	if err != nil {
		return u.fail(Idle, "check", err)
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.state.CheckedAt, u.state.Latest, u.file = time.Now(), release, ""
	if release == nil {
		u.state.Status = UpToDate
	} else {
		u.state.Status = Available
	}
	return nil
}

type feedRelease struct {
	Tag    string `json:"tag_name"`
	Draft  bool   `json:"draft"`
	Body   string `json:"body"`
	Page   string `json:"html_url"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

// latest returns the newest acceptable release after current, or nil.
func (u *Updater) latest(ctx context.Context, channel string, current Version) (*Release, error) {
	data, err := u.read(ctx, u.o.Feed, maxFeed)
	if err != nil {
		return nil, err
	}
	var releases []feedRelease
	if err := json.Unmarshal(data, &releases); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrResponse, err)
	}

	var best *Release
	newest := current
	for _, r := range releases {
		v, err := ParseVersion(r.Tag)
		if err != nil || r.Draft || !offered(channel, v) || Compare(v, newest) <= 0 {
			continue
		}
		name := strings.TrimPrefix(r.Tag, "v")
		out := &Release{Version: name, Channel: v.Channel(), Notes: r.Body, Page: Page + "/tag/" + url.PathEscape(r.Tag)}
		if len(out.Notes) > maxNotes {
			out.Notes = strings.ToValidUTF8(out.Notes[:maxNotes], "")
		}
		// only files of this project, named as the packaging script names them
		prefix := u.o.Downloads + r.Tag + "/"
		for _, a := range r.Assets {
			switch {
			case a.Name == "LiveDelayController-"+name+"-setup.exe" && a.URL == prefix+a.Name && a.Size > 0 && a.Size <= maxSetup:
				out.setupURL, out.Size = a.URL, a.Size
				out.digest, _ = strings.CutPrefix(a.Digest, "sha256:")
			case a.Name == sumsName && a.URL == prefix+a.Name:
				out.sumsURL = a.URL
			}
		}
		if out.setupURL == "" || out.sumsURL == "" {
			continue
		}
		best, newest = out, v
	}
	return best, nil
}

func (u *Updater) open(ctx context.Context, address string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrResponse, err)
	}
	req.Header.Set("User-Agent", "LiveDelayController/"+u.o.Current)
	resp, err := u.o.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp.Body, nil
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests ||
		resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0" {
		return nil, ErrRateLimit
	}
	return nil, fmt.Errorf("%w: %s", ErrResponse, resp.Status)
}

func (u *Updater) read(ctx context.Context, address string, limit int64) ([]byte, error) {
	body, err := u.open(ctx, address)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: more than %d bytes", ErrResponse, limit)
	}
	return data, nil
}

// published returns the checksum SHA256SUMS lists for name.
func published(sums []byte, name string) (string, error) {
	for _, line := range strings.Split(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			if raw, err := hex.DecodeString(fields[0]); err == nil && len(raw) == sha256.Size {
				return strings.ToLower(fields[0]), nil
			}
		}
	}
	return "", fmt.Errorf("%w: %s does not list %s", ErrChecksum, sumsName, name)
}

// Download fetches the available release and verifies it.
func (u *Updater) Download(ctx context.Context) error {
	release, err := u.startDownload()
	if err != nil {
		return err
	}
	return u.download(ctx, release)
}

// DownloadInBackground is Download without waiting: the state already says it is
// downloading when it returns, and tells how it ended.
func (u *Updater) DownloadInBackground() error {
	release, err := u.startDownload()
	if err != nil {
		return err
	}
	go func() { _ = u.download(context.Background(), release) }() // kept in the state
	return nil
}

func (u *Updater) startDownload() (*Release, error) {
	if !u.o.Installable {
		return nil, ErrUnsupported
	}
	u.mu.Lock()
	release := u.state.Latest
	u.mu.Unlock()
	if release == nil || !u.begin(Downloading) {
		return nil, ErrNotReady
	}
	return release, nil
}

func (u *Updater) download(ctx context.Context, release *Release) error {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	file, sum, err := u.fetch(ctx, *release)
	if err != nil {
		return u.fail(Available, "download", err)
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.file, u.sum = file, sum
	u.state.Status, u.state.Progress = Ready, 1
	return nil
}

func (u *Updater) fetch(ctx context.Context, r Release) (file, sum string, err error) {
	name := "LiveDelayController-" + r.Version + "-setup.exe"
	sums, err := u.read(ctx, r.sumsURL, maxSums)
	if err != nil {
		return "", "", err
	}
	want, err := published(sums, name)
	if err != nil {
		return "", "", err
	}
	if r.digest != "" && !strings.EqualFold(r.digest, want) {
		return "", "", fmt.Errorf("%w: %s disagrees with the release", ErrChecksum, sumsName)
	}

	// a fresh folder: nothing left from before is ever run
	if err := os.RemoveAll(u.o.Dir); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrDisk, err)
	}
	if err := os.MkdirAll(u.o.Dir, 0o700); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrDisk, err)
	}
	file = filepath.Join(u.o.Dir, name)
	part := file + ".part"
	defer os.Remove(part) // gone already when renamed

	body, err := u.open(ctx, r.setupURL)
	if err != nil {
		return "", "", err
	}
	defer body.Close()
	out, err := os.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrDisk, err)
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, hash, &progress{u: u, total: r.Size}), io.LimitReader(body, r.Size+1))
	if closeErr := out.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("%w: %v", ErrDisk, closeErr)
	}
	if err != nil {
		return "", "", err
	}
	if n != r.Size || hex.EncodeToString(hash.Sum(nil)) != want {
		return "", "", fmt.Errorf("%w: %d bytes received", ErrChecksum, n)
	}
	if err := os.Rename(part, file); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrDisk, err)
	}
	return file, want, nil
}

type progress struct {
	u           *Updater
	done, total int64
}

func (p *progress) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	p.u.mu.Lock()
	p.u.state.Progress = min(float64(p.done)/float64(p.total), 1)
	p.u.mu.Unlock()
	return len(b), nil
}

// Install runs the verified installer and closes the application. It refuses
// while that would cut a stream.
func (u *Updater) Install() error {
	if !u.o.Installable || u.o.Launch == nil || u.o.Quit == nil {
		return ErrUnsupported
	}
	if u.o.Busy != nil && u.o.Busy() {
		return ErrBusy
	}
	u.mu.Lock()
	file, sum, status := u.file, u.sum, u.state.Status
	u.mu.Unlock()
	if status != Ready || !u.begin(Installing) {
		return ErrNotReady
	}
	// checked again: the file waited on disk since the download
	if got, err := hashFile(file); err != nil || got != sum {
		return u.fail(Available, "installation", fmt.Errorf("%w: the downloaded file changed", ErrChecksum))
	}
	if err := u.o.Launch(file); err != nil {
		return u.fail(Ready, "installation", fmt.Errorf("%w: %v", ErrDisk, err))
	}
	u.o.Log.Info("installer started, closing")
	u.o.Quit()
	// still here only if closing was cancelled
	u.mu.Lock()
	defer u.mu.Unlock()
	u.state.Status = Ready
	return nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
