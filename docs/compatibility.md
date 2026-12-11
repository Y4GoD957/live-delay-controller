# Compatibility matrix

Statuses: `NOT TESTED`, `LOCALLY VALIDATED` (FFmpeg and local servers),
`REAL OBS VALIDATED`, `PLATFORM VALIDATED`, `FAILED`, `BLOCKED`.

A local RTMP test never validates a platform.

## OBS Studio 32.0.4, Windows 11

AAC 160 kbps stereo, keyframe interval 2 s, CBR, Radeon RX 7600, 2026-12-10. Run
with `scripts/obs-validation.ps1`.

All rows below were repeated or first run with the application code of
v0.1.0-alpha.1 (`b8ccfbb`), after the fix that keeps delay changes on the frame
grid.

| Video               | Encoder            | B-frames | Status             |
|---------------------|--------------------|----------|--------------------|
| 1080p60, 6000 kbps  | x264, AMD AMF      | 2        | REAL OBS VALIDATED |
| 720p60, 4500 kbps   | x264, AMD AMF      | 0        | REAL OBS VALIDATED |
| 1440p60, 12000 kbps | AMD AMF            | 2        | REAL OBS VALIDATED |

### Packaged v0.1.0-alpha.2

720p60, 2500 kbps, x264, 2 B-frames, 2026-12-11. OBS published to the packaged
executable, which was controlled only through its API (`TestPackagedBroadcast`).
REAL OBS VALIDATED: OBS WebSocket connected with a password; protection with 40 s
and the transition screen; delay of 30, 60, 120, 30 and 0 s, measured per packet
within 50 ms of the request; the window opened and ended twice on air; one
destination session; audio and video aligned; the recording decodes without
errors. The encoder matrix above was not repeated.

| Not covered                     | Status        |
|---------------------------------|---------------|
| NVIDIA NVENC H.264              | NOT TESTED (no NVIDIA GPU) |
| Intel Quick Sync                | NOT TESTED (no Intel GPU)  |
| Other keyframe intervals        | NOT TESTED with OBS        |
| HEVC, AV1                       | not supported |

Covered in each run: delay 0, 5, 12, 3 and 0 s, then protection with 40 s
(transition screen, then delayed gameplay) and return to live, with one
destination session, monotonic timestamps, aligned audio and video, and a
recording that FFmpeg decodes without errors.

The destination was a local test server, and OBS played a generated video rather
than capturing a game.

## Destinations

| Destination             | Status            |
|-------------------------|-------------------|
| Local RTMP server       | LOCALLY VALIDATED |
| Local RTMPS server      | LOCALLY VALIDATED |
| FFmpeg as RTMP server   | LOCALLY VALIDATED |
| YouTube Live            | NOT TESTED        |
| Twitch                  | NOT TESTED        |
| Kick                    | NOT TESTED        |
| Facebook Live           | NOT TESTED        |

## What platform tests still have to show

The transition screen changes the H.264 sequence header in the middle of the
stream (same resolution, profile and level). FFmpeg decodes this correctly. Each
platform's ingest and players still have to be checked.
