# Live Delay Controller

A desktop companion for OBS Studio that changes livestream delay **while the
broadcast is running**, without stopping OBS and without reconnecting to the
streaming platforms.

OBS publishes to a local RTMP endpoint. The application buffers the compressed
H.264/AAC packets and republishes them to one or more RTMP/RTMPS destinations.
Changing the delay moves a read position inside that buffer; nothing is
re-encoded and no output session is restarted.

> **Status: early development.** Not ready for real broadcasts. See
> [ROADMAP.md](ROADMAP.md) for what is implemented and what has been validated.

## Documentation

- [Architecture](docs/architecture.md)
- [Architecture decision records](docs/adr/)
- [Roadmap and known limitations](ROADMAP.md)
- [Contributing](CONTRIBUTING.md)
- [Security](SECURITY.md)

## Requirements

- Windows 10 or 11
- OBS Studio (H.264 video, AAC audio)
- To build from source: Go 1.26 or newer
- To run the end-to-end tests: FFmpeg on `PATH`
