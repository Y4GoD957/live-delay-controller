# Beta.1: one consolidated action package

Everything below needs a person or an account owner. Use a test profile in OBS,
type stream keys only into the application window, never in chat, a report or a
screenshot. Nothing here starts until the maintainer says so. Procedures with
more detail: [practical-testing.md](practical-testing.md).

| Action | Mandatory | Why | Active time |
|---|---|---|---|
| 1. Six-hour local run | yes (row 12) | a hosted runner stops a job at 6 h | about 10 min, then unattended |
| 2. Twitch and YouTube, alone and together | yes (row 3) | local RTMP is not a platform test | about 3 h |
| 3. Novice user with the guide | yes (row 14) | automation of the wizard is not a person | about 1 h, by someone else |
| 4. Physical shortcuts with a game | yes (row 5) | simulated keys are not a keyboard | about 30 min |
| 5. Narrator and display scaling | yes (row 10) | the accessibility tree is not Narrator | about 30 min |
| 6. Windows 10 and a clean Windows 11 | yes (row 5) | only a Windows Server runner is available to me | about 1 h, two machines |
| 7. Stream Deck, Streamer.bot, NVENC, Quick Sync | no | stay "experimental / not tested" if skipped | variable |

## 1. Six-hour run

Authorize one local run of the Beta.1 executable under `docs/stability.md`
(step F, 600 s sample). Needs 4 GB free RAM, no game, no production OBS.
Evidence: the report the script writes (delay accuracy, decoded integrity,
reconnects, resource trend). I start it only after your go-ahead.

## 2. Twitch and YouTube

Per platform, then both together: at least one hour, a private or unlisted
broadcast with non-sensitive content; delay changes, protection on, and a 15 s
publisher loss; confirm the application caused no reconnection or end of
broadcast; watch the playback and note its age against the protection delay.
Authorize each platform and each broadcast separately.
Evidence: dates, versions, a note per step; no keys.

## 3. Novice user

Someone who has not seen the application downloads the installer, and with only
the public guide streams to one platform, turns protection on and stops, without
a terminal or editing a file. Evidence: where they hesitated, what they could not
find, the time it took.

## 4. Physical shortcuts

In *Atalhos*, record a combination, use the test mode, then press it with a game
windowed, borderless and full screen; check that an administrator game says so;
try a conflicting combination; try to weaken protection from a shortcut (it must
be refused). Evidence: pass or fail per combination and mode, and the game's
frame rate impression.

## 5. Narrator and scaling

With Narrator on, walk the wizard, *Visão geral*, *Delay* and *Proteção*. Set
display scaling to 100%, 150% and 200% and check nothing is cut off. Evidence:
anything unnamed, unreadable or unreachable.

## 6. Windows 10 and clean Windows 11

On each machine (a virtual machine you already own is fine), install, open from
the Start menu, finish the wizard, check one with WebView2 missing, uninstall.
Evidence: the Windows build number and what happened.

## Recommended order

1. **Real platforms (action 2)**, the largest unknown and the only one that can
   change the code. Twitch alone, YouTube alone, then both.
2. **Physical shortcuts, Narrator and scaling (actions 4 and 5)** in one sitting.
3. **Windows 10 and clean Windows 11 (action 6)** and the **novice user (action 3)**
   at the same time; they are independent.
4. **Six-hour run (action 1)** last, on the executable that is finally frozen: a
   fix found in steps 1 to 3 would make it start over. Unattended.

The candidate to test: `LiveDelayController.exe` SHA-256
`24b5c121c243a190f5943d1a6e049764d18fffd69c8e7d414e2fccfb3248a57b`
([record](releases/v0.1.0-beta.1-validation.md)). The installer for people to test
is produced only at Stage B, which needs your authorization.
