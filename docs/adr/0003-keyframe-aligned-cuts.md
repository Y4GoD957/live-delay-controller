# ADR 0003: Cut when a keyframe reaches the requested age

Status: accepted

## Context

A decoder can only resume cleanly at an IDR frame, and keyframes are typically
two seconds apart.

## Options

1. Cut immediately to the nearest keyframe older than the request. Instant, but
   the applied delay overshoots by up to one keyframe interval, and returning to
   live would leave up to one interval of delay.
2. Cut immediately and send the excess faster than real time. Pushes timestamps
   ahead of the wall clock.
3. Wait until a keyframe's age equals the request, then cut.

## Decision

Option 3. A packet is released at `arrival + delay`; to apply delay `D`, cut to
the first keyframe whose `arrival + D` is not in the past, at that moment.

## Consequences

The applied delay is accurate and "return to live" really is near-live, at the
cost of a reaction time of up to one keyframe interval.

Amendment: the jump itself may be postponed by a few frames so that output
timestamps keep a full frame of spacing without running ahead of the wall clock.
In the local end-to-end test the delay measured at the destination was within
50 ms above the requested value.
