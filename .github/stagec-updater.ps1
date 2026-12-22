$ErrorActionPreference = 'Stop'
. "$PSScriptRoot/stagec-lib.ps1"
$a6 = 'https://github.com/Y4GoD957/live-delay-controller/releases/download/v0.1.0-alpha.6'
$dir = New-Item -ItemType Directory -Force "$env:RUNNER_TEMP/a6"
Invoke-WebRequest "$a6/LiveDelayController-0.1.0-alpha.6-setup.exe" -OutFile "$dir/setup6.exe"
Invoke-WebRequest "$a6/SHA256SUMS.txt" -OutFile "$dir/sums6.txt"
$h = (Get-FileHash "$dir/setup6.exe").Hash.ToLower()
if (-not (Select-String -Path "$dir/sums6.txt" -SimpleMatch $h)) { throw 'alpha.6 installer does not match its published checksum' }
Say "alpha.6 installer: $h"
$run = Start-Process "$dir/setup6.exe" -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART' -Wait -PassThru
if ($run.ExitCode) { throw "alpha.6 installer exit $($run.ExitCode)" }
$lnk = Get-ChildItem "$env:APPDATA\Microsoft\Windows\Start Menu\Programs" -Recurse -Filter 'Live Delay Controller.lnk' | Select-Object -First 1
$exe = (New-Object -ComObject WScript.Shell).CreateShortcut($lnk.FullName).TargetPath
Say "installed: $((& $exe -version | Out-String).Trim())"
Start-Process explorer.exe $lnk.FullName
$deadline = (Get-Date).AddSeconds(60); $win = $null
while ((Get-Date) -lt $deadline -and -not $win) { Start-Sleep -Milliseconds 500; $win = AppWindow }
if (-not $win) { Shot 'no-window'; throw 'no window' }
Start-Sleep -Seconds 4

# data to keep: a destination with a fake key, created through the local API of this installation
$cfg = Get-ChildItem $env:APPDATA, $env:LOCALAPPDATA -Recurse -Filter 'api-token' -ErrorAction SilentlyContinue | Select-Object -First 1
$conf = Join-Path $cfg.DirectoryName 'config.json'
$api = (Get-Content $conf -Raw | ConvertFrom-Json).apiAddress
$tok = (Get-Content $cfg.FullName -Raw).Trim()
$h = @{ Authorization = "Bearer $tok" }
$created = Invoke-RestMethod "http://$api/api/platforms" -Method Post -Headers $h -ContentType 'application/json' -Body (@{ name = 'kept-destination'; url = 'rtmp://127.0.0.1:19350/live'; streamKey = 'fake-key-not-real'; enabled = $false } | ConvertTo-Json)
Say "created a destination before updating: $($created.id)"
$beforeList = (Invoke-RestMethod "http://$api/api/platforms" -Headers $h)
$beforeCount = @($beforeList.platforms ?? $beforeList).Count

# the window: skip the assistant, open About
$skip = UiaFind $win 'Pular' ([Windows.Automation.ControlType]::Button)
if ($skip) { $skip.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke(); Start-Sleep 2 }
Shot 'a6-start'
$about = UiaFind $win 'Sobre' ([Windows.Automation.ControlType]::Button)
$about.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke(); Start-Sleep 2
Shot 'a6-about'

function ClickByName($name) {
  foreach ($t in 'Button', 'Hyperlink') {
    $e = UiaFind $win $name ([Windows.Automation.ControlType]::$t)
    if ($e) { $e.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke(); return $true }
  }
  $false
}
function PageText { (UiaAll $win | ForEach-Object { $_.Current.Name } | Where-Object { $_ }) -join ' | ' }

# stable channel (the default): alpha.7 must not be offered
if (-not (ClickByName 'Verificar atualizações')) { throw 'no check button' }
Start-Sleep -Seconds 8
$stable = PageText; Shot 'stable-check'
$stable | Out-File "$ev/stable-page.txt"
Say "stable channel: offers alpha.7? $(if ($stable -match 'alpha\.7') { 'YES' } else { 'no' })"
if ($stable -match 'alpha\.7') { throw 'the stable channel offers alpha.7' }

# the other channels
function ChooseChannel($label) {
  $combo = UiaFind $win 'Quais versões avisar' ([Windows.Automation.ControlType]::ComboBox)
  if (-not $combo) { throw 'no channel selector' }
  $combo.GetCurrentPattern([Windows.Automation.ExpandCollapsePattern]::Pattern).Expand(); Start-Sleep 1
  $items = $combo.FindAll([Windows.Automation.TreeScope]::Descendants, [Windows.Automation.Condition]::TrueCondition)
  Say "channel options: $((@($items | ForEach-Object { $_.Current.Name }) | Where-Object { $_ }) -join ' | ')"
  $it = $items | Where-Object { $_.Current.Name -eq $label } | Select-Object -First 1
  if (-not $it) { Shot 'no-option'; throw "no option $label" }
  $it.GetCurrentPattern([Windows.Automation.SelectionItemPattern]::Pattern).Select(); Start-Sleep 1
}
ChooseChannel 'Estáveis e beta'
if (-not (ClickByName 'Verificar atualizações')) { throw 'no check button (beta)' }
Start-Sleep -Seconds 8
$beta = PageText; Shot 'beta-check'
Say "beta channel: offers alpha.7? $(if ($beta -match 'alpha\.7') { 'YES' } else { 'no' })"
if ($beta -match 'alpha\.7') { throw 'the beta channel offers alpha.7' }

