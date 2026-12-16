# Practical testing

What is left can only be done with hardware, third party software, accounts or a
person at the computer. Page and button names are those of the Portuguese
interface, with English in parentheses. These features are in
0.1.0-alpha.6, published as an experimental pre-release
([download](https://github.com/Y4GoD957/live-delay-controller/releases/tag/v0.1.0-alpha.6)).

Rules for every item: use a test profile in OBS, never paste a stream key into a
report or screenshot, and do not go on a real platform until the maintainer has
authorized that test.

## Before any of them

1. Install 0.1.0-alpha.6 and open it from the Start menu.
2. In OBS, *Settings > Stream*: service *Custom*, server
   `rtmp://127.0.0.1:1935/live`, key `obs`; keyframe interval 2 s, AAC audio,
   OBS *Stream Delay* off.
3. In the application, *Plataformas* (Platforms): add only local test
   destinations.
4. Press *Start Streaming* in OBS and check that *Visão geral* (Overview) shows
   video arriving.

## Elgato Stream Deck (hardware and software)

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

## Streamer.bot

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

## Aitum Multistream and vertical video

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

## Unified chat

- **Implemented:** normalized messages, separate window, ingestion from
  Streamer.bot or from a local integration with the *Chat* permission.
- **Tested:** simulated messages only. No platform is connected directly.
- **Needs:** Streamer.bot with signed-in accounts. Direct adapters need
  applications registered by the maintainer
  ([multistream-plugins.md](multistream-plugins.md#chat-sources-not-built-in)).

Procedure: turn the chat on, open *Janela separada* (Pop out), send a message
from another account on each signed-in platform, and check author, platform and
order in both windows. Cover the separate window and check that it kept up.

Direct connections are a different item: each needs an application registered by
the maintainer with that platform, under its terms. Nothing is implemented or
registered for them.

## Physical keyboard shortcuts

- **Implemented:** global and application shortcuts, profiles, capture, test
  mode.
- **Tested:** automation that posts key events to the window.
- **Needs:** a person typing, with a game in the foreground.

Procedure: in *Atalhos* (Hotkeys), record a combination, use the test mode to see
it arrive, then press it with a game windowed and full screen. Check that a game
running as administrator does not receive it (Windows blocks that) and that
recording a new combination does not run the old one.

## Display scaling and screen reader

- **Tested:** accessible names, keyboard reach and contrast in the browser.
- **Needs:** you, because it changes Windows settings.

Procedure: at 125%, 150% and 200% (*Windows Settings > Display > Scale*), open
every page, the compact mode and the chat window; nothing may be cut off. With
Narrator (`Ctrl+Win+Enter`), go through the overview and turn protection on using
only the keyboard. Restore your settings.

## NVENC and Intel Quick Sync

- **Tested:** x264 and AMD AMF with real OBS. The development computer has an AMD
  card only.
- **Needs:** an NVIDIA card or an Intel processor with graphics.

Procedure, with a disposable portable OBS (never your own):

```powershell
.\scripts\obs-validation.ps1 -Encoders nvenc
.\scripts\obs-validation.ps1 -Encoders qsv
```

## Windows 10 and a clean Windows installation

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

## Real platforms

Only when explicitly authorized, one platform at a time, with a private or
unlisted stream where the platform allows it. Follow
[platform-test.pt-BR.md](platform-test.pt-BR.md) and record the results in
[platform-validation.md](platform-validation.md).
