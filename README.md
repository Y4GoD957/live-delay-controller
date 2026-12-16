<p align="center">
  <img src="internal/web/static/icon.svg" width="88" alt="Live Delay Controller logo">
</p>

<h1 align="center">Live Delay Controller</h1>

<p align="center">
  Turn your livestream delay on, off, up or down <b>while you are live</b>,
  without restarting OBS or reconnecting your platforms.<br>
  <a href="README.pt-BR.md"><b>🇧🇷 Leia em português</b></a>
</p>

<h3 align="center">
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.6/LiveDelayController-0.1.0-alpha.6-setup.exe">⬇&nbsp;&nbsp;Download for Windows (installer)</a>
</h3>

<p align="center">
  Version <b>0.1.0-alpha.6</b> · 6 MB · free · no account needed<br>
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.6/LiveDelayController-0.1.0-alpha.6-portable.zip">Portable ZIP</a> ·
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.6/SHA256SUMS.txt">Checksums</a> ·
  <a href="https://github.com/Y4GoD957/live-delay-controller/releases/tag/v0.1.0-alpha.6">Release notes</a>
</p>

> [!IMPORTANT]
> **Using an older version? Update.** 0.1.0-alpha.6 adds presets, shortcut
> profiles, themes, control surface integrations and vertical video, and keeps
> every alpha.5 fix. From alpha.4 or alpha.5, use *About > Updates* on the
> experimental channel; otherwise choose *Exit* in the tray and run the new
> installer. Settings and stream keys are kept. Shortcuts that remove protection
> now need *may remove protection* ticked.

> [!WARNING]
> **Experimental pre-release.** YouTube, Twitch, Kick and Facebook have **not**
> been tested. Do not use it for the first time on a broadcast that matters.

![Overview with protection active](docs/images/after/overview-protected.png)

## What it is

A standalone Windows desktop application for people who stream with OBS Studio.
Free to download and use, with no subscription, no account and no cloud service:
your video is processed on your own computer. It lives in the system tray, is
operated entirely through its window, and needs no connection to GitHub to run.

It is built to keep your platform connections open while the delay changes. That
has been verified against local test servers, **not yet against real platforms**.

OBS sends your video to this application, on your own computer, and the
application sends it on to your platforms. It holds the video for as long as you
ask. Nothing is re-encoded.

- Delay presets or a custom value, changed during the stream
- Stream sniping protection: nothing newer than the delay is sent, with a
  transition screen while it accumulates
- Several destinations at once (RTMP and RTMPS), each reconnecting on its own
- Named delay presets, shortcut profiles and global or window-only hotkeys
- Light, dark and custom color themes; setup assistant, compact mode, always on
  top, Portuguese and English, tray icon
- Optional second video input for a vertical canvas, with the same delay and
  protection
- Optional Stream Deck plugin, Streamer.bot connection and read-only unified chat
  ([setup](docs/integrations.md)); **not tried with those products yet**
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
of Windows 11. No terminal, no development tools. If WebView2 is missing, the
interface opens in your browser; the free
[WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/) gives
you the application window.

## Quick start

1. **Install** and open it from the Start menu.
2. **Point OBS at it** (server `rtmp://127.0.0.1:1935/live`).
3. **Add your platform** in the application, with its stream key.
4. **Start Streaming** in OBS.
5. **Control the delay** from the window, the tray or the hotkeys.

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

While strict protection is on, a shortcut removes it only if you tick *may remove
protection* for that shortcut.

- Adding delay **replays** what viewers already saw; removing it **skips** what
  was waiting.
- Closing the window keeps you live. *Exit* in the tray menu ends the broadcast,
  and asks first.
- Protection cannot recall what was already sent, and each platform adds its own
  latency.

## Questions

**Is it free?** Yes. No subscription, no paid service, no account.

**Do I need GitHub, Git or a terminal?** No. Download the installer and use the
window.

**Does it replace OBS?** No. OBS still captures and encodes; this application
sends the result to your platforms.

**Will my live drop when I change the delay?** The application does not
reconnect for a delay change. A network or platform failure can still drop it,
and real platforms have not been tested yet.

**Why does Windows warn me?** The program is not code signed: a certificate is
paid.

**Is my stream key safe?** It is stored in Windows Credential Manager and sent
only to the platform you entered it for.

**How do I update or remove it?** Choose *Exit* in the tray, then run the new
installer; settings and keys stay. Remove it in *Windows Settings > Apps*.

## Known limitations

- No real platform has been tested.
- The Stream Deck plugin, the Streamer.bot connection and the vertical video have
  not been tried with the Stream Deck software or a device, Streamer.bot or Aitum
  Multistream. The chat does not connect to any platform by itself.
- Not tested: a clean computer, Windows 10, display scaling above 100%, screen
  readers, hotkeys inside games, runs of 6 hours or more.
- H.264 and AAC only. No gradual speed-up or slow-down.
- NVIDIA NVENC and Intel Quick Sync have not been tested.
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
[First real platform test (Portuguese)](docs/platform-test.pt-BR.md) ·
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
