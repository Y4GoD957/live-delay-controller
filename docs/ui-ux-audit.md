# UI/UX audit of v0.1.0-alpha.1

Audit of the interface as released, before the redesign.

## Method

- The released `LiveDelayController.exe` ran with an isolated configuration, a
  synthetic 640x360 stream, one local destination that accepted it and one that
  refused it. No external platform was contacted.
- Screens were captured by `tests/ui` (headless Microsoft Edge, 1180x780, and
  620x420 at 200% scale). The HTML, CSS and JavaScript were read as well.
- Not covered: the tray menu, the installer and a screen reader were not
  exercised here. The test configuration had no hotkeys, so the hotkeys capture
  shows the empty list, not the six default shortcuts.

Severity: **High** can mislead during a live broadcast or blocks a common task;
**Medium** slows or confuses; **Low** is polish.

## Findings

### Overview

![Overview with delay active](images/before/overview.png)
![Overview without signal](images/before/overview-empty.png)

| # | Severity | Problem | Impact | Correction |
|---|----------|---------|--------|------------|
| 1 | High | Nine actions of similar weight; "Return to live" wraps onto its own row and is painted green, the success color, although it puts live gameplay on air. | The riskiest action looks like the safe one; under pressure the wrong button is easy to hit. | One control panel with a clear primary action, a warning style for returning to live, presets apart. |
| 2 | High | Protection state is not shown on its own; it is a buttons row and, only while active, the mode banner. | The streamer cannot confirm at a glance whether gameplay is protected. | Dedicated protection status with icon and text, and its own page. |
| 3 | High | Recent warnings print raw Go errors in English (`dial tcp ... connectex`). | Unreadable, and mixes languages. | Translated events with a suggested action; technical text on demand. |
| 4 | Medium | The mode appears twice on screen (header pill and full-width banner). | Wastes the most valuable space. | One state header. |
| 5 | Medium | "Platforms receiving: Not all". "Toggle", "− Less" and "+ More" do not say what they change. | Guesswork. | Show "1 of 2"; label controls by effect. |
| 6 | Medium | The 600 s preset is disabled with no reason. | Looks broken. | Say it exceeds the maximum delay and link to the setting. |

### Navigation and window

![Small window](images/before/overview-small.png)

| # | Severity | Problem | Impact | Correction |
|---|----------|---------|--------|------------|
| 7 | High | Below 640 CSS px the sidebar becomes a horizontally scrolling strip; at 200% scale the delay controls are below the fold. | Controls unreachable without scrolling on small or scaled displays. | Collapsible sidebar with icons; state and actions first. |
| 8 | Medium | Ten text-only entries without grouping or icons. | Slow to scan. | Grouped sidebar with icons. |
| 9 | Medium | No compact view. | The full window competes with the game and OBS on one monitor. | Compact mode, optionally always on top. |
| 10 | High | Nothing guides a first run. | A new user does not know to point OBS here or to disable the OBS stream delay. | Setup wizard, reopenable. |

### Platforms

![Platforms](images/before/platforms.png)
![Add platform](images/before/add-platform.png)

| # | Severity | Problem | Impact | Correction |
|---|----------|---------|--------|------------|
| 11 | High | "Stop output" and "Emergency stop" send the same command. | Two controls suggest two behaviors; there is one. | A single "Stop broadcast" with confirmation. |
| 12 | High | The failing destination shows the raw network error. | No idea what to fix. | Plain explanation and next step. |
| 13 | Medium | Four buttons per row wrap inside a cramped table. | Hard to read; "Remove" sits next to "Edit". | One card per destination, destructive action apart. |
| 14 | Low | The dialog starts on "custom"; showing the key is a loose checkbox. | Extra steps. | Service picker and a reveal button inside the field. |

### Delay control

![Delay control](images/before/delay.png)

| # | Severity | Problem | Impact | Correction |
|---|----------|---------|--------|------------|
| 15 | High | The page shows no requested delay, applied delay, buffer or memory. | The effect of a change must be checked on another page. | Live figures beside the controls. |
| 16 | Medium | The behavior (repeats, skips, platform latency) is three grey paragraphs. | Important consequences go unread. | Short statements with icons next to the control they affect. |

