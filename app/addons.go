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
	addonsFolder  = "addons"    // 3.0: plugins were here — moved to scripts\max
	scriptsFolder = "scripts"   // scripts\<dcc>: the user's own scripts (SCRIPTS ▾)
	maxTools      = "max/tools" // 3.2+: every tool of the 3ds Max toolbar — its own and the plugins (TOOLS ▾), each plugin with an addon.json
	nukeTools     = "nuke/tools" // tools of the Nuke toolbar (0.8.0+ loads every folder with an addon.json)
	addonManifest = "addon.json"
)

// toolsFolder: where the tools of a program ("max", "nuke") live on the drive.
func toolsFolder(host string) string {
	if host == "nuke" {
		return nukeTools
	}
	return maxTools
}

// afterDriveInstall: what a toolbar install needs around it on the drive.
func afterDriveInstall(root string, a *App, files map[string]string, rep *Report) {
	if a.DCC == "" {
		return
	}
	os.MkdirAll(filepath.Join(root, scriptsFolder, a.DCC), 0o755)
	if a.Key == "max" {
		defer func() { // plugins lying loose (DrivingLab's STM_DrivingLab.ms, Max2ALL.ms…) become plugins
			if adopted := adoptLoosePlugins(root, defaultEnv()); len(adopted) > 0 {
				if rep != nil {
					rep.Moved = append(rep.Moved, adopted...)
				}
				logLine(root, "max: recognized as plugins: "+strings.Join(adopted, ", "))
			}
		}()
		if moved := migrateScriptsLayout(root); len(moved) > 0 {
			if rep != nil {
				rep.Moved = append(rep.Moved, moved...)
			}
			logLine(root, fmt.Sprintf("max: %d plugin(s) / script(s) moved — plugins to max\\tools, scripts to scripts\\max (%s)", len(moved), strings.Join(moved, ", ")))
		}
		moved, err := migrateMaxScripts(root, a, files)
		if rep != nil {
			rep.Moved = append(rep.Moved, moved...)
		}
		if err != nil {
			logLine(root, "max: moving your scripts to scripts\\max stopped: "+err.Error())
		} else if len(moved) > 0 {
			logLine(root, fmt.Sprintf("max: %d of your scripts moved from max\\tools to scripts\\max (%s)", len(moved),
				strings.Join(moved, ", ")))
		}
	}
}

