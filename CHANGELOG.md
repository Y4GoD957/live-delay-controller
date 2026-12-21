# Changelog

All notable changes are recorded here, following
[Keep a Changelog](https://keepachangelog.com/).

## [Unreleased]

### Security

- **Strict protection could be silently weakened.** With protection on, an
  ordinary delay command sent with the window's token (scripts,
  `ldc-control.ps1`) or by an integration with the *sensitive* permission
  shortened the delay while the application kept reporting *protected*.
  Confirmed in 0.1.0-alpha.6. No ordinary command shortens what protection holds
  now, whoever sends it; lowering or ending protection is a separate action that
  names it (see [the API](docs/api.md#stream-sniping-protection)).
- *Protected* is no longer reported once the source has stopped and the buffer
  has drained.
- Uninstalling and choosing to delete the data left `integrations.json` behind,
  so an integration authorized before stayed authorized after a reinstallation.
  Authorizations are now deleted first, ones left by an earlier removal are
  discarded on a first start, and an incomplete removal is reported. Affects
  0.1.0-alpha.6; if you deleted the data with it and installed again, revoke
  unknown entries in *Settings > Integrations*.

### Fixed

- A vertical video taller than 1440 pixels, such as 1080x1920, got no transition
  screen: while protection was arming, its destinations received nothing. Nothing
  younger than the protection delay was ever sent. Present in 0.1.0-alpha.6.
- Saving a form that had been filled before a change made elsewhere silently
  restored the old values ([#83](https://github.com/Y4GoD957/live-delay-controller/issues/83)).
  This could turn automatic start back on, so that after a restart publishing
  from OBS sent to the enabled destinations without a click. The application now
  refuses such a save, keeps what was typed and asks for a reload. Present in
  0.1.0-alpha.6 and earlier.
- **API change:** `PUT` on settings, transition, OBS, Streamer.bot and a
  destination requires `If-Match` with the revision that was read; without it
  the answer is 428, and 412 when the values changed
  ([API](docs/api.md#changing-what-was-read)). Scripts that changed settings
  with `PUT` must be updated. `ldc-control.ps1` and the integration plugins are
  not affected.
- The same removal left `window.json` behind.
- `window.show`, `window.hide` and `window.toggle` were missing from the command
  catalog when shortcuts were off (`-no-hotkeys`). Hiding closes the window to
  the tray even when closing it quits, and showing answers only once the window
  is there.
- The chat's separate window was a generic browser popup that also took window
  commands, so some of them did nothing or reported a failure. It is now a chat
  window of the application: no address bar, no window controls, open while the
  main window is hidden and closed when the application exits.
- The window of an instance started with `-config` could not be reopened while
  another instance's window was open, and `-page` was ignored.
- The step buttons of the window ignored the configured adjustment step, and so
  did `/api/delay/increase` and `/api/delay/decrease`.
- Shortcuts are checked when changed: unknown keys, modifiers alone and two
  active ones on the same keys, however written, are refused. A global shortcut
  without a modifier gets a warning.
- `localhost`, `127.0.0.1` and `::1` count as one server when looking for two
  destinations that would publish the same stream.
- A settings file with a byte order mark was treated as damaged.
- Without video the delay no longer reports buffering progress, and integrations
  report *offline* rather than *protected* or *arming* once nothing is on air.
- The diagnostics said the global shortcuts were registered in a run that
  registers none.
- After the source ended, destinations kept reconnecting with nothing to send.
- Saving refuses an empty preset list and a new preset above the maximum delay,
  and a backup no longer carries shortcut confirmations.
- The log records what was asked to change, by which kind of caller and with
  what outcome, changes of delay and protection, and startup failures. It holds
  no tokens, keys or request contents.
- Settings changed by a script or an integration appear in the open window. A
  form with unsaved edits is left as it is, with a notice.
  The window tells its own saves apart by the revision each one produced, so a
  change made elsewhere right after a save is not missed, and a command from the
  top bar does not let a later change redraw over typed text.
- Saving *Settings* merged repeated delay presets and sorted them. The presets
  are now edited only in *Delay control*, which *Settings* links to.
- Named delay buttons overlapped each other in compact mode.
- A theme with unreadable colors could hide the way to undo it.
- Menu names read by screen readers stayed in the previous language.
- Recording a key combination already assigned gave no warning.
- The built-in shortcut profile was called *Default* in Portuguese.
- The *may remove protection* box broke shortcut rows apart.
- *Diagnostics* said it was waiting for OBS while receiving from it.
- Wording: singular counts, the buffer size against the maximum delay, the tray
  protection entry and the disabled delay step button.
- A shortcut or tray entry refused to keep protection now says so in the user's
  language, instead of appearing as a "streaming problem" with technical text.
- The user guide describes how shortcuts treat protection, and the features of
  0.1.0-alpha.6.
- A plan of the practical tests in stages and proposed criteria for the first
  Beta.

## [0.1.0-alpha.6] - 2026-12-16

Features of `develop` on top of every alpha.5 fix. Still experimental; no real
platform has been verified, and the integrations have been tested with
simulations only, not with the Stream Deck software, Streamer.bot, Aitum
Multistream or a chat platform. See
[release notes](docs/releases/v0.1.0-alpha.6.md).

### Changed

- Shortcuts that remove protection, including *return to live* while protection
  holds and *toggle protection* (Ctrl+Alt+F11 by default), now need *may remove
  protection* ticked in the shortcut settings. Without it, *toggle protection*
  only arms. A settings file you import never carries the tick, and the command
  API refuses commands that can remove protection (403).

### Added

- Named delay presets: create, rename, reorder, duplicate, choose a default and
  an increase/decrease step.
- Shortcut profiles, application-only shortcuts, preset shortcuts and more
  actions, including only arming or only leaving protection, and opening pages,
  compact mode, always on top, and showing or hiding the window.
- *Appearance*: color themes with preview, contrast warnings, import and export.
- Always on top in any window mode, remembered.
- *Settings > Integrations*: authorize, replace and revoke the credentials of
  control surfaces and tools, each with chosen permissions; pairing approved in
  the window; a command catalog and a state endpoint.
- Stream Deck plugin, installed from Settings: keys with icons, editable text and
  the real state, a preset dial, and a notice on a key whose preset was deleted.
- Streamer.bot connection over its WebSocket server: chat, commands from action
  names within chosen permissions, and state changes, plus C# snippets.
- A read-only unified chat fed by those tools, with filters, colors and a
  separate window. It does not connect to any platform by itself.
- Optional second video input for a vertical canvas (off by default). Delay and
  protection apply to both videos; each destination chooses which it takes, and
  *Diagnostics* checks the input.
- A warning when OBS streams through another output or to another place, which
  the delay and protection do not cover.

### Fixed

- A destination that is the application's own ingest is refused.
- Two enabled destinations with the same server and stream key are refused: the
  platform would drop one of them over and over.
- The default 600 s preset exceeded the default 300 s maximum.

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
