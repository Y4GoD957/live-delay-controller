# Long-duration tests

Build a copy of the application first, so that a running installation is not
touched, then check whether the computer can run the test at all:

```powershell
go build -o bin\ldc-soak.exe .\cmd\ldc
go run .\tests\soak -bin bin\ldc-soak.exe -check
go run .\tests\soak -bin bin\ldc-soak.exe -duration 30m -out soak-30m
```

The tool runs the real executable against local servers (one healthy, one that
goes down, one behind a proxy that adds latency, stalls, throttles and resets,
and one that is FFmpeg decoding everything), disconnects the publisher, switches
protection on and off, and finally kills and restarts the application. Real
packet loss is not emulated.

## Acceptance criteria

A run passes only if it reaches its full duration with at least one complete
scenario cycle and none of the following happens:

| Subject | Fails when |
|---|---|
| Healthy destinations | one reconnects, loses a packet or receives nothing for 20 s while the publisher runs |
| Injected destination failures | media does not resume within 30 s |
| Publisher | the application does not see it leave, or media does not resume within 30 s of its return |
| Delay changes | the applied delay is more than 0.1 s below the requested one, or 2.5 s above it (cuts wait for a keyframe) |
| Protection | it reports protected or degraded with less delay than requested |
| Timestamps | a decoding timestamp does not increase, or a video step is more than 3 ms from a whole number of frames |
| Audio/video | the gap between consecutive audio and video timestamps exceeds 1500 ms |
| Pacing | the video timestamps of a healthy destination drift more than 2 s from the clock |
| Recovery of protection | after the publisher returns, protection does not hold the requested delay again |
| Decoder | FFmpeg reports any error, apart from the I/O error when the run itself removes that destination at the end |
| Process | the application stops answering, accepts a delay above the maximum, or does not resume publishing after a restart |

Memory has no automatic threshold beyond the safety limit: compare
`overheadMB` (private memory minus buffered media) between the first and last
quarter. Growth above 10 MB there, or in goroutines above 5, needs
investigation.

The delay protection sample is taken every 5 s. That no younger frame is ever
sent is proven packet by packet by the unit and end-to-end tests, not by this
tool.

## What the soak shows and what it does not

The soak checks the protection status every 5 s and after the publisher returns.
It does **not** measure the age of each protected frame and does not overflow the
buffer. Those guarantees come from tests that run on every change:

| Guarantee | Test |
|---|---|
| No gameplay younger than the delay, packet by packet, under random use | `TestProtectionInvariantUnderRandomUse` |
| Buffer overflow | `TestBufferOverflowWhileProtectedSendsNothingYounger`, `TestProtectionNeverFallsBackWhenMemoryIsTooSmall` |
| Overflow followed by publisher loss and return | `TestProtectedAgeThroughOverflowAndPublisherRecovery` |
| Not enough media buffered yet | `TestProtectionWithoutHistoryShowsTheScreen`, `TestDelayedStartupShowsTheScreenUntilReady` |
| No transition screen available: nothing is sent | `TestProtectionSendsNothingWithoutATransitionScreen` |
| Transition sound that does not match the stream becomes silence | `TestCustomSoundLoopsAndNeverMismatches` |
| Through real RTMP, decoded | `TestProtectionNeverSendsYoungGameplay` (end-to-end) |

All but the last are in `internal/` and use a simulated clock and publisher.

## Attributing a deviation

`-trace` adds `timeline.csv` (a row a second: delay and protection state, stalls
of the computer, silences of the publisher, time waiting for the application,
drift, audio/video gap and age of the media at each destination, CPU and memory),
dates the worst values in `summary.json` and writes the packets around drifts
over 1 s to `deviation-*.csv`. It puts a relay between the publisher and the
application. It decides nothing: the criteria are the same with or without it.

`-keep-awake` asks the system not to sleep while the run lasts, as a media player
does; no setting is changed.

## Safety

- It refuses to start without enough available RAM, commit headroom and disk, or
  with OBS or the controller open (`-allow-running` overrides the last).
- While running it stops itself below `-min-free-mb` (700) or `-min-commit-mb`
  (2000), or when the application exceeds `-max-engine-mb` (twice the estimate).
- Ctrl+C, or a file named `stop` in the output directory, ends it cleanly.
- Child processes end with the tool, even if it is killed. If it was killed,
  `-cleanup -out <dir>` removes the test credentials it left.

A run ends as `passed`, `failed` or `interrupted`. An interrupted run is never a
pass. The output holds `summary.md`, `summary.json` (with memory trends per
hour), `samples.csv`, `events.log` and Go heap and goroutine profiles; a partial
summary is written every minute.

## Sequence

