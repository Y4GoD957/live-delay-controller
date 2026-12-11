# Releasing, updating and signing

## Build the packages

```powershell
winget install JRSoftware.InnoSetup
.\scripts\package.ps1 -Version 0.1.0-alpha.1
```

`dist\` then holds the portable ZIP, the installer and `SHA256SUMS.txt`.

Write `docs/releases/<tag>.md` first. Pushing a tag `vX.Y.Z[-suffix]` runs `.github/workflows/release.yml`, which
repeats the tests, builds the same files and creates a **draft pre-release**.
Review and publish it by hand. Do not drop the pre-release mark until the
platforms in [compatibility](compatibility.md) have been validated.

## Installer

Per-user, no administrator rights. Start Menu entry; desktop icon and start with
Windows are optional. Chosen over NSIS and WiX because one short script covers
everything needed. Inno Setup is used only at build time.

- It refuses to install or uninstall while the application is open, so an update
  cannot cut a broadcast. Exit from the tray first.
- Updating keeps settings and stored keys.
- Uninstalling keeps them too unless you answer *yes* to deleting them.

The portable ZIP needs no installation. It uses the same per-user settings folder
as the installed version.

## Updates

Versions from `0.1.0-alpha.4` on update from *About > Updates*
([ADR 0005](adr/0005-graphical-updates.md)). The updater needs a release to carry
`LiveDelayController-<version>-setup.exe` and `SHA256SUMS.txt`, both exactly
under those names; otherwise it ignores the release.

By hand, which is the only way from `0.1.0-alpha.3` or earlier:

1. Stop streaming and choose *Exit* in the tray menu.
2. Download the new installer or ZIP from the repository's releases.
3. Compare `Get-FileHash <file>` with `SHA256SUMS.txt`.
4. Run the installer, or replace the files of the portable folder.

## Code signing

The files are **not signed**. Windows SmartScreen will warn about an unknown
publisher, and some antivirus products are suspicious of unsigned executables
(the WebView2 loader is loaded from memory, which can add to that). Signing needs
a paid certificate; this is a decision for the maintainer.

## Third-party software

`package.ps1` writes `THIRD_PARTY_NOTICES.txt` from the license files of the
modules compiled into the executable, and fails if one has none. All are
permissive licenses (MIT, BSD, ISC). The WebView2 runtime is part of Windows 11
and is not redistributed. The project itself has no license file yet.

## Publishing without GitHub Actions

The repository is public, so standard GitHub-hosted runners cost nothing, but a
tag push would still build different binaries and draft a second release. To
publish the files built and tested locally:

1. Build with `scripts/package.ps1 -Version <v> -RequireInstaller` and verify the
   files.
2. Make sure the commit to be tagged has `[skip ci]` in its message, which makes
   GitHub skip the workflows a push would start.
3. Push the commit and run
   `gh release create v<v> <files> --prerelease --target <commit> --notes-file docs/releases/v<v>.md`.
4. Check `gh run list` and confirm that nothing started.

A release published this way was built and tested on one machine only: say so in
its notes.

