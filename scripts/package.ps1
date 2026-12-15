<#
.SYNOPSIS
Builds the Windows release files in dist\: portable ZIP, installer (when Inno
Setup 6 is available) and SHA-256 checksums. Nothing is signed or published.

.EXAMPLE
.\scripts\package.ps1 -Version 0.2.0-beta.1
#>
param(
    [Parameter(Mandatory)]
    [ValidatePattern('^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$')]
    [string]$Version,
    [switch]$RequireInstaller
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = (Resolve-Path "$PSScriptRoot\..").Path
$dist = Join-Path $root 'dist'
$work = Join-Path $root 'build'
$app = Join-Path $work 'app'
$resources = Join-Path $root 'cmd\ldc\rsrc_windows_amd64.syso'

foreach ($dir in $dist, $work) {
    if (Test-Path $dir) { Remove-Item -Recurse -Force $dir }
}
New-Item -ItemType Directory -Force $dist, $app | Out-Null

Push-Location $root
try {
    $env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'

    # icon, manifest and version information
    go run ./packaging/mkicon -dir $work
    Copy-Item packaging\winres.json $work
    $numbers = ($Version -split '-')[0] + '.0'
    go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --in "$work\winres.json" --out cmd\ldc\rsrc `
        --file-version $numbers --product-version $numbers

    go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$Version" -o "$app\LiveDelayController.exe" ./cmd/ldc

    # never ship a standard library other than the one pinned in go.mod
    $pinned = (Select-String -Path go.mod -Pattern '^toolchain (go\S+)').Matches[0].Groups[1].Value
    $built = ((go version "$app\LiveDelayController.exe") -split ' ')[-1]
    if ($built -ne $pinned) { throw "built with $built, go.mod pins $pinned" }
    Write-Host "built with $built"

    Copy-Item CHANGELOG.md $app
    # optional, for Stream Deck and Streamer.bot
    Copy-Item scripts\ldc-control.ps1, docs\integrations.md $app
    New-Item -ItemType Directory -Force "$app\streamerbot" | Out-Null
    Copy-Item plugins\streamerbot\*.cs "$app\streamerbot"

    # the user guide as one page that opens with a double click, pictures inside
    $guide = (ConvertFrom-Markdown -Path docs\first-use.pt-BR.md).Html
    $guide = [regex]::Replace($guide, 'src="(images/[^"]+\.png)"', {
        param($found)
        $picture = [Convert]::ToBase64String([IO.File]::ReadAllBytes((Join-Path $root "docs\$($found.Groups[1].Value)")))
        'src="data:image/png;base64,' + $picture + '"'
    })
    $page = '<!doctype html><html lang="pt-BR"><meta charset="utf-8"><title>Live Delay Controller: guia de uso</title>' +
        '<style>body{font:16px/1.6 "Segoe UI",sans-serif;max-width:46rem;margin:2rem auto;padding:0 1rem;color:#1a1d24}' +
        'img{max-width:100%;border:1px solid #ccd;border-radius:8px}table{border-collapse:collapse}' +
        'td,th{border:1px solid #ccd;padding:.4rem .6rem;text-align:left}code{background:#eef;padding:0 .2rem}</style>' + $guide
    Set-Content "$app\Guia-de-uso.html" $page -Encoding utf8

    # licenses of everything compiled into the executable
    $notices = [Collections.Generic.List[string]]::new()
    $notices.Add("Third-party software included in LiveDelayController.exe`n")
    $modules = @("Go standard library and runtime|$(go env GOROOT)") + (
        go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/ldc | Sort-Object -Unique)
    foreach ($module in $modules) {
        $name, $dir = $module -split '\|'
        $licenses = @(Get-ChildItem $dir -File | Where-Object Name -Match '^(LICENSE|COPYING|NOTICE)')
        # the WebView2 loader comes with its own license
        $licenses += @(Get-ChildItem $dir -Recurse -File -Filter LICENSE.txt | Where-Object FullName -Match 'webviewloader')
        if (-not $licenses) { throw "no license file found for $name" }
        $notices.Add("`n==== $name ====`n")
        foreach ($file in $licenses) { $notices.Add((Get-Content $file.FullName -Raw)) }
    }
    # the interface icons
    $notices.Add("`n==== Lucide icons ====`n")
    $notices.Add((Get-Content internal\web\static\lucide.LICENSE.txt -Raw))
    Set-Content "$app\THIRD_PARTY_NOTICES.txt" $notices

    # the optional Stream Deck plugin: inside the application, and a download of its own
    if (Get-Command npm -ErrorAction SilentlyContinue) {
        Push-Location plugins\streamdeck
        $env:LDC_VERSION = $Version
        try {
            npm ci --no-fund --no-audit
            npm run pack
        } finally {
            Remove-Item Env:LDC_VERSION
            Pop-Location
        }
        New-Item -ItemType Directory -Force "$app\streamdeck" | Out-Null
        Copy-Item plugins\streamdeck\dist\*.streamDeckPlugin "$app\streamdeck\LiveDelayController.streamDeckPlugin"
        Copy-Item plugins\streamdeck\dist\*.streamDeckPlugin "$dist\LiveDelayController-$Version.streamDeckPlugin"
    } elseif ($RequireInstaller) {
        throw 'npm was not found: the Stream Deck plugin cannot be built'
    } else {
        Write-Warning 'npm was not found: no Stream Deck plugin built'
    }

    Compress-Archive "$app\*" "$dist\LiveDelayController-$Version-portable.zip"

    $iscc = @(
        (Get-Command iscc -ErrorAction SilentlyContinue).Source
        "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
        "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
    ) | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
    if ($iscc) {
        & $iscc /Qp "/DVersion=$Version" "/DSourceDir=$app" "/DOutputDir=$dist" "/DIconFile=$work\icon.ico" packaging\installer.iss
    } elseif ($RequireInstaller) {
        throw 'Inno Setup 6 was not found'
    } else {
        Write-Warning 'Inno Setup 6 was not found: no installer built'
    }

    Get-ChildItem $dist -File | ForEach-Object {
        "$((Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower())  $($_.Name)"
    } | Set-Content "$dist\SHA256SUMS.txt"
    Get-ChildItem $dist | Select-Object Name, Length
}
finally {
    Pop-Location
    Remove-Item $resources -ErrorAction SilentlyContinue
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
}
