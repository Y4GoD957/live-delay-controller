# Work checkpoint

Written so a later session can resume without rebuilding the history. Last update:
2026-12-15.

## State on 2026-12-15

**v0.1.0-alpha.5 is published** (pre-release, from `5ce850e`); it is the public
release until the maintainer authorizes another. #48 closed; #24 open, not
blocking.

**Alpha.6 is in development.** Paused by the maintainer on 2026-12-15; nothing is
published or tagged, and none of that is authorized.

### Done
- `main` merged into `develop` (release tests kept; `develop`'s command catalog
  already refuses what the release's `keeping.go` did), PR #65, merge `729d531`,
  CI passed on the pull request and on `develop`.
- Audit fixes: queued media flushed lane by lane (`6748db9`), one stream cannot be
  published twice (`50422de`), vertical video diagnostics (`73cfdf7`), Stream Deck
  plugin version and more Streamer.bot state (`b3c9d9c`).
- The intermittent `TestDelayChangesKeepOutputSessionsConnected` was reproduced
  under load: the test publisher began half a second ahead of real time (FFmpeg's
  `-re` burst) and the engine held that video. Fixed in the test (`786683b`);
  9 runs under the same load passed.
- Full `go test ./...` passed locally on the product code of this batch.

### Branches
- `develop` = `729d531`. `main` = the published alpha.5 and its documentation.
- `validate/alpha.6` = `a8ffe6a` (pushed): validation workflow for the candidate
  `729d531`, `git tag` step in the soak action, and `scripts/benchmark.ps1` with
  `-Features` and cycle counts. The last two are not in `develop` yet.
- `docs/alpha6-checkpoint` (local only, from `develop`): this text. Merge it with
  the next change.

### Candidate 7225e7473b71 (develop, merge of PR #66)
Its product code is that of `729d531`: PR #66 only fixed tests, the benchmark
script and the soak action. Real OBS on this computer (isolated copies, local
destinations) passed on the branch: one canvas with x264 and AMD AMF (1080p60,
delays 5/12/3/0 s measured within 40 ms, protection window, A/V offset 0, no
engine repairs) and **landscape 1280x720 plus portrait 720x1280 together** (delay
6 s and protection 30 s measured on both destinations, A/V offset 0, both
recordings decode at their own size). `TestRealOBSHorizontalAndVertical` is in
`tests/e2e`.

Findings of validation run 49472286695 (candidate 729d531): only `TestTrayMenu`
failed, in the removal of its temporary folder (WebView2 still held the cache),
fixed by `scratchDir`; the benchmark table was empty because the script printed
through `Format-List` (fixed with `-PassThru`). The rest passed: build,
`govulncheck` of the executable, packaged broadcast, installer, uninstall and
upgrades from alpha.1 to alpha.5.

### Soak run 49589388270 on the candidate: all passed
5, 15, 30 min, 1 h, 3 h and 5 h 30 min on hosted runners (the first dispatch, 49583596191,
failed in 7 s: the download step needs the full commit hash, not the abbreviated one).
0 DTS violations, 0 decoder errors, 0 repairs, 0 unexpected reconnections; largest
pacing figure 1025 ms (limit 2000). Details: `docs/releases/v0.1.0-alpha.6-validation.md`.
Validation run 49583686099 (window, tray, 100 exits, packaged broadcast, installer,
upgrades, resource tables) passed; tables are in `docs/benchmarks.md`.

### Continue here
1. Everything independent is done. Alpha.6 is **READY FOR AUTHORIZATION**: the
   maintainer decides whether to publish. Tag `v0.1.0-alpha.6` must point at
   `7225e7473b71f2dd870c1f1c82c3acddcb16d733` (the validated commit; any other commit
   gives another executable hash). Notes are drafted in
   `docs/releases/v0.1.0-alpha.6.md`; fill in installer, ZIP and plugin hashes from the
   release build.
2. Practical tests that need hardware, software or accounts:
   [practical-testing.md](practical-testing.md).
Do not publish, tag or start a multi-hour local soak without authorization.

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

