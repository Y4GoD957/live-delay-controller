<#
.SYNOPSIS
Validates the controller against the installed OBS Studio.

.DESCRIPTION
Copies OBS to a disposable portable folder, so your profiles, scenes and stream
settings are never touched, and runs the OBS end-to-end test with it. OBS plays
a generated video, captures no screen or audio device, and publishes only to
this computer. Needs Go and FFmpeg.

.EXAMPLE
.\scripts\obs-validation.ps1 -Encoders x264,amf
#>
param(
    [string]$ObsInstall = 'C:\Program Files\obs-studio',
    [string]$WorkDir = (Join-Path $env:TEMP 'ldc-obs-portable'),
    [ValidateSet('x264', 'amf', 'nvenc', 'qsv')]
    [string[]]$Encoders = @('x264')
)

$ErrorActionPreference = 'Stop'
if (-not (Test-Path (Join-Path $ObsInstall 'bin\64bit\obs64.exe'))) { throw "OBS not found in $ObsInstall" }

if (-not (Test-Path (Join-Path $WorkDir 'bin\64bit\obs64.exe'))) {
    Copy-Item $ObsInstall $WorkDir -Recurse
}
New-Item -ItemType File -Force (Join-Path $WorkDir 'portable_mode.txt') | Out-Null

$env:LDC_OBS_DIR = $WorkDir
$env:LDC_OBS_ENCODERS = $Encoders -join ','
try {
    go test -v -count=1 -timeout 15m -run TestRealOBS ./tests/e2e   # matches both OBS tests
    if ($LASTEXITCODE -ne 0) { throw 'OBS validation failed' }
} finally {
    Remove-Item Env:LDC_OBS_DIR, Env:LDC_OBS_ENCODERS
}
