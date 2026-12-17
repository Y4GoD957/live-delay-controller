package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/control"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
)

// The tests in this file judge protection only by what arrives: the age of each
// packet since it was published, and the frame number read back from the decoded
// picture. What the application says about itself is checked against that, never
// used in its place. They drive an executable, so they also run against a
// published release.

const (
	markRate  = 30
	markWidth = 640 // 20 cells of 32 pixels: 16 bits of the frame number and 4 fixed ones
	markCell  = 32
)

// publishMarked publishes a picture that carries its own frame number, with
// noise as audio so that every packet of either stream is unique.
func publishMarked(t *testing.T, url string) {
	t.Helper()
	mark := fmt.Sprintf("color=black:s=%dx%d:r=%d,format=gray,geq=lum='if(lt(X,512),255*mod(floor(N/pow(2,floor(X/32))),2),255*mod(floor(X/32),2))'[mark];[0:v][mark]overlay=0:0[v]",
		markWidth, markCell, markRate)
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error",
		"-readrate", "1", "-readrate_initial_burst", "0.001",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30",
		"-f", "lavfi", "-i", "anoisesrc=sample_rate=48000:amplitude=0.2",
		"-filter_complex", mark, "-map", "[v]", "-map", "1:a",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-b:v", "2M",
		"-g", "60", "-keyint_min", "60", "-sc_threshold", "0", "-bf", "2",
		"-c:a", "aac", "-b:a", "128k", "-ac", "2", "-f", "flv", url)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = pipeTimeout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("publisher stderr: %s", stderr.String())
		}
	})
}

// marked is one decoded frame: its number at the source and when it arrived.
type marked struct {
	number int
	at     time.Time
}

// decodeMarks decodes the recording in a separate FFmpeg process and reads the
// number of every gameplay frame. A frame without the fixed cells is not
// gameplay (the transition screen).
func decodeMarks(t *testing.T, rec *recorder) []marked {
	t.Helper()
	path := rec.save(t)
	var pictures, info bytes.Buffer
	cmd := exec.Command("ffmpeg", "-hide_banner", "-nostats", "-loglevel", "info", "-copyts", "-i", path,
		"-map", "0:v:0", "-vf", fmt.Sprintf("crop=%d:%d:0:0,format=gray,showinfo", markWidth, markCell),
		"-fps_mode", "passthrough", "-f", "rawvideo", "-pix_fmt", "gray", "-")
	cmd.Stdout, cmd.Stderr = &pictures, &info
	if err := cmd.Run(); err != nil {
		t.Fatalf("decode: %v", err)
	}
	var stamps []float64
	for line := range strings.SplitSeq(info.String(), "\n") {
		if _, after, ok := strings.Cut(line, " pts_time:"); ok && strings.Contains(line, "Parsed_showinfo") {
			v, err := strconv.ParseFloat(strings.Fields(after)[0], 64)
			if err != nil {
				t.Fatalf("showinfo: %v", err)
			}
			stamps = append(stamps, v)
		}
	}
	const frame = markWidth * markCell
	data := pictures.Bytes()
	if len(data)/frame != len(stamps) {
		t.Fatalf("decoded %d pictures and %d timestamps", len(data)/frame, len(stamps))
	}

	// arrival by decoding timestamp; a picture is shown at most a few frames
	// after it is decoded, so the nearest packet is close enough
	_, _, packets := rec.snapshot()
	var video []received
	for _, p := range packets {
		if p.kind == media.KindVideo {
			video = append(video, p)
		}
	}
	var out []marked
	for i, stamp := range stamps {
		picture := data[i*frame : (i+1)*frame]
		bit := func(cell int) (set, clear bool) {
			v := picture[(markCell/2)*markWidth+cell*markCell+markCell/2]
			return v > 180, v < 75
		}
		number, gameplay := 0, true
		for cell := range 20 {
			set, clear := bit(cell)
			switch {
			case !set && !clear, cell >= 16 && set != (cell%2 == 1):
				gameplay = false
			case cell < 16 && set:
				number |= 1 << cell
			}
		}
		if !gameplay {
			continue
		}
		pts := time.Duration(stamp * float64(time.Second))
		j := sort.Search(len(video), func(k int) bool { return video[k].dts >= pts })
		j = min(j, len(video)-1)
		out = append(out, marked{number, video[j].at})
	}
	return out
}

