# 0008. A second video lane for vertical canvases

## Status

Accepted.

## Context

Multistream plugins publish straight from OBS, around the delay and protection.
Additional horizontal destinations belong in the application, which already
fans one video out. A vertical canvas is a different encoded video and cannot be
derived without transcoding, which the runtime path does not do. Aitum
Multistream accepts a custom RTMP server for its vertical outputs, so it can
publish that video to the application.

## Decision

The pipeline may have a second lane: its own ingest listener (another loopback
port), buffer, delay engine and outputs. It is off by default and created at
startup.

- Every delay and protection request goes through `app.Engines`, which applies it
  to both engines. There is no separate way to control one lane.
- While both lanes are in use, the reported status is the less protected and less
  advanced of the two.
- A destination takes one of the two videos. One marked vertical stays off while
  the lane does not exist, and never receives the main video.

## Consequences

- Memory for the buffer roughly doubles while the lane is in use.
- The two videos are delayed by the same request but cut at their own keyframes,
  so their applied ages can differ by up to a keyframe interval. Each still
  never sends content younger than requested under protection.
- Metrics, the buffer display and publisher diagnostics describe the main video
  only; the vertical input reports whether it is receiving.
- OBS does not say where a plugin's output sends, so the application cannot
  confirm that such an output is feeding the second lane.
