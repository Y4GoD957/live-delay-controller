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

## What each platform asks for

Taken on 2026-12-10 from search results of the official help pages, not from a
full reading of them and not from any test. Platforms change these: open the link
before testing.

| Platform | Video | Keyframes | Audio | Notes | Source |
|----------|-------|-----------|-------|-------|--------|
| YouTube  | H.264, CBR; bit rate per resolution, see source | 2 s, at most 4 | AAC, 128 kbps stereo | RTMPS recommended | [encoder settings](https://support.google.com/youtube/answer/2853702) |
| Twitch   | H.264, CBR; 6000 kbps at 1080p60, 4500 at 1080p30 | 2 s | AAC | keep well below the upload speed | [guidelines](https://help.twitch.tv/s/article/broadcasting-guidelines) |
| Kick     | H.264, CBR, at most 8000 kbps, 1080p60 | not stated; use 2 s | stereo, at most 48 kHz | server address from the creator dashboard | [connection help](https://help.kick.com/en/articles/14994318-obs-or-streamlabs-not-connecting-to-kick) |
| Facebook | H.264; 4500 to 9000 kbps at 1080p60 | 2 s, at most 4 | AAC-LC, 128 kbps | RTMPS required | [specifications](https://www.facebook.com/business/help/162540111070395) |

The same OBS encoding goes to every destination, so use the **lowest** bit rate
limit among them: with Twitch included, 6000 kbps.

## Before the first test

- [ ] The version under test is the packaged one, not a development build.
- [ ] OBS: server `rtmp://127.0.0.1:1935/live`, keyframe interval 2 s, CBR, AAC
      48 kHz stereo.
- [ ] *Platforms > Test network* passes for each destination.
- [ ] A scene with a visible clock and nothing private.
- [ ] A second device to watch the result.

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