Run each step only after the previous one passed. All use the defaults 720p60 at
6 Mbps with 3 destinations unless changed with `-size`, `-fps`, `-bitrate` and
`-destinations`.

| Step | Duration | Options |
|------|----------|---------|
| A    | 5 min    | `-duration 5m -delays 5,15 -step 20s` |
| B    | 15 min   | `-duration 15m -delays 30,60 -step 30s` |
| C    | 30 min   | `-duration 30m -step 45s` |
| D    | 1 h      | `-duration 1h -delays 30,60,120,300` |
| E    | 3 h      | `-duration 3h -delays 60,300,600` |
| F–H  | 6/12/24 h | `-duration 6h` and so on |

A scenario cycle lasts about nine times the step, so a short run needs a short
step; with the default of one minute, 5 minutes never reach the publisher
disconnection.

Add `-out soak-<step>` to each. The memory estimate printed by `-check` is
dominated by the buffer (about 1 MB per second of delay at 8 Mbps) and by FFmpeg
publishing the test stream.

## Cost of each step

Buffer and memory figures are what the tool estimates before starting for
720p60 at 6 Mbps; `-check` prints them for any other settings. Reports stay under
20 MB even for 24 hours, because media is never written to disk.

| Step | Longest delay | Buffered media | Free RAM to start | Commit headroom to start | GitHub Windows minutes |
|------|---------------|----------------|-------------------|--------------------------|------------------------|
| A    | 15 s          | 11 MB          | 1.3 GB            | 2.6 GB                   | A, B and C together: |
| B    | 60 s          | 44 MB          | 1.4 GB            | 2.7 GB                   | about 55 |
| C    | 120 s         | 88 MB          | 1.4 GB            | 2.7 GB                   | |
| D    | 300 s         | 220 MB         | 1.6 GB            | 2.9 GB                   | about 65 |
| E    | 600 s         | 441 MB         | 1.9 GB            | 3.2 GB                   | about 185 |
| F    | 600 s         | 441 MB         | 1.9 GB            | 3.2 GB                   | over the 6 hour job limit: local only (the workflow runs 5 h 30 min) |
| G, H | 600 s         | 441 MB         | 1.9 GB            | 3.2 GB                   | local only |

The run stops itself below 700 MB of available RAM or 2000 MB of commit
headroom. Steps F to H use `-delays 60,300,600`.

Standard runners cost nothing while the repository is public. GitHub charges
private repositories per Windows minute, from an amount included
in the account plan; check the remaining amount in the account's billing page
before starting a run.

Without a computer that can spare the memory, start the *Soak* workflow on GitHub
(or push a branch named `soak/...` for steps A to C only). It tests the published
executable of the chosen release, checking its SHA-256. With *long* on, 1 h, 3 h
and 5 h 30 min follow if A to C pass, each one continuous on its own runner. A job
ends after 6 hours, so the 6, 12 and 24 hour steps cannot run there, and shorter
runs added together are not equivalent to them. A shared virtual machine is not a
gaming PC, so its CPU figures do not transfer; memory growth and continuity do.

## Why the first 30 minute run stopped

It was ended by the memory pressure guard of the development tool that had
launched it in the background, not by Windows and not by the application:

- Windows logged no resource exhaustion event that day.
- The computer has 16 GB of RAM; other programs (browser, a game, an editor, a
  chat client) held more than 20 GB of commit.
- Up to the interruption (151 samples, 12.6 minutes) the application stayed at
  189 to 193 MB private and 154 to 160 MB working set once the buffer was full,
  with 17 goroutines and no dropped packets.

FFmpeg's and the tool's own memory were not recorded then. That run shows no sign
of a leak, but it is too short to rule one out. The checks above were added
because of it.

## Results for the v0.1.0-alpha.1 executable

2026-12-10, the executable of the release package (commit `b8ccfbb`), on the
development computer (16 GB, in normal use), 720p60 at 6 Mbps, 3 destinations
plus the decoder.

| Step | Result | Detail |
|------|--------|--------|
| A, 5 min | passed | 17 delay commands, 6 checked applied; publisher left and returned once; 4 of 4 destination failures recovered; no healthy reconnection or loss; 17576 frames decoded without error; no timestamp or frame grid violation; worst A/V gap 45 ms; private memory 64 to 87 MB (peak 90); CPU 7 % mean, 45 % peak of one processor |
| B, 15 min | **interrupted** at 9 min 25 s | ended by the memory pressure guard of the development tool that launched it, not by the soak limits (3.7 GB RAM and 5.3 GB commit headroom in the last sample). One complete cycle, no violation until then |
| C, 30 min | not run | |

As a control, the same checks against a build from before the frame grid fix
failed in a 3 minute run: 2 video steps off the grid per destination and 69
decoder error lines.

