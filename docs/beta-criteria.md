# Criteria for the first Beta

Approved by the maintainer on 2026-12-16, who still decides when a Beta is
released. It is judged on **one frozen executable**: a result on another build
does not count, except where noted. Procedures are in
[practical-testing.md](practical-testing.md).

A Beta says: an ordinary streamer can install it and use it on the platforms
named in its notes, and what was not tried is named too.

**Unconditional blocker:** strict protection must hold for every caller. The
defect found in alpha.6 (ordinary commands shortened the protected delay while
the status stayed *protected*) blocks Beta and alpha.7 until a frozen corrected
executable passes the decoded-video test (`TestPackagedProtectionCannotBeWeakened`)
and protection has then passed on a real platform.

Also still open for Beta: real YouTube, YouTube with Twitch at the same time,
a protection pass on Twitch after the fix, shortcuts with a game in front,
Windows 10, a clean Windows 11, display scaling, Narrator, a usability pass by a
person and one run of 6 hours.

Two rules apply to every row:

- Every confirmed critical defect of security, privacy, protection or media
  correctness is fixed before the Beta is published.
- Whatever is advertised as compatible (Stream Deck, Streamer.bot, Aitum
  Multistream, Kick, Facebook, NVENC, Quick Sync) says whether it was validated
  with the real product, or only implemented or simulated. An optional item that
  was not validated does not block the Beta if that limitation is written down.

## Mandatory

| # | Area | Criterion | State of the 0.1.0-alpha.7 candidate |
|---|---|---|---|
| 1 | Media correctness | Unit, race and end-to-end tests pass; soaks of 5 min to 5 h 30 min pass under [stability.md](stability.md) with no limit changed | replacement candidate `14c6973a`: six soaks passed (30 min on its second run, [#95](https://github.com/Y4GoD957/live-delay-controller/issues/95)) |
| 2 | Strict protection | No test sends a frame younger than requested; a shortcut, tray entry or integration without permission cannot weaken it; on each named platform, the watched playback never shows anything younger than the protection delay | automated part passed; **platforms not tested** |
| 3 | Real platforms | Stage D passes on **Twitch and YouTube**, alone and together: at least one hour each, with delay changes, protection and a 15 s publisher loss, and no reconnection or end of broadcast caused by the application. Kick and Facebook are named as verified only if they pass the same | **not met** |
| 4 | Real OBS | Current OBS with x264 and at least one hardware encoder, landscape and portrait | x264 and AMD AMF passed on an earlier build; **real OBS on the current candidate not run** |
| 5 | Native Windows | Stage C on a clean Windows 11 and on Windows 10, including a missing WebView2; 100 exit attempts pass; a person used the keyboard shortcuts with a game in front | exits passed on a runner; **rest not met** |
| 6 | Third party integrations | An integration is called supported only after its Stage B test with the real product; otherwise the interface and the notes call it experimental | none validated; all would be experimental |
| 7 | Security | `govulncheck` of source and executable clean; no secret in logs, reports, packages, screenshots or release text; secrets only in the Windows Credential Manager; services on localhost only | scans clean, A-1 fixed and passed on a runner |
| 8 | Configuration migration | An update from every published release keeps settings and keys and leaves a backup | met: alpha.1 to alpha.6 on a runner |
| 9 | Installer and updater | Install, uninstall keeping and removing settings, graphical update from the previous public release; the stable channel is offered no pre-release; files verified by `verify-release.ps1` | install and both uninstalls passed; **graphical update from alpha.6 and `verify-release.ps1` need publication** |
| 10 | Accessibility | Every control named and reachable by keyboard, legible contrast, nothing cut off from 100% to 200% scale, and a pass with Narrator | A-6, A-7 fixed; **scale and Narrator not tested** |
| 11 | Resources | Measured beside the previous release on the same machine: no unexplained growth; optional features cost nothing measurable while off; [benchmarks.md](benchmarks.md) updated | met on a runner |
| 12 | Extended stability | One uninterrupted run of 6 hours under stability.md, on top of criterion 1 | **not met** |
| 13 | Documentation | Guide, install, OBS setup, troubleshooting and release notes match the interface; limitations stated | guide updated with the corrections; not re-read by a new user |
| 14 | Ordinary users | A person who has not seen the application installs it and, with only the guide, streams to one platform, turns protection on and stops, without a terminal or a file to edit | **not done** |
| 15 | Open problems | No open defect that can end a broadcast, lose settings or weaken protection; **[#83](https://github.com/Y4GoD957/live-delay-controller/issues/83) (stale saves) must be completely resolved**. [#24](https://github.com/Y4GoD957/live-delay-controller/issues/24) is judged by the maintainer: not reproduced in the exit tests | **not met: #83 verified natively on `ef3ef840`, not yet closed**; 17 external findings on alpha.6 addressed; BUG-16 not closed until real OBS and platform passes |

## Not required for Beta

Claimed only if tested, and named as not tested otherwise:

- NVIDIA NVENC and Intel Quick Sync.
- A Stream Deck device, the Stream Deck + dial, ready-made profiles.
- Aitum Multistream.
- Runs of 12 and 24 hours.
- Direct platform chat (not implemented).
- Code signing: it needs a paid certificate, which the project does not buy; the
  Windows warning is documented.

## Simulations

A simulated server or SDK shows that the application behaves as written. It never
counts for criterion 6, nor as a platform or hardware test.
