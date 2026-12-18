# Benchmarks

Measured with `scripts/benchmark.ps1`: FFmpeg publishes a synthetic stream, the
controller relays it to local RTMP servers, and only the controller process is
sampled over 60 s after the delay is applied.

## Test machine

AMD Ryzen 5 5600 (12 threads), 16 GB RAM, Windows 11 Pro build 26300,
Go 1.27.4, FFmpeg 9.1.

## Results, 30 s delay (2026-12-10)

| Source             | Destinations | CPU, one core | CPU, whole machine | Working set | Buffered | Dropped / reconnects |
|--------------------|--------------|---------------|--------------------|-------------|----------|----------------------|
| 720p60, 6 Mbps     | 1            | 2.4 %         | 0.20 %             | 89 MB       | 56 MB    | 0 / 0                |
| 1080p60, 6 Mbps    | 1            | 2.0 %         | 0.16 %             | 89 MB       | 56 MB    | 0 / 0                |
| 1080p60, 8 Mbps    | 3            | 6.3 %         | 0.53 %             | 117 MB      | 74 MB    | 0 / 0                |
| 1080p60, 12 Mbps   | 3            | 6.0 %         | 0.50 %             | 168 MB      | 110 MB   | 0 / 0                |

Resolution has no direct effect: cost follows bitrate and destination count,
because nothing is decoded.

More cases, same method:

| Source             | Destinations | CPU, one core | Working set | Dropped / reconnects |
|--------------------|--------------|---------------|-------------|----------------------|
| 720p60, 6 Mbps     | 2            | 4.1 %         | 92 MB       | 0 / 0                |
| 1080p60, 6 Mbps    | 4            | 6.2 %         | 95 MB       | 0 / 0                |
| 1440p60, 8 Mbps    | 1            | 2.5 %         | 117 MB      | 0 / 0                |
| 1440p60, 12 Mbps   | 4            | 6.1 %         | 173 MB      | 0 / 0                |

## Transition screen

The only media the application creates. `go test ./internal/slate -run ^$ -bench
Screen`, per frame including the once-a-second countdown change:

| Size  | Time per frame | Of one core at 60 fps | Bit rate at 60 fps |
|-------|----------------|-----------------------|--------------------|
| 720p  | 0.13 ms        | 0.8 %                 | 0.48 Mbps          |
| 1080p | 0.30 ms        | 1.8 %                 | 0.83 Mbps          |
| 1440p | 0.54 ms        | 3.3 %                 | 1.31 Mbps          |

## Results, 600 s delay (2026-12-10)

1080p60 at 8 Mbps to 3 destinations, `maxDelaySeconds` 600: applied delay 600.1 s,
616 s (599 MB) buffered, CPU 7.0 % of one core, working set 415 MB when sampled
with a peak of 698 MB, no drops or reconnections.

## Baseline of the published v0.1.0-alpha.3 (2026-12-11)

`TestInterfaceCost` with `LDC_UI_PERF` set and `LDC_UI_BIN` pointing to the
published executable. Synthetic 640x360 stream at 1.5 Mbps, one local
destination, everyday programs open (21 % processor load afterwards), one run,
30 s per phase (60 s for the last two). CPU is a percentage of one logical
processor; memory is private bytes; "window" includes the WebView2 processes.

| Phase                      | Engine CPU, memory | Window CPU, memory   | Page work                    |
|----------------------------|--------------------|----------------------|------------------------------|
| Idle, no window            | 0.05 %, 51 MB      | none                 |                              |
| Idle, window open          | 0.05 %, 52 MB      | 1.2 %, 221 MB        | 4.3 ms/s, 2.2 layouts/s      |
| Broadcasting, dashboard    | 5.4 %, 63 MB       | 3.6 %, 256 MB        | 5.2 ms/s, 2.3 layouts/s      |
| Broadcasting, minimized    | 3.4 %, 72 MB       | 1.9 %, 206 MB        | 0.5 ms/s, 0 layouts/s        |
| Broadcasting, tray only    | 2.0 %, 82 MB       | none                 |                              |
| Delay changing, tray only  | 1.2 %, 98 MB       | none                 |                              |

"Page work" is the time the interface's own thread was busy: about 0.5 % of one
processor with the window visible, following the status poll every 500 ms. No
change was made: polling and rendering are not a demonstrated cost. The window's
memory is the WebView2 runtime; closing the window releases it. A single run does
not separate differences of a few percent of CPU.

## Alpha.6 candidate beside the published alpha.5

Measured on a hosted Windows runner (validation run 49583686099, commit
`7225e7473b71`), 1080p60 at 8 Mbps, three local destinations, a 30 s delay, three
rounds of 30 s, the same runner for both builds. CPU is counted in processor
**cycles** (`QueryProcessCycleTime`), because the sampled CPU time of Windows
gave 0.9 % and 9.9 % for the same alpha.5 binary on one computer.

