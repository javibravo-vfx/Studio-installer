# Locate... must not crash: opens the Open dialog from the app while it repaints and the GC runs
# hard (STINSTALLER_TEST_ACT), takes a screenshot, closes the dialog and checks the app is alive.
param([string]$Exe, [string]$Root, [string]$AppsRoot, [string]$Out, [string]$Act = "repaint-during-dialog", [string]$Title = "Where is 3D Lite Fast")
Add-Type -ReferencedAssemblies System.Drawing, System.Windows.Forms @"
using System; using System.Drawing; using System.Runtime.InteropServices; using System.Text;
public static class Dlg {
  public delegate bool EnumProc(IntPtr h, IntPtr p);
  [DllImport("user32.dll")] static extern bool EnumWindows(EnumProc f, IntPtr p);
  [DllImport("user32.dll")] static extern int GetWindowText(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
  public static IntPtr Find(string part) {
    IntPtr found = IntPtr.Zero;
    EnumWindows((h, p) => { var sb = new StringBuilder(512); GetWindowText(h, sb, 512);
      if (IsWindowVisible(h) && sb.ToString().Contains(part)) { found = h; return false; } return true; }, IntPtr.Zero);
    return found;
  }
  public static void Screen(string path) {
    var b = System.Windows.Forms.Screen.PrimaryScreen.Bounds;
    using (var bmp = new Bitmap(b.Width, b.Height)) {
      using (var g = Graphics.FromImage(bmp)) g.CopyFromScreen(b.Location, Point.Empty, b.Size);
      bmp.Save(path, System.Drawing.Imaging.ImageFormat.Png);
    }
  }
}
"@
$env:STINSTALLER_TEST_ACT = $Act
$p = Start-Process -FilePath $Exe -ArgumentList @("--root", $Root, "--apps-root", $AppsRoot, "--select", "3dlitefast") -PassThru
$dlg = [IntPtr]::Zero
for ($i = 0; $i -lt 40 -and $dlg -eq [IntPtr]::Zero; $i++) { Start-Sleep -Milliseconds 500; $dlg = [Dlg]::Find($Title) }
if ($dlg -eq [IntPtr]::Zero) { throw "the dialog '$Title' didn't open (exited: $($p.HasExited))" }
Start-Sleep -Seconds 6          # repainting + GC while the dialog is open
New-Item -ItemType Directory -Force -Path (Split-Path $Out) | Out-Null
[Dlg]::Screen($Out)
if ($p.HasExited) { throw "Studio Installer crashed with the dialog open (exit code $($p.ExitCode))" }
[Dlg]::PostMessage($dlg, 0x10, [IntPtr]::Zero, [IntPtr]::Zero) | Out-Null   # WM_CLOSE = Cancel
Start-Sleep -Seconds 4
if ($p.HasExited) { throw "Studio Installer crashed after the dialog closed (exit code $($p.ExitCode))" }
Stop-Process -Id $p.Id -Force
Write-Host "Dialog '$Title': opened, repainted, closed - app alive"
