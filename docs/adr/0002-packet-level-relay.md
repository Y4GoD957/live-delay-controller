# ADR 0002: Relay compressed RTMP packets, without FFmpeg in the media path

Status: accepted

## Context

Delay must change without restarting output sessions. We need to own the output
session, choose which packet is sent next and rewrite its timestamp.

## Options

- **FFmpeg subprocess per output**: FFmpeg owns the RTMP session. We would have to
  feed it a re-muxed stream through a pipe and keep that stream valid across
  cuts, with limited visibility into connection state and backpressure.
- **GStreamer pipeline**: capable, but adds a large runtime dependency for work
  that needs no codec processing.
- **MediaMTX**: a media router. We did not identify a way to move a read position
  inside a live stream through it, so it would not remove the core work.
- **Own relay on `gortmplib`**: H.264 access units and AAC frames are forwarded
  unchanged; only timestamps and ordering decisions are ours.

## Decision

Own relay on `gortmplib` at message level. FFmpeg is a development and test tool
only (test sources and decoded-output verification).

## Consequences

- No transcoding: CPU and GPU cost stays small. This still has to be measured.
- Timestamp correctness, codec configuration and keyframe handling are our
  responsibility and need end-to-end tests.
- Features that need new frames (transition screen, speed-up catch-up) require a
  separate encoding step and are deferred.
- Initial codec support is H.264 and AAC; Enhanced RTMP (HEVC, AV1, multitrack)
  is rejected explicitly rather than forwarded untested.
