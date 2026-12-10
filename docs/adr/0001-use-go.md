# ADR 0001: Implement the engine in Go

Status: accepted

## Context

The engine is mostly network I/O and packet scheduling: one RTMP server, several
RTMP/RTMPS clients, a large in-memory buffer and precise pacing. It must run
beside a game on Windows with low overhead and ship as a simple executable.

## Options

- **Go**: goroutines fit independent outputs; TLS in the standard library;
  single static binary; `gortmplib` (MIT, maintained by the MediaMTX authors)
  provides both RTMP server and client with access to raw messages.
- **Rust**: excellent performance, but needs the MSVC build tools and we found no
  RTMP server/client library we would trust as readily.
- **C++ with FFmpeg or GStreamer libraries**: powerful, with far more build and
  packaging complexity than a relay that never touches codecs needs.
- **Python/PyAV**: adequate throughput is plausible, but weaker packaging and
  timing behaviour under load.
- **TypeScript/Node**: single-threaded event loop and a large GC heap for the
  buffer make it a poor fit for the engine.

## Decision

Go, minimum version 1.26 (required by `gortmplib`).

## Consequences

Garbage collection must be watched with large buffers; packet payloads contain no
pointers, but heap growth needs to be measured and bounded.
