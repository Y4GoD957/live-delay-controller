# Roadmap

"Validated" means exercised by tests on this machine against local RTMP servers.
No platform (YouTube, Twitch, Kick, Facebook) has been verified yet.

## Done

- [x] Phase 0: repository, documentation, architecture decisions

## Current

- [ ] Phase 1-3: proof of concept: ingest, buffer, delay engine, timestamps

## Planned

- [ ] Phase 4: persistent RTMP/RTMPS outputs with reconnection
- [ ] Phase 5: multiple destinations with failure isolation
- [ ] Phase 6: desktop interface and system tray
- [ ] Phase 7: control API, global hotkeys, OBS WebSocket, integrations
- [ ] Phase 8: long-duration tests, benchmarks, optimization
- [ ] Phase 9: Windows packaging and release

## Later

- Transition screen while delay accumulates
- Gradual delay accumulation and catch-up (needs transcoding)
- HEVC/AV1 through Enhanced RTMP
- Native OBS dock, Linux and macOS

## Known limitations

- Software is not yet usable for broadcasting.

## Technical debt

- None recorded yet.
