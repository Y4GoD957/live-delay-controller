# Practical testing

What is left can only be done with hardware, third party software, accounts or a
person at the computer. Page and button names are those of the Portuguese
interface, with English in parentheses. The features are in 0.1.0-alpha.6,
published as an experimental pre-release
([download](https://github.com/Y4GoD957/live-delay-controller/releases/tag/v0.1.0-alpha.6)).
What these results are needed for is in [beta-criteria.md](beta-criteria.md).

Rules for every item: use a test profile in OBS, never paste a stream key into a
report or screenshot, and do not go on a real platform until the maintainer has
authorized that test.

## Order

| Stage | What | Needs authorization for | Person's time (estimate) |
|---|---|---|---|
| A | Core application on your computer, local destinations | installing the release; changing shortcuts in your games | about 1 hour |
| B | Stream Deck, Streamer.bot, Aitum | installing each program, accepting its terms | about 2 hours, plus the device |
| D | Real platforms (private or unlisted) | each platform, each broadcast, your stream keys | about 1 hour per platform |
| C | Windows compatibility | changing display and accessibility settings; a second computer or a virtual machine | about 2 hours, plus the machines |
| F | Long runs | using a computer for 6 to 24 hours | unattended |
| E | Direct platform chat | registering applications with each platform | not started; development work first |

A before everything, because a defect there changes what the others test. D
before C and E, because platform behaviour is the largest unknown.

Record every result in an issue or in this repository with: date, application
version (*Sobre*), Windows version, the third party software and its version,
what was done, what happened. A step not run is recorded as not run.

## Before any of them

1. Install 0.1.0-alpha.6 and open it from the Start menu.
2. In OBS, *Settings > Stream*: service *Custom*, server
   `rtmp://127.0.0.1:1935/live`, key `obs`; keyframe interval 2 s, AAC audio,
   OBS *Stream Delay* off.
3. In the application, *Plataformas* (Platforms): add only local test
   destinations.
4. Press *Start Streaming* in OBS and check that *Visão geral* (Overview) shows
   video arriving.

## Stage A: core application

### Physical keyboard and shortcuts in a game

- **Implemented:** global and application shortcuts, profiles, capture, test
  mode.
- **Tested:** automation that posts key events to the window.
- **Needs:** a person typing, with a game in the foreground.

Procedure: in *Atalhos* (Hotkeys), record a combination, use the test mode to see
it arrive, then press it with a game windowed and full screen. Check that a game
running as administrator does not receive it (Windows blocks that) and that
recording a new combination does not run the old one.

**Passes when:** every assigned shortcut works with the game windowed and full screen, or the game is one that runs as administrator and the page says so; the test mode shows each press; recording never runs the old action.

### Presets, profiles and themes

1. In *Controle de delay* > *Presets de delay*: create, rename, reorder,
   duplicate and delete presets; choose a default and a step.
2. In *Atalhos*: create a second profile with different keys and switch.
3. In *Aparência*: create a theme, preview, save, export, delete, import.
4. Restart the application.

**Passes when:** everything is as you left it after the restart; only the selected profile answers the keyboard; a theme with poor contrast warns.

### Protection controls, compact mode, always on top

1. With OBS publishing and a local destination, *Proteger*.
2. Press `Ctrl+Alt+F9` and `Ctrl+Alt+F11`, and use the tray entries.
3. Tick *pode desativar a proteção* on one of the shortcuts and repeat.
4. Turn on compact mode and always on top, over a game.

**Passes when:** an unticked shortcut never lowers or removes protection and the notice says why (in 0.1.0-alpha.6 the notice is a generic warning); a ticked one does; the compact window stays above the game in windowed and borderless modes.

### Multistream, horizontal and vertical

1. Add two or three local destinations (or RTMP test servers of your own).
2. Turn on *Vídeo vertical*, restart, send a vertical video from OBS or FFmpeg to
   the second input and tick *Vídeo vertical* on one destination.
3. Change the delay, protect, stop one destination, start it again.

**Passes when:** every destination shows the delay; none shows gameplay newer than protection asks; stopping one does not disturb the others.

## Stage B: external integrations

### Elgato Stream Deck

- **Implemented:** plugin with configurable actions, icons, key text, preset
  feedback, pairing and a preset dial; graphical installation from the
  application.
- **Tested:** built, validated with Elgato's CLI, run against a simulated Stream
  Deck software.
- **Needs:** the official Stream Deck application 7.1 or newer and a device
  (a Stream Deck + for the dial).
- **Authorization:** installing Elgato's software means accepting its terms.

Procedure:

1. *Configurações* (Settings) > *Stream Deck* > *Instalar plugin* (Install
   plugin); accept the dialog of the Stream Deck application.
2. Drag an action to a key, press **Pair**, approve the code in the application.
3. Put delay, preset, protection and return to live on keys. Press each and
   compare the application with the key.
4. Change the delay in the application: the key must follow.
5. Without the *Sensitive* permission, return to live and remove protection must
   be refused. Grant it and repeat.
6. Delete a preset used by a key: the key must say so.
7. On a Stream Deck +, turn the preset dial through the list and press it.
8. Close the application: keys must show it is not running; reopen it.

Ready-made profiles do not exist: Elgato documents creating them only by
exporting from its application. After step 4, export a profile there and attach
it to an issue.

**Passes when:** each of the 8 steps behaves as written, with the software version and the device model recorded; a key never shows a state the application is not in.

### Streamer.bot and chat forwarding

- **Implemented:** local WebSocket connection, commands named `LDC ...`, state
  action, chat forwarding, C# snippets as an alternative.
- **Tested:** against a simulated server; the snippets against a stub.
- **Needs:** Streamer.bot itself; a chat account signed in there for chat.
- **Authorization:** installing it; signing in to any platform in it.

Procedure: follow [integrations.md](integrations.md#streamerbot). Then check, in
order: connection status shows connected; an action named `LDC delay.set 60`
changes the delay; with no permission ticked it does nothing; an action named
`LDC state` receives the variables; restarting Streamer.bot reconnects by itself;
a message from the signed-in account appears once in *Chat*.

**Passes when:** each check of the list passes with the Streamer.bot version recorded.

### Unified chat

- **Implemented:** normalized messages, separate window, ingestion from
  Streamer.bot or from a local integration with the *Chat* permission.
- **Tested:** simulated messages only. No platform is connected directly.
- **Needs:** Streamer.bot with signed-in accounts.

Procedure: turn the chat on, open *Janela separada* (Pop out), send a message
from another account on each signed-in platform, and check author, platform and
order in both windows. Cover the separate window and check that it kept up.

**Passes when:** each message appears once, with the right author and platform, within a few seconds; the media is not disturbed when the chat source is closed.

### Aitum Multistream and vertical video

- **Implemented:** second ingest with the same delay and protection, its own
  destinations, a warning whenever an output bypasses the application.
- **Tested:** FFmpeg publishers, 1280x720 together with 720x1280.
- **Needs:** OBS with Aitum Multistream (and a vertical canvas), in a portable
  OBS or a separate profile.
- **Authorization:** installing the plugin in your OBS.

Procedure:

1. *Configurações* > *Vídeo vertical* (Vertical video): turn it on, restart the
   application.
2. In Aitum, add an output to the vertical canvas: *Other service*, server
   `rtmp://127.0.0.1:1936/live`, any key.
3. In *Plataformas*, add a local destination with **Vídeo vertical** ticked.
4. Start both outputs. Change the delay and turn protection on and off: record
   both destinations and compare them; each must show the delay and, while
   protected, never gameplay newer than it.
5. Stop only the vertical output: the horizontal one must not be affected.
6. Point an Aitum output somewhere else: every page must warn, and integrations
   must report `degraded`.

**Passes when:** the six steps behave as written with the plugin version recorded.

## Stage C: Windows compatibility

### Display scaling and screen reader

- **Tested:** accessible names, keyboard reach and contrast in the browser.
- **Needs:** you, because it changes Windows settings.

Procedure: at 125%, 150%, 175% and 200% (*Windows Settings > Display > Scale*), open
every page, the compact mode and the chat window; nothing may be cut off. With
Narrator (`Ctrl+Win+Enter`), go through the overview and turn protection on using
only the keyboard. Restore your settings.

**Passes when:** at every scale nothing is cut off or unreachable; Narrator announces every control used, by name and state.

### Windows 10, clean installation and WebView2

- **Tested:** Windows 11 with everything already present; a missing WebView2 only
  by simulation.
- **Needs:** a Windows 10 computer, and a Windows 10 or 11 installation that has
  never had developer tools (a spare computer or a virtual machine).
- **Authorization:** creating a virtual machine or enabling Windows Sandbox
  changes your computer and needs an administrator.

Procedure: download the installer in the browser and compare its SHA-256 with
the release page. Install it, noting the SmartScreen warning. Open it from the
Start menu: the setup assistant must appear. If WebView2 is missing, the message
must say so and offer the choices without downloading anything by itself. Add a
local destination, send video from OBS, turn a delay on and off, *Sair* in the
tray, then uninstall from *Windows Settings > Apps* keeping the settings, and
install again: they must still be there.

**Passes when:** the whole procedure works on both systems with nothing installed by hand except OBS; without WebView2 the choices are offered and work.

### NVENC and Intel Quick Sync

- **Tested:** x264 and AMD AMF with real OBS. The development computer has an AMD
  card only.
- **Needs:** an NVIDIA card or an Intel processor with graphics.

Procedure, with a disposable portable OBS (never your own):

```powershell
.\scripts\obs-validation.ps1 -Encoders nvenc
.\scripts\obs-validation.ps1 -Encoders qsv
```

**Passes when:** the test passes: delays measured, no engine repair, recording decodes.

## Stage D: real platforms

Only when explicitly authorized, one platform at a time, with a private or
unlisted stream where the platform allows it. Follow
[platform-test.pt-BR.md](platform-test.pt-BR.md) and record the results in
[platform-validation.md](platform-validation.md).

Then, in this order, each as its own broadcast:

1. Each platform alone, private or unlisted: start, watch the playback, delay on,
   change it, protect, return to live, stop.
2. Note the platform's own latency at delay 0 and the total with 30 s and 120 s,
   from a clock visible in the scene.
3. Stop OBS for 15 s with delay on and start it again.
4. Protection: watch the playback while protecting; nothing newer than the delay
   may appear, counting from the clock in the scene.
5. Two or more platforms at once.

**Passes when:** the playback shows the requested delay (plus the platform's own
latency), no broadcast ends or reconnects because of a delay change, the clock in
the scene never shows a time younger than protection allows, and the stream comes
back after OBS returns. A platform counts as verified only after its playback was
watched.

## Stage E: direct platform chat

Not implemented. What each platform requires is listed in
[integrations.md](integrations.md#chat-sources-not-built-in); confirm it in the
platform's own documentation when the time comes, because those rules change.
Order of work once an application is registered: authorization, a read-only
adapter behind the existing chat interface, tokens in the Windows Credential
Manager, reconnection, then the tests of the unified chat above with that source.
The chat is not delayed with the video: while the delay is on, viewers react to
what the streamer did earlier, and the streamer reads it later than that. Whether
to delay or mark messages is an open decision.

**Passes when:** messages arrive with the adapter alone, survive a network drop,
no token is found in logs or files, and turning the chat off stops every
connection.

## Stage F: extended stability

Use the soak tool ([stability.md](stability.md)), whose acceptance criteria apply
unchanged. It streams to local destinations only. Use the executable of the
release being judged:

```powershell
.\scripts\soak.ps1 -Steps D,E -Bin <path>\LiveDelayController.exe
go run .\tests\soak -bin <path>\LiveDelayController.exe -duration 6h -out soak-6h
```

and `-duration 12h` or `24h` likewise, after `-check` shows there are enough
resources. GitHub's runners stop at 6 hours per job, so these need a computer of
yours that will not sleep or update meanwhile.

**Passes when:** the run reaches its full duration under the criteria of
stability.md, with private memory not growing beyond the buffered media
(under 10 MB between the first and last quarter).

With OBS and a real integration attached for an hour or more, also note whether
the integration reconnects after its program restarts and whether memory or
processor use keeps rising.

## Independent validation of alpha.6 (2026-12-16)

An independent tester ran the **published 0.1.0-alpha.6** (executable hash checked)
on a Windows 11 computer with an isolated instance, a real OBS 33.0.3 (NVENC H.264,
1080p60, about 6 Mbps), local receivers and one real Twitch broadcast of about 38
minutes with one connection and no drops. This is evidence about alpha.6 only; none
of it is evidence about alpha.7, and the same tests are repeated on the final
alpha.7 executable.

What it established, measured outside the application (decoded frames and the
platform's own player, not the application's counters):

- On Twitch the delay followed 0, 15, 30, 60, 120, 30 and 0 s within 0.3 s and in
  under 3 s; the platform added about 3.7 s. Protection showed the transition
  screen and then 120-second-old content.
- A protected publisher reconnection let no fresh frame through. Audio and video
  stayed synchronized to 9.6 ms.
- Global shortcuts pressed on a physical keyboard acted within 0.25 s and refused
  to weaken protection.
- The Stream Deck plugin installed from the application and paired with the real
  Elgato software (MK.2); its keys were not exercised.
- **Critical defect (BUG-16):** with protection at 120 s and shown as *protected*,
  an ordinary delay command from the window's token or a sensitive credential was
  accepted, and gameplay 30 s and then 15 s old was delivered while the application
  kept saying *protected*. Reproduced three times, once on Twitch. Fixed in
  alpha.7 ([traceability](alpha7-traceability.md)); Twitch protection must pass
  again on the corrected build before it is called passed.
- Sixteen further defects (BUG-01 to BUG-15 and BUG-17) and twelve usability
  suggestions, all handled in the same traceability.

Not tested: passive Twitch discards (7,067 seen on the principal instance, cause
undetermined), audio on Twitch (the test stream was silent), the Stream Deck keys,
shortcuts with a game in front, gameplay performance, Streamer.bot, Aitum
Multistream and every other platform.

The original report and evidence stay in a private local folder; they hold paths,
names and platform captures and are not published.
