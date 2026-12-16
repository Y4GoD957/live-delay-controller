# Releasing, updating and signing

## Build the packages

```powershell
winget install JRSoftware.InnoSetup
.\scripts\package.ps1 -Version 0.1.0-alpha.1
```

`dist\` then holds the portable ZIP, the installer and `SHA256SUMS.txt`.

## Release

Nothing is released by pushing a tag, and nothing is published without the
maintainer's authorization.

1. **Freeze** a commit reachable from `main`. Product changes after it mean a new
   candidate.
2. **Learn its executable hash**: run the *Release* workflow from any branch with
   the version and the full commit, leaving the hash and *create draft* empty. It
   tests, builds, scans and verifies, and writes the hashes in the run summary.
   Nothing is uploaded or created.
3. **Validate** that executable (stability, real OBS, upgrades).
4. **Write** `docs/releases/v<version>.md` and merge it into `main`. It may come
   after the freeze: the workflow reads the notes from the branch it runs on, and
   the source from the frozen commit.
5. **Draft**, once authorized: run the workflow from `main` with the version, the
   commit, the validated hash and *create draft*. It refuses a build whose
   executable differs, files that do not match each other, notes still marked as a
   draft, an existing release, or a tag pointing elsewhere.
6. **Publish** the draft by hand. GitHub then creates the tag at the commit.
7. **Check** what visitors get:
   `.\scripts\verify-release.ps1 -Version <v> -Commit <hash> -ExecutableSha256 <hash>`,
   and update an installed previous version through *About > Updates* on a
   throwaway machine.

Go records the commit and the version in the executable, so the same commit and
version give the same executable hash. Installer, ZIP and plugin hashes differ
from build to build; the workflow publishes the files it verified, without
building again. Keep the pre-release mark until the platforms in
[compatibility](compatibility.md) have been validated.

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

To publish the files built and tested locally:

1. Build with `scripts/package.ps1 -Version <v> -RequireInstaller` and verify the
   files.
2. Push the commit and run
   `gh release create v<v> <files> --prerelease --target <commit> --notes-file docs/releases/v<v>.md`.

A release published this way was built and tested on one machine only: say so in
its notes.

