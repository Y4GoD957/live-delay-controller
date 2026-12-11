# Live Delay Controller

A companion for OBS Studio that changes livestream delay **while the broadcast is
running**, without stopping OBS and without reconnecting to the streaming
platforms.

OBS publishes to a local RTMP endpoint. The application buffers the compressed
H.264/AAC packets and republishes them to one or more RTMP/RTMPS destinations.
Changing the delay moves a read position inside that buffer; nothing is
re-encoded and no output session is restarted.

> **Status: experimental pre-release.** Tested locally with FFmpeg and local
> servers, and with OBS Studio 32 (x264 and AMD AMF) publishing to a local
> destination. **YouTube, Twitch, Kick and Facebook have not been verified.** Try
> it on a private or unlisted broadcast first. See
> [compatibility](docs/compatibility.md) and [ROADMAP.md](ROADMAP.md).

![Overview with protection active](docs/images/after/overview-protected.png)

## What works

- Enable, disable and change delay during a stream (presets or custom)
- Stream sniping protection: no gameplay younger than the delay is sent, with a
  transition screen while it accumulates
- Several destinations at once, each with its own queue and reconnection
- RTMP and RTMPS
- Window with a setup assistant, compact mode, dark and light themes, Portuguese
  and English, tray icon, global hotkeys and local HTTP API
- OBS WebSocket status and optional per-scene rules
- Stream keys and passwords kept in Windows Credential Manager

Not available yet: gradual speed-up or slow-down, animation or video and
detailed photographs on the transition screen, HEVC and AV1, automatic updates.

The transition screen takes a text with color, size and alignment, a logo, a
countdown, a background color or a graphic image (PNG, JPEG, WebP), and an
optional AAC sound loop matching the stream. It never contains anything from your
gameplay, microphone or desktop. If a file cannot be used, the plain screen is
sent instead.

## Install

Requires Windows 10 or 11 with the WebView2 runtime (included in Windows 11).
See [installation](docs/install.md), [OBS setup](docs/obs-setup.md) and [troubleshooting](docs/troubleshooting.md).
Download the installer or the portable ZIP from the repository's **Releases**
page. They are experimental pre-releases and are not code signed. To run from
source instead, with Go 1.26 or newer:

```powershell
winget install GoLang.Go
git clone https://github.com/Y4GoD957/live-delay-controller.git
cd live-delay-controller
go build -ldflags "-H windowsgui" -o bin\ldc.exe .\cmd\ldc
.\bin\ldc.exe
```

The window opens and an icon appears next to the clock. **Closing the window does
not stop the broadcast**; *Exit* in the tray menu does, and asks first while you
are on air. Starting the program again just shows the window.

Killing the process, shutting Windows down or losing the network interrupts the
stream.

## Set up OBS

Do this before going live:

1. **Settings > Stream**: Service *Custom*, Server `rtmp://127.0.0.1:1935/live`,
   Stream Key: anything (for example `obs`).
2. **Settings > Output**: H.264 encoder, AAC audio, **keyframe interval 2 s**.
3. **Settings > Advanced > Stream Delay**: leave **disabled**.
4. In the application, *Platforms > Add platform* with the server URL and stream
   key from each platform. Type the key only there.
5. *Start Streaming* in OBS. The platforms connect automatically.

When you stop streaming in OBS, delayed content that is still buffered is sent
first; the platform sessions close 30 seconds after the last frame.

To show the OBS scene and use scene rules, enable *Tools > WebSocket Server
Settings* in OBS and enter the password on the *OBS* page. The application only
reads from OBS: it never starts, stops or changes anything there.

## Using delay

| Shortcut      | Default action    |
|---------------|-------------------|
| Ctrl+Alt+F6   | 30 s delay        |
| Ctrl+Alt+F7   | 60 s delay        |
| Ctrl+Alt+F8   | 120 s delay       |
| Ctrl+Alt+F9   | Return to live    |
| Ctrl+Alt+F10  | Toggle delay      |
| Ctrl+Alt+F11  | Toggle protection |

Change them on the *Hotkeys* page. They are registered with the Windows hotkey
API: while the application runs, the combination is delivered only to it and the
focused game does not receive it. A combination another program already took is
reported on the same page. No keyboard hook or injection is used. They have not
been tried inside games, with anti-cheat software or with elevated programs
focused; **Test hotkeys** on that page shows whether yours arrive, and which
window was in front, without changing the delay.

How changes behave:

- **Adding delay replays** content viewers already saw.
- **Removing delay skips** the buffered content permanently.
- Changes take effect on the next keyframe (up to 2 s with the setting above).
- Without protection, asking for more delay than is buffered shows **BUFFERING**
  and viewers **do not have the new delay yet**.

### Stream sniping protection

With protection on, gameplay younger than the requested delay never leaves your
computer: the transition screen is sent until enough has accumulated. It stays on
across reconnections and errors until you turn it off.

It cannot recall what was already sent, and each platform adds its own latency on
top of this delay.

## Settings

`%APPDATA%\LiveDelayController\config.json`, created on first run (see
[config/config.example.json](config/config.example.json)). Most settings can
be changed in the application; restart after editing the file by hand. Logs are
in the `logs` folder beside it.

The buffer always keeps up to `maxDelaySeconds` (default 300) of video, so memory
use is roughly bitrate × duration: about 300 MB at 8 Mbps. `maxBufferMB` is a hard
cap.

## Automation

See [docs/api.md](docs/api.md) for the API, Stream Deck and Streamer.bot.

## Development

```powershell
go test ./internal/...                  # unit tests
go test -v -timeout 10m ./tests/e2e     # streaming tests, needs FFmpeg
go test -v ./tests/ui                   # interface tests, needs Edge and FFmpeg
.\scripts\benchmark.ps1                 # resource measurements
```

- [Architecture](docs/architecture.md)
- [Architecture decision records](docs/adr/)
- [Benchmarks](docs/benchmarks.md)
- [Releasing, updating and signing](docs/releasing.md)
- [Contributing](CONTRIBUTING.md)
- [Security](SECURITY.md)
