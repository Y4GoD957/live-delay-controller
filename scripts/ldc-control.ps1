<#
.SYNOPSIS
Controls a running Live Delay Controller. For Stream Deck, Streamer.bot and
other automation.

.EXAMPLE
ldc-control.ps1 enable 60
ldc-control.ps1 disable
ldc-control.ps1 protect 120
ldc-control.ps1 set 45
ldc-control.ps1 destinations

.NOTES
Queries: status (everything about the delay), delay (seconds on air now),
protection (state), streaming and destinations.
#>
param(
    [Parameter(Mandatory)]
    [ValidateSet('enable', 'set', 'disable', 'toggle', 'increase', 'decrease', 'protect', 'unprotect', 'toggle-protection',
        'status', 'delay', 'protection', 'streaming', 'destinations')]
    [string]$Action,
    [ValidateRange(0, 3600)]
    [int]$Seconds = 0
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
    'delay' { (Get-Api delay).appliedSeconds; return }
    'protection' { (Get-Api delay).protection; return }
    'streaming' {
        $s = Get-Api status
        [pscustomobject]@{ obsPublishing = $s.ingest.publishing; outputsRunning = $s.outputsRunning; obsStreaming = $s.obs.streaming }
        return
    }
    'destinations' { (Get-Api platforms) | Select-Object name, enabled, state, lastError; return }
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
}[$Action]
$request = @{ Method = 'Post'; Uri = "$base/api/$route"; Headers = $headers }
if ($Action -eq 'set' -or ($Action -in 'enable', 'protect' -and $Seconds -gt 0)) { $request.Body = @{ seconds = $Seconds } | ConvertTo-Json }
Invoke-RestMethod @request
