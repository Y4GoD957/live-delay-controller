# OBS multistream plugins (Aitum Multistream and others)

Looked at: [Aitum Multistream](https://github.com/Aitum/obs-aitum-multistream),
[Aitum Vertical](https://github.com/Aitum/obs-vertical-canvas) and
[obs-multi-rtmp](https://github.com/sorayuki/obs-multi-rtmp), all GPL-2.0.
According to its source (read 2026-12-12), Aitum Multistream adds custom RTMP
outputs with any server and key, for the main and the vertical canvas. **None of
the plugins was installed or tested** with this application.

## The rule

**An output added inside OBS goes from OBS straight to the platform.** It does
not pass through the local buffer, so it is live, and stream sniping protection
does not cover it.

## What the application does about it

With the OBS WebSocket connected (*OBS Studio* page), the application lists the
OBS outputs every few seconds, read only. When a streaming output other than
OBS's own is active, or OBS is streaming somewhere else:

- a warning names the output on every page, and *Diagnostics* explains it;
- integrations see `degraded` instead of `protected`.

It cannot see an output without the WebSocket connection, and it never stops or
changes anything in OBS.

## Ways to use them together

| Goal | How | Delayed and protected |
|---|---|---|
| Same picture to several platforms | Add each on the *Platforms* page; OBS encodes once | Yes |
| A service such as Restream | Add its server and key as a destination | Yes, up to the service |
| A second platform through a plugin | Plugin output straight to the platform | **No** |
| Vertical canvas | Plugin output to the application's second input | Yes |
| Vertical canvas, straight to the platform | Plugin output to the platform | **No** |

## The vertical input

Off by default. Turn it on under *Settings > Vertical video* and restart the
application; it then listens on `rtmp://127.0.0.1:1936/live` for a second
publisher. In Aitum Multistream add an output to the vertical canvas, choose
*Other service*, and use that server with any key. Add the platform in the
application with **Vertical video** ticked. Delay and protection apply to both
videos ([ADR 0008](adr/0008-second-video-lane.md)). A third video has no input.

*Diagnostics* says when the vertical input is off while a destination expects it,
on while no destination takes it, waiting, or refusing the publisher. Two enabled
destinations cannot share one server and stream key: give the vertical video its
own stream on the platform.

The application cannot read where a plugin output sends, so while such an output
is active it keeps warning that it cannot be checked, and integrations see
`degraded`.

---

# Português

**Uma saída criada dentro do OBS vai direto para a plataforma**: não passa pelo
delay nem pela proteção. Para enviar a mesma imagem a várias plataformas, cadastre
cada uma em *Plataformas*. Para um canvas vertical, ligue *Configurações > Vídeo
vertical*, reabra o aplicativo, aponte a saída vertical do Aitum para
`rtmp://127.0.0.1:1936/live` e marque **Vídeo vertical** no destino.

Com o WebSocket do OBS conectado, o aplicativo avisa quando existe outra saída
transmitindo ou quando o OBS transmite para outro lugar. Ele só lê: não
interrompe nada no OBS. Nenhum desses plugins foi instalado ou testado com o
aplicativo.
