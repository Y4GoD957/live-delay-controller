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

Open a private security advisory on the GitHub repository. Do not include real
stream keys in the report.
