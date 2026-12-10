# Manual checklist: startup, tray and notifications

Automated tests cover the registry entry, the notification rules and settings.
These checks need a person, because they involve logging off or looking at the
screen. Record the version, the date and the result of each line.

## Startup (installed and portable)

- [ ] Enable "start with Windows", log off and on: the tray icon appears, no
      window opens, and only one `ldc.exe` process exists.
- [ ] Same after restarting Windows.
- [ ] Portable: move the folder, start it once, confirm the checkbox shows the
      entry as disabled, and enable it again.
- [ ] Disable it, log off and on: the application does not start.
- [ ] Uninstall with startup enabled: nothing starts at the next logon.

## Lifecycle

- [ ] Closing the window keeps the broadcast and the tray icon.
- [ ] Starting the application twice opens the window and no second engine.
- [ ] Exit while broadcasting asks for confirmation.
- [ ] After Exit, no `ldc.exe` process remains.
- [ ] Suspend and resume the computer: OBS and destinations reconnect.

## Notifications

Windows can hide notifications during full-screen games and with "do not
disturb" on. Check with it off.

- [ ] Delay on air, and back to live.
- [ ] Protection active.
- [ ] A destination server stopped, then started again.
- [ ] OBS stops streaming.
- [ ] Unchecking each group silences it.
