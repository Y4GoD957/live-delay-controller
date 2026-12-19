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
| POST   | `/api/delay/increase`   | the configured step, or the next preset up |
| POST   | `/api/delay/decrease`   | the configured step, or the next preset down |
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
| GET    | `/api/hotkeys/test`     | test mode state and received presses   |
| PUT    | `/api/hotkeys/test`     | `{"enabled": true}`, ends by itself    |
| GET    | `/api/obs`              | settings and connection status         |
| PUT    | `/api/obs`              | settings; `password` is write-only     |
| GET    | `/api/autostart`        |                                        |
| PUT    | `/api/autostart`        | `{"enabled": true}`                    |
| GET    | `/api/logs`             | recent records                         |
| GET    | `/api/about`            |                                        |
| POST   | `/api/outputs/start`    |                                        |
| POST   | `/api/outputs/stop`     | `{"confirm": true}` (ends broadcast)   |
| POST   | `/api/outputs/hold`     | `{"hold": true}`, see below            |
| GET    | `/api/obs/install`      | whether OBS Studio was found           |
| GET    | `/api/defaults`         | default settings and transition screen |
| POST   | `/api/app/quit`         | exits; asks the user first when on air |
| GET    | `/api/update`           | installed and available version, state |
| POST   | `/api/update/check`     | asks GitHub for the channel's newest   |
| POST   | `/api/update/download`  | downloads and verifies it              |
| POST   | `/api/update/install`   | `409 busy` while on air or protected   |
| GET    | `/api/backup`           | settings file without secrets          |
| GET    | `/api/diagnostics`      | checks and a redacted text report      |
| POST   | `/api/backup`           | imports it; `409 busy` while on air    |
| GET    | `/api/presets`          | named delay presets                    |
| POST   | `/api/hotkeys/profiles` | `{"action": "create\|rename\|duplicate\|delete\|activate", "id", "name"}` |
| POST   | `/api/hotkeys/run`      | `{"keys"}`: an application-only shortcut |
| GET    | `/api/integration/state?since=` | state and revision; waits up to 10 s for a change |
| GET    | `/api/chat?after=`      | unified chat messages                  |
| POST   | `/api/chat/messages`    | `{"platform", "author", "text"}`       |
| POST   | `/api/chat/simulate`    | adds messages marked as simulated      |
| DELETE | `/api/chat`             | clears the feed                        |
| POST   | `/api/pair`             | asks to pair, see below                |
| GET    | `/api/pair/{id}`        | collects the answer                    |
| GET    | `/api/pairing`          | pending requests (window only)         |
| POST   | `/api/pairing/{id}/approve` | `{"scopes", "confirmSensitive"}` (window only) |
| DELETE | `/api/pairing/{id}`     | refuses it (window only)               |

Holding keeps the platforms from receiving anything while the OBS connection is
tried, and `status.outputsHeld` reports it. It is refused while a broadcast runs.
Releasing is refused while video is arriving or still draining from the buffer,
because that would start publishing. The hold also ends 30 s after the incoming
stream stops, or with `/api/outputs/start`. `/api/app/quit` answers `202` and is
refused when the application runs without a tray.

Platform body:

```json
{ "name": "My server", "url": "rtmp://host/app", "streamKey": "...", "enabled": true }
```

Stream keys and the OBS WebSocket password are write-only: no response ever
contains one.

Errors are `{"error": "..."}` with status 400, 401, 403, 404 or 500.

## Changing what was read

Since 0.1.0-alpha.7 a `PUT` that replaces stored values names the values it was
made from, so that it cannot silently undo a newer change. This is an
intentional incompatibility with scripts written for earlier versions. Only the
window's token can use these routes, as before.

| `PUT` route | Read first | Revision to send |
|---|---|---|
| `/api/settings` | `GET /api/settings` | the `ETag` header |
| `/api/transition` | `GET /api/transition` | the `ETag` header |
| `/api/obs` | `GET /api/obs` | the `ETag` header |
| `/api/streamerbot` | `GET /api/streamerbot` | the `ETag` header |
| `/api/platforms/{id}` | `GET /api/platforms` | the `revision` field of that destination |

Send it as `If-Match`, exactly as received:

```powershell
$read = Invoke-WebRequest "$base/api/settings" -Headers $headers
$write = $headers + @{ 'If-Match' = "$($read.Headers.ETag)" }
Invoke-RestMethod -Method Put "$base/api/settings" -Headers $write -Body '{"logLevel":"debug"}'
```

| Answer | Meaning | What the client does |
|---|---|---|
| 200 | saved | use the new `ETag` for a further change (destinations: read the list again) |
| 428 | no `If-Match`; nothing was saved | read first, then send the revision of that reading |
| 412 | the values changed since they were read; nothing was saved | read again, look at what changed, and decide whether the change is still wanted |

**Do not answer a 412 by fetching the new revision and resending the same body.**
That overwrites the newer change, which is what the check exists to stop. A
program with a person in front of it shows the current values and asks; one
without stops and reports the conflict.

A body may hold only the fields to change. The revision covers the stored values,
not secrets: a stream key or password sent in a `PUT` replaces the stored one.

Commands (`POST`) and `DELETE` need no revision: they say what to do, not what
every value should be. `ldc-control.ps1`, the Stream Deck plugin and the
Streamer.bot scripts use only reads and commands. Integration credentials cannot
use any `PUT` above.

