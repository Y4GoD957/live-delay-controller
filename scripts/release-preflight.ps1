<#
.SYNOPSIS
Refuses a release that could not be published correctly, before building it.

.DESCRIPTION
Run by the release workflow. -Source is a full clone checked out at the commit to
release; the notes come from this checkout, so they can be written after that
commit is frozen.
#>
param(
    [Parameter(Mandatory)][string]$Source,
    [Parameter(Mandatory)][string]$Version,
    [Parameter(Mandatory)][string]$Commit,
    [string]$ExecutableSha256,
    [switch]$Draft
)

$ErrorActionPreference = 'Stop'
function Assert-That([bool]$condition, [string]$message) { if (-not $condition) { throw "release refused: $message" } }

Assert-That ($Version -match '^\d+\.\d+\.\d+(-[A-Za-z]+\.\d+)?$') "'$Version' is not a version"
Assert-That ($Commit -cmatch '^[0-9a-f]{40}$') 'the commit must be given as its full 40 character hash'
Assert-That (-not $ExecutableSha256 -or $ExecutableSha256 -cmatch '^[0-9a-f]{64}$') 'the executable hash is not a SHA-256'
Assert-That (-not $Draft -or [bool]$ExecutableSha256) 'a draft needs the validated SHA-256 of the executable'

$notes = Join-Path $PSScriptRoot "..\docs\releases\v$Version.md"
Assert-That (Test-Path $notes) "there are no notes at docs/releases/v$Version.md"
$text = Get-Content $notes -Raw
Assert-That ($text.Contains("v$Version")) 'the notes do not name this version'
Assert-That ($text -notmatch '(?i)\(draft|not published') 'the notes still call themselves a draft'

Assert-That ((git -C $Source rev-parse HEAD) -eq $Commit) 'the checkout is not at the commit'
git -C $Source merge-base --is-ancestor $Commit origin/main
Assert-That ($LASTEXITCODE -eq 0) 'the commit is not reachable from main'
$tagged = git -C $Source rev-parse -q --verify "refs/tags/v$Version^{commit}"
Assert-That (-not $tagged -or $tagged -eq $Commit) "the tag v$Version already points to $tagged"
$global:LASTEXITCODE = 0
"preflight passed for $Version at $Commit"
