# ADR 0005: Updates from public releases, run by the user

Status: accepted

## Context

People who install the application have no terminal, GitHub account or
development tools, and a livestream must never be cut by an update. The project
pays for no server and no code signing certificate.

## Decision

- The source is the public releases of this repository, read without a token.
  Nothing is contacted unless the user asks, or turns on a daily check.
- Channels are `stable` (default), `beta` and `alpha`; experimental versions are
  opt-in. Only versions newer by semantic version order are offered.
- A download is accepted only if it is the installer of this project with the
  expected name, over HTTPS from GitHub's release hosts, no larger than the
  release declares, and its SHA-256 matches both `SHA256SUMS.txt` and the digest
  GitHub reports. The hash is checked again right before running it.
- Installing is a separate, confirmed action. It is refused while OBS is sending
  video, a broadcast is on or protection is armed. The installer waits for the
  application to exit (`/AFTEREXIT=yes`) and keeps its own refusal to replace a
  running application.
- Portable copies are told about new versions and do not replace themselves.

## Consequences

- The checksum is published in the same place as the file. It catches damaged or
  swapped downloads, not a compromised repository or account. Signed releases
  would fix that; the verification step is where a signature check would go.
- Files the application downloads carry no "from the internet" mark, so Windows
  SmartScreen does not warn about them as it does for a browser download.
- GitHub limits unauthenticated requests per address (60 an hour); the interface
  says so when it happens.
- A release without both files is ignored.
