# Security

## Handling of secrets

Stream keys grant the ability to broadcast on a channel and are treated as
passwords. They must not appear in logs, error messages, API responses,
screenshots, test artifacts or commits. If a key is ever exposed, reset it on
the platform immediately.

## Network exposure

The RTMP ingest and the control API are intended to listen on `127.0.0.1`.
Exposing either to a network is unsupported at this stage.

## Reporting a vulnerability

The repository is public, and so are its issues. Open an issue that only says you
found a security problem and ask for a private way to send the details; do not
describe the problem there. Never include a stream key, password or token.
