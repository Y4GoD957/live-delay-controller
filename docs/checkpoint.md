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

### Running remotely
Run `49472286695`, "Release validation" on `validate/alpha.6`. When paused:
build, `govulncheck` of the executable, packaged broadcast, installer and
upgrades from alpha.1 to alpha.5 **passed**; **"Browser, window and tray tests"
failed, not yet examined**; resource measurements still running. Its summary
holds the hashes and the measurement table.

### Continue here
1. `gh run view 49472286695 --log-failed`: find the failing interface tests and
   fix the cause (product or test). Do not weaken assertions.
2. Read the resource table in the run summary; record it in `docs/benchmarks.md`
   and bring `scripts/benchmark.ps1` to `develop` if the rows are complete.
3. New candidate if the fix touches the product; rerun the validation.
4. Progressive soaks of the exact candidate on hosted runners:
   `gh workflow run soak.yml --ref validate/alpha.6 -f application=<commit>
   -f version=0.1.0-alpha.6 -f long=true` (A to C, then 1 h, 3 h, 5 h 30 min).
5. Real OBS with an isolated configuration, on this computer: check free memory
   first, it ran out once during the local benchmark.
6. Release notes `docs/releases/v0.1.0-alpha.6.md` once the evidence supports
   them, then the final report. Practical testing:
   [practical-testing.md](practical-testing.md).

The local benchmark of 2026-12-15 showed equal memory for alpha.5 and the branch;
its processor times differed by up to ten times between runs and mean nothing.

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