**Importing a settings file** (`POST /api/backup`, or *Restore* in the window)
needs no revision: it is a request to replace the settings with the file's. That
includes `autoStartOutputs`, so an old file can turn automatic start back on, and
it can enable again a destination that has the same address. New destinations and
ones with another address arrive disabled and without a key.

## Command catalog

`GET /api/commands` returns `{version, commands}`; each command has a stable `id`, a
`risk` (`none`, `delay` or `protection`) and its parameters. `POST /api/commands/{id}`
runs one with a JSON object of parameters; unknown commands or parameters are 400.
They run the same handlers as the interface and shortcuts, so protection rules
apply. Anything that fires commands unattended (shortcuts, control surfaces) should
not bind a `protection` command unless the user chose it.

`POST /api/window/command` and `/api/window/ack` move the open window (see the
checkpoint); they answer 409 when no window carried the command out.

## Integration credentials and scopes

The token in `config` belongs to the application window: it can do everything the
window can, including remove protection. Anything that runs as the same Windows user
can read it, so it is **not** proof that the user agreed to anything, and localhost
binding does not change that. Plugins, scripts and control surfaces should use their
own credential instead (`api.Grants`): revocable, shown once, stored only as a hash,
limited to scopes `read`, `delay`, `protect`, `window`, `chat`, `sensitive`.
`chat` only adds messages (`POST /api/chat/messages`); it cannot read them.

A credential reaches only what its scopes name; every other route answers 403. The
older routes (`/api/delay/*`, `/api/protection/*`) are answered through the command
catalog for it, so a credential without `sensitive` cannot go live, drop protection
or lower the delay protection holds, whatever the request body says. With
`sensitive`, only the commands that name it can: `delay.live` (and
`/api/delay/disable`), `protection.disable`, `protection.toggle` and
`protection.change`. **Storage:** credentials are kept (as hashes, with name, type, scopes, creation and last use) in `integrations.json` beside the settings, written atomically; they are not part of the settings, backups, exports or diagnostics. A damaged file is moved aside as `.damaged` and every credential is refused until new ones are issued. Manage them in Settings > Integrations (or `GET/POST /api/integrations`, `POST /api/integrations/{id}/rotate`, `DELETE /api/integrations/{id}`), which only the window's own token can reach; the `sensitive` scope needs `confirmSensitive` in the request. That file and the window token are given an access list with only the current user and the system. A malicious process of the same user that can read
the window's token is not stopped by this.

## Streamer.bot connection

`GET/PUT /api/streamerbot` (window token only) holds `enabled`, `address`
(loopback), `scopes` and, on GET, `hasPassword` and `status`. On PUT,
`password` replaces the stored one (`forgetPassword` removes it) and granting
`sensitive` needs `confirmSensitive`. The application is the client; see
[integrations](integrations.md).

## Pairing

A plugin asks for its own credential instead of having one pasted into it:

1. `POST /api/pair` with header `X-LDC-Pairing: 1` and
   `{"name", "type", "scopes"}`. No token is needed; a request with a foreign
   `Origin` is refused. The answer has `id`, a `secret`, a 6 digit `code` and
   `expires`.
2. The plugin shows the code. The window lists the request with the same code;
   the user approves some or all of the scopes, or refuses.
3. `GET /api/pair/{id}` with header `X-LDC-Pairing-Secret` answers `202` while
   pending and, once, `200` with the token.

A request lives 2 minutes, at most 3 are open and at most 10 start per minute.

## Integration state

`GET /api/integration/state` returns `{revision, appVersion, state}`. `state`
has `version` (1), `mode` (`offline`, `live`, `delayed`, `arming`, `protected`,
`degraded`, `error`), `requestedSeconds`, `protection`, `covering`, `obsVideo`,
`obsConnected`, `broadcasting`, `bypassOutputs`, `destinations` and `presets`.
`protected` is reported only while the engine enforces the protected age and no
OBS output goes around it. Pass the last `revision` as `since` to wait for a
change.

## Metrics and profiling

`/api/metrics` includes CPU (100 is one logical processor), working set
(`memoryBytes`), `peakMemoryBytes`, `privateBytes`, goroutines, `uptimeSeconds`, allocation rates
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

**Nothing ordinary shortens protection.** While it is on, `delay.set`,
`delay.enable`, `delay.toggle`, `delay.decrease`, `delay.preset`,
`protection.enable` and their routes are refused with `403` when they would hold
less than is held, whoever sends them; a refused request changes nothing. Asking
for more raises what is held. Lowering or ending protection is done by name:

| To                          | Window token or script                                  | Integration with `sensitive` |
|-----------------------------|---------------------------------------------------------|------------------------------|
| end protection, keep delay  | `POST /api/protection/disable`                          | `protection.disable`         |
| end protection and go live  | `POST /api/delay/disable` with `{"confirm": true}`      | `delay.live`                 |
| hold a shorter delay        | `POST /api/protection/change` with `{"seconds": 60, "confirm": true}` | `protection.change` |

`protected` is reported only while delayed gameplay is being sent. When the
source has stopped and the buffer has drained, the protection stays requested and
is reported as `arming`.

These describe what this computer sends. Platforms add their own latency, and
content sent before arming cannot be recalled. Turning protection off keeps the
delay; use `/api/delay/disable` to return to live.

## Integrations

See [integrations](integrations.md) for the Stream Deck plugin, Streamer.bot and
the control script.

**curl**:

```
curl -X POST -H "Authorization: Bearer %LDC_TOKEN%" http://127.0.0.1:8750/api/delay/toggle
```
