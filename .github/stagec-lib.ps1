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
  [DllImport("user32.dll")] static extern bool EnumChildWindows(IntPtr p, EnumProc cb, IntPtr l);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] static extern int GetClassName(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] static extern bool IsWindowEnabled(IntPtr h);
  public static List<string> Buttons(IntPtr parent) { var l = new List<string>(); EnumChildWindows(parent, (h, _) => { var c = new StringBuilder(64); GetClassName(h, c, 64); if (c.ToString() == "TNewButton" || c.ToString() == "Button") { var t = new StringBuilder(128); GetWindowText(h, t, 128); l.Add(h.ToInt64() + "|" + t + "|" + IsWindowEnabled(h)); } return true; }, IntPtr.Zero); return l; }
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

