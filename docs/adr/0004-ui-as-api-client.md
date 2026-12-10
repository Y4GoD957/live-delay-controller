# ADR 0004: The user interface is a client of the local API

Status: accepted for the boundary; desktop shell still open

## Context

Hotkeys, Stream Deck, Streamer.bot and the graphical interface all issue the same
commands. Closing the window must not stop the broadcast.

## Decision

The engine runs independently of any window and exposes a localhost HTTP API.
The interface is a web frontend that uses only that API.

## Open

The desktop shell (Wails, a plain WebView2 host, or Tauri with the engine as a
sidecar) will be chosen when the interface phase starts, based on system tray
support and build complexity at that time.