Run the remaining steps in a terminal of their own:

```powershell
.\scripts\soak.ps1 -Steps B,C -Bin <path>\LiveDelayController.exe
```

## Results on a GitHub runner

2026-12-10, commit `d648497`, 8 GB virtual machine, 720p60 at 6 Mbps, 3
destinations, [run](https://github.com/Y4GoD957/live-delay-controller/actions/runs/48616265967).

| Step | Delays (s)  | Result | Private memory, first to last quarter | Goroutines |
|------|-------------|--------|---------------------------------------|------------|
| A    | 5, 15       | passed | 83 to 84 MB                           | 17         |
| B    | 30, 60      | passed | 129 to 132 MB                         | 17         |
| C    | 30, 60, 120 | passed | 196 to 197 MB (buffer 100 MB)         | 17         |

0 timestamp violations, 0 timeline repairs, CPU 1.6 % of one core on average. In
the heap profile at the end of C, 98 % of the memory in use is the buffered
media; most allocation is the per-destination serialization of video packets,
which at this CPU use is not worth optimizing.

**Not covered by that run:** the publisher disconnection. FFmpeg on the runner is
a launcher; the tool ended only the launcher and the real FFmpeg kept
publishing. The tool now ends the whole process tree and fails if the publisher
does not disconnect.

These steps also predate the fix that keeps delay changes on the frame grid.
Steps D to H have not been run.

## Extended results for the published v0.1.0-alpha.3 executable

This is **alpha.3** evidence, not alpha.4. Run
[48812946457](https://github.com/Y4GoD957/live-delay-controller/actions/runs/48812946457),
2026-12-11, application commit `5808644`, harness commit `796d386`, GitHub runner
image win25-vs2026 20261207.335.1, 4 logical processors, 720p60 at 6 Mbit/s, three
destinations, injected faults. Each step is its own job on its own runner; they
are not one continuous run.

| Step | Planned | Ran | Result |
|------|---------|-----|--------|
| A, B, C | 5, 15, 30 min | complete | passed |
| D | 1 h | complete | passed: 215929 frames decoded, 0 decoder errors, 0 timeline repairs, 8 of 8 destination failures recovered, CPU 3.2 % mean, no unexpected reconnection of a healthy destination |
| E | 3 h | 2 h 59 min 55 s | **FAILED** (below) |
| L | 5 h 30 min | not finished when this was written | not reported |

**Step E failed on two checks, both at the very end of the run**, after the
publisher had disconnected for 10 s at 10723 s and come back at 10733 s with
protection at 60 s:

- the FFmpeg decoder logged 1198 lines `non monotonically increasing dts to
  muxer in stream 0` (the timestamp equal to the previous one, e.g.
  329130 >= 329130, then 329133 >= 329133, and so on), plus an I/O error when the
  application was stopped;
- `healthy1` was 3308 ms away from real time.

The tool's own per-destination count reported **0 DTS violations** for all three
destinations, so the two measurements disagree. This is **not explained**. It is
tracked in a separate issue. Until it is understood, the 3 h run must not be
called passed, and the guarantee "output DTS is strictly increasing" is shown by
the unit and end-to-end tests and the shorter runs, not by this run.

Other figures of step E (after the buffer filled, delays 60, 300 and 600 s,
buffer limit 660 MB): 648032 frames decoded; 7 publisher disconnections and 7
reconnections confirmed; 14 of 14 destination failures recovered; 0 unexpected
reconnections of healthy destinations; private memory 705.5 to 714.5 MB (peak
722.5 MB, +10.6 MB per hour), buffer 451.7 to 451.9 MB, goroutines flat at 19,
handles 232 to 234, CPU 1.6 % (peak 31.3 %), worst audio/video gap 55 ms, API
response 1.1 ms (peak 23.6 ms); 48375 packets dropped on the failing
destinations. Artifacts: `soak-E`, `soak-D`, `soak-ABC` of that run.

## Earlier local results

Rows below were produced by the previous version of the tool.

Machine as in [benchmarks](benchmarks.md), 720p60 at 6 Mbps, 3 destinations.

| Planned | Delays (s)   | Ran       | Result                                  |
|---------|--------------|-----------|-----------------------------------------|
| 5 min   | 5, 15        | 5 min     | passed                                  |
| 30 min  | 30, 60, 120  | 12.6 min  | **interrupted**, no violation until then |
| 1 h     |              |           | not run                                 |
| 3 h     |              |           | not run                                 |
| 6 h     |              |           | not run                                 |
| 12 h    |              |           | not run                                 |
| 24 h    |              |           | not run                                 |

5 minute run: healthy destination in one session, 0 timestamp violations,
goroutines flat at 17, working set 91 to 96 MB.
