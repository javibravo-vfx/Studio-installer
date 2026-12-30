# Changelog — Studio Installer

## 0.7.0

**Tools for Nuke**
- New section in the list, like *Tools for 3ds Max*: tools installed in the studio drive (`nuke\tools`) and loaded by the Studio
  Toolbar for Nuke when Nuke starts. Nothing is copied to each PC, and updating the toolbar leaves them alone.
- **Flare Lite Fast** is the first one: headlight flares and volumetric beams from the 3D camera and one Axis per light.
- They need Studio Toolbar for Nuke 0.8.0 or newer; the THIS PC column says so when it has to be updated.
- An add-on ZIP says which program it is for in its `addon.json` (`"host": "nuke"`; without it, 3ds Max).

## 0.6.7

- The window opens with the size and place it was left with, also maximized. If its monitor isn't there, it opens inside the one
  that is.

## 0.6.6

**Clearer list**
- Every row has its box. It is greyed out only when there is nothing to do with it on this PC (a private app without its key).
- "3ds Max plugins" is now **Tools for 3ds Max**, with no path next to it: there is no folder to choose, least of all Max's own
  `plugins`. The other two say what their folder is: *Studio drive* and *This PC*.
- A native plugin's details say where it is copied (`%APPDATA%\Autodesk\ApplicationPlugins`) and that Max's folder isn't touched.
- THIS PC shows the 3ds Max versions for every tool, also the ones the toolbar loads from the drive.
- Ticking a Max version applies by itself; the Apply button shows only when that couldn't be done (Max was open).
- Private apps can be reinstalled too, and a version newer than the published one is never replaced by it.

## 0.6.5

**Every button says what it does**
- The main button follows what is ticked: **Install** (not here yet), **Update** (newer version), **Install + update** (both) or
  **Reinstall** (up to date). With something to install or update, the ticked ones already up to date are left alone.
- **Hook on this PC** (was Install on this PC) is only for toolbars; apps install with Install. It and Uninstall are
  enabled only when there is something to hook or take out.
- Every app's details have their own **Install x.y** / **Update to x.y**, not only 3ds Max plugins.
- One name for the manual way: **Install from ZIP…** / **Update from ZIP…** (some places said Install from a file…).
- The status line tells installed from updated; the UPDATE column is now LATEST; apps no longer say "Not on the drive".
- *Install from ZIP…* and *Set update access…* in the list are links that do that.
- Removing a plugin also clears its rollback, which could only bring back part of it. A plugin taken off the drive but still on
  this PC shows as such.

## 0.6.4

**Private apps install directly with an access key**
- With private update access on this PC (gear menu), Max2ALL, DrivingLab, Studio Outliner and any other private app show
  their latest version and install from the window, also after removing them: no ZIP needed. Without it, still from the ZIP.
- **Install** / **Update to** button in every 3ds Max plugin's details, public ones too.
- Command line: `--update --apps addon-studiooutliner` also does the first installation when there is access.

## 0.6.3

**Native 3ds Max plug-ins: per-version selection**
- Select which installed Max releases should load each native plug-in, independently from the toolbar and from other plug-ins. Unticking all removes only this PC's managed package.
- Keep the shared ZIP/package and backups intact; scope each local ApplicationPlugins manifest to selected years, omit unreferenced version-specific modules, and preserve choices through updates and rollback.
- Overscan Modifier is available as a public package for Max 2025, 2026 and 2027. Standalone manually installed copies in Max's standard plug-in directories are not replaced.
- Close Max before installing or removing native plug-ins. Packages installed outside Studio Installer are not changed.

## 0.6.2

**Live app catalogue**
- Studio Installer reads its app list and public/private update channels from Studio-Updates. Add, retire or change access to supported apps without publishing a new Installer.
- New portable Windows apps and 3ds Max add-ons use the same ZIP packaging and rollback mechanisms; private first installation stays ZIP-only with authenticated updates.
- Retired installations stay on disk, with local removal and backup controls; they never receive automatic updates.
- Saved catalogue and built-in defaults keep public updates available if the catalogue service is offline. The app list scrolls as the collection grows.

## 0.6.1

**Private add-on updates**
- Installed commercial add-ons can use the normal Update button with an authorized private distribution service.
- Initial installation still uses ZIP; public updates, backups and rollback are unchanged.
- Import one private access file in Settings; Windows encrypts local access with DPAPI.
- Includes a private release mirror and authorization Worker template in distribution/. Access is opt-in; Gumroad license validation is not enabled yet.

