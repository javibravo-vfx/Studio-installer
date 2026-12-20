package main

// Plugins installed before Studio Installer knew them: recognized, with their version, and turned into a plugin of
// the drive (max\tools\<name>\ + addon.json) — so the toolbar's TOOLS ▾ lists them, not SCRIPTS ▾ as loose scripts.
//
//	DrivingLab       DrivingLab.ms (STM_DrivingLab.ms until 2.7.1) (+ drivinglab_ui.py) loose in scripts\max, max\tools or scripts\ — CR_version
//	Max2ALL          Max2ALL.ms (portable) / Max2ALL_Install.ms loose — "-- Max2ALL x.y.z"; or installed on this PC
//	                 by its own installer (3ds Max's user scripts\Max2ALL) — max2all\core.py VERSION
//	Studio Outliner  installed on this PC by its Install.bat (ProgramData\Autodesk\ApplicationPlugins) — AppVersion

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Found struct {
	Version string
	Where   string   // the folder it was found in
	Files   []string // loose files on the drive (empty: installed on this PC, nothing to adopt)
	OnPC    bool     // installed on this PC by its own installer
	Entry   string   // what the toolbar runs once adopted
}

var (
	reCRVersion  = regexp.MustCompile(`(?m)CR_version\s*=\s*"([^"]+)"`)
	reM2AHeader  = regexp.MustCompile(`(?m)^--\s*Max2ALL\s+(\S+)`)
	rePyVersion  = regexp.MustCompile(`(?m)^VERSION\s*=\s*["']([^"']+)["']`)
	reAppVersion = regexp.MustCompile(`AppVersion\s*=\s*"([^"]+)"`)
)

type loose struct {
	entry   string
	re      *regexp.Regexp
	extra   []string
	desc    string
	glyph   string
	command string
}

var looseKnown = map[string][]loose{
	"addon-drivinglab": {
		{entry: "DrivingLab.ms", re: reCRVersion, extra: []string{"drivinglab_ui.py", "README.md"},
			desc: "Car rig: wheels, body shake and road surfaces", glyph: "driving"},
		{entry: "STM_DrivingLab.ms", re: reCRVersion, extra: []string{"drivinglab_ui.py", "README.md"}, // its name until 2.7.1
			desc: "Car rig: wheels, body shake and road surfaces", glyph: "driving"},
	},
	"addon-max2all": {
		{entry: "Max2ALL.ms", re: reM2AHeader, extra: []string{"Max2ALL_Install.ms", "Max2ALL Guide.html", "LICENSE.txt"},
			desc: "Send cameras, lights and objects to After Effects, Nuke, Fusion, Blender and Houdini", glyph: "camera"},
		{entry: "Max2ALL_Install.ms", re: reM2AHeader, extra: []string{"Max2ALL Guide.html", "LICENSE.txt"},
			desc: "Send cameras, lights and objects to After Effects, Nuke, Fusion, Blender and Houdini", glyph: "camera"},
	},
}

// looseDirs: where a plugin can be lying loose on the drive (newest layout first).
func looseDirs(root string) []string {
	base := filepath.Join(root, scriptsFolder, "max")
	dirs := []string{base}
	if ents, err := os.ReadDir(base); err == nil {
		for _, e := range ents {
			if e.IsDir() && !isFile(filepath.Join(base, e.Name(), addonManifest)) {
				dirs = append(dirs, filepath.Join(base, e.Name()))
			}
		}
	}
	mt := filepath.Join(root, filepath.FromSlash(maxTools))
	dirs = append(dirs, mt)
	if ents, err := os.ReadDir(mt); err == nil { // a plugin folder put in max\tools by hand, without addon.json
		for _, e := range ents {
			if e.IsDir() && !isFile(filepath.Join(mt, e.Name(), addonManifest)) {
				dirs = append(dirs, filepath.Join(mt, e.Name()))
			}
		}
	}
	return append(dirs, filepath.Join(root, scriptsFolder))
}

