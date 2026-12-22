$ErrorActionPreference = 'Stop'
$ev = New-Item -ItemType Directory -Force "$env:RUNNER_TEMP/evidence"
function Say($m) { $m | Tee-Object -Append "$ev/log.txt"; $m >> $env:GITHUB_STEP_SUMMARY }
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes, System.Windows.Forms, System.Drawing
Add-Type @'
using System; using System.Text; using System.Collections.Generic; using System.Runtime.InteropServices;
public static class W {
  public delegate bool EnumProc(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] static extern bool EnumWindows(EnumProc p, IntPtr l);
  [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] static extern IntPtr SendMessageTimeout(IntPtr h, uint m, IntPtr w, IntPtr l, uint f, uint t, out IntPtr res);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  public class Win { public IntPtr H; public string Title; public uint Pid; public bool Visible; }
  public static List<Win> All() { var l = new List<Win>(); EnumWindows((h, _) => { var sb = new StringBuilder(256); GetWindowText(h, sb, 256); uint pid; GetWindowThreadProcessId(h, out pid); if (sb.Length > 0) l.Add(new Win { H = h, Title = sb.ToString(), Pid = pid, Visible = IsWindowVisible(h) }); return true; }, IntPtr.Zero); return l; }
  public static long Ping(IntPtr h) { var sw = System.Diagnostics.Stopwatch.StartNew(); IntPtr r; var ok = SendMessageTimeout(h, 0, IntPtr.Zero, IntPtr.Zero, 2, 5000, out r); return ok == IntPtr.Zero ? -1 : sw.ElapsedMilliseconds; }
}
'@
function Shot($name) {
  $b = [Windows.Forms.Screen]::PrimaryScreen.Bounds
  $bmp = [Drawing.Bitmap]::new($b.Width, $b.Height)
  [Drawing.Graphics]::FromImage($bmp).CopyFromScreen($b.Location, [Drawing.Point]::Empty, $b.Size)
  $bmp.Save("$ev/$name.png"); $bmp.Dispose()
}
function AppWindow { [W]::All() | Where-Object { $_.Title -eq 'Live Delay Controller' -and $_.Visible } | Select-Object -First 1 }
function UiaAll($win) {
  $root = [Windows.Automation.AutomationElement]::FromHandle($win.H)
  $root.FindAll([Windows.Automation.TreeScope]::Descendants, [Windows.Automation.Condition]::TrueCondition)
}
function UiaFind($win, $name, $type) {
  $root = [Windows.Automation.AutomationElement]::FromHandle($win.H)
  $c = New-Object Windows.Automation.AndCondition((New-Object Windows.Automation.PropertyCondition([Windows.Automation.AutomationElement]::NameProperty, $name)), (New-Object Windows.Automation.PropertyCondition([Windows.Automation.AutomationElement]::ControlTypeProperty, $type)))
  $root.FindFirst([Windows.Automation.TreeScope]::Descendants, $c)
}

# 1. the uploaded installer, exactly the approved bytes
$dir = New-Item -ItemType Directory -Force "$env:RUNNER_TEMP/draft"
gh release download v0.1.0-alpha.7 --repo $env:GITHUB_REPOSITORY --dir $dir --pattern '*-setup.exe' --clobber
$setup = Get-Item "$dir/*-setup.exe"
$hash = (Get-FileHash $setup).Hash.ToLower()
Say "installer: $($setup.Length) bytes, $hash"
if ($hash -ne 'e38941c64f83eafb53248899e54ada51a6608579059aabda73e5672dc0cf86c3' -or $setup.Length -ne 6745469) { throw 'not the approved installer' }
$wv = (Get-ItemProperty 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}').pv
Say "WebView2 runtime: $wv"
$key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\{6F0B8B0A-3C1E-4C57-9B8F-2D7C1B9A4E31}_is1'
if (Test-Path $key) { throw 'already installed here' }

# 2. install on the clean runner, default folder and entries
$run = Start-Process $setup.FullName -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART' -Wait -PassThru
if ($run.ExitCode) { throw "installer exit $($run.ExitCode)" }
$lnk = Get-ChildItem "$env:APPDATA\Microsoft\Windows\Start Menu\Programs" -Recurse -Filter 'Live Delay Controller.lnk' | Select-Object -First 1
if (-not $lnk) { throw 'no Start menu entry' }
Say "Start menu entry: $($lnk.Name)"
$exe = (New-Object -ComObject WScript.Shell).CreateShortcut($lnk.FullName).TargetPath
$ver = (& $exe -version | Out-String).Trim()
Say "installed executable: $ver, $((Get-FileHash $exe).Hash.ToLower())"
if ($ver -ne '0.1.0-alpha.7' -or (Get-FileHash $exe).Hash.ToLower() -ne '14c6973a9f1624a8a371dedca5099094b8848bbafbaa2f0ce0ef647ea439a2cc') { throw 'wrong executable' }

