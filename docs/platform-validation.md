# Platform validation checklist

To be run by the maintainer: it needs their accounts and puts a broadcast on
real services. One platform at a time first, then together.

**Rules**

- Type stream keys only into *Platforms > Add platform*. Never paste them into a
  chat, an issue or a screenshot.
- Use a private, unlisted or test mode where the platform has one, and a scene
  with nothing sensitive in it.
- Take the server address from the platform's own dashboard. The addresses
  offered by the application are suggestions.

## Per platform

| # | Step | Expected |
|---|------|----------|
| 1 | *Test network* | server reachable |
| 2 | Start streaming in OBS | platform shows the stream; one connection |
| 3 | Watch 5 minutes at 0 s | stable, audio in sync |
| 4 | 30 s delay | picture repeats, then continues; **no** stream restart |
| 5 | 60 s, then 15 s, then return to live | same session throughout |
| 6 | Activate protection (120 s) | transition screen appears, then delayed gameplay |
| 7 | Compare a clock in the scene with the player | local delay plus the platform's usual latency |
| 8 | Stop in OBS | buffered content is sent, then the broadcast ends |
| 9 | Review the recording on the platform | no freezes or corruption at the changes |

Also note: whether the platform accepted the transition screen as normal video,
and whether it showed any health warning (bit rate, keyframe interval).

Leave the stream running for at least one hour in one of the sessions.

## Reporting

For each platform record the date, application version, OBS version, encoder,
resolution and bit rate, and the result in [compatibility](compatibility.md):
`PLATFORM VALIDATED`, `FAILED` or `BLOCKED`. Attach log lines if something
failed; they do not contain keys, but read them before posting.