### OBS, transition screen and hotkeys

![OBS](images/before/obs.png)
![Transition screen](images/before/transition.png)
![Hotkeys](images/before/hotkeys.png)

| # | Severity | Problem | Impact | Correction |
|---|----------|---------|--------|------------|
| 17 | High | The OBS page does not say whether video is arriving, only how to send it. | The main setup question is unanswered there. | Separate "video input" and "WebSocket" statuses. |
| 18 | Medium | The server address cannot be copied with a button. | Retyping errors. | Copy button. |
| 19 | Medium | Image, logo and sound are typed file paths; no way back to defaults. | Error prone. | File picker and "restore defaults". |
| 20 | Medium | An empty shortcut list has no explanation and no way to restore the defaults. | Dead end. | Empty state and "restore defaults". |

### Performance, logs and settings

![Performance](images/before/performance.png)
![Logs](images/before/logs.png)
![Settings](images/before/settings.png)

| # | Severity | Problem | Impact | Correction |
|---|----------|---------|--------|------------|
| 21 | High | Logs have no search, filter or export, and no suggested action. | Hard to diagnose or to report a problem. | Search, filters, copy, export and recommendations. |
| 22 | High | Settings are one long form of full-width fields; options needing a restart are mixed in and "Save" is off screen. | Changes are lost or believed to apply at once. | Groups, restart marker, always-visible save bar. |
| 23 | Medium | "Timestamp repairs / resyncs" and other figures have no explanation. | Numbers without meaning. | One line of explanation per figure. |

### Across the application

| # | Severity | Problem | Impact | Correction |
|---|----------|---------|--------|------------|
| 24 | High | Buttons stay clickable while a command is in flight. | Repeated clicks send repeated commands (`increase` stacks). | Lock the control until the reply arrives. |
| 25 | Medium | No `aria-` attributes: the current page, toggles and progress are not announced. | Poor screen reader support. | Labels, `aria-current`, `aria-pressed`, live regions. |
| 26 | Medium | Dark theme only. | No choice, no system preference. | Dark, light and system themes. |
| 27 | Low | The icon is a plain clock disc; About is a paragraph. | No identity. | Original mark for app, tray and installer. |

## Priorities

1. Safety and truthfulness: 1, 2, 11, 24.
2. Daily use: 3, 7, 12, 15, 17, 21, 22.
3. First run and compact mode: 9, 10.
4. The rest.

## Kept on purpose

- Stored stream keys are never returned by the API, so they cannot be revealed
  later; the key can only be shown while it is being typed.
- Closing the window does not stop the engine or the broadcast.

## Result in v0.1.0-alpha.2

All 27 findings were addressed. Nothing here says anything about real platforms:
the redesign was validated locally only.

| Overview | Protection active | Compact |
|---|---|---|
| ![Overview](images/after/overview.png) | ![Protection](images/after/overview-protected.png) | ![Compact](images/after/compact.png) |

| Platforms | Delay control | Protection page |
|---|---|---|
| ![Platforms](images/after/platforms.png) | ![Delay](images/after/delay.png) | ![Protection page](images/after/protection.png) |

| OBS | Transition screen | Hotkeys |
|---|---|---|
| ![OBS](images/after/obs.png) | ![Transition](images/after/transition.png) | ![Hotkeys](images/after/hotkeys.png) |

| Performance | Logs | Settings |
|---|---|---|
| ![Performance](images/after/performance.png) | ![Logs](images/after/logs.png) | ![Settings](images/after/settings.png) |

| Setup assistant | Local test step | About |
|---|---|---|
| ![Assistant](images/after/wizard.png) | ![Test](images/after/wizard-test.png) | ![About](images/after/about.png) |

![Installer](images/after/installer.png)

### How it was checked

`tests/ui` drives the real application, in headless Microsoft Edge and, opted in
with `LDC_UI_NATIVE`, in the real WebView2 window. The stream is synthetic and
every destination is local.

