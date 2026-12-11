# Troubleshooting

The log is `%APPDATA%\LiveDelayController\logs\ldc.log`, also shown on the *Logs*
page. It does not contain stream keys; read it before sharing it anyway.

| Symptom | What to check |
|---------|---------------|
| The application does not start | Another RTMP server, or another copy, using port 1935 or 8750. |
| No window | WebView2 runtime missing; the tray icon still works. |
| OBS: failed to connect to server | Application running; server exactly `rtmp://127.0.0.1:1935/live`. |
| A destination keeps reconnecting | Stream key, server address, *Test network*, upload bandwidth. The error is shown next to the destination. |
| Delay stays *buffering* | The buffer is still filling: it takes as long as the delay asked for. |
| Delay change takes seconds | It waits for a keyframe: set the interval to 2 s in OBS. |
| *Error*: memory limit cannot hold the delay | Raise the buffer limit in *Settings* or lower the bit rate. About 1 MB per second at 8 Mbps. |
| Protection shows only the transition screen | Normal while the delay accumulates. If it says *error*, see the warning; request the delay again once fixed. |
| Transition screen without your image or sound | The warning in the log says why: too detailed an image, or a sound with another sample rate or channel count. |
| A hotkey does nothing | *Hotkeys* page: conflicts and *Test hotkeys*. Programs running as administrator may receive the keys instead. |
| No notifications | Enabled in *Settings*; Windows "do not disturb" is off. |
| Stream dropped when the PC slept or the network failed | Expected: outputs reconnect, but the platform may have ended the broadcast. |

Versions after `0.1.0-alpha.3` have a *Diagnostics* page that checks OBS, the
ingest port, keyframe interval, memory, disk, WebView2, the credential store,
destinations and hotkeys, and builds a report with keys, passwords, names,
folders and server addresses removed. Nothing is sent anywhere.

## Reporting a problem

Give the version (*About*), Windows and OBS versions, encoder, resolution, bit
rate, what you did and the log lines around it. Never include a stream key.
