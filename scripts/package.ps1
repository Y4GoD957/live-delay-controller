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

    Copy-Item README.md, CHANGELOG.md, scripts\ldc-control.ps1, config\config.example.json $app
    Copy-Item docs\install.md "$app\INSTALL.md"
    Copy-Item docs\obs-setup.md, docs\troubleshooting.md, docs\integrations.md $app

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
