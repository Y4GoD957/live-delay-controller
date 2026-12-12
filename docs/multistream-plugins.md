# OBS multistream plugins (Aitum Multistream and others)

Looked at: [Aitum Multistream](https://github.com/Aitum/obs-aitum-multistream),
[Aitum Vertical](https://github.com/Aitum/obs-vertical-canvas) and
[obs-multi-rtmp](https://github.com/sorayuki/obs-multi-rtmp), all GPL-2.0.
Their published pages do not specify how outputs are encoded or whether they can
target a custom local server, and **none was installed or tested** with this
application.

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
| Vertical or another resolution | A second canvas and encoder in OBS | **No** |

The local ingest accepts a single publisher, so a second OBS output cannot be
pointed at it while OBS's own stream is there: it is refused, which also prevents
duplicated or looped publishing. A second, delayed vertical stream would need a
second ingest, buffer and encoder; that does not exist.

If a vertical output must stay live, do not show anything in that canvas that a
stream sniper could use.

---

# Português

**Uma saída criada dentro do OBS vai direto para a plataforma**: não passa pelo
delay nem pela proteção. Para enviar a mesma imagem a várias plataformas, cadastre
cada uma em *Plataformas*. Uma saída vertical (Aitum Vertical) fica ao vivo.

Com o WebSocket do OBS conectado, o aplicativo avisa quando existe outra saída
transmitindo ou quando o OBS transmite para outro lugar. Ele só lê: não
interrompe nada no OBS. Nenhum desses plugins foi instalado ou testado com o
aplicativo.
