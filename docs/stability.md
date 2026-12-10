# Long-duration tests

```powershell
go build -o bin\ldc.exe .\cmd\ldc
go run .\tests\soak -duration 1h -delays 30,60,120,300 -out soak-1h
```

The tool runs the real executable against three local servers (one healthy, one
that goes down, one behind a proxy that adds latency, stalls, throttles and
resets), disconnects the publisher, switches protection on and off, and finally
kills and restarts the application. It fails if the healthy destination
reconnects or loses packets, any destination sees a decoding timestamp that does
not increase, or protection reports less delay than requested. Results are
written as `summary.md`, `summary.json`, `samples.csv` and `events.log`.

Real packet loss is not emulated.

## Results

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

The 30 minute run was stopped from outside because the computer ran low on
memory. At that point: 151 samples, 17 goroutines throughout, 295 handles,
working set 155 MB with 135 s (99 MB) buffered, no packets lost by the healthy
destination. This is too short to say anything about leaks.