# experimental channel (alpha)
ChooseChannel 'Todas, incluindo alpha'
if (-not (ClickByName 'Verificar atualizações')) { throw 'no check button (experimental)' }
Start-Sleep -Seconds 8
$experimental = PageText; Shot 'experimental-check'
$experimental | Out-File "$ev/experimental-page.txt"
if ($experimental -notmatch 'alpha\.7') { throw 'the experimental channel does not offer alpha.7' }
Say 'experimental channel: offers 0.1.0-alpha.7'
if (-not (ClickByName 'Baixar')) { throw 'no download button' }
$deadline = (Get-Date).AddSeconds(90); $ready = $false
while ((Get-Date) -lt $deadline -and -not $ready) { Start-Sleep 2; $ready = [bool](UiaFind $win 'Instalar e fechar' ([Windows.Automation.ControlType]::Button)) }
Shot 'downloaded'
if (-not $ready) { throw 'the download did not finish' }
Say 'downloaded and checked against the published SHA-256 by the application'
[void](ClickByName 'Instalar e fechar')
Start-Sleep 2
# the confirmation dialog has its own button with the same name: invoke the one inside the dialog
$dlg = UiaAll $win | Where-Object { $_.Current.Name -eq 'Instalar e fechar' -and $_.Current.ControlType -eq [Windows.Automation.ControlType]::Button -and -not $_.Current.IsOffscreen -and $_.Current.IsEnabled } | Select-Object -Last 1
if ($dlg) { $dlg.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke() }
function DriveInstaller {
  foreach ($w in @([W]::All() | Where-Object { $_.Visible -and $_.Title -match 'Setup' })) {
    $root = [Windows.Automation.AutomationElement]::FromHandle($w.H)
    $buttons = $root.FindAll([Windows.Automation.TreeScope]::Descendants, (New-Object Windows.Automation.PropertyCondition([Windows.Automation.AutomationElement]::ControlTypeProperty, [Windows.Automation.ControlType]::Button)))
    $names = @($buttons | ForEach-Object { "$($_.Current.Name)/enabled=$($_.Current.IsEnabled)" })
    Say "installer window '$($w.Title)' buttons: $($names -join ', ')"
    foreach ($label in 'Finish', 'Install', 'Next', 'OK') {
      $btn = $buttons | Where-Object { $_.Current.IsEnabled -and ($_.Current.Name -replace '[&<> ]', '') -eq $label } | Select-Object -First 1
      if ($btn) {
        $h = [IntPtr]$btn.Current.NativeWindowHandle
        [void][W]::PostMessage($h, 0x00F5, [IntPtr]::Zero, [IntPtr]::Zero) # BM_CLICK
        Say "pressed $label"
        break
      }
    }
  }
}
$deadline = (Get-Date).AddSeconds(180); $v = ''
while ((Get-Date) -lt $deadline -and $v -ne '0.1.0-alpha.7') { Start-Sleep 3; DriveInstaller; try { $v = (& $exe -version | Out-String).Trim() } catch { $v = '' } }
Say "version after the update: $v"
if ($v -ne '0.1.0-alpha.7') {
  Shot 'not-updated'
  Say ('processes: ' + ((Get-Process | Where-Object { $_.ProcessName -match 'setup|LiveDelay|unins|is-' } | ForEach-Object { "$($_.ProcessName)#$($_.Id)" }) -join ', '))
  [W]::All() | Where-Object Visible | ForEach-Object { Say "visible window: '$($_.Title)' pid $($_.Pid)" }
  throw 'not updated'
}
$sha = (Get-FileHash $exe).Hash.ToLower(); Say "executable after the update: $sha"
if ($sha -ne '14c6973a9f1624a8a371dedca5099094b8848bbafbaa2f0ce0ef647ea439a2cc') { throw 'wrong executable after the update' }

# the setup survived
Start-Sleep 8
$after = Get-ChildItem $env:APPDATA, $env:LOCALAPPDATA -Recurse -Filter 'api-token' -ErrorAction SilentlyContinue | Select-Object -First 1
$api2 = (Get-Content (Join-Path $after.DirectoryName 'config.json') -Raw | ConvertFrom-Json).apiAddress
$tok2 = (Get-Content $after.FullName -Raw).Trim()
$l2 = Invoke-RestMethod "http://$api2/api/platforms" -Headers @{ Authorization = "Bearer $tok2" }
$list = @($l2.platforms ?? $l2)
Say "destinations after: $($list.Count) (before $beforeCount); kept destination present: $([bool]($list | Where-Object name -eq 'kept-destination'))"
$kept = $list | Where-Object name -eq 'kept-destination'
if (-not $kept) { throw 'the destination was lost' }
Say "kept destination as returned (secrets are never returned): $($kept | ConvertTo-Json -Compress)"
if (($kept | ConvertTo-Json) -match 'fake-key-not-real') { throw 'the API returned the stream key' }
# the key itself: still in the credential store under the reference kept in the settings
$refs = cmdkey /list | Select-String 'LiveDelayController/'
Say "credential store entries of the application after the update: $(@($refs).Count)"
if (@($refs).Count -lt 1) { throw 'the stored key is gone' }
Say 'PASSED: public updater from alpha.6'
Get-Process LiveDelayController -ErrorAction SilentlyContinue | Stop-Process -Force
