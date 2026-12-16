# Criteria for the first Beta

Approved by the maintainer on 2026-12-16, who still decides when a Beta is
released. It is judged on **one frozen executable**: a result on another build
does not count, except where noted. Procedures are in
[practical-testing.md](practical-testing.md).

A Beta says: an ordinary streamer can install it and use it on the platforms
named in its notes, and what was not tried is named too.

Two rules apply to every row:

- Every confirmed critical defect of security, privacy, protection or media
  correctness is fixed before the Beta is published.
- Whatever is advertised as compatible (Stream Deck, Streamer.bot, Aitum
  Multistream, Kick, Facebook, NVENC, Quick Sync) says whether it was validated
  with the real product, or only implemented or simulated. An optional item that
  was not validated does not block the Beta if that limitation is written down.

## Mandatory

| # | Area | Criterion | State at 0.1.0-alpha.6 |
|---|---|---|---|
| 1 | Media correctness | Unit, race and end-to-end tests pass; soaks of 5 min to 5 h 30 min pass under [stability.md](stability.md) with no limit changed | met for alpha.6 |
| 2 | Strict protection | No test sends a frame younger than requested; a shortcut, tray entry or integration without permission cannot weaken it; on each named platform, the watched playback never shows anything younger than the protection delay | automated part met; **platforms not tested** |
| 3 | Real platforms | Stage D passes on **Twitch and YouTube**, alone and together: at least one hour each, with delay changes, protection and a 15 s publisher loss, and no reconnection or end of broadcast caused by the application. Kick and Facebook are named as verified only if they pass the same | **not met** |
| 4 | Real OBS | Current OBS with x264 and at least one hardware encoder, landscape and portrait | met for alpha.6 (AMD AMF) |
| 5 | Native Windows | Stage C on a clean Windows 11 and on Windows 10, including a missing WebView2; 100 exit attempts pass; a person used the keyboard shortcuts with a game in front | exits met; **rest not met** |
| 6 | Third party integrations | An integration is called supported only after its Stage B test with the real product; otherwise the interface and the notes call it experimental | none validated; all would be experimental |
| 7 | Security | `govulncheck` of source and executable clean; no secret in logs, reports, packages, screenshots or release text; secrets only in the Windows Credential Manager; services on localhost only | **not met**: A-1 |
| 8 | Configuration migration | An update from every published release keeps settings and keys and leaves a backup | met for alpha.6 |
| 9 | Installer and updater | Install, uninstall keeping and removing settings, graphical update from the previous public release; the stable channel is offered no pre-release; files verified by `verify-release.ps1` | **not met**: the uninstall that removes settings leaves integration credentials valid ([A-1](stage-a-results.md)) |
| 10 | Accessibility | Every control named and reachable by keyboard, legible contrast, nothing cut off from 100% to 200% scale, and a pass with Narrator | **open**: A-6, A-7; **scale and Narrator not tested** |
| 11 | Resources | Measured beside the previous release on the same machine: no unexplained growth; optional features cost nothing measurable while off; [benchmarks.md](benchmarks.md) updated | met for alpha.6 |
| 12 | Extended stability | One uninterrupted run of 6 hours under stability.md, on top of criterion 1 | **not met** |
| 13 | Documentation | Guide, install, OBS setup, troubleshooting and release notes match the interface; limitations stated | to be checked again on the candidate |
| 14 | Ordinary users | A person who has not seen the application installs it and, with only the guide, streams to one platform, turns protection on and stops, without a terminal or a file to edit | **not done** |
| 15 | Open problems | No open defect that can end a broadcast, lose settings or weaken protection. [#24](https://github.com/Y4GoD957/live-delay-controller/issues/24) is judged by the maintainer: not reproduced in the exit tests | **open**: A-4 loses presets; #24 not blocking |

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
