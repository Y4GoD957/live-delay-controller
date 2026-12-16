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
| Maintainer's computer | Windows 11 Pro, 2560x1440 at 100% | six groups run by automation; a person's checks pending |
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

## Native window session

Run on the installed application on 2026-12-16, with a synthetic publisher and a
local destination. Controls were driven through Windows UI Automation (as a screen
reader does), key presses were **simulated**, and only the application's own
windows were captured. Nothing here is a physical keyboard or a user's opinion.

| Group | Result |
|---|---|
| 1. Setup wizard | passed: seven steps, destination added in the wizard, video detected, outputs held until started |
| 2. Language, themes, presets | passed except A-4, A-6, A-7: Portuguese and English on every page; theme create, preview, contrast warning, save, export, delete, import; preset rename, reorder, duplicate, delete |
| 3. Profiles and conflicts | profiles passed (new, rename, duplicate, delete); **conflict detection not verified**, see O-1 |
| 4. Shortcuts | global shortcuts F6 to F10 passed with another application in front, one destination session; test mode showed the press without changing the delay. **OBS focused and game in front not run** |
| 5. Protection | passed: every weakening shortcut refused; lower and live ask for confirmation; the permission on one shortcut lets only that one remove protection; no clamp or resync |
| 6. Window and tray | passed except A-5: compact, always on top, close and reopen during the broadcast, tray menu in Portuguese, exit asks while on air, settings identical after restart. **Notification text not read** |

The diagnostic data holds no stream key, destination name or address, user name,
path or token. Both recordings made by the local destination decode with no error.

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

- **Severity:** low. **Confirmed on screen:** *Atalhos* shows "Default" in
  Portuguese. Stored name in `internal/config/custom.go`.

### A-4: saving Settings drops presets and their order

- **Severity:** medium (loses the user's setup). No streaming effect.
- **Reproduce:** in *Controle de delay*, reorder presets and keep two with the same
  seconds; save; open *Configurações* and press *Salvar* without changing anything.
- **Expected:** presets unchanged.
- **Actual:** from `:10 | Curto:5 | Curto 2:5 | :15 ...` to `Curto:5 | :10 | :15 ...`:
  "Curto 2" is gone and the order is sorted. The comma separated field of that
  page rewrites the list.
- **Risk:** a shortcut or key bound to a dropped preset loses its target.

### A-5: named presets overlap in compact mode

- **Severity:** medium. In the 400x600 window "Curto · 5 s" and "Ranqueada · 30 s"
  are cut and cover the neighbouring buttons, inviting a wrong delay.

### A-6: previewing a low contrast theme hides the way back

- **Severity:** medium (accessibility). Text `#333333` on `#2a1f4a` also paints the
  warnings, *Cancelar* and *Restaurar padrão*, which become unreadable.

### A-7: menu names stay in the old language for screen readers

- **Severity:** medium (accessibility). After switching to English the side menu
  reads English on screen but its accessible names stay Portuguese.
  `internal/web/static/js/main.js` sets `aria-label` only with the sidebar.

### A-8: protection checkbox breaks the shortcut rows

- **Severity:** low. The *Voltar ao vivo* and *Alternar proteção* rows wrap onto
  three lines, with the delete button far from its row.

### A-9: diagnostics says it waits for OBS while receiving

- **Severity:** low. *Porta de entrada: Aguardando o OBS* sits above *Vídeo do OBS:
  Chegando normalmente*.

### A-10: wording

- **Severity:** low. "1 ativos, sem falhas"; "317 s de 300 s" for the buffer against
  the maximum delay; the tray says *Proteção anti stream sniping* and the
  application *Proteção contra stream sniping*.

## Observations, not confirmed as defects

- **O-1, recording shortcuts:** simulated keys never changed a key field, not even
  a free combination, so recording and the duplicate warning were not verified
  natively (both are covered by browser tests). The code keeps shortcuts
  registered while recording and only ignores their action
  (`cmd/ldc/hotkeys.go`), so a combination already assigned may never reach the
  field: to be tried by hand.
- **O-2:** seen once, the full interface squeezed into the compact size, on top,
  after reopening. Not reproduced by toggling, closing or minimizing.
- **O-3:** the window was found minimized several times while the maintainer was
  using the computer. No code path minimizes it by itself.
- **O-4:** *Alternar proteção* without permission, pressed while protected, keeps
  protection and says nothing.
- **O-5:** integrations and Streamer.bot are at the bottom of a long Settings page,
  and delay buttons are configured in two places (see A-4).
- **O-6:** the disabled decrease button shows "− –".

## Already corrected on `develop`, still in alpha.6

- A shortcut or tray entry refused to keep protection shows the generic
  "Problema na transmissão" warning with English text.
- The user guide did not describe that shortcuts no longer weaken protection, nor
  the alpha.6 features.

## Pending, with a person

1. Physical keys F6 to F11 with a game windowed, borderless and full screen, and
   with OBS focused.
2. Record a free combination, then one already used (O-1).
3. Read the Windows notifications for protection on and for a refused shortcut.
4. Compact mode kept on top of a borderless game.
5. Anything that reads as confusing.

## Corrections for 0.1.0-alpha.7

Fixed in the code and covered by automated tests; none of this is validation by a
person or on physical hardware.

| Finding | Correction | Covered by |
|---|---|---|
| A-1, A-2 | authorizations deleted first, discarded on a first start, incomplete removal reported; `window.json` removed | unit tests; installer test on a hosted runner |
| A-3 | the built-in profile follows the language until renamed | browser test |
| A-4 | one editor for delay buttons; the same delays sent again change nothing | unit and browser tests |
| A-5 | buttons take the width of their names and wrap | browser test at 320 to 1180 px, scales 1 and 2 |
| A-6 | editor and questions keep built-in colors; unreadable colors are not saved or applied | browser test |
| A-7 | menu names are set again on a change of language | browser test over every page |
| A-8 | the checkbox sits under its row | browser test |
| A-9 | the port check says OBS is connected | diagnostics check |
| A-10 | singular forms, buffer wording, one name for protection | - |
| O-1 | confirmed from the code: a registered combination never reached the field; the engine now returns it | unit and browser tests with a simulated press |
| O-6 | no dash on the disabled button | - |

O-2 and O-3 were not reproduced and nothing was changed for them. O-4 is the
intended behaviour of a shortcut without permission, which arms and never disarms.
O-5 is addressed only in part, by the single editor for delay buttons.