| Checked | Test |
|---|---|
| Destinations: add, validate, edit, remove, key masking, no publishing on save | `TestDestinationsCanBeManaged` |
| Delay and protection, confirmations, double click, "protected" only when enforced | `TestDelayAndProtectionFollowTheEngine` |
| Settings validation and persistence, language, themes | `TestSettingsLanguageAndThemePersist` |
| Shortcut editing and conflicts, transition preview and errors | `TestHotkeysAndTransitionScreen` |
| Engine gone: state shown as unknown | `TestUnreachableEngineIsReportedAsUnknown` |
| Setup assistant never starts a broadcast | `TestSetupAssistantNeverStartsABroadcast` |
| Contrast, accessible names, clipping at 100% to 200% sizes, both themes and languages | `TestInterfaceIsLegibleAndNamed` |
| Native window, compact, pin, remembered placement, minimize to tray | `TestNativeWindow` |
| Closing the window quits only after the answer when on air | `TestClosingTheWindowCanQuit` |
| Notification button: grouped, counted once, leads to the logs | `TestNotificationsReportProblems` |
| Every control reachable with Tab, with visible focus | `TestKeyboardReachesEveryControl` |
| Tray menu: open, enable delay, return to live, exit | `TestTrayMenu` |
| System file dialog: cancel and choose | `TestFileDialog` |
| New user with the real installer, from Explorer to exit | `TestInstalledApplication` |

The tests found and led to fixing three defects introduced by the redesign: a
confirmation could be handed to a previously cancelled question, "always on top"
was lost on reopening, and the settings page was empty.

**Not checked:** a screen reader; real display scaling above 100% on the native
window (sizes were emulated in the browser); Windows 10; a clean machine;
hotkeys inside games. The tray menu was driven by window messages, not by a
mouse.

### Cost of the interface

Ryzen 5 5600 (12 logical processors), Windows 11, synthetic 640x360 stream at
1.5 Mbps, one local destination, 2026-12-11. Everyday programs stayed open and
the machine used 11 to 27% of its processor before each run; no game. Two runs
of each version, alternating, one 30 s sample per phase (60 s while the delay
changed every 6 s). CPU is a percentage of **one** logical processor; memory is
private bytes. "Window" is the window process plus the WebView2 processes.
Figures are run 1 / run 2 (`TestInterfaceCost`).

| Phase | alpha.1 engine | alpha.2 engine | alpha.1 window | alpha.2 window |
|---|---|---|---|---|
| Idle, tray only | 0.05 / 0.21%, 52 MB | 0.05 / 0.21%, 52 MB | none | none |
| Idle, window open | 0.31 / 0.21%, 53 MB | 0.05 / 0.05%, 53 MB | 2.3 / 2.6%, 220 MB | 7.2 / 2.1%, 207-280 MB |
| Broadcasting, dashboard | 2.91 / 1.72%, 63 MB | 1.61 / 2.55%, 63 MB | 4.2 / 3.5%, 218 MB | 6.3 / 4.1%, 204-216 MB |
| Broadcasting, minimized | 2.19 / 2.81%, 72 MB | 0.36 / 0.73%, 72 MB | 0.6 / 0.8%, 197 MB | 0.4 / 0.2%, 205-215 MB |
| Broadcasting, tray only | 0.47 / 1.15%, 81 MB | 4.63 / 3.23%, 81 MB | none | none |
| Delay changing, tray only | discarded / 0.81%, 99 MB | 2.16 / 1.51%, 97 MB | none | none |

One alpha.1 sample was discarded: a window was opened from the test instance's
tray icon during it and was counted with the engine.

The engine stayed below 5% of one processor in every sample. Its figures move
too much between runs to rank the versions: alpha.2 was higher with only the
tray in both runs and lower with the window minimized in both, although the
engine does the same work in the two phases. Memory is the same.

The window costs about 200 to 280 MB while open. Closing it, or minimizing to
the tray when that setting is on, releases all of it.

With real OBS at 720p60 and 2500 kbps, buffering up to 120 s, the engine used 106
MB of private memory at the end of the run.
