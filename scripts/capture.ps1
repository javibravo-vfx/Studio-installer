# Opens the real exe on the Windows runner and saves a screenshot of its window (PrintWindow).
param([string]$Exe, [string]$Root, [string]$AppsRoot, [string]$Out, [string]$Select = "", [int]$Wait = 15)
Add-Type -ReferencedAssemblies System.Drawing @"
using System; using System.Drawing; using System.Runtime.InteropServices;
public static class Shot {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [DllImport("user32.dll")] static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] static extern bool PrintWindow(IntPtr h, IntPtr dc, uint f);
  [DllImport("user32.dll")] static extern bool SetForegroundWindow(IntPtr h);
  public static void Save(IntPtr h, string path) {
    SetForegroundWindow(h);
    RECT r; GetWindowRect(h, out r);
    using (var bmp = new Bitmap(r.R - r.L, r.B - r.T)) {
      using (var g = Graphics.FromImage(bmp)) { IntPtr dc = g.GetHdc(); PrintWindow(h, dc, 2); g.ReleaseHdc(dc); }
      bmp.Save(path, System.Drawing.Imaging.ImageFormat.Png);
    }
  }
}
"@
$args2 = @("--root", $Root, "--apps-root", $AppsRoot)
if ($Select) { $args2 += @("--select", $Select) }
$p = Start-Process -FilePath $Exe -ArgumentList $args2 -PassThru
$h = [IntPtr]::Zero
for ($i = 0; $i -lt 40 -and $h -eq [IntPtr]::Zero; $i++) { Start-Sleep -Milliseconds 500; $p.Refresh(); $h = $p.MainWindowHandle }
if ($h -eq [IntPtr]::Zero) { throw "no window" }
Start-Sleep -Seconds $Wait
New-Item -ItemType Directory -Force -Path (Split-Path $Out) | Out-Null
[Shot]::Save($h, $Out)
Stop-Process -Id $p.Id -Force
Write-Host "saved $Out"
