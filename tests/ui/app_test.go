package ui

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bluenviron/gortmplib"
	gortmpmessage "github.com/bluenviron/gortmplib/pkg/message"
)

const fakeKey = "ui-test-fake-key"

// instance is a running application with its own settings and ports.
type instance struct {
	t                  *testing.T
	ingest, api, token string
	dir                string
	kill               func() // ends the application at once
}

// executable returns the application to test: LDC_UI_BIN, or a build of this
// checkout.
func executable(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("LDC_UI_BIN"); bin != "" {
		return bin
	}
	bin := filepath.Join(t.TempDir(), "ldc-ui.exe")
	out, err := exec.Command("go", "build", "-o", bin, "../../cmd/ldc").CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	return bin
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// startApp runs the application with the given settings added to the defaults.
func startApp(t *testing.T, settings map[string]any) *instance {
	t.Helper()
	a := &instance{t: t, ingest: freeAddress(t), api: freeAddress(t), dir: t.TempDir()}
	cfg := map[string]any{"ingestAddress": a.ingest, "apiAddress": a.api}
	for k, v := range settings {
		cfg[k] = v
	}
	path := writeConfig(t, a.dir, cfg)
	cmd := exec.Command(executable(t), "-config", path, "-no-tray", "-no-hotkeys")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	a.kill = func() {
		once.Do(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
	}
	t.Cleanup(func() {
		// also removes the fake keys from the credential store
		for _, id := range a.platformIDs() {
			a.call("DELETE", "platforms/"+id, nil, nil)
		}
		a.kill()
	})
	a.waitReady()
	return a
}

func writeConfig(t *testing.T, dir string, cfg map[string]any) (path string) {
	t.Helper()
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (a *instance) waitReady() {
	a.t.Helper()
	waitUntil(a.t, 15*time.Second, "the application", func() bool {
		token, err := os.ReadFile(filepath.Join(a.dir, "api-token"))
		if err != nil {
			return false
		}
		a.token = strings.TrimSpace(string(token))
		return a.call("GET", "health", nil, nil) == nil
	})
}

func (a *instance) url() string { return "http://" + a.api + "/#token=" + a.token }

// call does what a correct client does: a change to something that can be read
// back names the revision it was made from.
func (a *instance) call(method, path string, body, result any) error {
	base := ""
	if method == "PUT" {
		var err error
		if base, err = a.revision(path); err != nil {
			return err
		}
	}
	return a.callFrom(method, path, base, body, result)
}

// revision is "" for what has none, as in versions before revisions.
func (a *instance) revision(path string) (string, error) {
	if id, ok := strings.CutPrefix(path, "platforms/"); ok {
		var list []struct{ ID, Revision string }
		if err := a.callFrom("GET", "platforms", "", nil, &list); err != nil {
			return "", err
		}
		for _, p := range list {
			if p.ID == id {
				return p.Revision, nil
			}
		}
		return "", nil
	}
	req, err := http.NewRequest("GET", "http://"+a.api+"/api/"+path, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	res.Body.Close()
	return res.Header.Get("ETag"), nil
}

func (a *instance) callFrom(method, path, base string, body, result any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, "http://"+a.api+"/api/"+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	if base != "" {
		req.Header.Set("If-Match", base)
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		message, _ := io.ReadAll(res.Body)
		return &apiError{res.Status + " " + string(message)}
	}
	if result == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(result)
}

type apiError struct{ text string }

func (e *apiError) Error() string { return e.text }

func (a *instance) platformIDs() []string {
	var list []struct{ ID string }
	if err := a.call("GET", "platforms", nil, &list); err != nil {
		return nil
	}
	var ids []string
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	return ids
}

func (a *instance) addPlatform(name, url string) {
	a.t.Helper()
	body := map[string]any{"name": name, "url": url, "streamKey": fakeKey, "enabled": true}
	if err := a.call("POST", "platforms", body, nil); err != nil {
		a.t.Fatal(err)
	}
}

// sink accepts RTMP publishers, discards the media and counts sessions.
type sink struct {
	address string

	mu       sync.Mutex
	sessions int
	bytes    int // media received
}

func startSink(t *testing.T) *sink {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	s := &sink{address: l.Addr().String()}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				sc := &gortmplib.ServerConn{RW: conn}
				if sc.Initialize() != nil || sc.AcceptConn() != nil || !sc.Publish || sc.AcceptAction() != nil {
					return
				}
				s.mu.Lock()
				s.sessions++
				s.mu.Unlock()
				for {
					message, err := sc.Read()
					if err != nil {
						return
					}
					var n int
					switch m := message.(type) {
					case *gortmpmessage.Video:
						n = len(m.AU)
					case *gortmpmessage.Audio:
						n = len(m.AU)
					}
					s.mu.Lock()
					s.bytes += n
					s.mu.Unlock()
				}
			}()
		}
	}()
	return s
}

func (s *sink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions
}

// media is how many bytes of audio and video arrived.
func (s *sink) media() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bytes
}

// restart closes the application and opens it again with the same settings file,
// as the user does.
func (a *instance) restart() {
	a.t.Helper()
	a.kill()
	cmd := exec.Command(executable(a.t), "-config", filepath.Join(a.dir, "config.json"), "-no-tray", "-no-hotkeys")
	if err := cmd.Start(); err != nil {
		a.t.Fatal(err)
	}
	var once sync.Once
	a.kill = func() {
		once.Do(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
	}
	a.t.Cleanup(func() {
		// this runs before the cleanup that closed the first process
		for _, id := range a.platformIDs() {
			a.call("DELETE", "platforms/"+id, nil, nil)
		}
		a.kill()
	})
	a.waitReady()
}

// publish streams a generated picture into the application until the test ends
// or the returned function is called.
func (a *instance) publish() (stop func()) {
	a.t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		a.t.Skip("FFmpeg not found")
	}
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-re",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-b:v", "1500k", "-g", "60",
		"-c:a", "aac", "-ac", "2", "-f", "flv", "rtmp://"+a.ingest+"/live/ui")
	if err := cmd.Start(); err != nil {
		a.t.Fatal(err)
	}
	var once sync.Once
	stop = func() {
		once.Do(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
	}
	a.t.Cleanup(stop)
	return stop
}