## 0.6.0 — 3ds Max plugins in max\tools
- Plugins install in `max\tools\<name>` (with the toolbar's tools — TOOLS ▾), not `scripts\max`, which is only the
  user's scripts (SCRIPTS ▾). Install from ZIP… and Make it a plugin put them there
- When the window opens (and with the 3ds Max toolbar's update), plugins already in `scripts\max` or `addons\` move to
  `max\tools`; loose DrivingLab / Max2ALL become plugins there. Your scripts and folders without `addon.json` stay
- Updating the toolbar never touches the plugins in `max\tools` (only the toolbar's own files are replaced)
- Gear: *Open the 3ds Max tools folder* and *Open the 3ds Max scripts folder*

## 0.5.2
- DrivingLab recognized as `DrivingLab.ms` too (its name from 2.7.2; `STM_DrivingLab.ms` before)

## 0.5.1
- 3ds Max section recognizes plugins installed before Studio Installer knew them, with their version:
  - DrivingLab (STM_DrivingLab.ms) and Max2ALL (Max2ALL.ms / Max2ALL_Install.ms) lying loose in scripts\max, max\tools or scripts\ — shown as "x.y.z · loose"; "Make it a plugin" moves them to scripts\max\<name>\ with an addon.json (also done on the 3ds Max toolbar's update). The toolbar then lists them in SCRIPTS ▾ › Plugins, not in Your scripts.
  - Max2ALL installed on this PC by its own installer (3ds Max's user scripts\Max2ALL) and Studio Outliner installed by its Install.bat (ProgramData\Autodesk\ApplicationPlugins): THIS PC shows "✓ x.y.z · its own installer".
- A plugin folder's addon.json gives its version on the drive.

## 0.5.0
- **New section: 3ds Max** (between Studio Toolbars and Apps) — the plugins and scripts that don't come with the
  toolbar: **Max2ALL**, **DrivingLab**, **Studio Outliner**, each with its version on the drive and, when it's sold apart,
  **Install from ZIP…** / **Update from ZIP…** right on it (no need for the gear), *Open folder* and *Remove…*.
  Paid ones are never looked up on GitHub. Studio Outliner shows whether it's in this PC's ApplicationPlugins
- **One folder per program for scripts**: plugins go to `scripts\max\<name>` (a folder with `addon.json`) next to your
  own scripts — what the toolbar's new SCRIPTS ▾ lists. `scripts\blender · houdini · maya · nuke` for the others
- **Moves the 3.0 layout once** (with the 3ds Max toolbar's update): the plugins of `addons\` and the loose files /
  folders of `scripts\` go to `scripts\max\` — nothing deleted, a name already there gets ` (2)`, other programs'
  folders stay. Scripts left in `max\tools` go straight to `scripts\max\`
- Gear: *Install a plugin from a ZIP…* · *Open the 3ds Max scripts folder*
- The ZIP sold on Gumroad is the same one Studio Installer takes (Max2ALL: `addon.json` + its own `Max2ALL_Install.ms`
  for a PC without Studio Installer)

## 0.4.0
- **New studio drive layout** (for Studio Toolbar for 3ds Max 3.0): `addons\` for add-ons and `scripts\` for your own
  scripts, next to `max\` and `shared\`. Both are created when a toolbar is installed and never touched by updates
- **Your scripts move out of `max\tools`**: the first 3ds Max toolbar that keeps its own tools in `max\tools\<tool>\`
  moves every file and folder there that the installer didn't put (your scripts, DrivingLab…) to `scripts\`. Nothing is
  deleted; a name already taken in `scripts\` gets ` (2)`. The window and the install log say what moved. Toolbars
  from before 3.0 move nothing
- **Add-ons**: gear menu › *Install add-on from a ZIP…* installs Max2ALL, DrivingLab, Studio Outliner… from the ZIP you
  bought or were given (it has an `addon.json`) into `addons\<name>`. Installing a newer ZIP updates it, like the
  toolbars: files that left the add-on are removed, files you added next to it stay. `--zips` takes add-on ZIPs too
- **Plugin add-ons** (`"kind": "max-package"`, e.g. Studio Outliner): an Autodesk plugin package is only loaded from a
  PC's ApplicationPlugins folder, so *Install on this PC* for 3ds Max also copies every plugin add-on of the drive to
  `%APPDATA%\Autodesk\ApplicationPlugins\<add-on>` (no administrator needed) and keeps it in step with the drive —
  updated, or removed when it leaves the drive. Installing a plugin add-on from its ZIP does it on this PC right away.
  A folder of the same name installed by hand is left alone; *Uninstall from this PC* removes only the ones it copied
- Gear menu: *Open add-ons folder*, *Open scripts folder* and the add-ons on the drive with their versions

## 0.3.6
- **Shared library updates weren't always seen**: its version is a commit (e.g. `7e1bb4f`), and a commit that
  started with digits was compared as a number — `3abc123` after `7def456` looked older and the update was
  skipped (also when a toolbar brings the shared library along). Commits are now only compared as different / same

## 0.3.5
- **Choose the versions**: under THIS PC each version found (Maya 2025, Maya 2026, 3ds Max 2027…) has its own
  tick. Untick one and its hook comes out right away; Install on this PC and the automatic hooking leave it
  out from then on (kept in the settings). Tick it again to hook it
  - Maya: the module gets one MAYAVERSION line per ticked version; Nuke: the block in init.py checks the version
  - A hook added by hand: Max's is renamed to .disabled, Nuke's line is commented out — asked first

## 0.3.4
- **Check for updates didn't see a new version while GitHub's limit was reached**: it used the answer kept in
  the cache, from before the release. Under the limit it now also reads the release page (no limit) and, when
  that shows a newer release, offers it — for Studio Installer itself and for every app
- **Finds the hooks you made by hand**: Nuke's `menu.py` (not only `init.py`) and `NUKE_PATH`; 3ds Max's own
  `scripts\Startup` in Program Files (and any startup script that loads the toolbar). They're left as they are;
  one pointing to another folder is pointed to this drive. Uninstall never deletes a hook made by hand
- **Blender found wherever it is**: any folder in Program Files, Steam, LocalAppData\Programs, and the one
  Windows opens .blend files with. Whether it's hooked is read from Blender's preferences — no need to start it
- **Hooks by itself**: after a toolbar is updated or installed on the drive, it's hooked into the programs on
  this PC that don't have it yet
- The list says "found 2027 · not hooked" instead of "not installed" when the program is there but not hooked

## 0.3.3
- **Locate… finds the others too**: after locating an app, VFX Explorer / Photo Lite Fast / 3D Lite Fast next to
  it (same parent folder, in their usual folder or any folder that has their exe) are picked up at once
- **Folders**: clicking the studio drive or the apps folder opens the same Explorer dialog as Locate… (Quick
  access, Desktop, address bar), starting where it is now
- **⚙**: 3D Lite Fast's gear, antialiased like there (drawn from its SVG at each scaling), as an icon-only button

## 0.3.2
- **"can't reach" / HTTP 403**: GitHub allows 60 API checks an hour per network without an account, and a
  check of everything used 11 — a few opens (or a few PCs in the studio) used it up. Now:
  - every answer is cached and asked again with its ETag; "not modified" answers don't count, so opening the
    window again costs nothing
  - the shared library's last commit comes from its Atom feed, not the API
  - when the limit is reached: the last known versions (cache), or the version read from the release page;
    the status says until when
- The release is just the ZIP (`StudioInstaller_<version>_Windows_x64_Portable.zip`): the self-update now
  downloads it, checks it and takes `StudioInstaller.exe` out of it. No more bare exe in the release

## 0.3.1
- **Locate… crashed** the app: the Open dialog pointed to text the window could free while it kept painting
  behind it. Every native dialog (Locate…, Install from a file…, folders, questions) now holds what it uses
  until it closes. A test on Windows opens Locate… while the window repaints non-stop and memory is collected
  hard, and checks the app is still alive
- **⚙ menu**: Check for updates of Studio Installer (or Update to x.y when one is out — a yellow dot on the
  gear says so), Check for updates when it opens (on / off), the install logs, the repo
- **Release ZIP** like the other apps: `StudioInstaller_<version>_Windows_x64_Portable.zip` with
  `StudioInstaller\StudioInstaller.exe`; the bare exe stays in the release for the self-update
- The copy with the old name (`StudioToolbarInstaller.exe`) is no longer published

## 0.3.0
- **Renamed Studio Installer** (the exe is `StudioInstaller.exe`)
- **Apps on this PC: VFX Explorer, Photo Lite Fast and 3D Lite Fast** — installed from their latest release
  into one folder per PC (`%LOCALAPPDATA%\Programs\StudioTools` by default, side by side so VFX Explorer finds
  Photo Lite Fast), with a Start menu shortcut (Studio Tools). Point the apps folder (click it above the list)
  at where you already have them and they're picked up
  - The version shown is the app's own — they update themselves too: read from the exe (Photo Lite Fast,
    3D Lite Fast) or from VFX Explorer's update record
  - Update / Rollback / Install from a file work for them too; an app that is open is left alone until you close it
  - Uninstall removes the app's own files and its shortcut; its data (`VFXExplorer_data`…) stays
- **Locate…** (an app's details): already have it somewhere on this PC? Pick its exe — from then on it is
  updated right there (your other files in that folder stay). **Use the apps folder** forgets it again
- The window: two groups, **Studio Toolbars** with the studio drive path above them (click it to change it —
  it left the top bar) and **Apps** with this PC's apps folder; the primary button is **Update** (toolbars to
  the drive, apps to this PC); an app's details have **Open** and **Locate…**
- **Install from a file…** (was Install from ZIP, in the top bar) moved to each app's details: that app from its
  release ZIP downloaded by hand; highlighted, with a hint, when GitHub can't be reached
- The details panel is narrower; the list wider
- Command line: the apps too (`--apps vfxexplorer,photolitefast,3dlitefast`), `--apps-root <folder>`;
  `--update` updates everything already installed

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
