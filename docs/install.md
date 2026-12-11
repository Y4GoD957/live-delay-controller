# Install

Windows 10 or 11, 64-bit, with the Microsoft Edge WebView2 runtime (included in
Windows 11).

## Get the files

No account is needed. Download from the
[release page](https://github.com/Y4GoD957/live-delay-controller/releases/tag/v0.1.0-alpha.3):
the installer (`...-setup.exe`) or the portable ZIP. The *Source code* archives
are not the application.

## Check them

Optional. `SHA256SUMS.txt` lists the expected SHA-256 of each file. Windows does
not show it in its own windows; the free [7-Zip](https://www.7-zip.org/) does:
right click the file > *7-Zip* > *CRC SHA* > *SHA-256*. A matching hash shows the
download is intact; it does not replace a signature.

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
or replace the portable files. Updating from `0.1.0-alpha.1` or `0.1.0-alpha.2`
keeps settings, destinations and stored keys.

Versions after `0.1.0-alpha.3` can also do this from *About > Updates*: choose the
channel (experimental versions are opt-in), check, download and install. The
download is verified against the published SHA-256, and installing is refused
while OBS sends video, a broadcast is on or protection is armed. A portable copy
only tells you where the new version is. Uninstalling keeps settings and keys unless you
choose to delete them. For a portable copy,
`LiveDelayController.exe -remove-data` deletes them.

Next: [set up OBS](obs-setup.md).
