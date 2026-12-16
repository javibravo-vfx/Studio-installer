package main

// Standalone apps (VFX Explorer, Photo Lite Fast, 3D Lite Fast) installed on each PC, in the apps
// folder (<LocalAppData>\Programs\StudioTools by default), side by side — VFX Explorer finds
// Photo Lite Fast next to it. They update themselves too, so the installed version is read from
// the app (its exe's version, or VFX Explorer's own update record), not only from the stamp.
// Their data (VFXExplorer_data…) lives in their folder and is never touched.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func defaultAppsRoot() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(base, "Programs", "StudioTools")
}

func currentAppsRoot() string {
	if r := loadSettings().AppsRoot; r != "" {
		return r
	}
	return defaultAppsRoot()
}

// rootFor: where an app lives — the studio drive, or this PC's apps folder.
// An app located by hand lives in its own folder: its "root" is that folder's parent (where the
// .stinstaller backups / log go).
func rootFor(a *App, drive, apps string) string {
	if a.PC {
		if p := appPaths[a.Key]; p != "" {
			return filepath.Dir(p)
		}
		return apps
	}
	return drive
}

func installedApp(root string, a *App) *Installed {
	d := appDir(root, a)
	exe := filepath.Join(d, a.Exe)
	if !isFile(exe) {
		return nil
	}
	in := &Installed{Version: "?"}
	var stampTime time.Time
	if s := readStamp(root, a); s != nil {
		in = &Installed{s.Version, s.Date, s.By, true}
		if st, err := os.Stat(filepath.Join(d, stampName)); err == nil {
			stampTime = st.ModTime()
		}
	}
	if v := exeVersion(exe); v != "" {
		if v != in.Version && in.Stamped {
			in.Date, in.By = "", "the app itself"
		}
		in.Version = v
		return in
	}
	// VFX Explorer: its own updater writes VFXExplorer_data\update\state.json
	if a.Key == "vfxexplorer" {
		p := filepath.Join(d, "VFXExplorer_data", "update", "state.json")
		if st, err := os.Stat(p); err == nil && st.ModTime().After(stampTime) {
			var js struct{ Status, Version string }
			if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &js) == nil && js.Status == "ok" && js.Version != "" {
				in.Version = strings.TrimPrefix(js.Version, "v")
				in.Date, in.By = st.ModTime().Format("2006-01-02 15:04"), "the app itself"
			}
		}
	}
	return in
}

// afterAppInstall: Start menu shortcut (Studio Tools ▸ <app>).
func afterAppInstall(root string, a *App) error {
	return makeShortcut(shortcutPath(a), filepath.Join(appDir(root, a), a.Exe))
}

func shortcutPath(a *App) string {
	base := os.Getenv("APPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(base, "Microsoft", "Windows", "Start Menu", "Programs", "Studio Tools", a.Label+".lnk")
}

// uninstallApp: removes the app's own files (the ones the installer put there) and its shortcut;
// anything else in its folder — its data — stays. Returns what was kept.
func uninstallApp(root string, a *App) ([]string, error) {
	d := appDir(root, a)
	if a.Exe != "" && fileInUse(filepath.Join(d, a.Exe)) {
		return nil, &appOpenError{a.Label}
	}
	s := readStamp(root, a)
	if s == nil {
		return nil, &noStampError{a.Label}
	}
	for rel := range s.Files {
		p := filepath.Join(d, filepath.FromSlash(rel))
		if os.Remove(p) == nil {
			prune(filepath.Dir(p), d)
		}
	}
	os.Remove(filepath.Join(d, stampName))
	os.RemoveAll(meta(root, "previous", a.Key))
	os.Remove(shortcutPath(a))
	os.Remove(filepath.Dir(shortcutPath(a))) // the Studio Tools folder, when empty
	var kept []string
	if ents, err := os.ReadDir(d); err == nil {
		for _, e := range ents {
			kept = append(kept, e.Name())
		}
		if len(kept) == 0 {
			os.Remove(d)
		}
	}
	logLine(root, a.Key+" uninstalled from this PC")
	return kept, nil
}

type appOpenError struct{ label string }

func (e *appOpenError) Error() string { return e.label + " is open — close it and try again" }

type noStampError struct{ label string }

func (e *noStampError) Error() string {
	return e.label + " wasn't installed by Studio Installer — delete its folder by hand if you want it gone"
}

// siblingsOf: after an app is located in dir, the other apps next to it — in the same parent,
// in their usual folder (<parent>\PhotoLiteFast\PhotoLiteFast.exe) or in any folder one level
// down that has their exe. Key → folder. The app itself and apps already found are skipped.
func siblingsOf(a *App, dir string, have func(*App) bool) map[string]string {
	parent := filepath.Dir(dir)
	out := map[string]string{}
	for i := range Apps {
		b := &Apps[i]
		if !b.PC || b.Key == a.Key || have(b) {
			continue
		}
		if p := filepath.Join(parent, b.Folder); isFile(filepath.Join(p, b.Exe)) {
			out[b.Key] = p
			continue
		}
		for _, m := range glob(filepath.Join(parent, "*", b.Exe)) {
			if isFile(m) {
				out[b.Key] = filepath.Dir(m)
				break
			}
		}
	}
	return out
}
