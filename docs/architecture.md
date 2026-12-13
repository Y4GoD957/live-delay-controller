# Architecture

## Pipeline

```
OBS Studio
   | RTMP (127.0.0.1)
   v
Ingest ........... accepts one publisher, turns RTMP messages into packets
   v
Circular buffer .. compressed packets, bounded by duration and bytes
   v
Playout .......... delay state machine, picks packets, rewrites timestamps
   v
Fan-out .......... one bounded queue per destination
   v
Outputs .......... one persistent RTMP/RTMPS publisher each
```

There is a single playout timeline. Every destination receives the same packets,
so encoded media is shared and never duplicated in memory.

## Packets

A packet is a video access unit or an audio frame with its ingest DTS, PTS-DTS
offset, keyframe flag, arrival time and a reference to the codec configuration
in force when it arrived. Because the configuration travels with the packet, a
publisher that reconnects with different settings does not corrupt content that
is still buffered.

## Delay model

A packet is released when `now >= arrival + delay`. A delay of zero is
pass-through.

Changing the delay to `D` uses one rule for every direction (enable, disable,
increase, decrease): pick the first keyframe whose release time `arrival + D`
is not in the past, and cut to it when that time is reached.

- The cut lands on a keyframe and the applied delay matches the requested one.
  It may exceed it by a few frames (see Output timestamps), never fall short.
- The wait is at most one keyframe interval when the buffer already holds `D`
  seconds. Until the cut, output continues unchanged.
- When the buffer holds less than `D`, the wait is the time needed to
  accumulate it. The output is **not yet delayed** during that wait, and the
  interface must say so.

Increasing the delay replays content viewers already saw. Decreasing it skips
content permanently. Both are inherent to changing delay at normal speed.

## Output timestamps

Playout maps ingest time to output time with one offset shared by audio and
video, which preserves lip sync. At a cut the offset is recomputed so that

- decoding timestamps keep increasing,
- the new keyframe comes a full frame after what was already sent, in decoding
  and in presentation order,
- the output timeline stays in step with the wall clock.

When the second rule would push timestamps ahead of the wall clock, the cut
waits (typically a few frames) and that wait is added to the delay of the new
segment. Without it, every change would add a little drift. If timestamps are
already ahead, because the source sent faster than real time, at most 50 ms more
is waited per change, so the lead is recovered gradually instead of becoming
latency.

## Late media

Packets are due at their arrival plus the delay. After a stall, media can arrive
much faster than it was made, and sent on that schedule it would run the output
timestamps ahead of the clock, for good if a cut happens meanwhile.

- A video packet is also held until the clock is within 100 ms of its timestamp.
  Nothing is rewritten, dropped or sped up, and nothing leaves younger than the
  delay; audio follows in order.
- What is held adds to the delay. Once video has been more than 200 ms late for
  2 s without growing, the engine schedules a cut to the requested delay, as if
  it had just been lowered. It skips as much gameplay as was surplus: there is no
  other way back without playing faster.
- A publisher that catches up slowly is left to finish before the cut.
- That cut is not a change the user asked for, so the state and the protection
  status stay as they are.

## States

| State        | Meaning                                              |
|--------------|------------------------------------------------------|
| `idle`       | No media to send                                     |
| `live`       | Applied delay is zero                                |
| `delayed`    | Applied delay equals the requested non-zero delay    |
| `buffering`  | Waiting for enough content to reach the request      |
| `transition` | Waiting for the next keyframe boundary               |

## Stream sniping protection

Strict mode adds one invariant: no gameplay younger than the requested delay is
released. When the buffer cannot satisfy it, the engine gives up its position and
releases the transition screen until a keyframe old enough exists. Outputs are
flushed when protection is armed, so queued live packets are not sent late. If
the screen cannot be generated, nothing is sent.

The screen is not encoded by a codec library: `internal/slate` writes lossless
H.264 intra frames and silent AAC frames matching the incoming stream's size and
format, so no transcoder runs and sessions stay open. The cost is a higher bit
rate than a lossy encoder would need for the same still image.

Every jump lands a whole number of frames after the last frame sent, moving
forward by less than one frame if needed, so that decoders and transcoders
working at a constant frame rate keep every frame.

Because there is no lossy encoder, a background image is accepted only if its
keyframes fit in 6 Mbps at 1080p. Macroblocks within a few levels of their
intra prediction are snapped to it, which keeps JPEG noise cheap. A custom sound
is not decoded: its AAC frames are sent as they are.

## Processes

The engine and its tray icon are one process; the window is another, started on
demand, that talks to the engine only through the local API
([ADR 0004](adr/0004-ui-as-api-client.md)).

## Failure isolation

Each output has its own goroutine, bounded queue and retry policy. When a queue
overflows, that output drops packets and resumes at the next keyframe. Ingest and
playout never block on a network write.

## Limits

- Transition granularity depends on the keyframe interval. Configure OBS with a
  2 second keyframe interval.
- Buffer memory is roughly `bitrate / 8 * seconds` (8 Mbps for 600 s is about
  600 MB), plus runtime overhead.
- Only destinations served by this application are delayed. Anything OBS or an
  OBS plugin sends directly to a platform bypasses the delay.