| Case                      | Mcycles/s (3 rounds) | Working set | Buffer | Dropped, reconnects |
|---------------------------|----------------------|-------------|--------|---------------------|
| alpha.5                   | 51.2, 52.0, 52.3     | 120-122 MB  | 74 MB  | 0, 0                |
| alpha.6                   | 52.1, 51.2, 51.4     | 120-122 MB  | 74 MB  | 0, 0                |
| alpha.6 + vertical video  | 72.8, 72.3, 71.7     | 218-221 MB  | 75 MB  | 0, 0                |
| alpha.6 + chat (20 msg/s) | 69.2, 68.3, 69.5     | 121 MB      | 74 MB  | 0, 0                |
| alpha.6 + two control surfaces following the state | 58.5, 57.9, 57.5 | 122-123 MB | 74 MB | 0, 0 |

- With everything optional off, alpha.6 costs what alpha.5 does: the difference
  (about 1 Mcycle/s) is inside the spread between rounds.
- The vertical video is a second stream of its own: about 20 Mcycles/s and 100 MB
  more, and 75 MB of buffer for the second lane at this size. It is only paid
  when the vertical input is on.
- The chat load is 20 messages per second, each an authenticated HTTP request: far
  more than a real chat. It adds about 17 Mcycles/s, roughly 0.85 Mcycle per
  message. How much of that is the request and how much the chat was **not**
  separated, so no optimization was made; memory did not change.
- Two control surfaces (Stream Deck and Streamer.bot style state followers) add
  about 6 Mcycles/s.

The window and tray, same run, sampled CPU time (the less stable measure):

| Phase                   | alpha.5 engine, window    | alpha.6 engine, window    |
|-------------------------|---------------------------|---------------------------|
| Idle, no window         | 0.00 %, 51 MB             | 0.83 %, 51 MB             |
| Idle, window open       | 0.05 %, 51 MB; 0.73 %, 157 MB | 0.57 %, 51 MB; 0.57 %, 162 MB |
| Broadcasting, dashboard | 0.42 %, 61 MB; 0.73 %, 158 MB | 1.15 %, 61 MB; 0.52 %, 160 MB |
| Broadcasting, minimized | 0.52 %, 70 MB; 0.21 %, 160 MB | 1.77 %, 70 MB; 0.31 %, 160 MB |
| Broadcasting, tray only | 0.31 %, 79 MB             | 1.30 %, 80 MB             |
| Delay changing, tray only | 0.76 %, 95 MB           | 1.80 %, 97 MB             |

Memory matches within 5 MB. The CPU percentages move between 0 and 2 % in both
builds and, with the cycle counts above, do not show a regression; they cannot
show a difference of that size either. The page's own work is 2.3 layouts/s and
0.6-0.7 ms/s of script with the window visible, and none when it is minimized.

## Alpha.7 candidate beside the published alpha.6

Same method, validation run 49912028655 (commit `98eb5f9e2773`).

| Build   | Mcycles/s (3 rounds) | Working set  | Dropped, reconnects |
|---------|----------------------|--------------|---------------------|
| alpha.6 | 60.5, 57.2, 58.4     | 122 MB       | 0, 0                |
| alpha.7 | 64.1, 71.3, 60.5     | 121-123 MB   | 0, 0                |

An earlier run of the same code (49864347345) measured 72.8, 73.2, 66.6 for
alpha.6 and 69.8, 66.3, 68.8 for alpha.7. The builds change sides between runs, so
no difference is claimed. Absolute figures differ from the section above because
the runner does.

## Alpha.7 replacement candidate beside the published alpha.6

Executable `dc43dd55...` (commit `80be52aa`), run 50367164236: one hosted runner,
1080p60, 8 Mbit/s, three destinations, eight rounds, which build ran first
alternating.

| Build   | Mcycles/s (8 rounds)                               | Mean  | Working set | Dropped, reconnects |
|---------|----------------------------------------------------|-------|-------------|---------------------|
| alpha.6 | 106.4, 92, 102.5, 102.9, 100, 101.2, 103.5, 100.4  | 101.1 | 121-123 MB  | 0, 0                |
| alpha.7 | 103.6, 100.7, 102.9, 103, 102.6, 97.9, 103.1, 101.8 | 102.0 | 120-123 MB  | 0, 0                |

No difference is visible. Three rounds in validation run 50358555198 had favoured
alpha.6 in two (63.4/65.4, 67.3/75, 72.7/80.5); absolute figures depend on the
runner, so only builds of the same run are compared.

## Limits of these numbers

- The 30 s cases buffered only about 76 s. Memory grows with the buffered
  duration, up to `maxDelaySeconds`: expect roughly `bitrate / 8 * seconds` plus
  overhead. With the default 300 s that is about 300 MB at 8 Mbps.
- The working set is what Windows kept resident; budget for the peak.
- Destinations are on the same machine: no TLS, no real network latency.
- GPU is not used by the controller.
- The impact on game frame rate has not been measured.
- The longest run was about 12 minutes. Multi-hour stability is still open.
