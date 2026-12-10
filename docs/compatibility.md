# Compatibility matrix

Statuses: `NOT TESTED`, `LOCALLY VALIDATED` (FFmpeg and local servers),
`REAL OBS VALIDATED`, `PLATFORM VALIDATED`, `FAILED`, `BLOCKED`.

A local RTMP test never validates a platform.

## OBS Studio 32.0.4, Windows 11

1920x1080 at 60 fps, CBR 6000 kbps, keyframe interval 2 s, AAC 160 kbps stereo,
2026-12-10. Run with `scripts/obs-validation.ps1`.

| Encoder              | Status             | Notes                          |
|----------------------|--------------------|--------------------------------|
| x264                 | REAL OBS VALIDATED | B-frames 2                     |
| AMD AMF H.264        | REAL OBS VALIDATED | Radeon RX 7600, B-frames 2     |
| NVIDIA NVENC H.264   | NOT TESTED         | no NVIDIA GPU available        |
| Intel Quick Sync     | NOT TESTED         | no Intel GPU available         |
| HEVC, AV1            | not supported      |                                |
| 720p60, 1440p60      | NOT TESTED with OBS |                               |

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
| FFmpeg as RTMP server   | see issue #3      |
| YouTube Live            | NOT TESTED        |
| Twitch                  | NOT TESTED        |
| Kick                    | NOT TESTED        |
| Facebook Live           | NOT TESTED        |

## What platform tests still have to show

The transition screen changes the H.264 sequence header in the middle of the
stream (same resolution, profile and level). FFmpeg decodes this correctly. Each
platform's ingest and players still have to be checked.
