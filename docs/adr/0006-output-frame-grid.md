# 0006. Every cut lands on one frame grid of the output

## Status

Accepted, 2026-12-12. Addresses #48; long soaks of the fixed build are pending.

## Context

A delay change jumps to another keyframe and rebases timestamps. The new start
was chosen from the last source frame step plus a 1 ms margin. With RTMP's
integer milliseconds a cut could land 1 ms off the cadence the stream began
with, most often when leaving the transition screen over the gap of a publisher
reconnection replayed under delay. The errors added up. At half a frame, a
decoder that assigns constant frame rate slots (FFmpeg's default for `-f null`)
placed one picture in three in an occupied slot and warned of non monotonic DTS,
although packet DTS stayed strictly increasing.

## Decision

The first picture sent anchors a grid of exact frame periods (the standard rate
matching the SPS and the measured cadence over at least 300 frames). Every later
cut is placed on that grid, never earlier than what was already sent allows. If
the period is unknown, the previous rule applies.

## Consequences

Cuts stay in phase however many there are. A change may start up to one frame
later than before. A publisher that changes frame rate mid session gets a grid
only when the new rate is measured. Reproduced and verified with a live FFmpeg
decoder (242 warnings before, 0 after, `tests/e2e/reconnect_grid_test.go`).
## The drift against real time in the same soaks

Explained on 2026-12-11 and separate from the grid. Two causes added up, about
250 ms per publisher reconnection, against a 2000 ms limit:

1. **Harness.** FFmpeg `-re` sends an initial burst, so each connection began
   with media 200 to 450 ms ahead. The soak and the long reproducer now publish
   with `-readrate 1 -readrate_initial_burst 0.001`.
2. **Application.** The transition screen was spliced in without waiting for a
   whole frame of real time, leaving the output about 35 ms further ahead per
   reconnection. The screen now starts no earlier than the clock allows
   (`TestReconnectionsDoNotRunTheOutputAheadOfTheClock`).

After both, the real-media reproducer ends 8.5 ms from real time. Long soaks on
the fixed build are still needed before #48 is closed.
