# Beta.1 readiness matrix

State on 2026-12-24 (candidate results added the same day), from the repository as it is (`main` = `develop` at
`bfe41da`, public release `v0.1.0-alpha.7`, commit `06862ce`, executable
`14c6973a…a2cc`). Criteria are those of [beta-criteria.md](beta-criteria.md),
unchanged. Target: `0.1.0-beta.1`.

No source change has been made since alpha.7. The version is taken from the tag at
build time, so a Beta.1 candidate with no fixes differs from alpha.7 only in
version metadata and packaging. Because the executable would differ, the exact-binary
claims below are for alpha.7 and are **historical** for Beta.1 until the Beta.1
executable is frozen and the cheap exact-candidate checks (package, native window,
updater, security scans, protection regression) are rerun on it.

Classes: PASSED, AUTOMATABLE (I can do it), HUMAN (needs a person), EXTERNAL
(needs an account owner's authorization), OPTIONAL.

| # | Criterion | Class | Evidence (tested build) | Remaining | Needs the maintainer | Parallel |
|---|---|---|---|---|---|---|
| 1 | Media correctness, soaks 5 min to 5 h 30 | PASSED (alpha.7) | six soaks on `14c6973a`, 30 min on second run, #95 | rerun only the 5 min soak and e2e on the Beta.1 executable | no | yes |
| 2 | Strict protection | PASSED locally; platform part EXTERNAL | decoded-video tests, real OBS, `TestPackagedProtectionCannotBeWeakened` on alpha.7 | protection pass on Twitch and YouTube (row 3) | account owner | with 3 |
| 3 | Real platforms, Twitch and YouTube, alone and together, 1 h each | EXTERNAL | none for alpha.7 | procedure in [beta1-human-actions.md](beta1-human-actions.md) | yes, mandatory | no |
| 4 | Real OBS, x264 and a hardware encoder, landscape and portrait | PASSED (alpha.7) | 7 scenarios, x264 and AMD AMF, 1920x1080 and 1080x1920 | none if the media path is unchanged | no | yes |
| 5 | Native Windows: clean Windows 11, Windows 10, missing WebView2, 100 exits, physical shortcuts with a game | partly AUTOMATABLE, partly HUMAN | window check on a Windows Server 2025 runner (alpha.7); exits passed on a runner | Windows 10 and a clean Windows 11 are not available to me; physical shortcuts need a person | yes | yes |
| 6 | Third-party integrations | OPTIONAL | none validated | stay "experimental" in the notes | no | yes |
| 7 | Security: scans, no secrets, localhost only | AUTOMATABLE | scans clean on alpha.7 | rerun `govulncheck` (source and executable) and the package secret scan on the Beta.1 build | no | yes |
| 8 | Configuration migration | PASSED | alpha.1 to alpha.7 keep settings and keys | add alpha.7 to the Beta.1 upgrade run | no | yes |
| 9 | Installer and updater | AUTOMATABLE | install, both uninstalls, graphical update alpha.6 to alpha.7 on the public release | repeat on the draft Beta.1 (draft) and then publicly; stable channel and beta channel offers are unit-tested | Stage B and C authorizations | after candidate |
| 10 | Accessibility: names, keyboard, contrast, 100% to 200%, Narrator | partly AUTOMATABLE, Narrator HUMAN | accessibility-tree audit at 100% to 200% in an emulated browser | native display scaling and Narrator need a person | yes (Narrator) | yes |
| 11 | Resources | PASSED | benchmarks.md | refresh next to alpha.7 on the Beta.1 build | no | yes |
| 12 | One uninterrupted 6 h run | HUMAN/EXTERNAL | none; the hosted runner stops a job at 6 h, so setup and teardown leave no room | one local run of about 6 h 10 min | **yes: authorization** | no |
| 13 | Documentation | AUTOMATABLE | guide updated | re-read against the interface for Beta.1 | no | yes |
| 14 | Ordinary user with only the guide | HUMAN | none | procedure in the action package | yes, mandatory | no |
| 15 | Open problems | see below | #83 closed; #24 and #95 open | maintainer judges #24 | yes (#24) | n/a |

## Defects

- 17 external alpha.6 findings, A-1 to A-10, BUG-16, #83 and the vertical
  transition screen: corrected and verified on alpha.7 (see
  [alpha7-traceability.md](alpha7-traceability.md)); none reopened.
- **#24**: not reproduced in the exit campaigns; the maintainer judges it.
- **#95**: one unexplained forced-restart failure, accepted as non-blocking for
  alpha.7, not reproduced since. Kept open. It is not a confirmed defect, so no
  fix is attempted.
- No new finding since alpha.7.

## What blocks `BETA.1 READY FOR DRAFT AUTHORIZATION`

Mandatory and not satisfiable by me: rows 3 (and the platform half of 2), 12, 14,
and the Windows 10 / clean Windows 11 / physical shortcut / Narrator parts of 5
and 10. Everything else is either passed or automatable once the executable is
frozen. The current status is therefore **BETA.1 PENDING HUMAN VALIDATION**.

## Update 2026-12-25

Frozen candidate verified again (source diff against alpha.7: documentation files only; `main` = `develop`). Exact-binary inspection done and clean; installed window check passed on the candidate. Decisions: #24 non-blocking, #95 non-blocking, #104 provisionally non-blocking. Mandatory still open: rows 3 (and the platform part of 2), 5 (Windows 10, clean Windows 11, physical shortcuts), 10 (Narrator, real scaling), 12, 14. Package in [beta1-human-actions.md](beta1-human-actions.md). Status: **BETA.1 PENDING HUMAN VALIDATION**.

## Candidate frozen

`372d0ee…` / executable `24b5c121…a57b`; checks run on it are in
[v0.1.0-beta.1-validation.md](releases/v0.1.0-beta.1-validation.md): rows 7 and 8
and the automatable part of rows 1, 5 and 9 passed on it, with one unexplained
intermittent failure of the installed-application test
([#104](https://github.com/Y4GoD957/live-delay-controller/issues/104)) that
passed 4 of 4 on the repeat. No criterion is marked passed that was not.
