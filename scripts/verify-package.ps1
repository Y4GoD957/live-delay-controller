<#
.SYNOPSIS
Checks a set of release files before anyone can download them.

.DESCRIPTION
Fails unless the folder holds exactly the installer, the portable ZIP, the
Stream Deck plugin and SHA256SUMS.txt, the checksums match, the ZIP carries the
expected executable and the same plugin, and the plugin has the version of the
release. With -Install it also installs the installer into a temporary folder,
compares what it installed and uninstalls it: use that only on a throwaway
machine.

.EXAMPLE
.\scripts\verify-package.ps1 -Dist dist -Version 0.2.0-beta.1
#>
param(
    [Parameter(Mandatory)][string]$Dist,
    [Parameter(Mandatory)][string]$Version,
    # the validated executable; without it the one in the ZIP is the reference
    [ValidatePattern('^([0-9a-f]{64})?$')][string]$ExecutableSha256,
    [switch]$Install
)

$ErrorActionPreference = 'Stop'
$Dist = (Resolve-Path $Dist).Path

function Get-Sha256([string]$path) { (Get-FileHash $path -Algorithm SHA256).Hash.ToLower() }
function Assert-That([bool]$condition, [string]$message) { if (-not $condition) { throw "verification failed: $message" } }

$setup = "LiveDelayController-$Version-setup.exe"
$zip = "LiveDelayController-$Version-portable.zip"
$plugin = "LiveDelayController-$Version.streamDeckPlugin"
$expected = @($zip, $setup, $plugin, 'SHA256SUMS.txt') | Sort-Object
$found = @(Get-ChildItem $Dist -File | ForEach-Object Name) | Sort-Object
Assert-That (-not (Compare-Object $expected $found)) "files are $($found -join ', '), expected $($expected -join ', ')"

$listed = @{}
foreach ($line in Get-Content (Join-Path $Dist 'SHA256SUMS.txt') | Where-Object { $_ }) {
    $hash, $name = $line -split '\s+', 2
    $listed[$name] = $hash
}
Assert-That ($listed.Count -eq 3) "SHA256SUMS.txt lists $($listed.Count) files"
foreach ($name in $zip, $setup, $plugin) {
    Assert-That ($listed[$name] -eq (Get-Sha256 (Join-Path $Dist $name))) "checksum of $name"
}

$work = Join-Path ([IO.Path]::GetTempPath()) "ldc-verify-$PID"
Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
try {
    Expand-Archive (Join-Path $Dist $zip) "$work\zip"
    foreach ($name in 'LiveDelayController.exe', 'THIRD_PARTY_NOTICES.txt', 'Guia-de-uso.html', 'integrations.md', 'streamdeck\LiveDelayController.streamDeckPlugin') {
        Assert-That (Test-Path "$work\zip\$name") "$name is missing from the ZIP"
    }
    $exe = Get-Sha256 "$work\zip\LiveDelayController.exe"
    if ($ExecutableSha256) { Assert-That ($exe -eq $ExecutableSha256) "the executable is $exe, expected $ExecutableSha256" }
    Assert-That ((Get-Sha256 "$work\zip\streamdeck\LiveDelayController.streamDeckPlugin") -eq $listed[$plugin]) 'the ZIP and the download carry different plugins'

    # as plugins/streamdeck/build.mjs numbers it
    Assert-That ($Version -match '^(\d+\.\d+\.\d+)(?:-[A-Za-z]+\.(\d+))?$') "unexpected version $Version"
    $pluginVersion = "$($Matches[1]).$(if ($Matches[2]) { $Matches[2] } else { 9999 })"
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = [IO.Compression.ZipFile]::OpenRead((Join-Path $Dist $plugin))
    try {
        $entry = @($archive.Entries | Where-Object Name -EQ 'manifest.json')
        Assert-That ($entry.Count -eq 1) 'the plugin has no manifest'
        $reader = [IO.StreamReader]::new($entry[0].Open())
        $manifest = $reader.ReadToEnd() | ConvertFrom-Json
        $reader.Dispose()
    } finally { $archive.Dispose() }
    Assert-That ($manifest.Version -eq $pluginVersion) "the plugin is version $($manifest.Version), expected $pluginVersion"

    if ($Install) {
        $key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\{6F0B8B0A-3C1E-4C57-9B8F-2D7C1B9A4E31}_is1'
        Assert-That (-not (Test-Path $key)) 'the application is installed here; refusing to touch it'
        $target = "$work\installed"
        $silent = '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART'
        $run = Start-Process (Join-Path $Dist $setup) -ArgumentList ($silent + "/DIR=$target") -Wait -PassThru
        Assert-That ($run.ExitCode -eq 0) "the installer exited with $($run.ExitCode)"
        try {
            $installed = Get-Sha256 "$target\LiveDelayController.exe"
            Assert-That ($installed -eq $exe) "the installer puts $installed, the ZIP has $exe"
            $said = (& "$target\LiveDelayController.exe" -version | Out-String).Trim()
            Assert-That ($said -eq $Version) "the executable says version '$said'"
        } finally {
            Start-Process "$target\unins000.exe" -ArgumentList $silent -Wait
        }
    }
    "verified $Version, executable $exe$(if ($Install) { ', installer included' })"
} finally {
    # the uninstaller removes itself a moment after it returns
    Start-Sleep -Seconds 1
    Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
}
