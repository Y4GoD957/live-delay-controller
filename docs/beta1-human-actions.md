# Beta.1: one consolidated action package

Candidate to test, and nothing else: `0.1.0-beta.1`, commit
`372d0ee646b6a7ea457b800d66adda9a75fb0848`, `LiveDelayController.exe` SHA-256
`24b5c121c243a190f5943d1a6e049764d18fffd69c8e7d414e2fccfb3248a57b`
([record](releases/v0.1.0-beta.1-validation.md)).

Everything below needs a person, an account owner or a machine the project does
not have. Use a test profile in OBS. Type stream keys only into the application
window: never in chat, a report or a screenshot. Procedures with more detail:
[practical-testing.md](practical-testing.md).

## How a tester gets the candidate (no release, no tag, no public download)

The maintainer hands over a folder containing the installer
(`LiveDelayController-0.1.0-beta.1-setup.exe`), the portable ZIP, the Stream Deck
plugin and `SHA256SUMS.txt`, plus the executable checksum above, by a private
channel of their choice. The tester never builds from source and never needs a
GitHub account.

1. Compare `Get-FileHash <file>` of each file with `SHA256SUMS.txt`.
2. Install (per user, no administrator rights) or extract the portable ZIP.
3. Before anything else, run `LiveDelayController.exe -version` (it prints
   `0.1.0-beta.1`) and compare `Get-FileHash LiveDelayController.exe` with the
   executable SHA-256 above. If either differs, stop and report it.
4. **Rollback:** exit from the tray, uninstall from *Apps* (answer *no* to
   deleting settings to keep them), or delete the portable folder. Settings are in
   `%APPDATA%\LiveDelayController`; a backup of the settings of the previous
   version is kept on update.

Installer, ZIP and plugin bytes differ from build to build; the executable does
not. The official files will be produced at Stage B and their executable checked
against the hash above, so a result on this executable carries over.

## Sessions

| Who | Action | Time | Criterion | Parallel |
|---|---|---|---|---|
| Account owner | A. Twitch, YouTube, both together | about 3 h | 2, 3 | yes, with B and C |
| Maintainer or tester | B. shortcuts with a game, Narrator, scaling | about 1 h | 5, 10 | yes |
| Someone else | C. novice user, guide only | about 1 h | 14 | yes |
| Owner of a Windows 10 and of a clean Windows 11 | D. [Windows checklist](#d-windows-10-and-clean-windows-11) | about 30 min each | 5 | yes |
| Maintainer | E. one local run of 6 h | 10 min, then unattended | 12 | **last** |

Optional and not a blocker if skipped (they are named *not tested*): Stream Deck
device, Streamer.bot, Aitum, NVENC, Quick Sync.

Run order: A first (only it can change the code), then B, C and D in parallel,
and E last on the executable that is finally frozen.

### A. Real platforms (account owner, their own computer)

Needs a separate authorization from the account owner for each platform and each
broadcast. Private or unlisted broadcasts, non-sensitive content.

1. Install the candidate; open it; finish the assistant; point OBS to
   `rtmp://127.0.0.1:1935/live`, key `obs`, keyframe 2 s, OBS *Stream Delay* off.
2. Local first, with a local destination: set protection on, change delay
   (0 to 20 to 60 s and back), check the status says *protected*. Nothing to a
   platform until this works.
3. Twitch alone, at least 1 hour: type the key in *Plataformas*; delay changes;
   protection on; a 15 s publisher loss (stop OBS output, restart); watch the
   public playback and note its age against the protection delay.
4. YouTube alone, same. 5. Both together, same, 1 hour.

Evidence per run: date, version in *Sobre*, delay values and times, whether the
platform showed a reconnection or ended the broadcast, the age of the playback
against the delay (platform latency is separate from the application's delay:
note the platform's own latency mode), nothing with keys.
Pass: no reconnection or end of broadcast caused by the application, and the
playback never younger than the protection delay.

### B. Shortcuts, Narrator, scaling (one sitting, the computer owner)

1. *Atalhos*: record a combination, use the test mode, press it physically with a
   game windowed, borderless and full screen (an administrator game says it is
   blocked), try a conflicting combination, try to weaken protection by shortcut
   (must be refused). Note frame rate impressions.
2. Compact mode and always on top: on and off with a game behind.
3. Narrator (Win+Ctrl+Enter): the assistant, *Visão geral*, *Delay*, *Proteção*:
   every control read with a name; Tab order sensible; focus visible.
4. Scaling 100, 125, 150, 200 %: nothing cut off or overlapping in the main
   pages and the assistant. Restore the setting afterwards.
Evidence: pass or fail per item; anything unnamed or unreachable.

### C. Novice user

Someone who has not seen the application, given only the guide (`Guia-de-uso`,
opened from the installer or the Start menu folder) and the candidate folder. Do
not help. Local synthetic destination and a fake key. Record: installed? understood
the assistant? configured OBS and a destination? understood delay and protection?
started and stopped a test transmission? understood an error? updated? uninstalled?
every hesitation, and every time help was needed.

### D. Windows 10 and clean Windows 11

On each machine (a virtual machine you already own is fine; the project buys none):
install; open from the Start menu; finish the assistant; open *Visão geral*; set
a setting, exit from the tray and reopen (it persists); tray menu; *Sobre > check
for updates* (it must say it is up to date or offer only what the chosen channel
allows); uninstall deleting settings. On one machine test with WebView2 missing
(the application explains and offers choices). Record Windows edition, version and
build (`winver`), the WebView2 version (`edge://version` or the installer folder
name under `C:\Program Files (x86)\Microsoft\EdgeWebView\Application`), the
candidate hash, and what happened. A Windows Server runner does not count.

### E. The six-hour run: authorization needed

Plan: on the maintainer's computer, with no game, no personal OBS and no
production broadcast, 4 GB free RAM and CPU below 40 % at the start:

    go run ./tests/soak -bin <path of the verified LiveDelayController.exe> -out soak-F -duration 6h -delays 60,300,600 -step 60s

The executable is the candidate's, its SHA-256 checked first. The tool measures
six uninterrupted hours; setup and teardown are outside the 6 h and are reported.
It stops itself below 700 MB of available RAM or 2000 MB of commit headroom
(unchanged thresholds). Needs 1.9 GB free RAM and 3.2 GB commit headroom. It
ends at about 6 h 10 min. Nothing else is started and no watcher is created.
It is passed only on the criteria of [stability.md](stability.md), unchanged.

**Authorization wanted, in these words:** "I authorize one uninterrupted local
6 hour soak of the Beta.1 executable `24b5c121…a57b` on my computer." It is run
after A to D, so a fix found there does not make it start again.
