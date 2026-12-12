# Work checkpoint

Written so a later session can resume without rebuilding the history. Last update:
2026-12-12.

## Paused 2026-12-12, about 21:00 UTC: continue from here

Task in progress: final reliability validation and release readiness of
Alpha.5 (maintainer's request of 2026-12-12: exact candidate, soaks, #48, #24,
installer and upgrades, release materials, final report in PT-BR classifying
the candidate as BLOCKED, VALIDATION PENDING or READY FOR AUTHORIZATION).
No release, tag or publication is authorized.

### Candidate (frozen: do not add commits)
- `reliability/alpha.5` at `af3a26cc61e82f38dc268f3c7ddadd95a0efd486`
  (merge of `main`; no application code from it). Draft PR #57 into `main`,
  mergeable, CI run 49014651284 passed. Do not merge without authorization.
- Executable as the release would build it (with tag v0.1.0-alpha.5), SHA-256
  `4d3e06f4f0ea6c9b253370e941de6221a071d99eff6ad1398407b8deabeaea77`; the same on
  a runner and locally. Reproduce: fresh `--no-tags` clone, local tag (never
  pushed), `scripts/package.ps1 -Version 0.1.0-alpha.5`, delete the tag.
- Local copy of packages: `dist/alpha.5-candidate/` (installer and ZIP hashes
  change per build; the executable does not).

### Branches
- `validate/alpha.5` (7814b28, pushed): test and workflow changes only; builds
  and tests the frozen candidate. Never merge into the candidate.
- `fix/tray-protection` (this branch, PR #58 into `develop`, CI passed at its
  pushed head): tray protection fix for `develop`. This checkpoint and
  `docs/practical-testing.md` are committed locally, **not pushed**.

### Done on the exact executable
- Fix added to the candidate: tray and global shortcuts could lower or drop
  strict protection (defect present in Alpha.4).
- Local: real OBS 32 packaged broadcast (0-120 s, one session, A/V 0),
  govulncheck binary clean. On the same application source (before the merge of
  `main`): gofmt, vet, Staticcheck, race, long e2e, govulncheck source, real OBS
  x264 and AMF, OBS WebSocket.
- Runner: browser, window, tray, packaged broadcast, clean installation,
  installer waits while on air, upgrades from Alpha.1-4 all passed (run
  49017616898 upgrades, 49018850652 native job).
- #24: about 1000 exits on idle runners, no real failure. Two flagged attempts
  had reached the application and it had ended; one was proven a false positive
  (csrss/wininit counted as children through a reused PID), fixed in the test.
  Window/exit code is identical to Alpha.4. Keep #24 open; assessed as not
  release blocking.
- Soak A, B, C of the candidate passed (run 49014652392, same SHA-256): healthy
  destination drift 42, 107, 44 ms (before: 443, 1083, 1478 ms), 0 DTS, grid or
  shared slot violations, 0 decoder errors.

### Running remotely (leave them; read once, no background watcher)
- 49014652392: candidate soaks D (1 h), E (3 h), L (5 h 30).
- 49020103044: latest validation (exit job passed; native job was running).
- 48995073547: old build 628b94c (without the pacing fix and with the burst
  publisher). D passed; E **failed** as expected from those causes (healthy drift
  4444 ms, everything else clean); L running. Superseded evidence.

### Next
1. Read the three runs; record SHA-256, drift, violations, memory, CPU,
   goroutines (old `events.log` artifacts hold the rest).
2. If candidate D, E and L pass with drift not growing with reconnections:
   document it on #48 and propose closing; otherwise investigate, keep open.
   Acceptance: healthy drift under 2000 ms (one 2 s keyframe interval, where
   cuts happen); measured tens of ms.
3. Write `docs/releases/v0.1.0-alpha.5-validation.md` (here or a docs branch),
   noting that the frozen release notes' #24 paragraph may be updated in the
   draft release before publishing.
4. Port the test fixes of `validate/alpha.5` to `develop` (debug port by policy,
   child process age, cleanup wait, upgrade retry, diagnostics).
5. Comment on #48 and #24, push this branch, check its CI, merge PR #58.
6. Final report in PT-BR. Publishing needs the maintainer's authorization.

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

