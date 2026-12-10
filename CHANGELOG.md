# Changelog

All notable changes are recorded here, following
[Keep a Changelog](https://keepachangelog.com/).

## [Unreleased]

### Added

- Hotkey test mode, to check shortcuts inside a game without changing the delay.

- Windows notifications for delay, protection, OBS and destination changes, each
  group with its own setting.

- Transition screen text color, size and alignment, graphic background images and
  an AAC sound loop.
- Memory, heap and garbage collection figures; opt-in Go profiles.

- Stream sniping protection that never sends gameplay younger than the requested
  delay.
- Generated transition screen with text, color, logo and countdown, also used when
  a stream starts with a delay already set.
- Window (WebView2) with Portuguese and English interface, tray icon, single
  instance, exit confirmation while broadcasting, notifications and start with
  Windows.
- Settings, hotkey editor, log viewer and platform network test.
- OBS WebSocket status and opt-in scene rules.
- Delay increase and decrease actions.
- Local RTMP ingest, compressed media buffer and keyframe-aligned delay engine.
- Persistent RTMP/RTMPS outputs with independent queues and reconnection.
- Authenticated local API, web dashboard and global hotkeys.
- Stream keys stored in Windows Credential Manager.
- End-to-end continuity tests, benchmark script and control script.

### Changed

- Default shortcuts now use Ctrl+Alt+F6 to F11, so games keep the plain function
  keys. Existing settings files keep their shortcuts.
- The `-no-browser` option was replaced by `-no-window`, `-minimized` and
  `-no-tray`.

### Fixed

- Protection could send one frame younger than the delay when the buffer memory
  limit was reached by a bit rate increase.

- Servers answering `onFCPublish` without arguments, such as FFmpeg's, are now
  accepted.
