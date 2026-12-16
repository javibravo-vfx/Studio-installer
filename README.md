<div align="center">
  <img src="assets/icon256.png" width="96" alt="Studio Installer logo">
  <h1>Studio Installer</h1>
  <p><strong>Installs and updates the Studio Toolbars for the whole studio, and VFX Explorer, Photo Lite Fast and 3D Lite Fast on each PC — in one window.</strong></p>
</div>

## Download

| Windows | Download |
| :--- | :--- |
| Windows 10 / 11 | **[Download StudioInstaller_…_Windows_x64_Portable.zip](https://github.com/javibravo-vfx/Studio-installer/releases/latest)** |

Portable, about 7 MB, nothing to install: unzip it anywhere (e.g. `T:\.studio-toolbar\`) and run
`StudioInstaller\StudioInstaller.exe`. Windows may show SmartScreen the first time (unsigned): *More info ▸ Run anyway*.
It updates itself (⚙ ▸ Check for updates).

## What it installs

| | Where | |
| :--- | :--- | :--- |
| **Studio Toolbar** for [3ds Max](https://github.com/javibravo-vfx/StudioToolbar-max), [Nuke](https://github.com/javibravo-vfx/StudioToolbar-nuke), [Maya](https://github.com/javibravo-vfx/StudioToolbar-maya), [Houdini](https://github.com/javibravo-vfx/StudioToolbar-houdini), [Blender](https://github.com/javibravo-vfx/StudioToolbar-blender) + [shared library](https://github.com/javibravo-vfx/StudioToolbar-shared) | the studio drive, once for everyone | hooked into every version of each program found on a PC |
| [**VFX Explorer**](https://github.com/javibravo-vfx/VFX-Explorer), [**Photo Lite Fast**](https://github.com/javibravo-vfx/PhotoLiteFast), [**3D Lite Fast**](https://github.com/javibravo-vfx/3DLiteFast) | each PC (`%LOCALAPPDATA%\Programs\StudioTools`, or your folder) | Start menu ▸ Studio Tools; their data stays theirs |

## Features

- **One look at everything** — the version installed, the one on GitHub and what this PC has, side by side; new ones come ticked.
- **Update** — the ticked ones in one click: toolbars on the studio drive (every PC gets them), apps on this PC.
- **Never touches your files** — your scripts, HDRIs, edited presets and the apps' settings and workspaces stay; only what the installer put there is replaced.
- **Rollback** — the version before the last update, back in one click.
- **Works without internet** — install release ZIPs downloaded on another machine; and if only some programs may go online, it downloads through Windows' `curl.exe`.
- **Scheduled updates** — `StudioInstaller.exe --update` for a Windows scheduled task.
- **Small and fast** — a single ~7 MB exe in Go, the same way as Photo Lite Fast.

## Screenshot

![Studio Installer](docs/screenshot.png)

---

[User guide](docs/USER-GUIDE.md) · [Release notes](https://github.com/javibravo-vfx/Studio-installer/releases)

Created by **Javi Bravo**.

---

<p align="center">If this keeps your tools up to date without the hassle and you'd like to support the project, buy me a coffee! ☕</p>

<p align="center">
  <a href="https://ko-fi.com/R6R51FQ52H"><img src="assets/kofi-support.svg" width="212" alt="Support me on Ko-fi"></a>
</p>
