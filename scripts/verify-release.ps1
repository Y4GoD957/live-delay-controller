<#
.SYNOPSIS
Checks a published release the way a visitor without an account gets it.

.DESCRIPTION
Confirms the release is public and marked as a pre-release, that its tag points
to the validated commit, downloads its files anonymously and runs
verify-package.ps1 on them. Changes nothing.

.EXAMPLE
.\scripts\verify-release.ps1 -Version 0.1.0-alpha.6 -Commit 7225e7473b71f2dd870c1f1c82c3acddcb16d733 -ExecutableSha256 569a7508af244cabb6759c0111cb84f14f0ac4de15f10194348f7acd51143ad5
#>
param(
    [Parameter(Mandatory)][string]$Version,
    [Parameter(Mandatory)][ValidatePattern('^[0-9a-f]{40}$')][string]$Commit,
    [Parameter(Mandatory)][ValidatePattern('^[0-9a-f]{64}$')][string]$ExecutableSha256,
    [string]$Repository = 'Y4GoD957/live-delay-controller'
)

$ErrorActionPreference = 'Stop'
$api = "https://api.github.com/repos/$Repository"
$release = Invoke-RestMethod "$api/releases/tags/v$Version"
if ($release.draft) { throw 'the release is a draft' }
if (-not $release.prerelease) { throw 'the release is not marked as a pre-release' }
$ref = (Invoke-RestMethod "$api/git/ref/tags/v$Version").object
if ($ref.type -eq 'tag') { $ref = (Invoke-RestMethod $ref.url).object } # annotated
if ($ref.sha -ne $Commit) { throw "the tag points to $($ref.sha), expected $Commit" }

$dir = Join-Path ([IO.Path]::GetTempPath()) "ldc-release-$PID"
New-Item -ItemType Directory -Force $dir | Out-Null
try {
    foreach ($asset in $release.assets) {
        Invoke-WebRequest $asset.browser_download_url -OutFile (Join-Path $dir $asset.name)
    }
    & "$PSScriptRoot\verify-package.ps1" -Dist $dir -Version $Version -ExecutableSha256 $ExecutableSha256
    "public release v$Version at $Commit"
} finally {
    Remove-Item $dir -Recurse -Force -ErrorAction SilentlyContinue
}
