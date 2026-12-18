# Alpha.7 traceability

Every defect the independent practical test of alpha.6 reported (BUG-01 to BUG-17),
with its cause, its correction and the test that would fail without it. Results
on the final executable are in the validation record of that candidate, not here.
The ten findings of the earlier stage A (A-1 to A-10, O-1, O-6) keep their tests;
see [stage-a-results.md](stage-a-results.md).

| Defect | Cause | Correction | Regression test |
|---|---|---|---|
| BUG-16, critical: ordinary commands shortened strict protection while *protected* showed | the rule lived in caller-chosen variants of the engine, so a window token or a sensitive credential got the unguarded one | the engine refuses every change below the held minimum; lowering is the separate `protection.change`, going live a confirmed `delay.live`/`delay/disable` | `internal/delay` invariant tests; `internal/api` and `internal/control` permission tests; `tests/e2e` `TestPackagedProtectionCannotBeWeakened`, which judges decoded video and packet age and fails on the published alpha.6 |
| BUG-14: *protected* with nothing on air | state not recalculated once the source ended and the buffer drained | idle detection in the engine; the integration mode reads *offline* | `internal/delay` (no protected after drain); `TestNothingOnAirIsNotProtected` |
| BUG-08: buffering progress without media | progress counted clock time | zero progress without video | `internal/delay` invariant test |
| BUG-01: `window.show/hide/toggle` missing | registered only with the global shortcuts | registered whenever there is a tray; hide goes to the tray; show answers when the window exists | `TestPackagedClientsNameKnownCommands`; `TestEachInstanceKeepsItsOwnWindow` |
| BUG-02: configured step ignored | legacy routes and the window used presets | one rule (`stepTarget`) for routes, commands and the window | `TestStepButtonsFollowTheConfiguredStep`; API and command tests |
| BUG-03: window commands failed about 5% | the chat popup polled for window commands | the chat window never reads them; acknowledgement only after the change is applied | `TestNativeChatWindow` (20 alternating commands), `TestChatWindowPageTakesNoWindowCommand` |
| BUG-04: chat popup was a generic browser window | `window.open` | a window of the application with no address bar, own lifecycle, closed on exit | `TestNativeChatWindow` |
| BUG-05: shortcut validation | no check on save | unknown keys, modifiers alone and duplicates are refused, the keys are written in one form; a warning for a global key without a modifier | `TestShortcutsAreCheckedHoweverWritten`, `TestStringReadsBack` |
| BUG-06: `localhost` and `127.0.0.1` | addresses compared as written | the names of this computer are one server | `TestLoopbackSpellingsAreOneServer` |
| BUG-07: settings with a byte order mark | parsed as damaged | the mark is ignored | `TestByteOrderMarkIsAccepted` |
| BUG-09: diagnostics said *registered* with `-no-hotkeys` | no knowledge of the run | off, none global and taken are told apart | `TestHotkeysSayWhatThisRunRegisters` |
| BUG-10: `-page` ignored | the page was dropped when starting the window | forwarded and validated against the known pages | `TestEachInstanceKeepsItsOwnWindow` |
| BUG-11: no audit trail | nothing logged | caller kind and credential id, outcome of each change, delay and protection changes, startup failures; no token, header, body or path | `TestAuditNamesTheCallerWithoutSecrets` |
| BUG-12: outdated documents | | guide, API, integrations and release notes updated | review |
| BUG-13: settings changed outside the window, **partially resolved** (see below, [#83](https://github.com/Y4GoD957/live-delay-controller/issues/83)) | the window read settings once | a settings revision in the status; a write by the window is answered with the revision before and after it, so its own saves are told from changes made elsewhere; unsaved edits are kept with a notice | `TestSettingsChangedOutsideTheWindowAppear`, `TestSavingSettingsIsNotAChangeMadeElsewhere`, `TestChangeRightAfterASaveIsStillPickedUp`, `TestUnsavedEditsSurviveACommandAndAChangeElsewhere`, `TestSettingsSavedInOneWindowAppearInAnother` |
| BUG-15: empty reconnections after the source ended | reconnect policy ignored silence | no new session while nothing has been offered for 5 s | `TestSilenceIsOnlyTheEndOfFlowingMedia`; the soak |
| BUG-17: window not reopened with `-config` | windows were found by title alone, so another instance's was taken | each window is marked with its settings file as it is created | `TestEachInstanceKeepsItsOwnWindow`; the exit tests |

### Regressions of the BUG-13 correction, found before release

| Found by | Defect | Correction |
|---|---|---|
| validation of the candidate frozen at `4f1db54` | saving settings was taken for a change made elsewhere: a false notice, and the page could be redrawn while being edited. That candidate is invalidated | #79 |
| review of #79 before the next freeze, reproduced by tests | a change made elsewhere within 3 s of a save was taken for the window's own and left stale fields; a command from the top bar marked typed text as saved | #81 |

### BUG-13 residual defect: partially resolved ([#83](https://github.com/Y4GoD957/live-delay-controller/issues/83))

**Decision, 2026-12-18:** the maintainer explicitly accepted this limitation for
alpha.7 only. Its complete resolution is mandatory for Beta. The frozen candidate
is not changed for it; new evidence against the assessment below reopens the
decision.

**Reopened the same day.** Tested on the candidate executable (rebuilt locally,
same SHA-256), local destination, fake key: automatic start turned off elsewhere
was turned back on by the stale *Save*; nothing started then; after a restart,
publishing to the application alone put the destination on air, protection off.
Without the stale save the destination received nothing. It takes, in order: an
unsaved edit left and revisited, automatic start (on by default) turned off
elsewhere meanwhile, the save, a restart, an enabled destination and a stream
from OBS. Potential release blocker; the maintainer's decision is pending.

Both need an edit left unsaved in a form and, meanwhile, a change to the same
settings by something holding the window's credential (another window or browser
tab, or a script using it). Integration credentials cannot write settings.

| Case | What the user sees | Severity |
|---|---|---|
| The change arrives while the page with the edit is open | a notice for 5 s, *Settings were changed outside this window. Reopen the page before saving.* Saving then writes the form's values, with no further confirmation. *Discard* reloads and drops the edit. In *Settings* and *Delay control* reopening the page keeps the edit, so the notice's advice works only through *Discard* | informed overwrite; the notice is short and its wording inaccurate on those two pages |
| *Settings* or *Delay control*: the edit is left, the user visits another page and returns, then the change arrives (or it arrives while away) | **nothing**: the form keeps the old values and saving silently undoes the change | silent loss of the other change; low |

Reproduced on 2026-12-18 with a temporary browser test on the candidate's code:
theme changed elsewhere to *light*, no notice, the form still showed *dark*, and
after *Save* the stored theme was *dark*. No field-by-field merge exists. It
cannot weaken a protection already active (the engine holds the minimum), but a
stale save can restore any field of the form to an older value: the default and
protection delays used by a later activation, the maximum delay and memory limit
(from the next start), the reconnection policy, automatic start of the
destinations and vertical ingest. Credentials and destinations are not affected. 0.1.0-alpha.6 never
refreshed the window at all, so it overwrote in every such case: this is not a
regression.

## The twelve usability suggestions

| # | Suggestion | Outcome |
|---|---|---|
| 1 | refuse presets above the maximum | done: only new ones |
| 2 | refuse an empty preset list | done |
| 3 | warn about repeated names | deferred: needs interface design |
| 4 | do not export confirmations | done |
| 5 | rate limit for chat messages | deferred: the chat is bounded by its history |
| 6 | translate simulated chat messages | deferred: test data only |
| 7 | warn that *increase* raises the protected minimum | documented |
| 8 | uniform error bodies | no change: errors are JSON |
| 9 | file version with the pre-release | deferred: a Windows version resource takes four numbers |
| 10 | explain that *toggle* goes back to the last delay | documented in the guide |
| 11 | warn when a shortcut is refused | already present (notification in the user's language) |
| 12 | document that raising the delay repeats video | documented in the guide |