// settleMaxPlugins: when the window opens on a drive with the 3ds Max toolbar, the plugins go to max\tools (and loose
// ones become plugins) without waiting for the toolbar's next update.
func settleMaxPlugins(root string) {
	if root == "" || !isDir(filepath.Join(root, "max")) {
		return
	}
	if moved := migrateScriptsLayout(root); len(moved) > 0 {
		logLine(root, "max: moved — plugins to max\\tools, scripts to scripts\\max: "+strings.Join(moved, ", "))
	}
	if adopted := adoptLoosePlugins(root, defaultEnv()); len(adopted) > 0 {
		logLine(root, "max: recognized as plugins: "+strings.Join(adopted, ", "))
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
	dst := filepath.Join(root, scriptsFolder, "max")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return nil, err
	}
	var moved []string
	for _, e := range entries {
		name := e.Name()
		if own[strings.ToLower(name)] || strings.HasPrefix(name, "__") || name == stampName ||
			isFile(filepath.Join(tools, name, addonManifest)) { // a plugin: its place (3.2+)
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

// dccScriptDirs: the folders of scripts\ that belong to a program (the rest is from 3.0, when scripts\ was 3ds Max's)
var dccScriptDirs = map[string]bool{"max": true, "blender": true, "houdini": true, "maya": true, "nuke": true}

// migrateScriptsLayout: 3ds Max's plugins go to max\tools (3.2) — from addons\ (3.0) and scripts\max (3.1); the
// loose files / folders of scripts\ (3.0) and of addons\ without addon.json go to scripts\max. A name already there
// keeps both ("name (2)"). Returns what moved.
func migrateScriptsLayout(root string) []string {
	dst := filepath.Join(root, scriptsFolder, "max")
	tools := filepath.Join(root, filepath.FromSlash(maxTools))
	if os.MkdirAll(dst, 0o755) != nil {
		return nil
	}
	var moved []string
	move := func(from string, skip func(string) bool) {
		entries, err := os.ReadDir(from)
		if err != nil {
			return
		}
		for _, e := range entries {
			name := e.Name()
			if skip(name) || strings.HasPrefix(name, ".") {
				continue
			}
			to := dst
			if isFile(filepath.Join(from, name, addonManifest)) {
				if os.MkdirAll(tools, 0o755) != nil {
					continue
				}
				to = tools
			} else if from == dst {
				continue // scripts\max: only its plugins move
			}
			target := filepath.Join(to, name)
			if _, err := os.Stat(target); err == nil {
				target = uniquePath(target)
			}
			if os.Rename(filepath.Join(from, name), target) == nil {
				moved = append(moved, filepath.Base(target))
			}
		}
	}
	move(filepath.Join(root, addonsFolder), func(string) bool { return false })
	move(dst, func(string) bool { return false })
	move(filepath.Join(root, scriptsFolder), func(n string) bool { return dccScriptDirs[strings.ToLower(n)] })
	if entries, err := os.ReadDir(filepath.Join(root, addonsFolder)); err == nil && len(entries) == 0 {
		os.Remove(filepath.Join(root, addonsFolder))
	}
	sort.Strings(moved)
	return moved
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
	Kind                        string // "" (script, run from the drive) or "max-package" (Autodesk plugin package)
	Dir                         string // where it is on the drive (installedAddons)
	Host                        string // the program it is for: "max" (default) or "nuke"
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
		Kind    string `json:"kind"`
		Host    string `json:"host"`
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
	host := strings.ToLower(strings.TrimSpace(m.Host))
	if host == "" {
		host = "max"
	}
	if host != "max" && host != "nuke" {
		return nil, fmt.Errorf("%s: it is for %q, which this Studio Installer doesn't know", addonManifest, m.Host)
	}
	return &AddonInfo{Name: strings.TrimSpace(m.Name), Version: v, Slug: slug, Prefix: prefix,
		Kind: strings.ToLower(strings.TrimSpace(m.Kind)), Host: host}, nil
}

// addonApp: the App an add-on is installed as (<root>\scripts\max\<slug>, its own stamp and backup) — the plugin
// of the 3ds Max section when it's one of them.
func addonApp(info *AddonInfo) *App {
	key := "addon-" + strings.ToLower(info.Slug)
	host := info.Host
	if host == "" {
		host = "max"
	}
	if a := findApp(key); a != nil && a.Plugin == host {
		c := *a
		c.ZipPrefix = info.Prefix
		return &c
	}
	return &App{Key: key, Label: info.Name, Folder: toolsFolder(host) + "/" + info.Slug,
		Kind: "addon", ZipPrefix: info.Prefix, Plugin: host}
}

// installAddonZip installs (or updates) an add-on from its ZIP into <root>\addons\<name>.
func installAddonZip(root, p string, progress progressFn) (*AddonInfo, *Report, error) {
	info, err := identifyAddonZip(p)
	if err != nil {
		return nil, nil, err
	}
	if dir := filepath.Join(root, filepath.FromSlash(toolsFolder(info.Host))); os.MkdirAll(dir, 0o755) != nil {
		return info, nil, fmt.Errorf("no permission to write %s", dir)
	}
	rep, err := installZip(root, addonApp(info), p, info.Version, progress)
	return info, rep, err
}

// installedAddons: the plugins on the drive (max\tools; scripts\max and addons\ until they're migrated), by folder → name, version.
func installedAddons(root string) []AddonInfo {
	var out []AddonInfo
	seen := map[string]bool{}
	for _, base := range []string{filepath.Join(root, filepath.FromSlash(maxTools)), filepath.Join(root, scriptsFolder, "max"), filepath.Join(root, addonsFolder)} {
		out = append(out, addonsIn(base, seen)...)
	}
	for _, a := range addonsIn(filepath.Join(root, filepath.FromSlash(nukeTools)), map[string]bool{}) {
		a.Host, a.Kind = "nuke", ""
		out = append(out, a)
	}
	return out
}

func addonsIn(base string, seen map[string]bool) []AddonInfo {
	var out []AddonInfo
	entries, _ := os.ReadDir(base)
	for _, e := range entries {
		if !e.IsDir() || seen[strings.ToLower(e.Name())] {
			continue
		}
		b, err := os.ReadFile(filepath.Join(base, e.Name(), addonManifest))
		if err != nil {
			continue
		}
		var m struct{ Name, Version, Kind string }
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		if m.Name == "" {
			m.Name = e.Name()
		}
		seen[strings.ToLower(e.Name())] = true
		out = append(out, AddonInfo{Name: m.Name, Version: m.Version, Slug: e.Name(), Kind: strings.ToLower(m.Kind),
			Dir: filepath.Join(base, e.Name())})
	}
	return out
}

// ── plugin add-ons (kind "max-package") ──────────────────────────────────────
// An Autodesk plugin package (PackageContents.xml + a build per Max version, e.g. Studio Outliner) is
// only loaded by 3ds Max from an ApplicationPlugins folder of the PC. When 3ds Max is hooked on a PC
// (Hook on this PC), every such add-on of the drive is copied to the user's
// %APPDATA%\Autodesk\ApplicationPlugins\<add-on> — no administrator needed — and kept in step with
// the drive. A marker file says the folder is ours; folders without it are never touched.

const maxPackageKind = "max-package"
const pkgMark = ".studio-installer-addon"

func maxPackagesDir(env Env) string {
	return filepath.Join(env.AppData, "Autodesk", "ApplicationPlugins")
}

// syncMaxPackages copies the drive's plugin add-ons to this PC and removes the ones the drive no
// longer has (only folders it put there).
func syncMaxPackages(root string, env Env) ([]Done, error) {
	var done []Done
	if env.AppData == "" {
		return nil, nil
	}
	dst := maxPackagesDir(env)
	want := map[string]bool{}
	for _, a := range installedAddons(root) {
		if a.Kind != maxPackageKind {
			continue
		}
		want[strings.ToLower(a.Slug)] = true
		d,err:=syncOneNativePackage(env,a)
		if err!=nil{return done,err}
		done=append(done,d)
	}
	entries, _ := os.ReadDir(dst)
	for _, e := range entries {
		p := filepath.Join(dst, e.Name())
		if e.IsDir() && !want[strings.ToLower(e.Name())] && isFile(filepath.Join(p, pkgMark)) {
			if err := os.RemoveAll(p); err != nil {
				return done, fmt.Errorf("%s: %v — close 3ds Max and try again", e.Name(), err)
			}
			done = append(done, Done{e.Name(), "plugin removed (no longer on the drive)"})
		}
	}
	return done, nil
}

// removeMaxPackages: Uninstall from this PC takes out the plugin add-ons it copied.
func removeMaxPackages(env Env) []Done {
	var done []Done
	if env.AppData == "" {
		return nil
	}
	dst := maxPackagesDir(env)
	entries, _ := os.ReadDir(dst)
	for _, e := range entries {
		p := filepath.Join(dst, e.Name())
		if e.IsDir() && isFile(filepath.Join(p, pkgMark)) && os.RemoveAll(p) == nil {
			done = append(done, Done{e.Name(), "plugin removed"})
		}
	}
	return done
}

// mirrorDir makes dst a copy of src (files that differ are copied, files src doesn't have are removed,
// the marker kept). Returns how many files changed.
func mirrorDir(src, dst string) (int, error) {
	return mirrorNativeFiles(src,dst,nil)
}
func mirrorNativeFiles(src,dst string,plan *nativePlan)(int,error){
	type fileCopy struct{from,to string}
	var copies []fileCopy
	var stale []string
	seen:=map[string]bool{pkgMark:true}
	xmlPath:=filepath.Join(dst,"PackageContents.xml")
	xmlChanged:=false
	err:=filepath.Walk(src,func(p string,info os.FileInfo,err error)error{
		if err!=nil{return err}
		rel,_:=filepath.Rel(src,p)
		if info.IsDir() || rel==stampName{return nil}
		rel=filepath.ToSlash(rel)
		if plan!=nil && plan.exclude[strings.ToLower(rel)]{return nil}
		seen[rel]=true
		t:=filepath.Join(dst,filepath.FromSlash(rel))
		if plan!=nil && strings.EqualFold(rel,"PackageContents.xml"){
			b,_:=os.ReadFile(t)
			xmlChanged=string(b)!=string(plan.xml)
			return nil
		}
		if !isFile(t)||hashOf(t)!=hashOf(p){copies=append(copies,fileCopy{p,t})}
		return nil
	})
	if err!=nil{return 0,err}
	if err=filepath.Walk(dst,func(p string,info os.FileInfo,err error)error{
		if err!=nil{return err}
		if !info.IsDir(){
			rel,_:=filepath.Rel(dst,p)
			if !seen[filepath.ToSlash(rel)]{stale=append(stale,p)}
		}
		return nil
	});err!=nil && !os.IsNotExist(err){return 0,err}
	if len(copies)+len(stale)>0 || xmlChanged {
		if err=nativePackageUnlocked(dst);err!=nil{return 0,err}
	}
	changed:=0
	for _,c:=range copies{
		if err=copyFile(c.from,c.to);err!=nil{return changed,err}
		changed++
	}
	if xmlChanged{
		f,e:=os.CreateTemp(dst,".package-*.tmp")
		if e!=nil{return changed,e}
		p:=f.Name()
		defer os.Remove(p)
		_,e=f.Write(plan.xml)
		ce:=f.Close()
		if e==nil{e=ce}
		if e!=nil{return changed,e}
		if e=os.Rename(p,xmlPath);e!=nil{return changed,e}
		changed++
	}
	for _,p:=range stale{
		if err=os.Remove(p);err!=nil{return changed,err}
		prune(filepath.Dir(p),dst)
		changed++
	}
	return changed,nil
}
