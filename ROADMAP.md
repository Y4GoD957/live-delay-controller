# Roadmap

Levels used here and in [compatibility](docs/compatibility.md):

- **Local**: tests on this machine, FFmpeg as publisher, local RTMP/RTMPS
  destinations.
- **Real OBS**: OBS Studio 32.0.4 publishing to the application, local
  destination.
- **Platform**: a real service. **Nothing has reached this level yet.**

Open work is tracked in [GitHub issues](https://github.com/Y4GoD957/live-delay-controller/issues).

## Done

| Item                                                  | Level    |
|-------------------------------------------------------|----------|
| Ingest, buffer, delay engine, persistent outputs      | Real OBS |
| Stream sniping protection and transition screen       | Real OBS |
| Delayed startup behind the transition screen          | Local    |
| OBS WebSocket connection and scene reporting          | Real OBS |
| Scene rules                                           | Local    |
| RTMPS, reconnection, failure and stall isolation      | Local    |
| Short RTMP command interoperability (FFmpeg server)   | Local    |
| Window, tray, single instance, exit confirmation      | Local    |
| Global hotkeys, including with no window open         | Local    |
| Settings, logs, network test, start with Windows      | Local    |
| CPU and memory benchmarks (short runs)                | Local    |
| Portable ZIP, installer, checksums                    | Local    |
| Soak tool with failure injection and resource limits  | Local    |
| Transition images, text styling and sound             | Local    |
| Event notifications and hotkey test mode              | Local    |
| Redesigned interface, setup assistant, compact mode   | Local    |
| Automated interface tests (browser and native window) | Local    |
| Installer to exit as a new user; tray menu, file dialog | Local  |
| Packaged alpha.2 with OBS: delays up to 120 s         | Real OBS |
| Alpha.3 security release (Go 1.27.5), same coverage   | Real OBS |
| Automated upgrade test from alpha.1 and alpha.2       | Local    |

## Partly validated

- Interface: not tried with a screen reader, nor on the native window at display
  scales above 100%; the interface tests do not run in CI.
- Hotkeys: not tried inside a game.
- Stream Deck and Streamer.bot: script tested, not with the products.
- Windows notifications and start with Windows after a real sign-in: not observed.

## Now: product maturity

Reliability before new features. Order of work; each item is done only when the
validation in the last column has actually happened.

| # | Item | Done when |
|---|------|-----------|
| 1 | Soak of the published executable, 5 min to 5 h 30 min (#4) | runs on GitHub runners passed and recorded |
| 2 | Exit reliability and shutdown diagnostics (#24) | exit scenarios covered by tests |
| 3 | Resource baseline of engine and window | measured; optimized only where a problem shows |
| 4 | Clear handling of a missing WebView2 | tested with the runtime absent |
| 5 | Graphical updates with verified downloads | update from the app tested, refused on air |
| 6 | Diagnostic center with a redacted report | tests prove no secret appears in it |
| 7 | Settings backup, restore and recovery from a damaged file | tests for each path |
| 8 | OBS setup checks (codecs, keyframe interval, stream delay) | tested with real OBS |
| 9 | Fuzzing and more protection regression tests | in CI |
| 10 | Next experimental release | its exact files validated |

## Waiting for something outside this project

- **Real platforms (#2): postponed by the maintainer** on 2026-12-11. No platform
  is verified, so no version is production ready
  ([checklist](docs/platform-validation.md)).
- NVIDIA NVENC and Intel Quick Sync (#1): no such hardware.
- Clean Windows and Windows 10: no such environment. Windows Sandbox is not
  enabled on the development computer; enabling it needs an administrator and a
  restart.
- Continuous 6, 12 and 24 hour soak (#4): longer than a GitHub job.
- Code signing: needs a paid certificate.

## Later

- Different layouts per platform (see
  [multistream plugins](docs/multistream-plugins.md))
- Lossy encoding for photographs, animation and video on the transition screen;
  sound formats other than AAC and a volume control
- Gradual accumulation and catch-up (needs transcoding), HEVC/AV1, native OBS
  dock, Stream Deck plugin, Linux and macOS

## Known limitations

- Only H.264 video with AAC audio; Enhanced RTMP is refused.
- Audio-only streams are not supported: playback starts on a video keyframe.
- Changes apply on a keyframe, and may add a few frames over the requested delay.
- The transition screen needs mono or stereo audio and at most 2560x1440; it uses
  about 0.9 Mbps at 1080p60.
- Each output starts at a keyframe, so the first seconds after connecting are
  not sent.
- If the memory limit cannot hold the delay, the delay is reduced and an error is
  shown; with protection on, gameplay is withheld instead.
- The executable is not code signed.

## Technical debt

- `cmd/ldc` has no automated tests; its lifecycle was checked by script.
- The installer, upgrade and interface tests run only on a developer machine.
