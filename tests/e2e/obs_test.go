package e2e

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/Y4GoD957/live-delay-controller/internal/app"
	"github.com/Y4GoD957/live-delay-controller/internal/delay"
	"github.com/Y4GoD957/live-delay-controller/internal/media"
	"github.com/Y4GoD957/live-delay-controller/internal/obs"
	"github.com/Y4GoD957/live-delay-controller/internal/output"
)

// The tests in this file drive a real OBS Studio. They need LDC_OBS_DIR to point
// to a disposable portable copy, because its configuration is overwritten; use
// scripts/obs-validation.ps1. OBS plays a generated test video, captures no
// screen or audio device, and publishes only to 127.0.0.1.

type obsEncoder struct {
	id       string
	settings map[string]any
}

var obsEncoders = map[string]obsEncoder{
	"x264":  {"obs_x264", map[string]any{"preset": "veryfast", "bf": 2}},
	"amf":   {"h264_texture_amf", map[string]any{"bf": 2}},
	"nvenc": {"obs_nvenc_h264_tex", map[string]any{"bf": 2}},
	"qsv":   {"obs_qsv11_v2", map[string]any{"bframes": 2}},
}

// obsVideo is what OBS publishes. The defaults are 1080p60 at 6000 kbps with a
// 2 s keyframe interval; the LDC_OBS_* variables change them.
type obsVideo struct {
	width, height, kbps, keyint, bframes int
}

func videoFromEnv(t *testing.T) obsVideo {
	t.Helper()
	v := obsVideo{width: 1920, height: 1080, kbps: 6000, keyint: 2, bframes: 2}
	number := func(name string, into *int) {
		if s := os.Getenv(name); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 {
				t.Fatalf("%s=%q is not a number", name, s)
			}
			*into = n
		}
	}
	number("LDC_OBS_KBPS", &v.kbps)
	number("LDC_OBS_KEYINT", &v.keyint)
	number("LDC_OBS_BFRAMES", &v.bframes)
	if s := os.Getenv("LDC_OBS_SIZE"); s != "" {
		if _, err := fmt.Sscanf(s, "%dx%d", &v.width, &v.height); err != nil {
			t.Fatalf("LDC_OBS_SIZE=%q: %v", s, err)
		}
	}
	return v
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeJSONFile(t *testing.T, path string, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(data))
}

// configureOBS writes a complete portable configuration.
func configureOBS(t *testing.T, root, server, video string, enc obsEncoder, v obsVideo) {
	t.Helper()
	config := filepath.Join(root, "config", "obs-studio")
	if err := os.RemoveAll(config); err != nil {
		t.Fatal(err)
	}

	general := "[General]\nFirstRun=true\nLastVersion=536870916\nEnableAutoUpdates=false\nConfirmOnExit=false\n"
	writeFile(t, filepath.Join(config, "global.ini"), general)
	writeFile(t, filepath.Join(config, "user.ini"), general+
		"[Basic]\nProfile=LDC\nProfileDir=LDC\nSceneCollection=LDC\nSceneCollectionFile=LDC\n"+
		"[BasicWindow]\nWarnBeforeStartingStream=false\nWarnBeforeStoppingStream=false\n")

	profile := filepath.Join(config, "basic", "profiles", "LDC")
	writeFile(t, filepath.Join(profile, "basic.ini"), fmt.Sprintf("[General]\nName=LDC\n"+
		"[Video]\nBaseCX=%[1]d\nBaseCY=%[2]d\nOutputCX=%[1]d\nOutputCY=%[2]d\nFPSType=0\nFPSCommon=60\n"+
		"[Output]\nMode=Advanced\nDelayEnable=false\nReconnect=true\n"+
		"[AdvOut]\nEncoder=%[3]s\nAudioEncoder=ffmpeg_aac\nTrack1Bitrate=160\nTrackIndex=1\n"+
		"[Audio]\nSampleRate=48000\nChannelSetup=Stereo\n", v.width, v.height, enc.id))
	settings := map[string]any{"bitrate": v.kbps, "rate_control": "CBR", "keyint_sec": v.keyint}
	for key, value := range enc.settings {
		if key == "bf" || key == "bframes" {
			value = v.bframes
		}
		settings[key] = value
	}
	writeJSONFile(t, filepath.Join(profile, "streamEncoder.json"), settings)
	writeJSONFile(t, filepath.Join(profile, "service.json"), map[string]any{
		"type":     "rtmp_custom",
		"settings": map[string]any{"server": server, "key": "obs"},
	})

	source := map[string]any{
		"id": "ffmpeg_source", "versioned_id": "ffmpeg_source", "name": "Test video", "mixers": 255,
		"settings": map[string]any{"is_local_file": true, "local_file": filepath.ToSlash(video), "looping": true, "restart_on_activate": false},
	}
	scene := map[string]any{
		"id": "scene", "versioned_id": "scene", "name": "Gameplay",
		"settings": map[string]any{"id_counter": 1, "items": []any{map[string]any{"name": "Test video", "id": 1, "visible": true}}},
	}
	lobby := map[string]any{
		"id": "scene", "versioned_id": "scene", "name": "Lobby",
		"settings": map[string]any{"id_counter": 0, "items": []any{}},
	}
	writeJSONFile(t, filepath.Join(config, "basic", "scenes", "LDC.json"), map[string]any{
		"name": "LDC", "current_scene": "Gameplay", "current_program_scene": "Gameplay",
		"scene_order": []any{map[string]any{"name": "Gameplay"}, map[string]any{"name": "Lobby"}},
		"sources":     []any{source, scene, lobby},
	})
}

