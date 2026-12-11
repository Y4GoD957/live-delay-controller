# Install

Windows 10 or 11, 64-bit, with the Microsoft Edge WebView2 runtime (included in
Windows 11).

## Get the files

Open the project's **Releases** page (if the repository is private, sign in with
an account that has access), or run:

```powershell
gh release download v0.1.0-alpha.2 --repo Y4GoD957/live-delay-controller --dir ldc
```

## Check them

```powershell
Get-FileHash ldc\LiveDelayController-* -Algorithm SHA256
Get-Content ldc\SHA256SUMS.txt
```

The hashes must match. They show the download is intact; they do not replace a
signature.

Without a terminal, follow the Portuguese [user guide](first-use.pt-BR.md),
installed with the application.

## Windows warning

The files are not code signed, so SmartScreen shows *Windows protected your PC*
with an unknown publisher. After checking the hash, *More info > Run anyway* runs
it. Some antivirus products distrust unsigned programs; if one blocks the file,
do not disable it: report the detection.

## Installer or portable

- **Installer** (`...-setup.exe`): per user, no administrator rights, Start Menu
  entry, optional desktop icon and start with Windows.
- **Portable** (`...-portable.zip`): extract anywhere and run
  `LiveDelayController.exe`.

Both keep settings in `%APPDATA%\LiveDelayController` and stream keys in the
Windows Credential Manager.

## Update and remove

Stop streaming and choose *Exit* in the tray first; then run the new installer,
or replace the portable files. Updating from `0.1.0-alpha.1` keeps settings,
destinations and stored keys. Uninstalling keeps settings and keys unless you
choose to delete them. For a portable copy,
`LiveDelayController.exe -remove-data` deletes them.

Next: [set up OBS](obs-setup.md).
