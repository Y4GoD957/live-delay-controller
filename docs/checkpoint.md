# Work checkpoint

Written so a later session can resume without rebuilding the history. Last update:
2026-12-16.

## State on 2026-12-16

### Alpha.7: VALIDATION PENDING, replacement candidate (2026-12-21)
Frozen at `06862ce6e162ec3cc25704d71e027b1487170d9d`, executable
`14c6973a9f1624a8a371dedca5099094b8848bbafbaa2f0ce0ef647ea439a2cc`.
Candidate `2563f8b8` (`ef3ef840`) is **invalidated**: real OBS showed no transition
screen on 1080x1920 (fail-closed; availability only; see the validation record).

Passed on the replacement: verification-only release 50837774982, native
validation 50841718810, package comparison 50841857670.
Soaks: five passed first time; step C failed once at the restart after the run
(cause unknown, issue #95, accepted as non-blocking by the maintainer 2026-12-22)
and passed on repeat 50963957370. Details in the validation record.
Real OBS (2026-12-22): all seven checks passed on the frozen executable, including
horizontal 1920x1080 with vertical 1080x1920. Issue #83 closed. Stage A complete.
Stage B done 2026-12-22. Stage C done 2026-12-22 19:21 UTC: v0.1.0-alpha.7 is
published as a pre-release, tag at 06862ce, files and updater verified publicly
(validation record). Next: nothing authorized; Beta work needs the maintainer.
Issues #24 and #95 stay open.
The rest of this entry describes the invalidated candidate.
Frozen at `2563f8b8ea7ea883907d6b9d50641ce6b75862c4`, executable
`ef3ef8402bb72c5f3a484aca030a47255b68eee2a41c93eabe775724e9432dee`.

Passed: verification-only release (50416772599), native validation
(50416786911), package comparison (50422914340), soaks A to D.

Gates still open:
1. Soaks E and L (run 50422819806, branch `soak/alpha.7-rc4`). Heartbeats:
   `gh api repos/Y4GoD957/live-delay-controller/commits/c2962002136c1448d9c44ea75b736430950970a5/statuses`.
   Collect with `gh run download` into `.local/alpha7-evidence/`.
2. Real OBS: one command, `.local/alpha7-obs/rc4/run.ps1` (checks the hash and
   the safeguards before each test, keeps passed ones). Last attempt
   2026-12-19 02:36 UTC: not started, 2.6 GB free. It covers, including protection across a publisher loss,
   horizontal with vertical, and the unintended-transmission check (4 GB free,
   CPU below 40%, no game, no production broadcast; harness in
   `.local/alpha7-obs/`).
3. Record the results of E, L and real OBS and bring them to `main` before any
   draft: the release notes come from there.

#83 stays open until the maintainer accepts the verification. Candidate
`80be52aa` is invalidated by it; see the
[record](releases/v0.1.0-alpha.7-validation.md). Release stages: **A** candidate
validation; **B** draft and check of the exact files, only with authorization;
**C** publication, with a further one. An additional warning about stale
settings forms was authorized and added to the public alpha.6 notes on
2026-12-19 (binaries, checksums, tag and earlier text unchanged, checked without
credentials).

### Previous state: alpha.7 BLOCKED on `fix/protection-bypass`
The candidate below (`98eb5f9`) is **invalidated**: strict protection could be
weakened by ordinary commands (reproduced on the published alpha.6 and on the
candidate, with decoded video). The correction and the other findings of the
independent alpha.6 test (BUG-01 to BUG-17) are committed on that branch.

A short safety notice was authorized and added to the top of the published
alpha.6 release notes on 2026-12-16 (Portuguese and English; binaries,
checksums, tag and previous notes unchanged, checked without credentials). The
detailed advisory and the alpha.7 publication need separate authorization.

Pull request #77 carries the corrections. End-to-end and interface tests started
on the development computer were stopped for lack of memory: **not completed**
there; heavy tests run on hosted runners.

Preliminary validation on hosted runners (2026-12-17), on the branch before the
last window fixes:
- PR #77 CI passed: race, end-to-end, Staticcheck, plugin, soak smoke run, package,
  and the decoded-video protection test (30 s).
- Branch `validate/alpha.7-preliminary` (`validate.yml`): the **published alpha.6
  fails** the decoded test with "accepted ... while protection held" and
  "was delivered while", reproducing the defect; the corrected build **passes**
  it at 120 s (youngest decoded picture and packets at the protected age,
  requests refused, explicit removal accepted). The same run found two real
  faults, fixed afterwards and re-run: the window marker was set after the
  WebView2 runtime started (an exit in that time left the window process), and
  the chat window lost `?popout=1`. Native window, exit and installer results of
  that run do not count; the re-run does.

Next: end-to-end, browser and race tests; push and CI; merge; freeze a new
candidate; validate that exact executable (decoded-video protection test, native
window and chat tests, installer, upgrades, real OBS, soaks). The tester's
evidence and the advisory drafts are in `.local/` and are not published. PR #76
is superseded by the records now on this branch. Nothing is released without the
maintainer's authorization.


### First alpha.7 candidate, invalidated
Frozen at `98eb5f9e27735831b62d230b8c9f1145dad2b2d9` on `main`, executable SHA-256
`d28d8a328699abd19e7a95d7e67e47e4659d160d55584c2b887b3386d38bc33a`. Stage A
findings corrected; native, installer, removal of data and upgrade validation
passed ([record](releases/v0.1.0-alpha.7-validation.md)).

Real OBS was authorized by the maintainer on 2026-12-16 and partly run (frozen
executable broadcast, x264, AMD AMF, WebSocket: passed). Left: protection across
an OBS reconnection (frozen executable) and landscape with portrait
(`TestRealOBSHorizontalAndVertical`). Both need at least 3 GB of free RAM; the
runner script, which checks it and cleans up, and the reconnection test are in
`.local/alpha7-obs/` (the test goes into `tests/e2e/` of a clone at the frozen
commit, and into the repository once it has passed).

Also open: the soak (run 49911901890), and merging `docs/alpha7-validation` into
`develop` and `main`. A security advisory draft for A-1 is in `.local/`; it is not
to be published without authorization, and not before the alpha.7 release.
Creating the draft release needs authorization too.

### v0.1.0-alpha.6 published on 2026-12-16
Pre-release from `7225e7473b71f2dd870c1f1c82c3acddcb16d733`, executable SHA-256
`569a7508af244cabb6759c0111cb84f14f0ac4de15f10194348f7acd51143ad5`; public
downloads and the graphical update from alpha.5 verified
([record](releases/v0.1.0-alpha.6-validation.md)). Alpha.5 and earlier are
untouched. Issue #24 stays open.

### Post-release consolidation (2026-12-16)
- `release.yml` is started by hand, takes a frozen commit and the validated hash,
  and drafts only when asked ([releasing.md](releasing.md)); a tag push builds
  nothing. `verify-package.ps1` runs in CI, `verify-release.ps1` checks a
  published release.
- Rehearsed from `main` without creating anything (run 49840320842): alpha.6 rebuilt
  with the published executable hash and passed every check; only the drafting step
  was skipped, so it has not run yet.
- On `develop`, not released: a refused shortcut or tray entry is explained in the
  user's language; user guide updated.
- [practical-testing.md](practical-testing.md) is ordered in stages;
  [beta-criteria.md](beta-criteria.md) was approved on 2026-12-16.

### Stage A (2026-12-16)
The published alpha.6 is installed on the maintainer's computer; the automated
part and a native window session of the six groups are done. Ten findings, to be
fixed in one batch: A-1 high (removing the data on uninstall leaves integration
credentials valid; needs a regression test that uninstalls, reinstalls and expects
the old token refused), A-4 to A-7 medium, the rest low. See
[stage-a-results.md](stage-a-results.md).

Test state left on that computer: alpha.6 installed, destination "Teste local"
with a fake key, renamed presets, a profile "Jogo" and a theme "Meu tema". The
test signal and local destination are stopped.

### Continue here (after alpha.7)
The maintainer's physical checks (end of stage-a-results.md) and the report of the
independent tester. Then the consolidated correction batch.

## Historical notes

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

**#48 investigation, session of 2026-12-11 (evidence, not conclusions):**
- Alpha.3 L (5 h 30) failed like E. Both are decoder warnings in *frame* units: values divide by 60 into stream seconds (L cluster 1 starts at 3804 s = the "protection 600 s" entry at 3803.5 s, ends 5018 s; cluster 2 15238-15696 s). Warned frames are **exactly one third** of the frames in a cluster (E 1198/3594, L 24271/72810).
- Both failing entries raise protection **from an applied delay that had just been lowered** (E: 30 to 60 s; L: "lower delay: 300 s" at 3743 s, then "protection 600 s" at 3803 s), i.e. the history of the higher delay is still buffered and the engine jumps back to a keyframe of older content. Not shown: that this is the only trigger (other entries are from live and passed).
- **Rejected at engine output:** equal consecutive RTMP millisecond timestamps. A 60 fps / AAC engine simulation (`internal/delay/realtime_test.go`, ms-integer source, cover) with protection 60/120/300/600 s and with the lower-then-raise rewind produced 0 equal-ms DTS and 0 shared decoder slots. The soak sink also counts `dts <= last`: 0. So "ms truncation collision" is not what FFmpeg saw.
- **Leading hypothesis (unproven):** after the jump, presentation times sit half a frame off the grid the stream began on; with 16/17 ms source timestamps that makes exactly every third frame share a decoder slot, for as long as that segment lasts (the whole protection period in L). `timeline.onGrid` uses the last source frame step (16 or 17 ms, not 16.667) and `maxPTS`; its error grows with the number of frames it skips. The simulation did not reproduce it, so something real differs (B-frame PTS offsets of x264, publisher timestamps, the order of keyframes).
- **Harness gap found:** the sink checked DTS only (`dts <= last`, steps off grid); the decoder uses presentation times. Added `videoFramesSharingASlot` (PTS slot reuse counted from the first frame) with a negative control, reported and a violation. It was not in the failed runs; the original artifacts are unchanged.
- Needed next: the alpha.4 E run (md5 attribution) and a soak with the new counter; then packet dump (dts, cts) around a lower-then-raise entry.

