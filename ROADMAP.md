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
| Alpha.4: updates in the app, diagnostics, backup, recovery | Real OBS |

## Partly validated

- Interface: not tried with a screen reader, nor on the native window at display
  scales above 100%; the interface tests do not run in CI.
- Hotkeys: not tried inside a game.
- Stream Deck and Streamer.bot: tested with simulations, not with the products.
- Windows notifications and start with Windows after a real sign-in: not observed.

## Now: product maturity

Reliability before new features. Status as of v0.1.0-alpha.6 (2026-12-16); an
item is done only when the validation in the last column has actually happened.

| # | Item | Done when |
|---|------|-----------|
| 1 | Soak of the published executable, 5 min to 5 h 30 min (#4) | **5 min to 1 h passed** (alpha.3 executable); 3 h and 5 h 30 min running; alpha.4 not soaked. **Alpha.5: 5 min to 5 h 30 min passed** |
| 2 | Exit reliability and shutdown diagnostics (#24) | **done for diagnostics and tests**; the problem itself is not reproduced and #24 stays open; native exit tests are occasionally flaky |
| 3 | Resource baseline of engine and window | **measured** (docs/benchmarks.md); nothing optimized: no problem shown |
| 4 | Clear handling of a missing WebView2 | **done**, simulated absence only; not a computer that really lacks it |
| 5 | Graphical updates with verified downloads | **implemented**; check and download verified against the real releases, refusal on air tested; the updates from alpha.4 to alpha.5 and from alpha.5 to alpha.6 passed on hosted runners |
| 6 | Diagnostic center with a redacted report | **done** |
| 7 | Settings backup, restore and recovery from a damaged file | **done** |
| 8 | OBS setup checks (codecs, keyframe interval, stream delay) | **done**, tested with real OBS |
| 9 | Fuzzing and more protection regression tests | **fuzz tests and regression tests added**; fuzzing runs locally, not in CI |
| 10 | Next experimental release | **v0.1.0-alpha.5 published** after its exact files were validated |
| 11 | Alpha.6: features of `develop` | **v0.1.0-alpha.6 published** on 2026-12-16 from `7225e74` after its exact files were validated ([record](docs/releases/v0.1.0-alpha.6-validation.md)); integrations still to be tried with the real products |
| 12 | Alpha.7: corrections from practical validation | **Stage A complete, not published; waiting for the maintainer's draft authorization.** Replacement candidate `06862ce` (`2563f8b` invalidated) with [#83](https://github.com/Y4GoD957/live-delay-controller/issues/83) corrected: release verification, native validation and package comparison passed; six soaks and real OBS passed (the invalidated `2563f8b` had no transition screen on vertical 1080x1920) ([traceability](docs/alpha7-traceability.md), [record](docs/releases/v0.1.0-alpha.7-validation.md)) |

## Waiting for something outside this project

- **Real platforms (#2): postponed by the maintainer** on 2026-12-11. No platform
  is verified, so no version is production ready
  ([checklist](docs/platform-validation.md)).
- NVIDIA NVENC and Intel Quick Sync (#1): no such hardware.
- Clean Windows and Windows 10: no such environment. Windows Sandbox is not
  enabled on the development computer; enabling it needs an administrator and a
  restart.
- Continuous 6, 12 and 24 hour soak (#4): longer than a GitHub job.
- Display scaling and screen reader checks on the native window: not done.
- Code signing: needs a paid certificate.

## Optional integrations and personalization (unreleased)

| Item | Level | Missing |
|------|-------|---------|
| Output frame grid and screen splice fixes (#48) | Local, live decoder, 5 h 30 min soak | real platforms |
| Delay presets, shortcut profiles, themes | Local (browser, native window) | physical keyboard, display scaling |
| Stream Deck plugin, installed from Settings | Simulated Stream Deck | Stream Deck software and hardware; ready-made profiles |
| Streamer.bot WebSocket connection and C# snippets | Simulated server and stub | Streamer.bot itself |
| Vertical video second input (ADR 0008) | FFmpeg publishers | the Aitum plugin, a long soak |
| Warning for OBS outputs around the delay (#10) | Simulated OBS | a real multistream plugin |
| Unified chat, including its own window | Simulated messages, native window | a real source; direct platform adapters need an application registration with each platform, not authorized |

See [integrations](docs/integrations.md) and
[multistream plugins](docs/multistream-plugins.md).

## Later

- Different layouts per platform (see
  [multistream plugins](docs/multistream-plugins.md))
- Lossy encoding for photographs, animation and video on the transition screen;
  sound formats other than AAC and a volume control
- Gradual accumulation and catch-up (needs transcoding), HEVC/AV1, native OBS
  dock, Linux and macOS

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

- The native exit tests drive a real tray menu under the real mouse pointer and fail now and then without an application fault.
- The transition screen was not changed in this phase.
- The installer, upgrade and interface tests run only on a developer machine.
