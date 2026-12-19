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
| BUG-13: settings changed outside the window, and stale saves (see below, [#83](https://github.com/Y4GoD957/live-delay-controller/issues/83)) | the window read settings once | a settings revision in the status; a write by the window is answered with the revision before and after it, so its own saves are told from changes made elsewhere; unsaved edits are kept with a notice | `TestSettingsChangedOutsideTheWindowAppear`, `TestSavingSettingsIsNotAChangeMadeElsewhere`, `TestChangeRightAfterASaveIsStillPickedUp`, `TestUnsavedEditsSurviveACommandAndAChangeElsewhere`, `TestSettingsSavedInOneWindowAppearInAnother` |
| BUG-15: empty reconnections after the source ended | reconnect policy ignored silence | no new session while nothing has been offered for 5 s | `TestSilenceIsOnlyTheEndOfFlowingMedia`; the soak |
| BUG-17: window not reopened with `-config` | windows were found by title alone, so another instance's was taken | each window is marked with its settings file as it is created | `TestEachInstanceKeepsItsOwnWindow`; the exit tests |

### Regressions of the BUG-13 correction, found before release

| Found by | Defect | Correction |
|---|---|---|
| validation of the candidate frozen at `4f1db54` | saving settings was taken for a change made elsewhere: a false notice, and the page could be redrawn while being edited. That candidate is invalidated | #79 |
| review of #79 before the next freeze, reproduced by tests | a change made elsewhere within 3 s of a save was taken for the window's own and left stale fields; a command from the top bar marked typed text as saved | #81 |

### Stale saves ([#83](https://github.com/Y4GoD957/live-delay-controller/issues/83)): corrected; verified natively on the frozen candidate, final validation pending

The first correction of BUG-13 refreshed clean forms only. A form with an unsaved
edit, left and revisited, kept old values and saving it undid newer ones, without
a notice. Accepted for alpha.7 on 2026-12-18, then **revoked** the same day when
it was shown to turn automatic start back on and put destinations on air after a
restart without a click. Candidate `80be52aa` is invalidated.

| Cause | Correction | Tests |
|---|---|---|
| writes carried no statement of what they were made from, and several handlers read, merged and saved in separate steps | `If-Match` with the revision read, compared under the lock that saves; 412 stale, 428 missing; the window keeps the edit and offers a reload | `TestStaleWritesAreRefused`, `TestSimultaneousWritesFromOneRevision`, `TestSuccessiveWritesFollowTheAnsweredRevision`, `TestWhatMakesSettingsStale`, `tests/ui/conflict_test.go` |

Writers reviewed: settings, transition, OBS, Streamer.bot and destinations require
the revision. Commands (including shortcut profiles) and deletions say what to do
and replace no earlier reading. Importing a settings file replaces settings on
explicit request and is unchanged: a file can turn automatic start on. No
integration can write any of these, as before.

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
