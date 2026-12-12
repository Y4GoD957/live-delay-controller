# Stream Deck, Streamer.bot and other tools

*Português abaixo.*

Every integration talks to the application on the same computer, with its own
credential and only the permissions you grant. Manage and revoke them under
*Settings > Integrations*. Removing protection and returning to live need the
**Sensitive** permission, which is never ticked for you.

## Stream Deck plugin

The `.streamDeckPlugin` file adds keys (and Stream Deck + dials) that show the
real state. Open the file, drag an action onto a key, press **Pair** and approve
the code in the application. Requires Stream Deck 7.1 or newer.

It has been built, validated with Elgato's CLI and tested against the
application with a simulated Stream Deck software. It has **not** been tried with
the Stream Deck application or hardware.

## Streamer.bot

The snippets are in the `streamerbot` folder next to the application. They are
compiled and run against the application in the tests, with Streamer.bot itself
replaced by a stub: they have **not** been tried inside Streamer.bot.

1. In the application: *Settings > Integrations > Add*, type Streamer.bot. Tick
   what it needs (*Delay*, *Protection*, *Chat*) and copy the credential.
2. In Streamer.bot: create a persisted global variable `ldcToken` with it.
   Streamer.bot keeps global variables as plain text on your computer; revoke the
   credential in the application if that file may have been seen.
3. **Commands**: add *Set Argument* `ldcCommand` (and `ldcSeconds` or
   `ldcPreset` when needed), then *Execute C# Code* with `ldc-command.cs`.
4. **Chat**: in an action triggered by a chat message, set `ldcPlatform`,
   `ldcAuthor` and `ldcText` from the variables of your trigger (see them in
   *Action History > Inspect Variables*), then run `ldc-chat.cs`. Turn the chat
   on in the application.

To read the state, use *Fetch URL* on `http://127.0.0.1:8750/api/integration/state`
with the header `Authorization: Bearer <credential>`.

Commands: `delay.enable`, `delay.set`, `delay.disable`, `delay.toggle`,
`delay.increase`, `delay.decrease`, `delay.preset`, `protection.enable`,
`protection.disable`, `protection.toggle`, `delay.live`, `window.show`,
`window.hide`, `window.toggle`, `window.compact`, `window.onTop`,
`window.navigate`. See [api.md](api.md).

## Global hotkeys (no plugin, no credential)

Add the *System > Hotkey* action of either product and press one of the
application's shortcuts. The key cannot show the current state.

## Control script

`ldc-control.ps1`, next to the application, reads the local token itself; never
paste that token into a button.

| Command                    | Effect                                  |
|----------------------------|-----------------------------------------|
| `enable` / `enable 60`     | delay on, default or given seconds      |
| `set 45`                   | exact delay, `set 0` returns to live    |
| `disable`, `toggle`        | live, or switch                         |
| `increase`, `decrease`     | next preset or configured step          |
| `preset 60`, `preset -Preset Ranked` | apply a preset                |
| `protect 120`, `unprotect`, `toggle-protection` | stream sniping protection |
| `show`, `hide`             | the application window                  |
| `delay`, `protection`      | seconds on air now; protection state    |
| `status`, `state`          | full delay state; integration state     |
| `streaming`, `destinations` | what is being sent and where           |

---

# Português

Toda integração conversa com o aplicativo no mesmo computador, com credencial
própria e só as permissões que você conceder, em *Configurações > Integrações*.
Tirar a proteção e voltar ao vivo exigem a permissão **Sensível**, que nunca vem
marcada.

**Stream Deck**: abra o arquivo `.streamDeckPlugin`, arraste uma ação para uma
tecla, aperte **Parear** e autorize o código no aplicativo. Requer Stream Deck
7.1 ou mais novo. Testado apenas com o software do Stream Deck simulado; ainda
não foi testado no aplicativo da Elgato nem em hardware.

**Streamer.bot**: crie uma integração do tipo Streamer.bot, guarde a credencial
na variável global persistente `ldcToken` e use os trechos da pasta
`streamerbot` em *Execute C# Code*: `ldc-command.cs` (argumento `ldcCommand`) e
`ldc-chat.cs` (argumentos `ldcPlatform`, `ldcAuthor`, `ldcText`). Os trechos são
compilados e executados contra o aplicativo nos testes, mas ainda não foram
testados dentro do Streamer.bot.

**Atalhos globais** e o **script de controle** (tabela acima) continuam
funcionando.
