# Changelog

All notable changes are recorded here, following
[Keep a Changelog](https://keepachangelog.com/).

## [Unreleased]

### Fixed
- The `delay.decrease` command could lower the delay that strict protection
  holds.
- A destination that is the application's own ingest is refused.
- Arming protection with a shorter time could lower the delay it already held,
  for integrations and shortcuts without permission to weaken it.
- Global shortcuts no longer run while a new combination is being recorded.
- The default 600 s preset exceeded the default 300 s maximum.
- The popped-out chat window stopped updating while covered by another window.

### Added
- Named delay presets: create, rename, reorder, duplicate, choose a default and
  an increase/decrease step.
- Shortcut profiles, application-only shortcuts and preset shortcuts; more
  actions.
- *Appearance*: color themes with preview, contrast warnings, import and export.
- A read-only unified chat fed by local tools, with filters and a pop-out window.
  It does not connect to any platform by itself.
- Stream Deck plugin (tested only with simulated Stream Deck software), pairing
  approved in the window, and a state endpoint for integrations.
- The Stream Deck plugin ships with the application and is installed from
  Settings; keys have icons and editable text, a deleted preset is named on its
  key, and a preset dial was added.
- Optional second video input for a vertical canvas (off by default). Delay and
  protection apply to both videos; each destination chooses which it takes.
  Tested with a test publisher, not with the Aitum plugin.
- Streamer.bot connection over its WebSocket server: chat, commands from action
  names within chosen permissions, and state changes, plus C# snippets as an
  alternative. Tested only against a simulated server and a stub.
- A warning when OBS streams through another output or to another place, which
  the delay and protection do not cover.

- Settings > Integrations: authorize, replace and revoke the credentials of control surfaces and tools, each with chosen permissions; they survive restarts.
- Always on top works in any window mode, not only compact, and is remembered.
- The shortcut editor lists its actions from the engine's command catalog.

### Fixed
- A "show window" shortcut sent right after "hide" is no longer lost.
- Window commands from the engine are queued instead of replacing each other, are handed to the window once, and report an uncertain result when the window took them but did not confirm.

### Added

- **Changed behavior:** the shortcut "toggle protection" (Ctrl+Alt+F11 by default) now only arms protection until you tick *may remove protection* for it in the shortcut settings. A shortcut that removes protection is refused without that tick, a settings file you import never carries it, and the command API refuses commands that can remove protection (403).
- The engine can move the open window to a page or in and out of compact mode and learns whether it happened (`/api/window/command`). Shortcuts to open settings or diagnostics, toggle compact mode or the pin, and show or hide the window use it.
- Shortcut actions to only arm protection and to only leave it. Leaving protection is never in the defaults and is shown with a warning.

## [0.1.0-alpha.5] - 2026-12-15

Reliability release: fixes only. Still experimental; no real platform has been
verified. See
[release notes](docs/releases/v0.1.0-alpha.5.md).

### Fixed

- Pictures could share one instant at a destination that decodes at a constant
  frame rate, after the publisher reconnected under delay (#48).
- Output timestamps ran ahead of the clock at each such reconnection.
- After the computer stalled under delay, the transition screen covered media
  that was only late, leaving the output that far ahead of the clock for good
  and dropping up to a keyframe interval of gameplay.
- Output timestamps could run ahead of the clock for good when the delay was
  changed over the media of a stall (also in alpha.4). Video is now held until
  the clock reaches its timestamp, and the surplus delay is removed by an
  automatic jump on a keyframe.
- The tray menu and global shortcuts could lower or drop strict protection
  without confirmation.

## [0.1.0-alpha.4] - 2026-12-11

Maturity release: updates, diagnostics and recovery. Still experimental; no real
platform has been verified. See
[release notes](docs/releases/v0.1.0-alpha.4.md).

### Added

- The diagnostic page points out when OBS's own *Stream Delay* is on, which
  adds to the controller's delay.
- A taken port is explained in plain words instead of a network error.
- A *Diagnostics* page with an explanation and a fix for each check, including
  the keyframe interval measured on what OBS sends, and a report that can be
  copied or saved with private data removed.
- Export and import of settings (*Settings > Settings backup*), without stream
  keys, passwords or local file paths. Imported destinations that are new or
  point elsewhere arrive disabled and without a key.
- A damaged settings file no longer stops the application from opening: the last
  good copy is restored, the damaged file is kept and a warning is shown.
- Updates inside the application (*About > Updates*): channels with experimental
  versions as opt-in, release notes, verified download and confirmed
  installation, refused while on air. See
  [ADR 0005](docs/adr/0005-graphical-updates.md).
- The log records who asked the application to exit, whether that was cancelled
  and how long closing took. If closing stalls for 10 s, where every task was is
  written to `logs/shutdown-stacks.txt` (#24).

### Changed

- When the window cannot open because the WebView2 runtime is missing or broken,
  the application now says so and offers Microsoft's download page or the browser,
  instead of opening the browser without a word.

## [0.1.0-alpha.3] - 2026-12-11

Security release. No change to the interface or the media path. Still
experimental; no real platform has been verified. See
[release notes](docs/releases/v0.1.0-alpha.3.md).

### Security

- Built with Go 1.27.5, which fixes six standard library vulnerabilities present
  in the published 0.1.0-alpha.2 files: GO-2026-7037, 7038, 7039, 7049, 7051 and
  7052 ([#26](https://github.com/Y4GoD957/live-delay-controller/issues/26)).
- Packaging fails if the executable was not built with the pinned Go version,
  and the packaged executable is scanned for known vulnerabilities.

## [0.1.0-alpha.2] - 2026-12-11

Interface release. Still experimental; no real platform has been verified. See
[release notes](docs/releases/v0.1.0-alpha.2.md).

### Added

- Setup assistant on first run, with a local test that cannot go on air.
- Compact mode, optionally always on top, with remembered size and position.
- Dark, light and system themes; stream sniping protection page.
- Options to minimize to the tray and to quit when the window closes.
- Log search, filters, selection, copy, export, advice and troubleshooting.
- Bit rate and memory history and per destination figures.
- File picker for the transition screen and restore defaults.
- New application icon and About page.
- Notification button with grouped warnings and suggested actions.
- User guide in Portuguese installed with the application, in the Start menu.
- Interface tests in a real browser and in the native window.

### Changed

- The packages no longer include developer documents.
- Redesigned navigation and every page; grouped sidebar, top bar and status bar.
- Server addresses are prefilled only where the service documents one (Twitch).
  YouTube and Facebook addresses must be copied from their dashboards.
- Commands that would publish or weaken protection ask first.

### Fixed

- Repeated clicks no longer send repeated commands.
- The window is sized for the display scale.

## [0.1.0-alpha.1] - 2026-12-10

First experimental pre-release. See
[release notes](docs/releases/v0.1.0-alpha.1.md) for what was validated.

### Added

- Local RTMP ingest, compressed media buffer and keyframe-aligned delay engine.
- Persistent RTMP/RTMPS outputs with independent queues and reconnection.
- Stream sniping protection that never sends gameplay younger than the requested
  delay.
- Generated transition screen with text, color, size, alignment, logo, countdown,
  graphic background image and AAC sound loop, also used when a stream starts
  with a delay already set.
- Window (WebView2) with Portuguese and English interface, tray icon, single
  instance, exit confirmation while broadcasting and start with Windows.
- Windows notifications for delay, protection, OBS, destination changes and
  problems, with per-group settings.
- Global hotkeys with an editor and a test mode for trying them inside games.
- Authenticated local API, control script, settings, log viewer and platform
  network test.
- OBS WebSocket status and opt-in scene rules.
- Stream keys stored in Windows Credential Manager.
- Windows installer, portable ZIP and checksums (not code signed).
- Memory and garbage collection figures; opt-in Go profiles.
- End-to-end continuity tests, benchmark script and a soak test with failure
  injection and resource limits.

### Fixed

- A delay change could place the video between two frame positions, making
  constant frame rate decoders drop frames until the next change.
