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

## Next

- Find the cause of the application once not exiting
  ([#24](https://github.com/Y4GoD957/live-delay-controller/issues/24))
- Verify against the real platforms; needs the maintainer's accounts
  ([checklist](docs/platform-validation.md), #2)
- 15 and 30 minute soak of the published `v0.1.0-alpha.1` executable with the
  current harness, then runs of 1 to 24 hours, locally to avoid runner charges
  ([status](docs/stability.md), #4)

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
