<#
.SYNOPSIS
Controls a running Live Delay Controller. For Stream Deck, Streamer.bot and
other automation.

.EXAMPLE
ldc-control.ps1 enable 60
ldc-control.ps1 disable
ldc-control.ps1 protect 120
ldc-control.ps1 set 45
ldc-control.ps1 preset 60
ldc-control.ps1 preset -Preset Ranked
ldc-control.ps1 destinations
ldc-control.ps1 disable -RemoveProtection
ldc-control.ps1 change-protection 60 -RemoveProtection

.NOTES
While protection is on, no command shortens the delay by itself: 'set',
'disable', 'toggle', 'decrease', 'preset' and 'protect' with fewer seconds are
refused. Removing or lowering protection is 'unprotect', or -RemoveProtection
with 'disable' or 'change-protection'.

Queries: status (everything about the delay), delay (seconds on air now),
protection (state), state (the integration state), streaming and destinations.
A preset is chosen by name with -Preset, or as the first preset of a duration.
#>
param(
    [Parameter(Mandatory)]
    [ValidateSet('enable', 'set', 'disable', 'toggle', 'increase', 'decrease', 'protect', 'unprotect', 'toggle-protection',
        'change-protection', 'preset', 'show', 'hide', 'status', 'state', 'delay', 'protection', 'streaming', 'destinations')]
    [string]$Action,
    [ValidateRange(0, 3600)]
    [int]$Seconds = 0,
    [string]$Preset,
    [switch]$RemoveProtection
)

$ErrorActionPreference = 'Stop'

$base = if ($env:LDC_API_URL) { $env:LDC_API_URL } else { 'http://127.0.0.1:8750' }
# the token is only ever sent to this computer
if (([uri]$base).Host -notin '127.0.0.1', 'localhost') { throw 'LDC_API_URL must point to localhost' }

$token = $env:LDC_TOKEN
if (-not $token) { $token = (Get-Content "$env:APPDATA\LiveDelayController\api-token").Trim() }
$headers = @{ Authorization = "Bearer $token" }

function Get-Api($path) { Invoke-RestMethod "$base/api/$path" -Headers $headers }

switch ($Action) {
    'status' { Get-Api delay; return }
    'state' { (Get-Api integration/state).state; return }
    'delay' { (Get-Api delay).appliedSeconds; return }
    'protection' { (Get-Api delay).protection; return }
    'streaming' {
        $s = Get-Api status
        [pscustomobject]@{ obsPublishing = $s.ingest.publishing; outputsRunning = $s.outputsRunning; obsStreaming = $s.obs.streaming }
        return
    }
    'destinations' { (Get-Api platforms) | Select-Object name, enabled, state, lastError; return }
}

if ($Action -in 'preset', 'show', 'hide') {
    $command = @{ preset = 'delay.preset'; show = 'window.show'; hide = 'window.hide' }[$Action]
    $body = @{}
    if ($Action -eq 'preset') {
        if (-not $Preset) {
            $Preset = (Get-Api presets).presets | Where-Object seconds -EQ $Seconds | Select-Object -First 1 -ExpandProperty id
        }
        if (-not $Preset) { throw 'no such preset: give -Preset with its name, or the seconds of one' }
        $body.preset = $Preset
    }
    Invoke-RestMethod -Method Post -Uri "$base/api/commands/$command" -Headers $headers -Body ($body | ConvertTo-Json)
    return
}

$route = @{
    'enable'            = 'delay/enable'
    'set'               = 'delay/set'
    'disable'           = 'delay/disable'
    'toggle'            = 'delay/toggle'
    'increase'          = 'delay/increase'
    'decrease'          = 'delay/decrease'
    'protect'           = 'protection/enable'
    'unprotect'         = 'protection/disable'
    'toggle-protection' = 'protection/toggle'
    'change-protection' = 'protection/change'
}[$Action]
$request = @{ Method = 'Post'; Uri = "$base/api/$route"; Headers = $headers }
if ($Action -eq 'set' -or ($Action -in 'enable', 'protect' -and $Seconds -gt 0)) { $request.Body = @{ seconds = $Seconds } | ConvertTo-Json }
if ($Action -eq 'disable' -and $RemoveProtection) { $request.Body = @{ confirm = $true } | ConvertTo-Json }
if ($Action -eq 'change-protection') { $request.Body = @{ seconds = $Seconds; confirm = [bool]$RemoveProtection } | ConvertTo-Json }
Invoke-RestMethod @request
