# Local control API

Base address: `http://127.0.0.1:8750` (setting `apiAddress`, loopback only).

## Authentication

Every route except `/api/health` needs `Authorization: Bearer <token>`. The
token is generated on first run and stored in
`%APPDATA%\LiveDelayController\api-token`. Requests whose `Host` is not
localhost are refused.

## Routes

| Method | Path                    | Body                                   |
|--------|-------------------------|----------------------------------------|
| GET    | `/api/health`           |                                        |
| GET    | `/api/status`           |                                        |
| GET    | `/api/delay`            |                                        |
| GET    | `/api/buffer/status`    |                                        |
| GET    | `/api/metrics`          |                                        |
| POST   | `/api/delay/enable`     | optional `{"seconds": 60}`             |
| POST   | `/api/delay/set`        | `{"seconds": 45}` (0 returns to live)  |
| POST   | `/api/delay/disable`    |                                        |
| POST   | `/api/delay/toggle`     |                                        |
| GET    | `/api/platforms`        |                                        |
| POST   | `/api/platforms`        | platform                               |
| PUT    | `/api/platforms/{id}`   | platform; omit `streamKey` to keep it  |
| DELETE | `/api/platforms/{id}`   |                                        |
| POST   | `/api/outputs/start`    |                                        |
| POST   | `/api/outputs/stop`     | `{"confirm": true}` (ends broadcast)   |

Platform body:

```json
{ "name": "My server", "url": "rtmp://host/app", "streamKey": "...", "enabled": true }
```

Stream keys are write-only: no response ever contains one.

Errors are `{"error": "..."}` with status 400, 401, 403, 404 or 500.

## Delay state

```json
{
  "state": "delayed",
  "requestedSeconds": 30,
  "appliedSeconds": 30.02,
  "progress": 1,
  "remainingSeconds": 0,
  "maxSeconds": 300,
  "defaultSeconds": 30
}
```

`state` is `idle`, `live`, `delayed`, `buffering`, `transition` or `error` (see
[architecture](architecture.md#states)). A request is accepted immediately and
applied later: poll `state` or `appliedSeconds` before assuming viewers are
delayed.

## Integrations

`scripts/ldc-control.ps1` wraps the delay routes and reads the token itself.

**Elgato Stream Deck**: add a *System > Open* action, or any plugin able to run a
command, with:

```
pwsh -NoProfile -WindowStyle Hidden -File C:\path\to\ldc-control.ps1 enable 60
```

**Streamer.bot**: add a *Core > System > Run a Program* sub-action with target
`pwsh` and the same arguments.

Use `powershell` instead of `pwsh` if PowerShell 7 is not installed.

These two setups have not been tested with the actual products yet.

**curl**:

```
curl -X POST -H "Authorization: Bearer %LDC_TOKEN%" http://127.0.0.1:8750/api/delay/toggle
```
