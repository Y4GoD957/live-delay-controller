# Live Delay Controller

A companion for OBS Studio that changes livestream delay **while the broadcast is
running**, without stopping OBS and without reconnecting to the streaming
platforms.

OBS publishes to a local RTMP endpoint. The application buffers the compressed
H.264/AAC packets and republishes them to one or more RTMP/RTMPS destinations.
Changing the delay moves a read position inside that buffer; nothing is
re-encoded and no output session is restarted.

> **Status: pre-release.** The delay engine is tested locally with FFmpeg playing
> OBS and local servers playing the platforms. It has **not** yet been verified
> with a real OBS session or with YouTube, Twitch, Kick or Facebook. Try it on a
> private or unlisted broadcast before relying on it. See
> [ROADMAP.md](ROADMAP.md).

## What works

- Enable, disable and change delay during a stream (presets or custom)
- Several destinations at once, each with its own queue and reconnection
- RTMP and RTMPS
- Global hotkeys, local HTTP API, web dashboard
- Stream keys kept in Windows Credential Manager

Not available yet: native window and tray icon, installer, transition screen,
OBS WebSocket integration, gradual speed-up or slow-down.

## Install

Requires Windows 10 or 11. Until a release is published, build from source with
Go 1.26 or newer:

```powershell
winget install GoLang.Go
git clone https://github.com/Y4GoD957/live-delay-controller.git
cd live-delay-controller
go build -o bin\ldc.exe .\cmd\ldc
.\bin\ldc.exe
```

A console window opens and the dashboard opens in your browser. **Closing the
console ends the broadcast**; closing the browser tab does not.

## Set up OBS

Do this before going live:

1. **Settings > Stream**: Service *Custom*, Server `rtmp://127.0.0.1:1935/live`,
   Stream Key: anything (for example `obs`).
2. **Settings > Output**: H.264 encoder, AAC audio, **keyframe interval 2 s**.
3. **Settings > Advanced > Stream Delay**: leave **disabled**.
4. In the dashboard, *Add platform* with the server URL and stream key from each
   platform.
5. *Start Streaming* in OBS. The platforms connect automatically.

When you stop streaming in OBS, delayed content that is still buffered is sent
first; the platform sessions close 30 seconds after the last frame.

## Using delay

| Key | Default action          |
|-----|-------------------------|
| F6  | 30 s delay              |
| F7  | 60 s delay              |
| F8  | 120 s delay             |
| F9  | Return to live          |
| F10 | Toggle                  |

While the application runs, these keys are captured system-wide: games will not
receive them. Change or remove them in the settings file.

How changes behave:

- **Adding delay replays** content viewers already saw.
- **Removing delay skips** the buffered content permanently.
- Changes take effect on the next keyframe (up to 2 s with the setting above).
- If you ask for more delay than has been buffered, the mode shows **BUFFERING**
  and viewers **do not have the new delay yet**.
- Setting a delay before the stream starts sends nothing until it has
  accumulated, and a platform may drop a silent connection.

## Settings

`%APPDATA%\LiveDelayController\config.json`, created on first run (see
[config/config.example.json](config/config.example.json)). Restart after editing.
Logs are in the `logs` folder beside it.

The buffer always keeps up to `maxDelaySeconds` (default 300) of video, so memory
use is roughly bitrate × duration: about 300 MB at 8 Mbps. `maxBufferMB` is a hard
cap.

## Automation

See [docs/api.md](docs/api.md) for the API, Stream Deck and Streamer.bot.

## Development

```powershell
go test ./internal/...                  # unit tests
go test -v -timeout 10m ./tests/e2e     # streaming tests, needs FFmpeg
.\scripts\benchmark.ps1                 # resource measurements
```

- [Architecture](docs/architecture.md)
- [Architecture decision records](docs/adr/)
- [Benchmarks](docs/benchmarks.md)
- [Contributing](CONTRIBUTING.md)
- [Security](SECURITY.md)
