package e2e

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Y4GoD957/live-delay-controller/internal/media"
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
func configureOBS(t *testing.T, root, server, video string, enc obsEncoder) {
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
		"[Video]\nBaseCX=1920\nBaseCY=1080\nOutputCX=1920\nOutputCY=1080\nFPSType=0\nFPSCommon=60\n"+
		"[Output]\nMode=Advanced\nDelayEnable=false\nReconnect=true\n"+
		"[AdvOut]\nEncoder=%s\nAudioEncoder=ffmpeg_aac\nTrack1Bitrate=160\nTrackIndex=1\n"+
		"[Audio]\nSampleRate=48000\nChannelSetup=Stereo\n", enc.id))
	settings := map[string]any{"bitrate": 6000, "rate_control": "CBR", "keyint_sec": 2}
	for k, v := range enc.settings {
		settings[k] = v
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
	writeJSONFile(t, filepath.Join(config, "basic", "scenes", "LDC.json"), map[string]any{
		"name": "LDC", "current_scene": "Gameplay", "current_program_scene": "Gameplay",
		"scene_order": []any{map[string]any{"name": "Gameplay"}},
		"sources":     []any{source, scene},
	})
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

func startOBS(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "bin", "64bit")
	cmd := exec.Command(filepath.Join(dir, "obs64.exe"), "--portable", "--multi", "--profile", "LDC",
		"--collection", "LDC", "--startstreaming", "--minimize-to-tray", "--disable-updater",
		"--disable-shutdown-check")
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatalf("start OBS: %v", err)
	}
	t.Cleanup(func() {
		// only the process started here
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("OBS log:\n%s", obsLog(root))
		}
	})
}

func testVideo(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gameplay.mp4")
	out, err := exec.Command("ffmpeg", "-hide_banner", "-v", "error",
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=60",
		"-f", "lavfi", "-i", "anoisesrc=sample_rate=48000:amplitude=0.2",
		"-t", "180", "-c:v", "libx264", "-preset", "ultrafast", "-crf", "23", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-ac", "2", path).CombinedOutput()
	if err != nil {
		t.Fatalf("generate test video: %v: %s", err, out)
	}
	return path
}

func TestRealOBS(t *testing.T) {
	root := os.Getenv("LDC_OBS_DIR")
	if root == "" {
		t.Skip("set LDC_OBS_DIR to a portable OBS copy (scripts/obs-validation.ps1)")
	}
	requireFFmpeg(t)
	if strings.Contains(strings.ToLower(root), "program files") {
		t.Fatal("LDC_OBS_DIR must be a disposable copy: its configuration is overwritten")
	}
	video := testVideo(t)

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
			configureOBS(t, root, u, video, enc)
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
			t.Logf("engine: resyncs=%d clamps=%d", st.Resyncs, st.Clamps)
			if st.Resyncs != 0 || st.Clamps != 0 {
				t.Errorf("engine had to repair the stream: %+v", st)
			}
			h.pipeline.Outputs.Stop()
			decodeCheck(t, rec.save(t))
		})
	}
}
