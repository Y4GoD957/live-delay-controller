# Work checkpoint

Written so a later session can resume without rebuilding the history. Last update:
2026-12-12.

## State on 2026-12-13, 23:50 UTC

Alpha.5: **VALIDATION PENDING**. Candidate `5ce850e`, executable SHA-256
`4f48bc9d...20df5b`. Passed: CI, local checks, real OBS, native window,
installer, upgrades, soaks A to E. L failed by 2965 ms of late media from runner
stalls and is being run again. Record:
[releases/v0.1.0-alpha.5-validation.md](releases/v0.1.0-alpha.5-validation.md).
Correction ported to `develop` in PR #60.

### Next
1. Read run **49179546679** once (step L only, same executable; harness also
   reports `maxPacingAheadMS`; ends about 05:05 UTC on 2026-12-14).
2. Passes: READY FOR AUTHORIZATION, update the record, mark PR #57 ready, ask
   for publication authorization.
3. Fails behind the clock with stalls again: keep BLOCKED from release by the
   criterion and let the maintainer decide (another run, or a test publisher
   that catches up at once). Fails ahead of the clock: application defect.
4. Merge PR #60 if its CI passed and it is not merged; open the pull request of
   `docs/alpha5-assessment` into `develop` with the final record.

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

