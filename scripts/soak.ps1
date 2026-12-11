# Runs stability steps of docs/stability.md in order, stopping at the first one
# that does not pass. Run it in a terminal of its own: nothing but the safety
# limits of the soak tool itself should end it.
#
#   .\scripts\soak.ps1 -Steps B,C
#   .\scripts\soak.ps1 -Steps B,C -Bin C:\path\to\LiveDelayController.exe
[CmdletBinding()]
param(
    [ValidateSet('A', 'B', 'C', 'D', 'E')]
    [string[]]$Steps = @('A', 'B', 'C'),
    # executable to test; built from this checkout when omitted
    [string]$Bin,
    [string]$Out = 'soak-results',
    # only report whether there are enough resources
    [switch]$Check
)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$options = @{
    A = '-duration', '5m', '-delays', '5,15', '-step', '20s'
    B = '-duration', '15m', '-delays', '30,60', '-step', '30s'
    C = '-duration', '30m', '-step', '45s'
    D = '-duration', '1h', '-delays', '30,60,120,300'
    E = '-duration', '3h', '-delays', '60,300,600'
}

foreach ($tool in 'go', 'ffmpeg') {
    if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) { throw "$tool is not on PATH" }
}
# resolve before changing directory
if ($Bin) { $Bin = (Resolve-Path -LiteralPath $Bin).Path }
$Out = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Out)

Push-Location $root
try {
    $soak = Join-Path $root 'bin\soak.exe'
    go build -o $soak ./tests/soak
    if ($LASTEXITCODE) { throw 'could not build the soak tool' }
    if (-not $Bin) {
        $Bin = Join-Path $root 'bin\ldc-soak.exe'
        go build -o $Bin ./cmd/ldc
        if ($LASTEXITCODE) { throw 'could not build the application' }
    }
    foreach ($step in $Steps) {
        $dir = Join-Path $Out $step
        $arguments = @('-bin', $Bin, '-out', $dir) + $options[$step]
        if ($Check) { $arguments += '-check' }
        Write-Host "`n=== step $step ===" -ForegroundColor Cyan
        & $soak @arguments
        if ($LASTEXITCODE) { throw "step $step did not pass (exit $LASTEXITCODE); see $dir" }
    }
    Write-Host "`nsteps $($Steps -join ', ') finished; reports in $Out" -ForegroundColor Green
}
finally {
    Pop-Location
}