// enableWebSocket turns the obs-websocket server on in the portable copy.
func enableWebSocket(t *testing.T, root string, port int, password string) {
	t.Helper()
	writeJSONFile(t, filepath.Join(root, "config", "obs-studio", "plugin_config", "obs-websocket", "config.json"),
		map[string]any{"alerts_enabled": false, "auth_required": true, "first_load": false,
			"server_enabled": true, "server_password": password, "server_port": port})
}

// obsLog returns the lines of the newest OBS log that explain a failure.
func obsLog(root string) string {
	files, err := filepath.Glob(filepath.Join(root, "config", "obs-studio", "logs", "*.txt"))
	if err != nil || len(files) == 0 {
		return "no OBS log"
	}
	data, err := os.ReadFile(files[len(files)-1])
	if err != nil {
		return err.Error()
	}
	var keep []string
	for _, line := range strings.Split(string(data), "\n") {
		l := strings.ToLower(line)
		for _, word := range []string{"error", "fail", "encoder", "stream", "rtmp", "profile", "scene"} {
			if strings.Contains(l, word) {
				keep = append(keep, strings.TrimSpace(line))
				break
			}
		}
	}
	return strings.Join(keep, "\n")
}

// startOBS returns a function that ends the instance; it also runs on cleanup.
func startOBS(t *testing.T, root string) (stop func()) {
	t.Helper()
	dir := filepath.Join(root, "bin", "64bit")
	cmd := exec.Command(filepath.Join(dir, "obs64.exe"), "--portable", "--multi", "--profile", "LDC",
		"--collection", "LDC", "--startstreaming", "--minimize-to-tray", "--disable-updater",
		"--disable-shutdown-check")
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatalf("start OBS: %v", err)
	}
	stop = sync.OnceFunc(func() {
		// only the process started here
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	t.Cleanup(func() {
		stop()
		if t.Failed() {
			t.Logf("OBS log:\n%s", obsLog(root))
		}
	})
	return stop
}

func testVideo(t *testing.T, v obsVideo) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gameplay.mp4")
	out, err := exec.Command("ffmpeg", "-hide_banner", "-v", "error",
		"-f", "lavfi", "-i", fmt.Sprintf("testsrc2=size=%dx%d:rate=60", v.width, v.height),
		"-f", "lavfi", "-i", "anoisesrc=sample_rate=48000:amplitude=0.2",
		"-t", "180", "-c:v", "libx264", "-preset", "ultrafast", "-crf", "23", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-ac", "2", path).CombinedOutput()
	if err != nil {
		t.Fatalf("generate test video: %v: %s", err, out)
	}
	return path
}

func obsDir(t *testing.T) string {
	t.Helper()
	root := os.Getenv("LDC_OBS_DIR")
	if root == "" {
		t.Skip("set LDC_OBS_DIR to a portable OBS copy (scripts/obs-validation.ps1)")
	}
	requireFFmpeg(t)
	if strings.Contains(strings.ToLower(root), "program files") {
		t.Fatal("LDC_OBS_DIR must be a disposable copy: its configuration is overwritten")
	}
	return root
}

// switchScene plays the part of the user clicking a scene in OBS. The
// application itself never sends such a request.
func switchScene(t *testing.T, address, password, scene string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws://"+address, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 20)

	var hello struct {
		D struct {
			Authentication struct{ Salt, Challenge string }
		}
	}
	if err := wsjson.Read(ctx, conn, &hello); err != nil {
		t.Fatal(err)
	}
	hash := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return base64.StdEncoding.EncodeToString(sum[:])
	}
	a := hello.D.Authentication
	var reply map[string]any
	for _, message := range []map[string]any{
		{"op": 1, "d": map[string]any{"rpcVersion": 1, "authentication": hash(hash(password+a.Salt) + a.Challenge), "eventSubscriptions": 0}},
		{"op": 6, "d": map[string]any{"requestType": "SetCurrentProgramScene", "requestId": "1", "requestData": map[string]string{"sceneName": scene}}},
	} {
		if err := wsjson.Write(ctx, conn, message); err != nil {
			t.Fatal(err)
		}
		if err := wsjson.Read(ctx, conn, &reply); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRealOBSWebSocket(t *testing.T) {
	root := obsDir(t)
	v := videoFromEnv(t)
	video := testVideo(t, v)
	h := newHarness(t)
	configureOBS(t, root, strings.TrimSuffix(h.rtmpURL, "/obs"), video, obsEncoders["x264"], v)

	address := freeAddr(t)
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	password := hex.EncodeToString(random[:])
	enableWebSocket(t, root, n, password)
	// the delay of OBS itself must be noticed; one second keeps the test short
	ini := filepath.Join(root, "config", "obs-studio", "basic", "profiles", "LDC", "basic.ini")
	profile, err := os.ReadFile(ini)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, ini, strings.Replace(string(profile), "DelayEnable=false", "DelayEnable=true\nDelaySec=1", 1))

	scenes := make(chan string, 8)
	client := obs.New(func(s string) { scenes <- s }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { client.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	client.Configure(obs.Settings{Address: address, Password: password})

	wait := func(what string, ok func(obs.Status) bool) obs.Status {
		t.Helper()
		deadline := time.Now().Add(45 * time.Second)
		for {
			s := client.Status()
			if ok(s) {
				return s
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %+v", what, s)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}

	stop := startOBS(t, root)
	st := wait("connect and stream", func(s obs.Status) bool { return s.Connected && s.Streaming && s.Version != "" && s.Scene != "" })
	t.Logf("OBS %s, scene %q, scenes %v", st.Version, st.Scene, st.Scenes)
	wait("the stream delay of OBS", func(s obs.Status) bool { return s.StreamDelay })
	if st.Scene != "Gameplay" || len(st.Scenes) != 2 || st.Recording {
		t.Errorf("status = %+v", st)
	}

	// OBS may announce its first scene while loading; only the switch counts
	for len(scenes) > 0 {
		<-scenes
	}
	switchScene(t, address, password, "Lobby")
	select {
	case got := <-scenes:
		if got != "Lobby" {
			t.Errorf("scene event = %q", got)
		}
		t.Log("scene change reported")
	case <-time.After(10 * time.Second):
		t.Fatal("scene change not reported")
	}

	stop()
	wait("notice OBS closing", func(s obs.Status) bool { return !s.Connected })
	startOBS(t, root)
	wait("reconnect after OBS restarted", func(s obs.Status) bool { return s.Connected })
	t.Log("reconnected after restart")
}

func TestRealOBS(t *testing.T) {
	root := obsDir(t)
	v := videoFromEnv(t)
	video := testVideo(t, v)
	t.Logf("publishing %dx%d at %d kbps, keyframes every %d s, B-frames %d", v.width, v.height, v.kbps, v.keyint, v.bframes)

	names := strings.Split(os.Getenv("LDC_OBS_ENCODERS"), ",")
	if names[0] == "" {
		names = []string{"x264"}
	}
	for _, name := range names {
		enc, ok := obsEncoders[name]
		if !ok {
			t.Fatalf("unknown encoder %q", name)
		}
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, withSlate)
			rec := newRecorder(t, "127.0.0.1:0")
			h.add("recorder", rec.url())
			h.pipeline.Outputs.Start()

			u := strings.TrimSuffix(h.rtmpURL, "/obs")
			if _, _, err := net.SplitHostPort(strings.TrimPrefix(strings.TrimSuffix(u, "/live"), "rtmp://")); err != nil {
				t.Fatalf("ingest address %q: %v", u, err)
			}
			configureOBS(t, root, u, video, enc, v)
			startOBS(t, root)

			deadline := time.Now().Add(30 * time.Second)
			for !h.pipeline.Ingest.Status().Publishing {
				if time.Now().After(deadline) {
					t.Fatalf("OBS did not start publishing: %s", h.pipeline.Ingest.Status().LastError)
				}
				time.Sleep(200 * time.Millisecond)
			}
			time.Sleep(10 * time.Second)
			h.expectDelay(rec, 0)

			if p, frame := h.pipeline.Buffer.Source(); p == nil {
				t.Fatal("no video from OBS")
			} else {
				avcc := p.Config.Video.AVCConfig
				t.Logf("source: profile %d, level %d, frame interval %v", avcc.Profile, avcc.Level, frame)
			}

			h.change(5*time.Second, 6*time.Second)
			h.expectDelay(rec, 5*time.Second)
			h.change(12*time.Second, 6*time.Second)
			h.expectDelay(rec, 12*time.Second)
			h.change(3*time.Second, 6*time.Second)
			h.expectDelay(rec, 3*time.Second)
			h.change(0, 6*time.Second)
			h.expectDelay(rec, 0)

			// more than has ever been buffered: the transition screen fills in
			armed := h.protect(40 * time.Second)
			h.waitProtected(30 * time.Second)
			time.Sleep(3 * time.Second)
			returned := time.Now()
			h.change(0, 6*time.Second)
			time.Sleep(4 * time.Second)

			h.checkOneSession(rec, "recorder")
			_, _, packets := rec.snapshot()
			game, screen := h.checkWindow(packets, armed, returned, 40*time.Second)
			t.Logf("protected window: %d gameplay and %d screen frames", game, screen)
			if screen == 0 || game == 0 {
				t.Error("expected both the transition screen and delayed gameplay")
			}

			keyframes, videoPackets := 0, 0
			for _, p := range packets {
				if p.kind == media.KindVideo {
					videoPackets++
					if p.keyframe {
						keyframes++
					}
				}
			}
			t.Logf("destination: %d video packets, %d keyframes", videoPackets, keyframes)
			h.checkStream(packets)
			st := h.pipeline.Engine.Status(time.Now())
			t.Logf("engine: resyncs=%d clamps=%d recoveries=%d", st.Resyncs, st.Clamps, st.Recoveries)
			if st.Resyncs != 0 || st.Clamps != 0 {
				t.Errorf("engine had to repair the stream: %+v", st)
			}
			h.pipeline.Outputs.Stop()
			decodeCheck(t, rec.save(t))
		})
	}
}

// Two real OBS instances, one per canvas, feed the two lanes: a landscape one to
// the main ingest and a portrait one to the second input, as Aitum Vertical
// would. Protection and a delay change must hold for both destinations. It needs
// a second disposable copy in LDC_OBS_DIR_VERTICAL.
func TestRealOBSHorizontalAndVertical(t *testing.T) {
	wideRoot := obsDir(t)
	tallRoot := os.Getenv("LDC_OBS_DIR_VERTICAL")
	if tallRoot == "" {
		t.Skip("set LDC_OBS_DIR_VERTICAL to a second portable OBS copy")
	}
	if strings.Contains(strings.ToLower(tallRoot), "program files") || tallRoot == wideRoot {
		t.Fatal("LDC_OBS_DIR_VERTICAL must be its own disposable copy")
	}
	wideSize := videoFromEnv(t)
	tallSize := wideSize
	tallSize.width, tallSize.height = wideSize.height, wideSize.width
	t.Logf("landscape %dx%d and portrait %dx%d, %d kbps each", wideSize.width, wideSize.height, tallSize.width, tallSize.height, wideSize.kbps)

	h := newHarness(t, withSlate, func(o *app.Options) { o.Second = true })
	wide, tall := newRecorder(t, "127.0.0.1:0"), newRecorder(t, "127.0.0.1:0")
	h.add("wide", wide.url())
	if err := h.pipeline.Outputs.Set(output.Destination{ID: "tall", Name: "tall", URL: tall.url(), StreamKey: "test-key",
		Enabled: true, Vertical: true}); err != nil {
		t.Fatal(err)
	}
	h.pipeline.Outputs.Start()

	enc := obsEncoders["x264"]
	configureOBS(t, wideRoot, strings.TrimSuffix(h.rtmpURL, "/obs"), testVideo(t, wideSize), enc, wideSize)
	configureOBS(t, tallRoot, strings.TrimSuffix(h.verticalURL, "/vertical"), testVideo(t, tallSize), enc, tallSize)
	startOBS(t, wideRoot)
	startOBS(t, tallRoot)

	deadline := time.Now().Add(45 * time.Second)
	for !(h.pipeline.Ingest.Status().Publishing && h.pipeline.Second.Ingest.Status().Publishing) {
		if time.Now().After(deadline) {
			t.Fatalf("not both publishing: main %v, vertical %v", h.pipeline.Ingest.Status().Publishing, h.pipeline.Second.Ingest.Status().Publishing)
		}
		time.Sleep(200 * time.Millisecond)
	}
	time.Sleep(10 * time.Second)
	h.expectDelay(wide, 0)
	h.expectDelay(tall, 0)

	h.change(6*time.Second, 8*time.Second)
	h.expectDelay(wide, 6*time.Second)
	h.expectDelay(tall, 6*time.Second)

	const d = 30 * time.Second
	armed := h.protect(d)
	h.waitProtected(40 * time.Second)
	time.Sleep(5 * time.Second)
	end := time.Now()
	if st := h.pipeline.Second.Engine.Status(end); st.Protection != delay.ProtectionProtected {
		t.Errorf("protected reported while the portrait video is %v", st.Protection)
	}
	for id, rec := range map[string]*recorder{"wide": wide, "tall": tall} {
		h.checkOneSession(rec, id)
		_, _, packets := rec.snapshot()
		game, screen := h.checkWindow(packets, armed, end, d)
		t.Logf("%s: %d gameplay and %d screen frames", id, game, screen)
		if game == 0 || screen == 0 {
			t.Errorf("%s: expected both the screen and delayed gameplay", id)
		}
		h.checkStream(packets)
	}
	for _, lane := range []struct {
		name string
		st   delay.Status
	}{{"main", h.pipeline.Engine.Status(end)}, {"vertical", h.pipeline.Second.Engine.Status(end)}} {
		if lane.st.Resyncs != 0 || lane.st.Clamps != 0 {
			t.Errorf("%s lane had to repair the stream: %+v", lane.name, lane.st)
		}
	}
	h.pipeline.Outputs.Stop()
	for _, check := range []struct {
		rec  *recorder
		size string
	}{{wide, fmt.Sprintf("%d,%d", wideSize.width, wideSize.height)}, {tall, fmt.Sprintf("%d,%d", tallSize.width, tallSize.height)}} {
		path := check.rec.save(t)
		decodeCheck(t, path)
		out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height",
			"-of", "csv=p=0", path).Output()
		if err != nil || !strings.HasPrefix(strings.TrimSpace(string(out)), check.size) {
			t.Errorf("recording is %q (%v), want %s", out, err, check.size)
		}
	}
}
