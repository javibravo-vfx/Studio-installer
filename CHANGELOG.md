# Changelog — Studio Toolbar Installer

## 0.2.0
- **Rewritten in Go with plain Win32, like Photo Lite Fast**: the exe goes from 34 MB to about 7 MB, opens
  at once, no Python or Qt inside. Same look as Photo Lite Fast (dark bar, light-blue accent)
- Same features and the same files on the drive and on the PC as 0.1.0 — it picks up what 0.1.0 installed
- **Install from ZIP…** moved to the top bar, next to Check GitHub
- Release notes in the window: wrapped lines joined, the release's Install section left out
- A first install leaves no Rollback (there was nothing before it)
- Command line: `--zip a.zip,b.zip` installs release ZIPs on the drive (PCs without internet, scripts)
- The window can open on another drive: `StudioToolbarInstaller.exe --root D:\pipeline\studio-toolbar`
- 0.1.0 updates itself to this version from its banner

## 0.1.0
- First version: one window to install and update every Studio Toolbar
  - **Studio drive** (default `T:\.studio-toolbar`, or any folder): the shared library and the toolbars for
    3ds Max, Nuke, Maya, Houdini and Blender from their latest GitHub releases. Versions on the drive vs
    GitHub, newer ones ticked; **Update drive** installs them for the whole studio
  - Only the installer's own files are replaced or removed: your scripts in `max\tools`, HDRIs in `shared`…
    are never touched; Lookdev presets / charts you edited in `shared\lookdev` are kept
  - **Rollback** puts back the version before the last update (backup in `<drive>\.stinstaller\previous`);
    a lock stops two people updating at once; everything goes to `<drive>\.stinstaller\install.log`
  - **Install on this PC**: hooks the ticked toolbars into every version found here — 3ds Max 2024+ (startup
    script per version), Nuke (a marked block in `~\.nuke\init.py`), Maya 2022+ (module + shelf), Houdini 20+
    (package), Blender 4.2+ (local extensions repository on the drive, set up in the background) —
    and **Uninstall from this PC** takes out only what it added
  - **Install from ZIP**: release ZIPs downloaded on another machine, for PCs without internet
  - Downloads checked against GitHub's size and sha256; if the exe can't connect (a firewall by program),
    it tries again through Windows' `curl.exe`
  - Command line for a scheduled task: `--update`, `--install-local`, `--status`, `--root`, `--apps`
  - Updates itself when a new installer is released
