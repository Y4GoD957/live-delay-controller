# Work checkpoint

Written so a later session can resume without rebuilding the history. Last update:
2026-12-12.

## Paused on 2026-12-13, 16:47 UTC

Alpha.5: **VALIDATION PENDING**. Nothing published, no tag.

Maintainer decision: permanent output timing advancement is **not** an accepted
limitation; it is corrected before Alpha.5. A temporary longer delay during
recovery is acceptable if it returns to the requested delay safely. One
consolidated batch, one candidate, no CI cycle per small change.

### Current candidate

- Commit `5ce850ec85f7198f9faec418b5d28debb22302dc` (`reliability/alpha.5`,
  pushed, draft PR #57).
- Executable SHA-256
  `4f48bc9d80fa989163a77c79511069a711cc04848d1df9dba54c4eabe220df5b`, built
  with a local, unpushed tag `v0.1.0-alpha.5`; `vcs.modified=false`.
- Packages kept in `dist/alpha.5-candidate-5ce850e/` (ignored by git).
- Superseded: `a4505a8` (`3d315688...`) and `af3a26c` (`4d3e06f4...`).

### What the correction does

`internal/delay/recovery.go`: video is held until the clock is within 100 ms of
its timestamp; surplus delay over 200 ms, steady for 2 s, is removed by an
automatic keyframe cut to the requested delay. State and protection status are
unchanged by it. Counter `delayRecoveries` in the API and soak report.

### Evidence on the candidate code

- Passed: unit, race, Staticcheck, govulncheck (source and exact executable),
  long e2e (`LDC_LONG=1`, on the same application code).
- `internal/delay/recovery_test.go`: stalls 0.5 to 10 s, computer, burst and
  slow publisher, seven kinds of delay or protection change, repeated stalls,
  reconnection, an hour of uneven publisher with no recovery.
- `tests/e2e/recovery_test.go`: real media, 489 ms of lead that stayed without
  the fix, 74 ms at most with it, applied delay back to 6.05 s, one session.
- Real suspensions with a development build of the same code and FFmpeg: no lead
  above 29 ms (the previous candidate reached 514 ms), 2 ms at the end. That
  3 min run "fails" the soak limit only because of the forced stalls (2.5 s
  behind while nothing runs).

### Investigations

- 432 ms audio/video: in simulation a cut made while the output is behind the
  clock moves audio and video forward together by 360 to 500 ms, which the soak
  meter counts as a gap; offsets stay identical. Likely, **not proven**: confirm
  with the "video ahead of audio" lines of run 49123329123. It is under the
  harness limit (1500 ms) and was not what failed E.
- 2125 ms of the old E: sign unknown (lead, or behind during a runner stall).
  Read `lastPacingDriftMS` and stall lines before attributing it.
- A runner stall over 2 s can by itself exceed the 2000 ms limit (nothing is
  sent meanwhile). The limit stays; explain any such failure with events.

### Remote runs left running

| Run | What | Use |
|---|---|---|
| 49136130720 | CI, candidate `5ce850e` | required |
| 49136185744 | release validation (native, installer, upgrades), `5ce850e` | required |
| 49136202767 | soaks A to L, `5ce850e` | required; long steps after the short ones, L ends about 00:00 UTC on 2026-12-14 |
| 49128384263 | soaks, `a4505a8` (A, B, C passed) | diagnosis only |
| 49123329123 | instrumented E and L, `af3a26c` | diagnosis only (432 ms) |

### Remaining

1. **Real OBS and packaged broadcast on the exact `5ce850e` executable**: started
   and stopped by the pause, not passed. Command: in a checkout of the
   candidate, `LDC_OBS_DIR=%TEMP%\ldc-obs-portable`,
   `LDC_PACKAGED_BIN=<exe>`, `LDC_OBS_ENCODERS=x264,amf`,
   `go test -run 'TestRealOBS$|TestRealOBSWebSocket|TestPackagedBroadcast' ./tests/e2e`.
   Check that `recoveries=0` with real OBS.
2. Read runs 49136130720 and 49136185744 (same executable SHA-256 expected).
3. Read the soaks once, when finished.
4. Port the two commits (`6af13e3`, `5ce850e`) to `develop` through a branch and
   pull request.
5. Rewrite the validation record for `5ce850e`, keeping earlier failures; its
   section on the lead as a limitation is outdated (now corrected).
6. Comment on #48 (alpha.4 defects: screen over late media, lead after a delay
   change); #24 unchanged and open.
7. All pass: READY FOR AUTHORIZATION, mark PR #57 ready, ask for publication.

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

