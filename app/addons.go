package main

// Studio drive layout from Studio Toolbar for 3ds Max 3.0 on:
//
//	<root>\max\           the toolbar (core), installed and updated here — not edited by hand
//	<root>\shared\        shared library
//	<root>\addons\<name>\ add-ons (Max2ALL, DrivingLab, Studio Outliner…), each with an addon.json
//	<root>\scripts\       the user's own scripts (TOOLS ▾ › Scripts)
//
// addons\ and scripts\ are created when a toolbar is installed. The first install of a 3ds Max toolbar
// that has its tools in max\tools\<tool>\ moves whatever the user kept in max\tools (scripts,
// DrivingLab…) to scripts\: every file and folder there that this installer didn't put. Nothing is
// deleted. An add-on is installed from its ZIP (gear menu › Install add-on from a ZIP…, or --zips):
// the ZIP has an addon.json at its top or in its single top folder.

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	addonsFolder  = "addons"
	scriptsFolder = "scripts"
	addonManifest = "addon.json"
)

// afterDriveInstall: what a toolbar install needs around it on the drive.
func afterDriveInstall(root string, a *App, files map[string]string, rep *Report) {
	if a.DCC == "" {
		return
	}
	os.MkdirAll(filepath.Join(root, addonsFolder), 0o755)
	os.MkdirAll(filepath.Join(root, scriptsFolder), 0o755)
	if a.Key == "max" {
		moved, err := migrateMaxScripts(root, a, files)
		if rep != nil {
			rep.Moved = append(rep.Moved, moved...)
		}
		if err != nil {
			logLine(root, "max: moving your scripts to scripts\\ stopped: "+err.Error())
		} else if len(moved) > 0 {
			logLine(root, fmt.Sprintf("max: %d of your scripts moved from max\\tools to scripts\\ (%s)", len(moved),
				strings.Join(moved, ", ")))
		}
	}
}

// migrateMaxScripts moves the user's things out of max\tools once the toolbar keeps its own tools
// there (3.0+): files and folders that aren't part of the installed toolbar go to scripts\.
// files: the toolbar's files, relative to max\ (what was just installed).
func migrateMaxScripts(root string, a *App, files map[string]string) ([]string, error) {
	tools := filepath.Join(appDir(root, a), "tools")
	own := map[string]bool{} // entries of tools\ that belong to the toolbar
	toolDirs := 0
	for rel := range files {
		if r := strings.TrimPrefix(rel, "tools/"); r != rel {
			parts := strings.SplitN(r, "/", 2)
			own[strings.ToLower(parts[0])] = true
			if len(parts) == 2 {
				toolDirs++
			}
		}
	}
	if toolDirs == 0 { // before 3.0 (tools\ held loose scripts): max\tools is still the user's folder
		return nil, nil
	}
	entries, err := os.ReadDir(tools)
	if err != nil {
		return nil, nil
	}
	dst := filepath.Join(root, scriptsFolder)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return nil, err
	}
	var moved []string
	for _, e := range entries {
		name := e.Name()
		if own[strings.ToLower(name)] || strings.HasPrefix(name, "__") || name == stampName {
			continue
		}
		target := uniquePath(filepath.Join(dst, name))
		if err := os.Rename(filepath.Join(tools, name), target); err != nil {
			return moved, fmt.Errorf("%s: %v", name, err)
		}
		moved = append(moved, filepath.Base(target))
	}
	sort.Strings(moved)
	return moved, nil
}

// uniquePath: p, or "name (2).ext", "name (3).ext"… when p is taken.
func uniquePath(p string) string {
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		c := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := os.Stat(c); os.IsNotExist(err) {
			return c
		}
	}
}

// ── add-ons ──────────────────────────────────────────────────────────────────

type AddonInfo struct {
	Name, Version, Slug, Prefix string
}

var slugRe = regexp.MustCompile(`[^A-Za-z0-9_\-]+`)

// identifyAddonZip: the add-on in a ZIP (its addon.json at the top or in the single top folder).
func identifyAddonZip(p string) (*AddonInfo, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return nil, fmt.Errorf("not a valid zip: %v", err)
	}
	defer zr.Close()
	var mf *zip.File
	prefix := ""
	for _, f := range zr.File {
		n := strings.ReplaceAll(f.Name, `\`, "/")
		parts := strings.Split(n, "/")
		if strings.EqualFold(parts[len(parts)-1], addonManifest) && len(parts) <= 2 {
			if mf == nil || len(parts) < len(strings.Split(strings.ReplaceAll(mf.Name, `\`, "/"), "/")) {
				mf = f
				prefix = ""
				if len(parts) == 2 {
					prefix = parts[0]
				}
			}
		}
	}
	if mf == nil {
		return nil, fmt.Errorf("no %s in the zip — not an add-on", addonManifest)
	}
	rc, err := mf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	var m struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(rc).Decode(&m); err != nil {
		return nil, fmt.Errorf("%s can't be read: %v", addonManifest, err)
	}
	if strings.TrimSpace(m.Name) == "" {
		return nil, fmt.Errorf("%s has no name", addonManifest)
	}
	slug := strings.Trim(slugRe.ReplaceAllString(m.Name, ""), "-_")
	if slug == "" {
		return nil, fmt.Errorf("%s: name %q can't be a folder name", addonManifest, m.Name)
	}
	v := strings.TrimSpace(m.Version)
	if v == "" {
		v = "?"
	}
	return &AddonInfo{Name: strings.TrimSpace(m.Name), Version: v, Slug: slug, Prefix: prefix}, nil
}

// addonApp: the App an add-on is installed as (<root>\addons\<slug>, its own stamp and backup).
func addonApp(info *AddonInfo) *App {
	return &App{Key: "addon-" + strings.ToLower(info.Slug), Label: info.Name, Folder: addonsFolder + "/" + info.Slug,
		Kind: "addon", ZipPrefix: info.Prefix}
}

// installAddonZip installs (or updates) an add-on from its ZIP into <root>\addons\<name>.
func installAddonZip(root, p string, progress progressFn) (*AddonInfo, *Report, error) {
	info, err := identifyAddonZip(p)
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(filepath.Join(root, addonsFolder), 0o755); err != nil {
		return info, nil, permErr(err, filepath.Join(root, addonsFolder))
	}
	rep, err := installZip(root, addonApp(info), p, info.Version, progress)
	return info, rep, err
}

// installedAddons: the add-ons on the drive, by folder name → name and version.
func installedAddons(root string) []AddonInfo {
	var out []AddonInfo
	entries, _ := os.ReadDir(filepath.Join(root, addonsFolder))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, addonsFolder, e.Name(), addonManifest))
		if err != nil {
			continue
		}
		var m struct{ Name, Version string }
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		if m.Name == "" {
			m.Name = e.Name()
		}
		out = append(out, AddonInfo{Name: m.Name, Version: m.Version, Slug: e.Name()})
	}
	return out
}
