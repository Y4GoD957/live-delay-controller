# Stream Deck and Streamer.bot

*Português abaixo.*

Neither product has been tested with these steps yet. The script has been run
against the application.

## Option 1: global hotkeys (no script, no token)

Add the *System > Hotkey* action and press one of the application's shortcuts,
for example Ctrl+Alt+F11 for protection. Change shortcuts on the *Hotkeys* page.
The key cannot show the current state.

## Option 2: the control script

`ldc-control.ps1` (in the `scripts` folder, and next to the installed
application) reads the local token itself; never paste the token into a button.

| Command                    | Effect                                  |
|----------------------------|-----------------------------------------|
| `enable` / `enable 60`     | delay on, default or given seconds      |
| `set 45`                   | exact delay, `set 0` returns to live    |
| `disable`, `toggle`        | live, or switch                         |
| `increase`, `decrease`     | next preset                             |
| `protect 120`, `unprotect`, `toggle-protection` | stream sniping protection |
| `delay`                    | seconds on air now                      |
| `protection`               | `disabled`, `arming`, `protected`, ...  |
| `status`                   | the full delay state                    |
| `streaming`, `destinations` | what is being sent and where           |

**Streamer.bot**: add the sub-action *Core > System > Run a Program* with target
`pwsh` and arguments:

```
-NoProfile -WindowStyle Hidden -File "C:\path\to\ldc-control.ps1" protect 120
```

**Stream Deck**: the built-in *Open* action does not document support for
arguments. Create one small file per button, for example `protect.cmd`, and open
it with *System > Open*:

```
@pwsh -NoProfile -WindowStyle Hidden -File "C:\path\to\ldc-control.ps1" protect 120
```

A console window may flash. Use `powershell` instead of `pwsh` without
PowerShell 7.

Showing the state on a key needs a dedicated plugin, which does not exist. It
would be worth building if hotkeys prove not to be enough: the data is already
available from `GET /api/delay`.

---

# Português

Nenhum dos dois produtos foi testado com estes passos. O script foi executado
contra o aplicativo.

## Opção 1: atalhos globais (sem script e sem token)

Adicione a ação *System > Hotkey* e grave um atalho do aplicativo, por exemplo
Ctrl+Alt+F11 para a proteção. Os atalhos são alterados na página *Atalhos*. A
tecla não mostra o estado atual.

## Opção 2: o script de controle

O `ldc-control.ps1` lê o token local sozinho; nunca cole o token em um botão. Os
comandos são os da tabela acima.

**Streamer.bot**: adicione a subação *Core > System > Run a Program*, com destino
`pwsh` e os argumentos do exemplo em inglês.

**Stream Deck**: a ação *Open* não documenta suporte a argumentos. Crie um
arquivo por botão (como `protect.cmd` acima) e abra-o com *System > Open*. Uma
janela de console pode piscar.

Mostrar o estado na tecla exigiria um plugin próprio, que ainda não existe.