# 3. launch the way a user does
Start-Process explorer.exe $lnk.FullName
$deadline = (Get-Date).AddSeconds(60); $win = $null
while ((Get-Date) -lt $deadline -and -not $win) { Start-Sleep -Milliseconds 500; $win = AppWindow }
if (-not $win) { Shot 'no-window'; [W]::All() | Where-Object Visible | ForEach-Object { Say "visible window: '$($_.Title)'" }; throw 'no window from the Start menu' }
Start-Sleep -Seconds 5
$rect = New-Object W+RECT; [void][W]::GetWindowRect($win.H, [ref]$rect)
Say "window: visible, $($rect.R-$rect.L)x$($rect.B-$rect.T) at $($rect.L),$($rect.T), pid $($win.Pid)"
Shot 'window'

# 4. WebView2 started by the application
$procs = Get-CimInstance Win32_Process | Where-Object { $_.Name -eq 'msedgewebview2.exe' }
$mine = $procs | Where-Object { $_.CommandLine -match 'ldc|LiveDelay|webview2\\EBWebView' }
Say "msedgewebview2 processes: $($procs.Count); with the application's data folder: $(@($mine).Count)"
$ping = [W]::Ping($win.H); Say "window answers a message in $ping ms"

# 5. the rendered interface, read through UI Automation and not the DevTools target
$all = UiaAll $win
Say "UI Automation elements in the window: $($all.Count)"
$names = foreach ($e in $all) { $n = $e.Current.Name; if ($n) { "$($e.Current.ControlType.ProgrammaticName.Replace('ControlType.',''))|$n" } }
$names | Out-File "$ev/uia-names.txt"
$names | Select-Object -First 30 | ForEach-Object { Say "  $_" }
if ($all.Count -lt 10 -or -not ($names -match 'Window\|Bem-vindo') -or -not ($names -match 'Button\|Avançar')) { throw 'the window has no rendered interface' }
Say 'the welcome assistant is rendered and exposed to UI Automation (the page behind a modal dialog is not)'

# 6. interaction: skip the assistant, open About, read the version there
$t0 = Get-Date
$skip = UiaFind $win 'Pular' ([Windows.Automation.ControlType]::Button)
if (-not $skip) { throw 'no Skip button' }
$skip.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()
Start-Sleep -Seconds 2
$page = (UiaAll $win | ForEach-Object { $_.Current.Name } | Where-Object { $_ }) -join "`n"
if ($page -notmatch 'Visão geral' -or $page -notmatch '0\.1\.0-alpha\.7') { Shot 'after-skip'; $page | Out-File "$ev/uia-page.txt"; throw 'the overview page or the version is not shown after the assistant' }
Say 'after the assistant: the overview page and the version 0.1.0-alpha.7 are exposed'
$about = UiaFind $win 'Sobre' ([Windows.Automation.ControlType]::Button)
if (-not $about) { $about = UiaFind $win 'Sobre' ([Windows.Automation.ControlType]::Hyperlink) }
if (-not $about) { $about = UiaFind $win 'Sobre' ([Windows.Automation.ControlType]::ListItem) }
if (-not $about) { Shot 'no-about'; throw 'no About entry' }
$about.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()
Start-Sleep -Seconds 2
Shot 'about'
$after = (UiaAll $win | ForEach-Object { $_.Current.Name } | Where-Object { $_ }) -join "`n"
$after | Out-File "$ev/uia-about.txt"
if ($after -notmatch '0\.1\.0-alpha\.7') { throw 'About does not show the version' }
Say "assistant skipped and About opened by UI Automation in $([int]((Get-Date)-$t0).TotalSeconds) s; About shows 0.1.0-alpha.7; ping $([W]::Ping($win.H)) ms"

# 7. closing the window leaves the tray program running
$enginePid = $win.Pid
[void][W]::PostMessage($win.H, 0x0010, [IntPtr]::Zero, [IntPtr]::Zero) # WM_CLOSE
Start-Sleep -Seconds 4
$still = AppWindow
Shot 'after-close'
$alive = Get-Process -Id $enginePid -ErrorAction SilentlyContinue
$engines = @(Get-Process LiveDelayController -ErrorAction SilentlyContinue)
Say "after closing: visible window $(if ($still) { 'yes' } else { 'no' }); window process alive: $(if ($alive) { 'yes' } else { 'no' }); LiveDelayController processes: $($engines.Count)"
if ($engines.Count -lt 1) { throw 'nothing keeps running in the tray after closing the window' }
if ($still) { throw 'the window is still visible after closing' }
Say 'PASSED: the installed window rendered, answered, showed the version and went to the tray'
$engines | Stop-Process -Force
