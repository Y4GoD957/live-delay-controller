<#
.SYNOPSIS
Controls a running Live Delay Controller. For Stream Deck, Streamer.bot and
other automation.

.EXAMPLE
ldc-control.ps1 enable 60
ldc-control.ps1 disable
ldc-control.ps1 protect 120
ldc-control.ps1 status
#>
param(
    [Parameter(Mandatory)]
    [ValidateSet('enable', 'disable', 'toggle', 'increase', 'decrease', 'protect', 'unprotect', 'toggle-protection', 'status')]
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

if ($Action -eq 'status') {
    Invoke-RestMethod "$base/api/delay" -Headers $headers
    return
}

$route = @{
    'enable'            = 'delay/enable'
    'disable'           = 'delay/disable'
    'toggle'            = 'delay/toggle'
    'increase'          = 'delay/increase'
    'decrease'          = 'delay/decrease'
    'protect'           = 'protection/enable'
    'unprotect'         = 'protection/disable'
    'toggle-protection' = 'protection/toggle'
}[$Action]
$request = @{ Method = 'Post'; Uri = "$base/api/$route"; Headers = $headers }
if ($Action -in 'enable', 'protect' -and $Seconds -gt 0) { $request.Body = @{ seconds = $Seconds } | ConvertTo-Json }
Invoke-RestMethod @request
