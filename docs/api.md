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
| POST   | `/api/delay/increase`   | next preset up                         |
| POST   | `/api/delay/decrease`   | next preset down                       |
| POST   | `/api/protection/enable`  | optional `{"seconds": 120}`          |
| POST   | `/api/protection/disable` | keeps the delay                      |
| POST   | `/api/protection/toggle`  |                                      |
| GET    | `/api/transition`         |                                      |
| PUT    | `/api/transition`         | transition screen settings           |
| POST   | `/api/transition/preview` | settings; returns a PNG              |
| GET    | `/api/platforms`        |                                        |
| POST   | `/api/platforms`        | platform                               |
| PUT    | `/api/platforms/{id}`   | platform; omit `streamKey` to keep it  |
| DELETE | `/api/platforms/{id}`   |                                        |
| POST   | `/api/platforms/{id}/test` | network and TLS check, publishes nothing |
| GET    | `/api/settings`         |                                        |
| PUT    | `/api/settings`         | settings; omitted fields are kept      |
| GET    | `/api/hotkeys/problems` | shortcuts that could not be registered |
| GET    | `/api/obs`              | settings and connection status         |
| PUT    | `/api/obs`              | settings; `password` is write-only     |
| GET    | `/api/autostart`        |                                        |
| PUT    | `/api/autostart`        | `{"enabled": true}`                    |
| GET    | `/api/logs`             | recent records                         |
| GET    | `/api/about`            |                                        |
| POST   | `/api/outputs/start`    |                                        |
| POST   | `/api/outputs/stop`     | `{"confirm": true}` (ends broadcast)   |

Platform body:

```json
{ "name": "My server", "url": "rtmp://host/app", "streamKey": "...", "enabled": true }
```

Stream keys and the OBS WebSocket password are write-only: no response ever
contains one.

Errors are `{"error": "..."}` with status 400, 401, 403, 404 or 500.

## Metrics and profiling

`/api/metrics` includes CPU (100 is one logical processor), working set
(`memoryBytes`), `peakMemoryBytes`, `privateBytes`, goroutines, allocation rates
and, under `runtime`, the Go heap (live, retained, released, total), allocation
counters, GC cycles and the longest GC pause.

Go profiles are off by default. Starting the application with `-profiling` serves
`heap`, `allocs`, `goroutine`, `mutex`, `block`, `threadcreate`, `profile` and
`trace` under `/debug/pprof/`, on the same local address and behind the same
token:

```powershell
$token = Get-Content "$env:APPDATA\LiveDelayController\api-token"
Invoke-WebRequest http://127.0.0.1:8750/debug/pprof/heap -OutFile heap.pb.gz `
  -Headers @{ Authorization = "Bearer $token" }
go tool pprof -top bin\ldc.exe heap.pb.gz
```

A profile can contain fragments of memory. Do not publish one taken while real
destinations are configured.

## Delay state

```json
{
  "state": "delayed",
  "requestedSeconds": 30,
  "appliedSeconds": 30.02,
  "progress": 1,
  "remainingSeconds": 0,
  "maxSeconds": 300,
  "defaultSeconds": 30,
  "protection": "protected",
  "protectionSeconds": 120,
  "covering": false,
  "exposed": false,
  "receiving": true
}
```

`state` is `idle`, `live`, `delayed`, `buffering`, `transition` or `error` (see
[architecture](architecture.md#states)). A request is accepted immediately and
applied later: poll `state` or `appliedSeconds` before assuming viewers are
delayed.

## Stream sniping protection

While protection is on, no gameplay younger than the requested delay leaves this
computer. Until delayed gameplay is available the transition screen is sent, or
nothing if the screen cannot be generated.

| `protection`    | Meaning                                                      |
|-----------------|--------------------------------------------------------------|
| `disabled`      | not armed                                                    |
| `arming`        | armed; delayed gameplay is not on air yet                    |
| `protected`     | delayed gameplay is on air                                   |
| `transitioning` | changing the delay while already protected                   |
| `degraded`      | enforced, but a platform is not connected                    |
| `error`         | the delay cannot be held; gameplay is withheld               |

- `exposed`: the gameplay being sent is younger than requested (includes live).
- `covering`: the transition screen is on air.
- `receiving`: every enabled platform is connected.

These describe what this computer sends. Platforms add their own latency, and
content sent before arming cannot be recalled. Turning protection off keeps the
delay; use `/api/delay/disable` to return to live.

## Integrations

`scripts/ldc-control.ps1` wraps these routes and reads the token itself. Actions:
`enable [seconds]`, `disable`, `toggle`, `increase`, `decrease`,
`protect [seconds]`, `unprotect`, `toggle-protection`, `status`.

**Elgato Stream Deck, simplest setup**: add a *System > Hotkey* action with one
of the application's global shortcuts (for example Ctrl+Alt+F11 for
protection). No script or token is involved. The button does not show the state.

**Elgato Stream Deck, with a script**: add a *System > Open* action, or any plugin able to run a
command, with:

```
pwsh -NoProfile -WindowStyle Hidden -File C:\path\to\ldc-control.ps1 enable 60
```

**Streamer.bot**: add a *Core > System > Run a Program* sub-action with target
`pwsh` and the same arguments.

Use `powershell` instead of `pwsh` if PowerShell 7 is not installed.

None of these setups has been tested with the actual products yet. A dedicated
Stream Deck plugin that shows the delay state on a key is possible with the
routes above (`GET /api/delay`) but has not been built.

**curl**:

```
curl -X POST -H "Authorization: Bearer %LDC_TOKEN%" http://127.0.0.1:8750/api/delay/toggle
```
