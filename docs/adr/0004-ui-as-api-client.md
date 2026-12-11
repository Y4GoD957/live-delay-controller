# ADR 0004: The user interface is a client of the local API

Status: accepted

## Context

Hotkeys, Stream Deck, Streamer.bot and the graphical interface all issue the same
commands. Closing the window must not stop the broadcast, and a crash in the
interface must not either.

## Decision

The engine exposes a localhost HTTP API, and the interface is a web frontend that
uses only that API.

One executable, two processes:

- `ldc` is the engine, with a small native tray icon (Win32, no UI toolkit).
- `ldc ui` is the window: the frontend in the WebView2 runtime that Windows
  already ships, through `github.com/jchv/go-webview2` (pure Go, MIT). The engine
  starts it on demand and it exits when closed.

The window process reads the API token from the token file, so the token is never
on a command line. Without WebView2 the user can open the interface in the
browser instead.

## Alternatives

- **Wails**: brings its own build tool and binds the engine to the window
  lifecycle; the tray still needs separate work.
- **Tauri with the engine as a sidecar**: adds a Rust toolchain and a second
  binary for a window that only shows a local page.
- **Native widgets**: a second implementation of the interface.

## Consequences

- No web runtime stays in memory while the window is closed.
- The WebView2 binding is a small, little-changing dependency; if it stops being
  maintained, the browser fallback still works.
- Killing the engine process, shutting Windows down or losing the network ends
  the broadcast. No service or elevation is used to hide this.
