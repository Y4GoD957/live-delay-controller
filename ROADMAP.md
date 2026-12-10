# Roadmap

"Validated" means exercised by tests on this machine, with FFmpeg as the
publisher and local RTMP/RTMPS servers as destinations. **No real OBS session and
no platform (YouTube, Twitch, Kick, Facebook) has been verified yet.**

Open work is tracked in [GitHub issues](https://github.com/Y4GoD957/live-delay-controller/issues)
and milestones.

## Done and validated locally

- [x] RTMP ingest, compressed circular buffer, keyframe and IDR detection
- [x] Delay engine: instant rewind, instant return, changes during the stream
- [x] Timestamp rebasing; audio and video keep the same offset
- [x] Persistent RTMP and RTMPS outputs, reconnection, failure and stall isolation
- [x] Local API with authentication, stream keys in Windows Credential Manager
- [x] Output start and stop following the incoming stream
- [x] CPU and memory benchmarks (short runs)

## Implemented, only partly validated

- [ ] Web dashboard: main flows checked manually, no automated UI tests
- [ ] Global hotkeys: registration, dispatch and conflicts tested; not tried
      inside a game
- [ ] Stream Deck and Streamer.bot: script tested, not with the products

## Next (v0.1.0)

- [ ] Validate with real OBS Studio (#1)
- [ ] Verify against the real platforms (#2)
- [ ] Short RTMP command interoperability (#3)
- [ ] Long-duration test (#4)
- [ ] Portable release (#5)

## Later

- v0.2.0: native window and tray (#6), transition screen (#7), settings, logs and
  connection test (#8), OBS WebSocket (#9), multistream plugins (#10)
- v1.0.0: installer (#11)
- Unscheduled: gradual accumulation and catch-up (needs transcoding), HEVC/AV1,
  native OBS dock, Linux and macOS

## Known limitations

- Only H.264 video with AAC audio; Enhanced RTMP is refused.
- Audio-only streams are not supported: playback starts on a video keyframe.
- Changes apply on a keyframe, and may add a few frames over the requested delay.
- A delay set before the stream starts sends nothing until it accumulates.
- Each output starts at a keyframe, so the first seconds after connecting are
  not sent.
- If the memory limit cannot hold the delay, the delay is reduced and an error is
  shown, rather than stopping the output.
- The application runs in a console window; closing it ends the broadcast.

## Technical debt

- `controller.go` has no direct unit tests beyond the API tests.
- The race detector runs only in CI (no C compiler on the development machine).
- The FFmpeg destination test relies on a test-only protocol workaround (#3).
