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
.\scripts\obs-validation.ps1 -Encoders amf -Size 2560x1440 -BitrateKbps 12000
.\scripts\obs-validation.ps1 -Vertical -Size 1280x720 -BitrateKbps 3000
#>
param(
    [string]$ObsInstall = 'C:\Program Files\obs-studio',
    [string]$WorkDir = (Join-Path $env:TEMP 'ldc-obs-portable'),
    [ValidateSet('x264', 'amf', 'nvenc', 'qsv')]
    [string[]]$Encoders = @('x264'),
    [ValidatePattern('^\d+x\d+$')]
    [string]$Size = '1920x1080',
    [int]$BitrateKbps = 6000,
    [int]$KeyframeSeconds = 2,
    [int]$BFrames = 2,
    # run two OBS instances, a landscape one and a portrait one for the second
    # video input, each from its own disposable copy
    [switch]$Vertical
)

$ErrorActionPreference = 'Stop'
if (-not (Test-Path (Join-Path $ObsInstall 'bin\64bit\obs64.exe'))) { throw "OBS not found in $ObsInstall" }

if (-not (Test-Path (Join-Path $WorkDir 'bin\64bit\obs64.exe'))) {
    Copy-Item $ObsInstall $WorkDir -Recurse
}
New-Item -ItemType File -Force (Join-Path $WorkDir 'portable_mode.txt') | Out-Null
$test = 'TestRealOBS'   # matches both OBS tests
if ($Vertical) {
    $second = "$WorkDir-vertical"
    if (-not (Test-Path (Join-Path $second 'bin\64bit\obs64.exe'))) { Copy-Item $ObsInstall $second -Recurse }
    New-Item -ItemType File -Force (Join-Path $second 'portable_mode.txt') | Out-Null
    $env:LDC_OBS_DIR_VERTICAL = $second
    $test = 'TestRealOBSHorizontalAndVertical'
}

$env:LDC_OBS_DIR = $WorkDir
$env:LDC_OBS_ENCODERS = $Encoders -join ','
$env:LDC_OBS_SIZE = $Size
$env:LDC_OBS_KBPS = $BitrateKbps
$env:LDC_OBS_KEYINT = $KeyframeSeconds
$env:LDC_OBS_BFRAMES = $BFrames
try {
    go test -v -count=1 -timeout 15m -run $test ./tests/e2e
    if ($LASTEXITCODE -ne 0) { throw 'OBS validation failed' }
} finally {
    Remove-Item Env:LDC_OBS_DIR_VERTICAL -ErrorAction SilentlyContinue
    Remove-Item Env:LDC_OBS_DIR, Env:LDC_OBS_ENCODERS, Env:LDC_OBS_SIZE, Env:LDC_OBS_KBPS, Env:LDC_OBS_KEYINT, Env:LDC_OBS_BFRAMES
}
