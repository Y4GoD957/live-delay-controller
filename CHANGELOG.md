# Changelog

All notable changes are recorded here, following
[Keep a Changelog](https://keepachangelog.com/).

## [Unreleased]

## [0.1.0-alpha.1] - 2026-12-10

First experimental pre-release. See
[release notes](docs/releases/v0.1.0-alpha.1.md) for what was validated.

### Added

- Local RTMP ingest, compressed media buffer and keyframe-aligned delay engine.
- Persistent RTMP/RTMPS outputs with independent queues and reconnection.
- Stream sniping protection that never sends gameplay younger than the requested
  delay.
- Generated transition screen with text, color, size, alignment, logo, countdown,
  graphic background image and AAC sound loop, also used when a stream starts
  with a delay already set.
- Window (WebView2) with Portuguese and English interface, tray icon, single
  instance, exit confirmation while broadcasting and start with Windows.
- Windows notifications for delay, protection, OBS, destination changes and
  problems, with per-group settings.
- Global hotkeys with an editor and a test mode for trying them inside games.
- Authenticated local API, control script, settings, log viewer and platform
  network test.
- OBS WebSocket status and opt-in scene rules.
- Stream keys stored in Windows Credential Manager.
- Windows installer, portable ZIP and checksums (not code signed).
- Memory and garbage collection figures; opt-in Go profiles.
- End-to-end continuity tests, benchmark script and a soak test with failure
  injection and resource limits.

### Fixed

- A delay change could place the video between two frame positions, making
  constant frame rate decoders drop frames until the next change.
