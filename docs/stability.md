# Long-duration tests

Build a copy of the application first, so that a running installation is not
touched, then check whether the computer can run the test at all:

```powershell
go build -o bin\ldc-soak.exe .\cmd\ldc
go run .\tests\soak -bin bin\ldc-soak.exe -check
go run .\tests\soak -bin bin\ldc-soak.exe -duration 30m -out soak-30m
```

The tool runs the real executable against local servers (one healthy, one that
goes down, one behind a proxy that adds latency, stalls, throttles and resets),
disconnects the publisher, switches protection on and off, and finally kills and
restarts the application. It fails if a healthy destination reconnects or loses
packets, any destination sees a decoding timestamp that does not increase, or
protection reports less delay than requested. Real packet loss is not emulated.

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

| Step | Duration | Options                           |
|------|----------|-----------------------------------|
| A    | 5 min    | `-duration 5m -delays 5,15`       |
| B    | 15 min   | `-duration 15m -delays 30,60`     |
| C    | 30 min   | `-duration 30m`                   |
| D    | 1 h      | `-duration 1h -delays 30,60,120,300` |
| E    | 3 h      | `-duration 3h -delays 60,300,600` |
| F–H  | 6/12/24 h | `-duration 6h` and so on         |

Add `-out soak-<step>` to each. The memory estimate printed by `-check` is
dominated by the buffer (about 1 MB per second of delay at 8 Mbps) and by FFmpeg
publishing the test stream.

Without a computer that can spare the memory, push a branch named `soak/...`:
the *Soak* workflow runs steps A to C on a GitHub Windows runner and keeps the
reports as an artifact. A shared virtual machine is not a gaming PC, so its CPU
figures do not transfer; memory growth and continuity do.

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

## Results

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
