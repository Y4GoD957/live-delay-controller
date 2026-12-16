# Stage A results: 0.1.0-alpha.6

Practical validation of the published release, started 2026-12-16. Findings are
collected here and corrected together. Procedures are in
[practical-testing.md](practical-testing.md), criteria in
[beta-criteria.md](beta-criteria.md).

Tested executable: SHA-256
`569a7508af244cabb6759c0111cb84f14f0ac4de15f10194348f7acd51143ad5`. Streams used
local destinations and synthetic keys only.

## Sources

| Source | Machine | State |
|---|---|---|
| Maintainer's computer | Windows 11 Pro, 2560x1440 | automated part done; keyboard and game tests pending |
| Independent tester | another computer | report not received; nothing assumed |

## Done on the maintainer's computer

- Installer checksum matches the release; installed through the graphical wizard;
  installed executable has the approved hash; services listen on 127.0.0.1 only;
  no run-at-startup entry. The installer was downloaded by command line, so the
  Windows SmartScreen warning was **not** exercised.
- 24 interface tests in a browser against the published executable: passed
  (navigation, language and theme persistence, custom themes, presets, profiles,
  keyboard reach, contrast, names, protection controls, wizard). Native window,
  tray and global shortcut tests were not repeated here.
- Published executable, three local destinations, one vertical (720x1280) and two
  horizontal: delay 0, 40 (protected), 0, 30, 60, 15 and 0 s measured within
  0.08 s of requested; one session per destination; nothing younger than the
  protection delay; no repair; audio and video offset equal; recordings decode.
- Duplicate destination and routes back to either input: refused.
- Real OBS (portable test copy, x264 1080p60 6000 kbps) through the published
  executable: delay up to 120 s within 0.13 s, one session, no repair.
- Uninstall that removes the data, on a GitHub-hosted runner: see A-1.

## Findings

### A-1: removing the data leaves integration credentials valid

- **Severity:** high (security and privacy). Present in alpha.6 and on `develop`.
- **Affected:** uninstaller option that deletes settings, logs and stored keys
  (`-remove-data`).
- **Reproduce:** install; authorize an integration in *Integrações*; exit; uninstall
  and answer yes to deleting the data; install again; use the old token.
- **Expected:** `integrations.json` is deleted and the token is refused.
- **Actual:** the file stays and `GET /api/integration/state` answers 200 with the
  old token.
- **Evidence:** Actions run 49848278475, branch `validate/alpha.6-uninstall`.
- **Streaming affected:** no. **Protection:** whoever kept a token keeps its
  permissions, including protection ones if they had been granted.
- **Correct in the same run:** settings, their backup, window token, logs, WebView2
  data and stored secrets were removed; files the application did not create were
  kept.

### A-2: window position file is left behind

- **Severity:** low. `window.json` survives the same removal. It holds no secret.

### A-3: default profile is named in English

- **Severity:** low (usability). The first shortcut profile is stored and shown as
  "Default" in the Portuguese interface. Found by reading the code; to be
  confirmed on screen.

## Already corrected on `develop`, still in alpha.6

- A shortcut or tray entry refused to keep protection shows the generic
  "Problema na transmissão" warning with English text.
- The user guide did not describe that shortcuts no longer weaken protection, nor
  the alpha.6 features.

## Pending, with a person

Physical keyboard, shortcuts with OBS and with a game in front, shortcut capture
and conflict, compact mode, always on top, tray and notifications on screen, first
run as a new user.
