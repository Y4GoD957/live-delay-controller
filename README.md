<p align="center">
  <img src="internal/web/static/icon.svg" width="88" alt="Live Delay Controller logo">
</p>

<h1 align="center">Live Delay Controller</h1>

<p align="center">
  Turn your livestream delay on, off, up or down <b>while you are live</b>,
  without restarting OBS or reconnecting your platforms.<br>
  <a href="README.pt-BR.md"><b>🇧🇷 Leia em português</b></a>
</p>

<p align="center">
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.2/LiveDelayController-0.1.0-alpha.2-setup.exe"><b>⬇ Download the Windows installer</b></a>
  &nbsp;·&nbsp;
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.2/LiveDelayController-0.1.0-alpha.2-portable.zip">Portable ZIP</a>
  &nbsp;·&nbsp;
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/tag/v0.1.0-alpha.2">Release notes and checksums</a>
</p>

<p align="center">Version 0.1.0-alpha.2 · free · no account needed</p>

> [!WARNING]
> **Experimental pre-release.** YouTube, Twitch, Kick and Facebook have **not**
> been tested. Do not use it for the first time on a broadcast that matters.

![Overview with protection active](docs/images/after/overview-protected.png)

## What it does

OBS sends your video to this application, on your own computer, and the
application sends it on to your platforms. It holds the video for as long as you
ask. Nothing is re-encoded.

- Delay presets or a custom value, changed during the stream
- Stream sniping protection: nothing newer than the delay is sent, with a
  transition screen while it accumulates
- Several destinations at once (RTMP and RTMPS), each reconnecting on its own
- Setup assistant, compact mode, dark and light themes, Portuguese and English,
  tray icon and global hotkeys
- Stream keys kept in Windows Credential Manager

| Setup assistant | Platforms | Compact mode |
|---|---|---|
| ![Setup assistant](docs/images/after/wizard.png) | ![Platforms](docs/images/after/platforms.png) | ![Compact mode](docs/images/after/compact.png) |

## Requirements

| System | Status |
|---|---|
| Windows 11, 64-bit | tested, on one computer |
| Windows 10, 64-bit | expected to work, **not tested** |
| macOS, Linux | not supported |

You also need OBS Studio and the Microsoft Edge WebView2 runtime, which is part
of Windows 11. No terminal, no development tools.

## Install

1. Download the installer with the link above.
2. The program is **not code signed**, so Windows shows *Windows protected your
   PC*. Download only from this page, then *More info* > *Run anyway*.
3. *Next* > *Install* > *Finish*. No administrator rights needed.
4. Open **Live Delay Controller** from the Start menu. The setup assistant guides
   you.

## Set up OBS

Tip: create a new OBS profile first, so your current setup stays as it is.

1. *Settings > Stream*: Service **Custom**, Server `rtmp://127.0.0.1:1935/live`,
   Stream Key `obs` (any text).
2. *Settings > Output*: H.264, CBR, **keyframe interval 2 s**, AAC audio.
3. *Settings > Advanced > Stream Delay*: **off**.
4. In the application, *Platforms > Add platform*: paste each platform's server
   address and stream key **only there**.
5. *Start Streaming* in OBS.

## Use

Click **Enable delay**, a preset, **Protect** or **Return to live**, or use the
hotkeys:

| Shortcut | Action |
|---|---|
| Ctrl+Alt+F6 / F7 / F8 | 30 / 60 / 120 s delay |
| Ctrl+Alt+F9 | Return to live |
| Ctrl+Alt+F10 | Toggle delay |
| Ctrl+Alt+F11 | Toggle protection |

- Adding delay **replays** what viewers already saw; removing it **skips** what
  was waiting.
- Closing the window keeps you live. *Exit* in the tray menu ends the broadcast,
  and asks first.
- Protection cannot recall what was already sent, and each platform adds its own
  latency.

## Known limitations

- No real platform has been tested.
- Not tested: a clean computer, Windows 10, display scaling above 100%, screen
  readers, hotkeys inside games, long stability runs.
- H.264 and AAC only. No gradual speed-up or slow-down, no automatic updates.
- Open problem: [the application once did not exit](https://github.com/Y4GoD957/live-delay-controller/issues/24).

## Security and privacy

Everything runs on your computer. The application listens only on `127.0.0.1`,
sends your video only to the destinations you add, and has no telemetry or
account. Never share your stream key. See [SECURITY.md](SECURITY.md).

## Help

[Troubleshooting](docs/troubleshooting.md) ·
[OBS setup](docs/obs-setup.md) ·
[Installation and updates](docs/install.md) ·
[Stream Deck and Streamer.bot](docs/integrations.md) ·
[Report a problem](https://github.com/Y4GoD957/live-delay-controller/issues)

## License

The source is public, but this is **not an open source project**: no license has
been granted, and all rights are reserved by the author. Third party components
and their licenses are listed in `THIRD_PARTY_NOTICES.txt`, installed with the
application.

## Development

[Contributing](CONTRIBUTING.md) · [Architecture](docs/architecture.md) ·
[Decision records](docs/adr/) · [API](docs/api.md) ·
[Compatibility](docs/compatibility.md) · [Roadmap](ROADMAP.md)
