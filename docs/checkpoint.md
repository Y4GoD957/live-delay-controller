# Work checkpoint

Written so a later session can resume without rebuilding the history. Last update:
2026-12-11.

## State
- Published: v0.1.0-alpha.4 (tag at `b3536aa`). Alpha.5 is **not** started; it is
  gated on #48 (see below).
- Soak, alpha.4 (run 48849527574, steps A to C): **passed** (17595, 53921 and 107952
  frames decoded, 0 error lines, 0 timeline repairs). Steps D, E, L not run.
- Soak, alpha.3 (run 48812946457): A to D passed; E (3 h) **failed** (#48); L
  (5 h 30 min) was still running at last look.
- Artifacts of the failed 3 h run: `soak-E` of run 48812946457 (decoder.log,
  events.log, samples.csv, summary.md).

## Findings on #48 (confirmed from the artifact; cause not yet known)
- Every warning is on `stream 0` (video) of the `healthy-decoder` destination,
  which decodes with `ffmpeg -map 0 -f null -`. There are 1198, one per 3 time
  base ticks, from 329130 to 332723, i.e. one cluster of about 3594 ticks. At 60
  fps that is about 60 s: the length of the protection window.
- It lines up with the only entry into protection from an **already applied
  smaller delay** (state `arming`, samples at 5545 s: delay 30 s, protection
  requested 60 s). The other five cycles enter protection from live and did not
  warn. The publisher reconnection (5629.9 s) was inside that window but is not
  its start.
- The tool's own DTS count compares per destination packets, not what the decoder
  does after decoding, which is why it says 0.
- The 3308 ms "media away from real time" is reported at 10800 s, after the last
  reconnection at 10733 s; not yet explained.
- Memory: private 705.5 to 714.5 MB, buffer flat at 451.9 MB, heap live flat;
  +10.6 MB/h is a slope over a run that was still filling, not shown to be a leak.

## Reproducer attempt
`tests/e2e/arming_test.go` raises protection from an applied delay (arming state
seen) with short times and decodes the recording: **it passes** (no equal DTS, no
decoder error). So the short FLV path does not reproduce it. A second test, `TestProtectionRaisedFromAnAppliedDelayLiveDecoder`, uses 720p60, 6 Mbit/s, B-frames and a live FFmpeg RTMP decoder with `-map 0 -f null -` as the soak does (delay 4 s, then protection 25 s): **0 warnings**. Both pass, so neither reproduces #48. Untested differences:
the soak's decoder reads the live RTMP stream, at 720p60 6 Mbit/s with B-frames
unknown, and a 60 s screen at the real frame rate.

## Running now
- Alpha.4 progressive soak, run 48862203035 (branch `test/protect-from-delay`, harness
  with the copy-mode output): short A to C, then D (1 h), E (3 h), L (5 h 30 min) as
  separate jobs. Read with `gh run view 48862203035`.
- Alpha.3 step L, run 48812946457, ends about 21:50 UTC.
- PR #50 (tests, checkpoint, harness change) waits for CI.

## Extensibility and personalization workstream (requested 2026-12-11)
Separate branches, no change to the media engine. Status: **audit only, nothing
implemented yet.**

Hotkeys, audited in the code (not yet in the packaged interface):
- Already there: a graphical table in *Settings*, key capture, add, remove, enable
  per row, restore defaults, duplicate detection that blocks saving, a test mode
  that records presses, and persistence (`config.Hotkeys`, in backups).
- Six actions only: enable (with seconds), disable (return to live), toggle,
  protect (**toggles** protection), increase, decrease.
- Missing against the request: separate protection on and off, show or hide the
  window, compact mode, always-on-top, diagnostics and chat pages, delay presets
  as actions, hotkey profiles, a warning for risky shortcuts, scope column.
- Next step: extend `config.HotkeyActions` and `cmd/ldc/hotkeys.go` (the action
  table) and `HOTKEY_ACTIONS` in `js/hotkeys.js`; a toggle that can switch
  protection off needs explicit opt-in.

### Elgato Stream Deck (requested 2026-12-11) - not started
Two optional paths, neither required by the application: a native plugin (official
SDK, packaged as `.streamDeckPlugin`, bidirectional state) and plain hotkeys through
the standard Stream Deck hotkey action. Decisions already fixed by the request:
- Commands go through the same validated handlers as the interface and hotkeys; no
  second control path; risky actions (protection off, disconnecting a destination)
  need explicit confirmation or hold-to-confirm; buttons show the engine's actual
  state (PROTECTED only when enforced), never a locally toggled flag.
- Pairing is explicit and revocable, over the existing authenticated localhost API;
  no shared secret in the public plugin; credentials in the Windows credential store.
- A versioned state-event stream is the prerequisite on the application side.
- Marketplace publication, developer accounts, agreements and fees need the
  maintainer's explicit approval. No hardware compatibility is claimed without the
  device; simulated events are reported as simulated.
- Order: after #48 and #24; ship in a later experimental release, not alpha.5.

**Implemented (branch `feature/hotkey-actions`, unit and browser tests only):**
hotkey actions `protectOn` (arm, with seconds) and `protectOff` (leave protection;
not in the defaults, warned in the interface). Not tested in the packaged window,
nor with a real key press. Also `openWindow`, `openSettings`, `openDiagnostics` (start the
window, or only focus it when already open: it is a separate process and is not
moved to the page). Still missing: compact and always-on-top (state lives in the window
process, needs a channel from the engine), notifications, presets, profiles, scope.

**Engine-to-window channel (branch `feature/hotkey-actions`, same PR #51):**
`POST /api/window/command` (navigate, compact, onTop; mode on/off/toggle) rides on the
status the window already polls (`windowCommand`), the window carries it out and
acknowledges with `POST /api/window/ack`; the sender gets 409 if no window answered
in 3 s, so a shortcut learns whether it worked. Shortcut actions `openSettings`,
`openDiagnostics`, `toggleCompact`, `toggleOnTop`, `hideWindow`, `toggleWindow` use
it (a closed window is started on the page instead). Tested: unit (channel, API) and
a browser test that the page, compact mode and a refusal without a window work.
**Not tested:** the native packaged window, a real key press, always-on-top (it only
applies in compact mode, as the window frame already does), hiding while the window
is opening. Missing: notifications page, profiles, scopes, presets.

**Command catalog (same branch):** `internal/control/commands.go`, `GET /api/commands`,
`POST /api/commands/{id}`; ids `delay.enable|set|toggle|increase|decrease|live`,
`protection.enable|disable|toggle`, `window.navigate|compact|onTop`, each with a risk
class and validated parameters. Unit and API tested. **Not yet migrated:** the hotkey
dispatcher (`cmd/ldc/hotkeys.go`) still has its own table; show/hide window and
presets are not registered; no UI lists the catalog. Next: move the hotkey table onto
`Execute`, then profiles, scopes, presets.

**Hotkeys now run through the catalog (same branch):** `commandFor` in `cmd/ldc/hotkeys.go`
maps every stored action to a catalog id; the desktop process registers
`window.show|hide|toggle|navigate|compact|onTop` (a closed window is started instead of
refused). Test: every `config.HotkeyActions` entry maps to a registered command with
declared parameters; race detector clean. **Known gap:** the default set still binds
`protect` (toggle protection, risk `protection`) to Ctrl+Alt+F11 because it predates the
risk classes; risk is descriptive, not yet enforced anywhere. No UI reads the catalog yet,
`notifications.open` and `presets.*` do not exist, native packaged validation not done.

**Risk enforcement (branch `feature/command-safety`, from `f6fd207`; not pushed on #51 so its CI can finish):**
`Hotkey.Confirmed` (set only in the settings screen, cleared on every backup import);
legacy `protect` arms only until confirmed; `protectOff` refused unconfirmed;
`POST /api/commands/{id}` answers 403 for risk `protection` commands (`ExecuteExternal`).
Tests: unit, API, import, browser hotkey page. Gaps: `delay.live` (the `disable` shortcut)
is not gated; no scoped integration permission yet; the editor still has its own action
list; native packaged validation not done.

**Return-to-live gate (branch `feature/command-safety`):** `Engine.SetDelayKeepingProtection`
refuses, under the engine lock, a delay below the one strict protection holds (including 0).
Catalog commands `delay.set|enable|toggle|live` use it unless the caller is a shortcut the user
confirmed (`ExecuteAllowing`); the flag cannot be passed in parameters. Ordinary changes
without protection are unaffected. Tests: control (refused, still works unprotected, longer
delay accepted, confirmed allowed), race detector. **Known gap, not closed:** the interface's
own endpoints (`/api/delay/disable`, `/api/protection/disable|toggle`, `/api/delay/set`)
are what the window uses with the same token, so anything holding the token can still use
them; closing that needs per-integration scoped credentials (next milestone).

**Scoped integration credentials (branch `feature/command-safety`):** `internal/api/grants.go`
(issue, revoke, list; hashed; scopes read/delay/protect/window/sensitive), enforced in the
authentication middleware: a credential reaches only listed routes, and the legacy
`/api/delay/*` and `/api/protection/*` routes are answered through the catalog for it, so
protection cannot be dropped by it. Tests (api, race): ordinary change works, going live
or lowering under protection 403 with the body unable to grant, `sensitive` allowed,
isolation from settings/backup/logs, revocation. **Not done:** no screen to issue credentials,
not persisted, the window's own token still has every power (documented in `docs/api.md`),
`/api/window/command` is closed to credentials (window scope not wired).

**Hotkey editor reads the catalog (branch `feature/hotkey-catalog`):** `CommandInfo.Shortcuts`
declares the stored identifiers each command serves (stays backward compatible); the editor
builds its action list, seconds field and confirmation box (risk `protection`, which now also
covers "return to live") from `GET /api/commands`. A confirmation is cleared when the action
changes. Without the catalog: error banner, saved shortcuts shown but locked, no list of its
own. Tested: Go (every stored action listed once under the command it runs) and browser
(options equal the catalog, confirmation follows risk, outage state). Names/descriptions stay
in the interface's i18n keyed by the stable identifier. Not native-tested.

**Window channel hardened (branch `feature/hotkey-catalog`), related to #24 only as groundwork:**
review of the channel found that a newer command silently replaced one nobody had picked up,
that a command the window had taken but not confirmed was reported as "no window" (i.e. as
if nothing happened), that the command rode on every status read and was offered again to a
restarted window, and that shutdown waited out pending commands. Now: one command at a time,
queued in order, total 3 s budget (a command that has not started by then never runs);
handed out once, only to the window's own poll (`GET /api/window/status`, closed to
credentials; ordinary `status` no longer carries it); taken but unconfirmed -> 504
`ErrWindowUnconfirmed`; exit closes the channel (waiting commands fail with 503). Tests (unit,
race, 5x): delivery, queue/no overwrite, expiry behind another, uncertain outcome, no re-delivery,
late/duplicate/untaken acks, shutdown, 20 concurrent senders, validation; API: credentials
cannot poll/ack/send, plain status hides the command, ack completes. **Still not covered:** a
real window crash/restart (needs the native run) and the lifecycle flakiness in #24, which
these tests do not explain.

**Packaged native validation (2026-12-11, dev build 0.1.0-dev.1 from `scripts/package.ps1`, portable zip):**
`tests/ui/shortcuts_native_windows_test.go`, run with `LDC_UI_NATIVE=1 LDC_UI_BIN=<exe>`. Keys are
**synthesized with SendInput** (Ctrl+Alt+Shift+F13..F23): they reach RegisterHotKey like a keyboard
but are *not* a physical keyboard, which stays **pending**. Verified natively: show, navigate to
settings/diagnostics in the open window, compact on/off, always-on-top on/off, hide, toggle, minimized
window, tray-only delay + protection authorization (unconfirmed `disable`, `protectOff` and legacy
`protect` cannot weaken protection; confirmed `disable` works), shutdown with a command waiting (exit
151 ms, command answers 503), shortcut while a disposable portable OBS has focus (delay changed, focus
stayed in OBS; OBS showed its own missing-files dialog). Repeated presses of one shortcut inside
300 ms are debounced by design. **Defect found by it (packaged build failed):** "show" sent within
~170 ms of "hide" was lost (the closing window was still found, then the new process met the held
single-instance slot). Fixed (closing window counts as closed; a new window process waits up to 3 s for the slot).
The same test fails on the packaged exe and passes on the fixed build. Always-on-top is now independent
of compact mode (header pin button, any mode, remembered in `window.json`; native test: on in the full
window, kept after close/reopen, kept when leaving compact). Not covered: a crashing window process,
installer/upgrade path with these shortcuts, screen scaling, a physical keyboard, full-screen games.

**Persistent integration credentials + Settings > Integrations (branch `feature/integration-credentials`):**
`integrations.json` (versioned, atomic, hashes only, outside settings/backups), rotate, revoke,
last-used and "connected" (used within 30 s) state, fail-closed on damage, issuing/rotating/revoking only
with the window's token and `confirmSensitive` for the sensitive scope; window scope runs window commands
through the catalog (409 when no window is open) and nothing of the desktop channel. Tested: unit/race
(survival of scopes, revocation and rotation, damaged and truncated files, failed writes, concurrency,
isolation), browser (authorize, review, one-time token, replace, revoke, sensitive not default). Not done:
pairing protocol for plugins, persistence of "last used" is rate limited (once a minute), file ACL is the
profile folder's. **#48 new evidence:** alpha.3 step L (5 h 30) failed with the same signature as E (33425
lines in two clusters tied to long protection entries); commented on #48; both failed artifacts kept.

Native (dev build, SendInput): killing the window process while a window command is pending leaves the engine and delay untouched, the answer is never 200-for-unrun (409/504 accepted, 200 only if it was acknowledged first), the next window starts at the overview and still follows later commands. Relates to #24 as lifecycle coverage only; it does not explain the exit flakiness.

**#48 investigation, session of 2026-12-11 (evidence, not conclusions):**
- Alpha.3 L (5 h 30) failed like E. Both are decoder warnings in *frame* units: values divide by 60 into stream seconds (L cluster 1 starts at 3804 s = the "protection 600 s" entry at 3803.5 s, ends 5018 s; cluster 2 15238-15696 s). Warned frames are **exactly one third** of the frames in a cluster (E 1198/3594, L 24271/72810).
- Both failing entries raise protection **from an applied delay that had just been lowered** (E: 30 to 60 s; L: "lower delay: 300 s" at 3743 s, then "protection 600 s" at 3803 s), i.e. the history of the higher delay is still buffered and the engine jumps back to a keyframe of older content. Not shown: that this is the only trigger (other entries are from live and passed).
- **Rejected at engine output:** equal consecutive RTMP millisecond timestamps. A 60 fps / AAC engine simulation (`internal/delay/realtime_test.go`, ms-integer source, cover) with protection 60/120/300/600 s and with the lower-then-raise rewind produced 0 equal-ms DTS and 0 shared decoder slots. The soak sink also counts `dts <= last`: 0. So "ms truncation collision" is not what FFmpeg saw.
- **Leading hypothesis (unproven):** after the jump, presentation times sit half a frame off the grid the stream began on; with 16/17 ms source timestamps that makes exactly every third frame share a decoder slot, for as long as that segment lasts (the whole protection period in L). `timeline.onGrid` uses the last source frame step (16 or 17 ms, not 16.667) and `maxPTS`; its error grows with the number of frames it skips. The simulation did not reproduce it, so something real differs (B-frame PTS offsets of x264, publisher timestamps, the order of keyframes).
- **Harness gap found:** the sink checked DTS only (`dts <= last`, steps off grid); the decoder uses presentation times. Added `videoFramesSharingASlot` (PTS slot reuse counted from the first frame) with a negative control, reported and a violation. It was not in the failed runs; the original artifacts are unchanged.
- Needed next: the alpha.4 E run (md5 attribution) and a soak with the new counter; then packet dump (dts, cts) around a lower-then-raise entry.

Not started: theme tokens and editor (`Settings > Appearance`), delay presets,
Aitum Multistream research (needs the official documentation; no undocumented API
is to be assumed), unified chat (read-only, simulated adapters first), Stream Deck
and Streamer.bot contract on the existing local API.

## Next actions
1. Run the same arming scenario at 720p60 against a live FFmpeg RTMP decoder like
   the soak's (`-listen 1 ... -map 0 -f null -`), with a 30 s delay then protection
   60 s. If it reproduces, capture the packets (`ffprobe -show_packets`) of the
   window to see whether DTS repeats in the application output.
2. If the application output is strictly increasing, the warning is an FFmpeg CFR
   artifact: change the soak decoder (e.g. `-vsync passthrough`) and add a check
   that the tool compares packet DTS strictly; keep the failed evidence.
3. If it repeats, fix the engine at the screen/arming hand-over with a failing
   unit test first.
4. Only then run alpha.4 through D (1 h) and beyond (`long=true`).
5. #24 (native exit flakiness), then the remaining alpha.5 items.