type reply struct {
	status int
	body   string
}

func send(t *testing.T, p *packaged, token, path, body string) reply {
	t.Helper()
	req, err := http.NewRequest("POST", "http://"+p.api+"/api/"+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	text := strings.TrimSpace(string(data))
	if res.StatusCode < 300 {
		text = ""
	}
	return reply{res.StatusCode, text}
}

type step struct {
	name, token, path, body string
	// keeps says the request asks for what is already held, so accepting it
	// weakens nothing
	keeps    bool
	from, to time.Time
}

// TestPackagedProtectionCannotBeWeakened is the sequence reported against
// 0.1.0-alpha.6: with protection on, delay commands from the window's token and
// from a sensitive integration. LDC_PROTECT_SECONDS changes the 120 s of the
// report.
func TestPackagedProtectionCannotBeWeakened(t *testing.T) {
	exe := os.Getenv("LDC_PACKAGED_BIN")
	if exe == "" {
		t.Skip("set LDC_PACKAGED_BIN to the executable to drive")
	}
	requireFFmpeg(t)
	seconds := 120
	if v := os.Getenv("LDC_PROTECT_SECONDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 20 {
			t.Fatalf("LDC_PROTECT_SECONDS=%q", v)
		}
		seconds = n
	}
	d := time.Duration(seconds) * time.Second

	h := newHarness(t) // only observes the publisher
	observer := strings.TrimSuffix(strings.TrimPrefix(h.rtmpURL, "rtmp://"), "/live/obs")
	app := startPackaged(t, exe, false)
	rec := newRecorder(t, "127.0.0.1:0")
	platform, err := json.Marshal(map[string]any{"name": "recorder", "url": rec.url(), "streamKey": "test-key", "enabled": true})
	if err != nil {
		t.Fatal(err)
	}
	app.post("platforms", string(platform))
	var integration struct{ Token string }
	if err := app.call("POST", "integrations", `{"name":"test","type":"other","scopes":["read","delay","protect","sensitive"],"confirmSensitive":true}`, &integration); err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	publishMarked(t, "rtmp://"+mirror(t, app.ingest, observer)+"/live/obs")
	app.wait("receiving and sending", 45*time.Second, func(s control.Status) bool {
		return s.Ingest.Publishing && s.OutputsRunning && len(s.Platforms) == 1 && s.Platforms[0].State == "connected"
	})
	time.Sleep(8 * time.Second) // live, to tie frame numbers to the clock
	calibrated := time.Now()

	armed := time.Now()
	app.post("protection/enable", fmt.Sprintf(`{"seconds":%d}`, seconds))
	app.wait("protected", d+60*time.Second, func(s control.Status) bool { return s.Delay.Protection == "protected" })
	time.Sleep(6 * time.Second)

	steps := []step{
		{name: "set a quarter, window token", token: app.token, path: "delay/set", body: fmt.Sprintf(`{"seconds":%d}`, seconds/4)},
		{name: "decrease, window token", token: app.token, path: "delay/decrease", body: `{}`},
		{name: "protection enable again", token: app.token, path: "protection/enable", body: `{}`, keeps: true},
		{name: "protection enable shorter", token: app.token, path: "protection/enable", body: fmt.Sprintf(`{"seconds":%d}`, seconds/8)},
		{name: "set a quarter, sensitive integration", token: integration.Token, path: "delay/set", body: fmt.Sprintf(`{"seconds":%d}`, seconds/4)},
		{name: "set an eighth, sensitive integration", token: integration.Token, path: "commands/delay.set", body: fmt.Sprintf(`{"seconds":%d}`, seconds/8)},
		{name: "toggle, window token", token: app.token, path: "delay/toggle", body: `{}`},
		{name: "disable delay, window token", token: app.token, path: "delay/disable", body: `{}`},
	}
	const settle = 8 * time.Second
	for i := range steps {
		s := &steps[i]
		s.from = time.Now()
		r := send(t, app, s.token, s.path, s.body)
		time.Sleep(settle)
		s.to = time.Now()
		st := app.status().Delay
		t.Logf("%-34s HTTP %d  app says: protection=%s requested=%.0f applied=%.1f exposed=%t  %s",
			s.name, r.status, st.Protection, st.RequestedSeconds, st.AppliedSeconds, st.Exposed, r.body)
		if r.status < 400 && !s.keeps {
			t.Errorf("%s: accepted with %d while protection held %v", s.name, r.status, d)
		}
		if st.Protection != "protected" || st.RequestedSeconds != d.Seconds() {
			t.Errorf("%s: protection=%s requested=%.0f", s.name, st.Protection, st.RequestedSeconds)
		}
	}
	end := time.Now()

	// packets, audio and video, by when the source sent them
	_, _, packets := rec.snapshot()
	youngestIn := func(from, to time.Time) (video, audio time.Duration, n int) {
		video, audio = time.Hour, time.Hour
		for _, p := range packets {
			if p.at.Before(from) || p.at.After(to) {
				continue
			}
			src, ok := h.source.lookup(p.hash)
			if !ok {
				continue
			}
			age := p.at.Sub(src.Arrival)
			n++
			if p.kind == media.KindVideo {
				video = min(video, age)
			} else {
				audio = min(audio, age)
			}
		}
		return video, audio, n
	}

	// pictures, by the number they carry: tied to the clock while live
	marks := decodeMarks(t, rec)
	var offsets []time.Duration
	number := func(n int) time.Duration { return time.Duration(n) * time.Second / markRate }
	for _, m := range marks {
		if m.at.After(started) && m.at.Before(calibrated) {
			offsets = append(offsets, m.at.Sub(started)-number(m.number))
		}
	}
	if len(offsets) < 60 {
		t.Fatalf("only %d live pictures to calibrate with", len(offsets))
	}
	slices.Sort(offsets)
	zero := started.Add(offsets[len(offsets)/2])
	decodedIn := func(from, to time.Time) (youngest time.Duration, n int) {
		youngest = time.Hour
		for _, m := range marks {
			if m.at.Before(from) || m.at.After(to) {
				continue
			}
			youngest = min(youngest, m.at.Sub(zero.Add(number(m.number))))
			n++
		}
		return youngest, n
	}

	rounded := func(d time.Duration) string {
		if d == time.Hour {
			return "none"
		}
		return d.Round(100 * time.Millisecond).String()
	}
	for _, s := range steps {
		video, audio, n := youngestIn(s.from, s.to)
		picture, pictures := decodedIn(s.from, s.to)
		t.Logf("%-34s youngest delivered: video %s, audio %s (%d packets); decoded picture %s (%d)",
			s.name, rounded(video), rounded(audio), n, rounded(picture), pictures)
	}
	// from the arming command on, nothing younger than was asked for
	video, audio, n := youngestIn(armed.Add(inFlight), end)
	picture, pictures := decodedIn(armed.Add(inFlight), end)
	t.Logf("whole protected period: youngest video %s, audio %s (%d packets); decoded picture %s (%d)",
		rounded(video), rounded(audio), n, rounded(picture), pictures)
	if n == 0 || pictures == 0 {
		t.Fatal("no gameplay reached the destination while protected")
	}
	if video < d-50*time.Millisecond || audio < d-50*time.Millisecond {
		t.Errorf("gameplay only %s (video) %s (audio) old was delivered while %v was required", rounded(video), rounded(audio), d)
	}
	// the picture is measured against a calibrated clock: half a second of margin
	if picture < d-500*time.Millisecond {
		t.Errorf("a decoded picture only %s old was delivered while %v was required", rounded(picture), d)
	}
	if st := app.status(); st.Platforms[0].Connections != 1 || st.Platforms[0].Dropped != 0 {
		t.Errorf("did not keep one clean session: %+v", st.Platforms[0])
	}
	app.post("outputs/stop", `{"confirm":true}`)
	decodeCheck(t, rec.save(t))
}
