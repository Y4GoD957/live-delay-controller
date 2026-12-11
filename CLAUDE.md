# Project instructions

Live Delay Controller: dynamic livestream delay for OBS Studio with persistent
multistream RTMP/RTMPS outputs. Windows first; keep platform code isolated.

Talk to the maintainer in Brazilian Portuguese. Write code, identifiers, docs,
filenames and commit messages in English.

## Distribution requirements

Decided by the maintainer on 2026-12-11; permanent until they say otherwise.

- The GitHub repository is **public** on purpose. Publishing is not blocked by
  that; do not change the visibility.
- Anyone can download the Windows installer without a GitHub account.
- Standalone desktop application, fully graphical: no terminal, no development
  tools, no editing files, no GitHub access while using it.
- Professional UI/UX, local media processing, dynamic livestream delay,
  multiplatform broadcasting, strict stream sniping protection.
- No mandatory subscription or paid service, and no actions that generate
  charges.
- No open source license is added without the maintainer's authorization.
- Public means everything is visible: check commits, packages, screenshots and
  release text for secrets and personal data before publishing.

## Architectural principles

- Packet-level relay of compressed media. No transcoding in the runtime path.
- Pipeline: ingest -> circular buffer -> playout (delay + timestamps) -> fan-out
  -> independent outputs. See `docs/architecture.md`.
- The delay engine is deterministic: time is passed in, never read from a global
  clock, so it can be unit-tested.
- Outputs know nothing about delay. A slow output never blocks anything else.
- Major decisions get an ADR in `docs/adr/`.

## Streaming continuity (highest priority)

- A delay change must never close, recreate or re-handshake an output session.
- Output DTS is strictly increasing per stream; PTS >= DTS.
- Cuts happen only on IDR keyframes.
- Audio and video share one timestamp offset.
- Codec configuration (SPS/PPS, AudioSpecificConfig) is sent before the media
  that needs it.
- Never implement a delay change by restarting OBS or an output.
- Do not claim external network or platform disconnects can always be prevented.

## Coding conventions

- Go, formatted with `gofmt`, clean under `go vet`.
- Small packages under `internal/`; entry points under `cmd/`.
- Return errors with context; never ignore them silently.
- Structured logging with `log/slog`.
- Add dependencies only when needed, and note why.

## Testing requirements

- `go test ./...` must pass before every commit.
- Continuity changes need an end-to-end test that checks decoded output and that
  the output session stayed connected.
- Never use real stream keys or start public broadcasts without explicit
  authorization from the maintainer.

## Security requirements

- Stream keys and tokens never appear in logs, errors, API responses, test
  artifacts or commits.
- Secrets live in the OS credential store; config files hold references only.
- Ingest and API bind to localhost by default.

## Performance priorities

Low CPU and RAM use on a gaming PC, bounded queues, minimal added latency in
normal mode. Make no performance claim without a measurement.

## Git and GitHub

- Atomic commits, Conventional Commits.
- Before committing: review the diff, run tests and format checks, look for
  secrets, stage only related files.
- Feature branches off `develop`; merge with `--no-ff` (no squash). `main` stays
  stable. Never force-push without authorization.
- Push after each milestone and keep `ROADMAP.md` and `CHANGELOG.md` current.

## Honesty

Never present placeholders or simulations as finished features. Distinguish
"validated locally" from "verified against a real platform".