// findPlugin: a plugin of the 3ds Max section found where Studio Installer didn't put it (nil: not found).
func findPlugin(root string, env Env, a *App) *Found {
	for _, k := range looseKnown[a.Key] {
		for _, d := range looseDirs(root) {
			p := filepath.Join(d, k.entry)
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			v := "?"
			if m := k.re.FindSubmatch(b); m != nil {
				v = string(m[1])
			}
			files := []string{p}
			for _, x := range k.extra {
				if q := filepath.Join(d, x); isFile(q) {
					files = append(files, q)
				}
			}
			return &Found{Version: v, Where: d, Files: files, Entry: k.entry}
		}
	}
	switch a.Key {
	case "addon-max2all":
		// installed on this PC by Max2ALL_Install.ms: <3ds Max user folder>\scripts\Max2ALL\max2all\core.py
		matches, _ := filepath.Glob(filepath.Join(env.LocalAppData, "Autodesk", "3dsMax", "*", "*", "scripts", "Max2ALL", "max2all", "core.py"))
		for _, m := range matches {
			if b, err := os.ReadFile(m); err == nil {
				v := "?"
				if x := rePyVersion.FindSubmatch(b); x != nil {
					v = string(x[1])
				}
				return &Found{Version: v, Where: filepath.Dir(filepath.Dir(m)), OnPC: true}
			}
		}
	case "addon-studiooutliner":
		for _, base := range []string{os.Getenv("ProgramData"), env.AppData} {
			if base == "" {
				continue
			}
			p := filepath.Join(base, "Autodesk", "ApplicationPlugins", "StudioOutliner", "PackageContents.xml")
			if b, err := os.ReadFile(p); err == nil && !isFile(filepath.Join(filepath.Dir(p), pkgMark)) {
				v := "?"
				if x := reAppVersion.FindSubmatch(b); x != nil {
					v = string(x[1])
				}
				return &Found{Version: v, Where: filepath.Dir(p), OnPC: true}
			}
		}
	}
	return nil
}

// adoptPlugin: the loose files of a plugin go to scripts\max\<name>\ with an addon.json (what the toolbar's
// TOOLS ▾ lists). Nothing is deleted; a name already in the folder keeps both.
func adoptPlugin(root string, a *App, f *Found) error {
	if f == nil || len(f.Files) == 0 {
		return nil
	}
	dst := appDir(root, a)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, p := range f.Files {
		if strings.EqualFold(filepath.Clean(filepath.Dir(p)), filepath.Clean(dst)) {
			continue // already in its folder (a DrivingLab folder without addon.json): only the addon.json is missing
		}
		t := filepath.Join(dst, filepath.Base(p))
		if _, err := os.Stat(t); err == nil {
			t = uniquePath(t)
		}
		if err := os.Rename(p, t); err != nil {
			return err
		}
		if d := filepath.Dir(p); !isBaseDir(root, d) {
			os.Remove(d) // its own folder, now empty (os.Remove leaves a folder that still has files)
		}
	}
	m := map[string]any{"name": a.Label, "version": f.Version, "entry": f.Entry}
	for _, k := range looseKnown[a.Key] {
		if k.entry == f.Entry {
			m["description"], m["glyph"] = k.desc, k.glyph
		}
	}
	b, _ := json.MarshalIndent(m, "", " ")
	return os.WriteFile(filepath.Join(dst, addonManifest), append(b, '\n'), 0o644)
}

// isBaseDir: scripts\max, max\tools or scripts\ — folders that are never removed when they end up empty.
func isBaseDir(root, d string) bool {
	for _, b := range []string{filepath.Join(root, scriptsFolder, "max"), filepath.Join(root, filepath.FromSlash(maxTools)),
		filepath.Join(root, scriptsFolder)} {
		if strings.EqualFold(filepath.Clean(b), filepath.Clean(d)) {
			return true
		}
	}
	return false
}

// adoptLoosePlugins: every known plugin lying loose on the drive becomes a plugin (with the 3ds Max toolbar's update).
func adoptLoosePlugins(root string, env Env) []string {
	var done []string
	for i := range Apps {
		a := &Apps[i]
		if a.Plugin == "" || isFile(filepath.Join(appDir(root, a), addonManifest)) {
			continue
		}
		if f := findPlugin(root, env, a); f != nil && len(f.Files) > 0 && adoptPlugin(root, a, f) == nil {
			done = append(done, a.Label+" "+f.Version)
		}
	}
	return done
}

// pluginVersion: the version in a plugin folder's addon.json ("" when there is none).
func pluginVersion(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, addonManifest))
	if err != nil {
		return ""
	}
	var m struct{ Version string }
	json.Unmarshal(b, &m)
	return strings.TrimSpace(m.Version)
}
