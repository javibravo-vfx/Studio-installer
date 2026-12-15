<div align="center">
  <img src="assets/icon256.png" width="96" alt="Studio Toolbar Installer logo">
  <h1>Studio Toolbar Installer</h1>
  <p><strong>Installs and updates every Studio Toolbar — for the whole studio and on each PC — in one window.</strong></p>
</div>

## Download

| Windows | Download |
| :--- | :--- |
| Windows 10 / 11 | **[Download StudioToolbarInstaller.exe](https://github.com/javibravo-vfx/StudioToolbar-installer/releases/latest)** |

Portable, about 7 MB, nothing to install: put it anywhere (e.g. `T:\.studio-toolbar\`) and run it.
Windows may show SmartScreen the first time (unsigned): *More info ▸ Run anyway*. It updates itself.

**Part of Studio Toolbar** — for [3ds Max](https://github.com/javibravo-vfx/StudioToolbar-max), [Nuke](https://github.com/javibravo-vfx/StudioToolbar-nuke), [Maya](https://github.com/javibravo-vfx/StudioToolbar-maya), [Houdini](https://github.com/javibravo-vfx/StudioToolbar-houdini) and [Blender](https://github.com/javibravo-vfx/StudioToolbar-blender).

## Features

- **Update the studio drive** — the toolbars live in one folder every PC reads (`T:\.studio-toolbar` or yours); see what's there vs GitHub and update in one click.
- **Install on this PC** — hooks the toolbars into every version of 3ds Max, Nuke, Maya, Houdini and Blender found on the machine, and takes them out again.
- **Never touches your files** — your own scripts, HDRIs and edited presets stay; only what the installer put there is replaced.
- **Rollback** — the version before the last update, back in one click.
- **Works without internet** — install release ZIPs downloaded on another machine; and if only some programs may go online, it downloads through Windows' `curl.exe`.
- **Scheduled updates** — `StudioToolbarInstaller.exe --update` for a Windows scheduled task.
- **Small and fast** — a single ~7 MB exe in Go, the same way as Photo Lite Fast.

## Screenshot

![Studio Toolbar Installer](docs/screenshot.png)

---

[User guide](docs/USER-GUIDE.md) · [Release notes](https://github.com/javibravo-vfx/StudioToolbar-installer/releases)

Created by **Javi Bravo**.
