# Studio Toolbar Installer — user guide

## Two places

| Where | What | Who does it |
| :--- | :--- | :--- |
| **Studio drive** — `T:\.studio-toolbar\` (or the folder you pick with **…**) | the toolbars themselves, one folder each: `shared`, `max`, `nuke`, `maya`, `houdini`, `blender` | once for the studio, by anyone who can write there |
| **This PC** | a small hook in each program so it loads the toolbar from the drive | once per PC and user |

Updating the drive updates every PC: each program picks up the new version the next time it starts the toolbar.

## The window

- **On the drive** — the version installed there (`—` if it isn't).
- **GitHub** — the latest release; `↑ 2.23.0` when it is newer. Newer ones come ticked.
- **This PC** — `✓` with the versions hooked (e.g. `✓ 2025 2026`), *not installed*, *points to another drive*, or *not on this PC* (the program isn't installed here).

Select an app to see its folder, who installed it and when, each hook on this PC and the release notes.

| Button | What it does |
| :--- | :--- |
| **Update drive** | downloads the ticked apps and installs them on the drive. A toolbar brings the shared library along when it's missing or old. |
| **Install on this PC** | hooks the ticked toolbars into this PC (if one isn't on the drive yet, it offers to install it there first). Restart the program after. |
| **Uninstall from this PC…** | removes only what the installer added; the drive is not touched. |
| **Rollback…** | the selected app on the drive goes back to the version before the last update (one level). |
| **Install from ZIP…** | release ZIPs you downloaded by hand (`StudioToolbar-max-2.22.0.zip`, `StudioToolbar-shared-main.zip`…) — for PCs without internet. |

## What "install on this PC" writes

| Program | File |
| :--- | :--- |
| 3ds Max 2024+ | `%LOCALAPPDATA%\Autodesk\3dsMax\<year> - 64bit\ENU\scripts\startup\StudioToolbar-max_Start.ms` (each version and language folder), pointing to the drive |
| Nuke | a marked block in `%USERPROFILE%\.nuke\init.py` with `nuke.pluginAddPath(<drive>/nuke)` — the rest of the file is left as it is (a line added by hand before is respected) |
| Maya 2022+ | `Documents\maya\modules\StudioToolbar.mod` + `Documents\maya\<year>\prefs\shelves\shelf_StudioToolbar.mel`. A Maya never opened has no prefs yet: open it once, then Install again for the shelf |
| Houdini 20+ | `Documents\houdini<version>\packages\StudioToolbar.json` |
| Blender 4.2+ | runs Blender in the background to add `<drive>\blender` as a local extensions repository and enable Studio Toolbar |

If the drive isn't `T:\.studio-toolbar`, the `STUDIO_TOOLBAR_ROOT` user variable is set so the toolbars find the shared library.

## Your files are safe

Each install leaves `.stinstaller.json` in the app's folder with the files it wrote. On the next update:

- files that came from the release are replaced, files no longer in it are removed;
- anything else in the folder (your scripts in `max\tools`, HDRIs and caches in `shared\lookdev`) is never touched;
- in `shared\lookdev` (presets, charts), a file you edited is kept — the window says so.

Everything replaced or removed is copied first to `<drive>\.stinstaller\previous\<app>\` (that's what Rollback uses).
A lock (`<drive>\.stinstaller\lock`) stops two people updating at once. Log: `<drive>\.stinstaller\install.log`.

## No internet / firewall

- The installer downloads from `api.github.com` and `github.com`. If Python can't connect but Windows can
  (a firewall that only lets some programs out), it retries through `curl.exe`, built into Windows 10 / 11.
- No internet at all: download the release ZIPs on another machine and use **Install from ZIP…**.
- Test from a `cmd`: `curl -I https://api.github.com/repos/javibravo-vfx/StudioToolbar-max/releases/latest` → `HTTP/1.1 200`.

## Command line (scheduled task)

```
StudioToolbarInstaller.exe --update                  updates every app already on the drive
StudioToolbarInstaller.exe --update --apps max,nuke  only these
StudioToolbarInstaller.exe --install-local           hooks every toolbar on the drive into this PC
StudioToolbarInstaller.exe --status                  versions on the drive, GitHub and this PC
--root "D:\pipeline\studio-toolbar"                  another drive folder (default: the one saved in the window)
```

Windows Task Scheduler ▸ Create Basic Task ▸ daily ▸ *Start a program*: `StudioToolbarInstaller.exe`,
arguments `--update`. The result goes to `<drive>\.stinstaller\install.log`.

## Development

```
pip install "PySide6-Essentials==6.8.*"
python run.py                                         # the window, from source
QT_QPA_PLATFORM=offscreen python tests/test_installer.py [screenshot folder]
```

The apps it knows are in `stinstaller/apps.py` (repo, drive folder, zip layout). GitHub Actions runs the
tests on Linux and Windows and builds the exe on every push; a push to `main` with a new `VERSION`
(`stinstaller/__init__.py`) publishes the release.
