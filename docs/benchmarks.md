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

## Limits of these numbers

- The 30 s cases buffered only about 76 s. Memory grows with the buffered
  duration, up to `maxDelaySeconds`: expect roughly `bitrate / 8 * seconds` plus
  overhead. With the default 300 s that is about 300 MB at 8 Mbps.
- The working set is what Windows kept resident; budget for the peak.
- Destinations are on the same machine: no TLS, no real network latency.
- GPU is not used by the controller.
- The impact on game frame rate has not been measured.
- The longest run was about 12 minutes. Multi-hour stability is still open.
