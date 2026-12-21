# Compatibility matrix

Statuses: `NOT TESTED`, `LOCALLY VALIDATED` (FFmpeg and local servers),
`REAL OBS VALIDATED`, `PLATFORM VALIDATED`, `FAILED`, `BLOCKED`.

A local RTMP test never validates a platform.

## Transition screen size

Streaming resolution and the transition screen are separate limits. The
application relays any resolution the encoder produces, but the transition screen
(shown while protection arms or the delay is raised) is generated only for
pictures with the longer side up to 2560 pixels and an area up to 2560x1440, in
either orientation (1920x1080, 1080x1920 and 1440x2560 work; 4K does not).
For a larger picture nothing is sent while the screen is needed, which can
interrupt the media long enough for a platform to end the stream. Content younger
than the delay is never sent. Checked with decoded output at 1280x720,
1920x1080, 720x1280 and 1080x1920 (FFmpeg publisher; real OBS where the validation
record says so).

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

### v0.1.0-alpha.6

2026-12-15, with the published executable and local destinations. REAL OBS
VALIDATED: 1080p60 with x264 and AMD AMF, and a landscape and a portrait OBS
instance together (1280x720 and 720x1280). Aitum Multistream, NVENC and Quick
Sync remain NOT TESTED.

### v0.1.0-alpha.5

2026-12-14, with the published executable and local destinations. REAL OBS
VALIDATED: 1080p60, packaged broadcast with protection on and off (one session,
audio and video offsets identical), x264, AMD AMF and the OBS WebSocket. NVENC
and Quick Sync remain NOT TESTED.

### v0.1.0-alpha.4

2026-12-11, with the published files. REAL OBS VALIDATED: the packaged executable at
720p60, 2500 kbps x264, controlled only through its API (protection with the
transition screen; delay of 30 s, 1 min, 2 min and 30 s; one destination session;
recording decoded), plus OBS WebSocket with stream delay detection and x264
1280x720 in the end-to-end tests. The encoder matrix was not repeated; NVENC and
Quick Sync remain NOT TESTED.

### v0.1.0-alpha.3

2026-12-11, with the application code of this version, built with Go 1.27.5.
REAL OBS VALIDATED:

- the three rows of the table above (x264 and AMF at 1080p60 and at 720p60
  without B-frames, AMF at 1440p60) and OBS WebSocket;
- the packaged executable at 720p60, 2500 kbps x264, controlled only through its
  API: protection with 40 s, delay of 30, 60, 120, 30 and 0 s measured per packet
  within 70 ms of the request, one destination session, the window opened and
  ended twice on air, audio and video aligned.

The published files (built by GitHub Actions from `5808644`) were then tested the
same way with OBS: within 50 ms, one destination session. REAL OBS VALIDATED.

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
