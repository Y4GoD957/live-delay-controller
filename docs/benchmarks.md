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

## Limits of these numbers

- Each case buffered only about 76 s. Memory grows with the buffered duration, up
  to `maxDelaySeconds`: expect roughly `bitrate / 8 * seconds` plus overhead.
- Destinations are on the same machine: no TLS, no real network latency.
- GPU is not used by the controller.
- The impact on game frame rate has not been measured.
- Runs were short. Long-duration stability is still open.
