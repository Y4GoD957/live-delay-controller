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

Read on 2026-12-10. "Not stated" means the page that could be read does not say;
it does not mean there is no rule. Nothing here was tested against a platform.

| | YouTube | Twitch | Kick | Facebook |
|---|---|---|---|---|
| Server | from Live Control Room; RTMPS recommended (port 443) | `rtmp://<ingest>/app`, list from Twitch; the application suggests an RTMPS address | from Creator Dashboard > Channel > Stream URL and Key | from Live Producer; RTMPS |
| Authentication | stream key | stream key | stream key | stream key |
| Video | H.264 (the application sends nothing else) | H.264 | H.264 only | H.264 level 4.1 |
| Audio | AAC, 128 kbps stereo | AAC | stereo, at most 48 kHz | 128 kbps stereo |
| Resolution, frame rate | up to 4K60 | up to 1080p60 | at most 1080p60 | help page recommends 1080p**30** |
| Bit rate (CBR) | 1080p60: at least 6, recommended 17 Mbps; 720p60: 3 and 8 | 6000 kbps at 1080p60 | at most 8000 kbps | 3000 to 6000 kbps (1080p30) |
| Keyframes | 2 s, at most 4 | 2 s | not stated; use 2 s | 2 s |
| Test without an audience | set the broadcast to private or unlisted (not on the pages read) | add `?bandwidthtest=true` after the key: nobody can watch | none stated: assume public | preview in Live Producer before going live |
| Health | Live Control Room | [Twitch Inspector](https://inspector.twitch.tv) | not stated | Live Producer |
| Restrictions | verified channel, age 16 or more, no live restriction in 90 days | not read | not stated | 8 hours per broadcast |
| Sources | [encoder](https://support.google.com/youtube/answer/2853702), [live](https://support.google.com/youtube/answer/2474026) | [broadcast](https://dev.twitch.tv/docs/video-broadcast/), [guidelines](https://help.twitch.tv/s/article/broadcasting-guidelines) | [help](https://help.kick.com/en/articles/14994318-obs-or-streamlabs-not-connecting-to-kick) | [help](https://www.facebook.com/help/1534561009906955), [specifications](https://www.facebook.com/business/help/162540111070395) |

Twitch's guidelines page and Facebook's specification page did not render for the
reader used here; their bit rate and audio figures come from search results of
those pages. Facebook's two pages disagree about 1080p60: test it at 1080p30
first.

One OBS encoding goes to every destination, so use settings every one accepts:
at most 6000 kbps with Twitch, and 1080p30 if Facebook rejects 60 fps.

## Upload capacity

Each destination receives its own copy. For 6000 kbps video and 160 kbps audio,
by arithmetic and not measured on a real link:

| Destinations | Stream traffic | Upload to have (1.5 times) |
|---|---|---|
| 1 | 6.2 Mbps | 10 Mbps |
| 2 | 12.3 Mbps | 19 Mbps |
| 3 | 18.5 Mbps | 28 Mbps |
| 4 | 24.6 Mbps | 37 Mbps |

## Before the first test

- [ ] The version under test is the packaged one, not a development build.
- [ ] OBS: server `rtmp://127.0.0.1:1935/live`, keyframe interval 2 s, CBR, AAC
      48 kHz stereo.
- [ ] *Platforms > Test network* passes for each destination.
- [ ] A scene with a visible clock and nothing private.
- [ ] A second device to watch the result.

## Per platform

Run the whole table once for each platform, alone.

| # | Step | Expected |
|---|------|----------|
| 1 | *Test network* | server reachable |
| 2 | Start streaming in OBS | platform shows the stream; one connection |
| 3 | Watch 5 minutes at 0 s | stable, audio in sync |
| 4 | 15 s, then 30 s, 60 s and 120 s | the picture repeats and continues; **no** stream restart |
| 5 | Lower to 30 s, then return to live | the picture skips and continues; same session |
| 6 | Activate protection (120 s) | transition screen, then delayed gameplay |
| 7 | Return to live | gameplay again; same session |
| 8 | Stop in OBS, set 30 s, start again | transition screen first, then delayed gameplay |
| 9 | Disable the destination, wait 20 s, enable it | the platform resumes; others are not affected |
| 10 | Stop in OBS | buffered content is sent, then the broadcast ends |
| 11 | Review the recording on the platform | no freezes or corruption at the changes |

At every step note: the clock in the player against the clock in the scene, audio
and picture sync (beep and flash), warnings in the health page, and whether the
*Platforms* page shows a reconnection. A connection alone validates nothing: watch
the playback.

The delay the application enforces is only part of what a viewer sees:
network, platform processing and player buffering add to it.

## Together

After each platform passed alone: two destinations, then three, then four. Repeat
steps 2 to 7, disable one destination in the middle and check the others, and
note the upload rate and the figures of the *Performance* page.

Leave the stream running for at least one hour in one of the sessions.

## Reporting

For each platform record the date, application version, OBS version, encoder,
resolution and bit rate, and the result in [compatibility](compatibility.md):
`PLATFORM VALIDATED`, `FAILED` or `BLOCKED`. Attach log lines if something
failed; they do not contain keys, but read them before posting.
