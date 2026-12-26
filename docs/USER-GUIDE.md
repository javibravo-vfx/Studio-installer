# Studio Installer — user guide

## App catalogue (0.6.2 and later)

The installed app list is refreshed when Studio Installer checks for updates. The owner manages the catalogue in the private Studio-Updates repository's `apps.json`. Public apps use their GitHub releases; a private app installs and updates directly when this PC has private update access (gear menu › Import private update access…); without it, it installs from its ZIP. No GitHub login is required. Retired apps remain installed but receive no updates; the last known inventory is kept when the service is offline. See [distribution setup](../distribution/README.md).

## Native 3ds Max plug-ins on this PC (0.6.3+)

Select a native plug-in such as Overscan Modifier or Studio Outliner under Tools for 3ds Max. Tick which compatible Max releases should load it. Changes apply immediately to the selected plug-in when its package is already on the drive, or are saved for first installation; Apply to 3ds Max shows up when a change is pending. Untick all to remove only the managed local copy. Close 3ds Max first and restart after a change. The shared package, other PCs, toolbar hooks, and other plug-ins are not changed. Existing version-specific choices persist when the package is updated or rolled back. A manually installed package is never replaced. For Overscan Modifier, move previously installed standalone .dlm files out of the Max plug-ins directories before enabling the managed copy. Other plug-in search paths must also not contain a duplicate.

## Where things go

| Where | What | Who does it |
| :--- | :--- | :--- |
| **Studio drive** — `T:\.studio-toolbar\` (click the path above the Studio Toolbars list to pick another folder) | the toolbars themselves, one folder each: `shared`, `max`, `nuke`, `maya`, `houdini`, `blender` — plus `addons` (add-ons, gear menu › Install add-on from a ZIP…) and `scripts` (your own scripts, never touched) | once for the studio, by anyone who can write there |
| **This PC** — the programs | a small hook in each program so it loads the toolbar from the drive | once per PC and user |
| **This PC** — the apps folder, `%LOCALAPPDATA%\Programs\StudioTools\` (click it above the Apps list to change it) | VFX Explorer, Photo Lite Fast, 3D Lite Fast — one folder each, side by side, plus Start menu ▸ Studio Tools | once per PC and user |

The apps go on each PC, not on the drive, because they keep their data (settings, workspaces, caches) next to
their exe. They update themselves as well; the window shows the version they really have.
The installer finds an app by its exe in its folder (`<apps folder>\VFXExplorer\VFXExplorer.exe`…) — portable
apps have no other record. If you already have one somewhere else, select it and click **Locate…** in its
details: pick its exe and from then on it is updated right there (**Use the apps folder** forgets it). If all
three are side by side in one folder, you can instead point the apps folder at it.

Updating the drive updates every PC: each program picks up the new version the next time it starts the toolbar.

## The window

- **On the drive / On this PC** — the version installed (`—` if it isn't).
- **Latest** — the latest release; `↑ 2.23.0` when it is newer. Newer ones come ticked.
- **This PC** — for a toolbar: `✓` with the versions hooked (e.g. `✓ 2025 2026`), *found … · not hooked*, *points to another drive*, or *not on this PC* (the program isn't installed here). For an app: installed (Start menu ▸ Studio Tools) or *open now*.

Select an app to see its folder, who installed it and when, each hook on this PC and the release notes.

Under **THIS PC** every version of the program found here has a tick. Untick a version (e.g. Maya 2025) to leave it without the toolbar: its hook comes out right away, and Hook on this PC / the automatic hooking after an update leave it out. Tick it again to hook it. A hook added by hand is never deleted: 3ds Max's is renamed to `.disabled`, Nuke's line is commented out (asked first).

| Button | What it does |
| :--- | :--- |
| **Install / Update** | says what it will do with the ticked ones — Install, Update, Install + update, or Reinstall when they are up to date. It downloads toolbars to the drive (a toolbar brings the shared library along when it's missing or old), apps to this PC. |
| **Hook on this PC** | hooks the ticked toolbars into this PC's programs (if one isn't on the drive yet, it offers to install it there first) — restart the program after. The first installation does it by itself. |
| **Uninstall from this PC…** | removes only what the installer added; the drive is not touched, and the apps' data stays. |
| **Rollback…** | the selected one goes back to the version before the last update (one level). |
| **Install x.y / Update to x.y** (an app's details) | only that app, ticked or not. |
| **Install from ZIP… / Update from ZIP…** (an app's details) | that app from its release ZIP downloaded by hand on another machine (`StudioToolbar-max-2.22.0.zip`, `VFXExplorer_0.69.3_Windows_x64_Portable.zip`…) — for PCs without internet. It is highlighted when GitHub can't be reached. |
| **Open** (an app's details) | starts the app. |
| **Locate…** (an app's details) | picks the exe of a copy you already have; it is updated there from then on. |

An app that is open is left alone: close it, then Update / Uninstall / Rollback.

## What "Hook on this PC" writes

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

- The installer downloads from `api.github.com` and `github.com`. If it can't connect but Windows can
  (a firewall that only lets some programs out), it retries through `curl.exe`, built into Windows 10 / 11.
- No internet at all: download the release ZIP on another machine, select the app and use **Install from ZIP…**.
- Test from a `cmd`: `curl -I https://api.github.com/repos/javibravo-vfx/StudioToolbar-max/releases/latest` → `HTTP/1.1 200`.

## Command line (scheduled task)

```
StudioInstaller.exe --update                  updates everything already installed (drive + this PC's apps)
StudioInstaller.exe --update --apps max,nuke  only these
StudioInstaller.exe --install-local           hooks every toolbar on the drive into this PC
StudioInstaller.exe --status                  versions on the drive, GitHub and this PC
StudioInstaller.exe --zip StudioToolbar-max-2.22.0.zip   release ZIPs downloaded by hand
--apps vfxexplorer,photolitefast,3dlitefast,shared,max,nuke,maya,houdini,blender   only these
--apps-root "D:\Tools"                                this PC's apps folder (default: the one saved in the window)
--root "D:\pipeline\studio-toolbar"                  another drive folder (default: the one saved in the window);
                                                     with no other option, the window opens on it
```

Windows Task Scheduler ▸ Create Basic Task ▸ daily ▸ *Start a program*: `StudioInstaller.exe`,
arguments `--update`. The result goes to `<drive>\.stinstaller\install.log`.

## Development

Go 1.23+, no dependencies — plain Win32 / GDI like Photo Lite Fast.

```
go test ./app                                         # drive install / update / rollback, this-PC hooks, versions
python3 scripts/build_resources.py                    # icon, manifest, version → app/resource_windows_amd64.syso (needs clang)
GOOS=windows go build -trimpath -ldflags="-s -w -H windowsgui" -o StudioInstaller.exe ./app
```

The apps it knows are in `app/apps.go` (repo, folder, zip layout, drive or PC). GitHub Actions runs the tests, builds
the exe, runs it on Windows (a ZIP install, updates from GitHub, `--status`) and commits a screenshot of the
real window to `docs/screenshot.png`; a push to `main` with a new `app/VERSION` publishes the release.

### Private add-on updates

With a private access file (gear menu › Import private update access…), private apps install and update with the same buttons as public ones. No GitHub login is required, and existing tools work offline. Manual ZIP installation and rollback are still available. See [private distribution setup](../distribution/README.md).
