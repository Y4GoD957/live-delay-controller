# Security

## Handling of secrets

Stream keys grant the ability to broadcast on a channel and are treated as
passwords. They must not appear in logs, error messages, API responses,
screenshots, test artifacts or commits. If a key is ever exposed, reset it on
the platform immediately.

## Network exposure

The RTMP ingest and the control API are intended to listen on `127.0.0.1`.
Exposing either to a network is unsupported at this stage.

Outgoing connections are the destinations you add, OBS on this computer and,
since `0.1.0-alpha.4`, GitHub when checking for updates: only on request, or
daily if turned on. See [ADR 0005](docs/adr/0005-graphical-updates.md) for how
downloads are verified and what that does not protect against.

## Changes to settings

A change to stored settings or destinations must name the values it was made
from, so that an old form or script cannot silently turn a safety choice, such as
automatic start, back on
([API](docs/api.md#changing-what-was-read); [#83](https://github.com/Y4GoD957/live-delay-controller/issues/83),
present in 0.1.0-alpha.6 and earlier). This is not an access control: whoever
holds the window's credential may still change anything by reading first.

## Supported versions

Only the newest pre-release receives fixes. No version is stable yet.

| Version       | Status |
|---------------|--------|
| 0.1.0-alpha.5 | current; built with Go 1.27.5 |
| 0.1.0-alpha.4 | superseded; no known vulnerability |
| 0.1.0-alpha.3 | superseded; no known vulnerability |
| 0.1.0-alpha.2 | superseded; built with Go 1.27.4, which has the vulnerabilities below |
| 0.1.0-alpha.1 | superseded; built with Go 1.27.4, with the same vulnerabilities |

Standard library vulnerabilities fixed in Go 1.27.5
([#26](https://github.com/Y4GoD957/live-delay-controller/issues/26)):

| Advisory | CVE | Component | What it takes | In this application |
|---|---|---|---|---|
| [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052) | CVE-2026-97047 | HTTP reverse proxy and HTTP/2 | a hostile server behind a reverse proxy | no reverse proxy is used |
| [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051) | CVE-2026-97044 | `net/http` | a long, invalid host name | the HTTP clients connect only to this computer |
| [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049) | CVE-2026-97053 | `net/http` | a hostile HTTPS proxy | requests to this computer do not use a proxy |
| [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039) | CVE-2026-97049 | `mime/multipart` | a crafted multipart upload | no form or upload is parsed |
| [GO-2026-7038](https://pkg.go.dev/vuln/GO-2026-7038) | CVE-2026-97050 | `encoding/json` | crafted JSON | JSON comes from the local settings file, the local OBS and the token protected local API |
| [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037) | CVE-2026-97048 | media type parsing | a crafted request header, sent to form parsing | no form or upload is parsed |

The last column is the project's reading of its own code, not a proof: the
vulnerability scanner reports all six as reachable, so update. No way to exploit
them from another computer was identified.

## Reporting a vulnerability

Use **[Report a vulnerability](https://github.com/Y4GoD957/live-delay-controller/security/advisories/new)**
(the *Security* tab of the repository). The report is private; it needs a GitHub
account. Do not describe a vulnerability in a public issue, and never include a
stream key, password or token.
