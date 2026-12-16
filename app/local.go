package main

// This PC: hooks each Studio Toolbar on the studio drive into the DCCs installed here, and takes
// the hooks out again. Only the installer's own files / marked lines are written or removed.
//
//	3ds Max  <LocalAppData>\Autodesk\3dsMax\<year> - 64bit\<lang>\scripts\startup\StudioToolbar-max_Start.ms
//	Nuke     ~\.nuke\init.py — a marked block with nuke.pluginAddPath(<root>/nuke)
//	Maya     <Documents>\maya\modules\StudioToolbar.mod + <Documents>\maya\<year>\prefs\shelves\shelf_StudioToolbar.mel
//	Houdini  <Documents>\houdini<ver>\packages\StudioToolbar.json
//	Blender  a local extensions repository on <root>\blender, set up by blender.exe in the background

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const defaultRoot = `T:\.studio-toolbar`
const markBegin = "# >>> Studio Toolbar (installer) >>>" // kept as is: finds blocks written by older versions
const markEnd = "# <<< Studio Toolbar (installer) <<<"
const msMark = "-- Installed by Studio Installer"
const mayaShelf = "shelf_StudioToolbar.mel"

// Env: where things are on this PC (overridable in tests).
type Env struct {
	Home, Documents, LocalAppData, AppData string
	ProgramFiles                           []string
}

func defaultEnv() Env {
	home, _ := os.UserHomeDir()
	pf := []string{}
	seen := map[string]bool{}
	for _, k := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
		if v := os.Getenv(k); v != "" && !seen[strings.ToLower(v)] {
			seen[strings.ToLower(v)] = true
			pf = append(pf, v)
		}
	}
	if len(pf) == 0 {
		pf = []string{`C:\Program Files`}
	}
	return Env{Home: home, Documents: documentsDir(home), LocalAppData: os.Getenv("LOCALAPPDATA"),
		AppData: os.Getenv("APPDATA"), ProgramFiles: pf}
}

// Target: one place a toolbar is hooked, e.g. 3ds Max 2026.
type Target struct {
	DCC, Label, Path, State, Note string // State: installed / missing / other root / needs first run / unknown
}

type Done struct{ Label, Msg string }

func normPath(p string) string {
	p = strings.ReplaceAll(filepath.Clean(strings.ReplaceAll(p, `\`, "/")), `\`, "/")
	return strings.TrimRight(strings.ToLower(p), "/")
}

func fwd(p string) string { return strings.ReplaceAll(p, `\`, "/") }

func readText(p string) (string, bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", false
	}
	return string(b), true
}

func writeText(p, s string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(s), 0o644)
}

func isFile(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }
func isDir(p string) bool  { st, err := os.Stat(p); return err == nil && st.IsDir() }

func glob(pattern string) []string { m, _ := filepath.Glob(pattern); return m }

func srcFile(root, key string, rel ...string) (string, error) {
	a := findApp(key)
	p := filepath.Join(append([]string{appDir(root, a)}, rel...)...)
	if !isFile(p) {
		return "", fmt.Errorf("%s isn't on the drive yet (%s) — install it there first", a.Label, p)
	}
	return p, nil
}

func verLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return len(pa) < len(pb)
}

func sortedKeys(m map[string]bool, less func(a, b string) bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return less(out[i], out[j]) })
	return out
}

// ── 3ds Max ──────────────────────────────────────────────────────────────────

var yearRe = regexp.MustCompile(`^(20\d\d)`)

func maxVersions(env Env) []string {
	years := map[string]bool{}
	for _, pf := range env.ProgramFiles {
		for _, d := range glob(filepath.Join(pf, "Autodesk", "3ds Max 20[0-9][0-9]")) {
			if isFile(filepath.Join(d, "3dsmax.exe")) {
				years[d[len(d)-4:]] = true
			}
		}
	}
	for _, d := range glob(filepath.Join(env.LocalAppData, "Autodesk", "3dsMax", "20[0-9][0-9] - 64bit")) {
		years[filepath.Base(d)[:4]] = true
	}
	for y := range years {
		if y < "2024" {
			delete(years, y)
		}
	}
	return sortedKeys(years, func(a, b string) bool { return a < b })
}

var langRe = regexp.MustCompile(`^[A-Z]{3}$`)

func maxStartups(env Env, year string) []string {
	base := filepath.Join(env.LocalAppData, "Autodesk", "3dsMax", year+" - 64bit")
	var out []string
	for _, d := range glob(filepath.Join(base, "*")) {
		if isDir(d) && langRe.MatchString(filepath.Base(d)) {
			out = append(out, filepath.Join(d, "scripts", "startup"))
		}
	}
	if len(out) == 0 {
		out = []string{filepath.Join(base, "ENU", "scripts", "startup")}
	}
	return out
}

var msPathRe = regexp.MustCompile(`(local\s+TOOLBAR_PATH\s*=\s*)@"[^"]*"`)
var msReadRe = regexp.MustCompile(`TOOLBAR_PATH\s*=\s*@"([^"]*)"`)

func maxScript(root string) (string, error) {
	p, err := srcFile(root, "max", "startup", "StudioToolbar-max_Start.ms")
	if err != nil {
		return "", err
	}
	text, _ := readText(p)
	py := filepath.Join(appDir(root, findApp("max")), "StudioToolbar-max.py")
	if !msPathRe.MatchString(text) {
		return "", errors.New("StudioToolbar-max_Start.ms: TOOLBAR_PATH not found")
	}
	text = msPathRe.ReplaceAllStringFunc(text, func(m string) string {
		return msPathRe.FindStringSubmatch(m)[1] + `@"` + py + `"`
	})
	return msMark + "\r\n" + text, nil
}

// maxPFStartup: the startup folder inside 3ds Max's own install (scripts\Startup) — hooks people add by hand.
func maxPFStartups(env Env, year string) []string {
	var out []string
	for _, pf := range env.ProgramFiles {
		d := filepath.Join(pf, "Autodesk", "3ds Max "+year, "scripts", "Startup")
		if isDir(d) {
			out = append(out, d)
		}
	}
	return out
}

// pointsTo: the text names the folder (any slashes, any case).
func pointsTo(text, dir string) bool {
	t := strings.ToLower(strings.ReplaceAll(text, `\`, "/"))
	for strings.Contains(t, "//") {
		t = strings.ReplaceAll(t, "//", "/")
	}
	return strings.Contains(t, normPath(dir))
}

var maxHookRe = regexp.MustCompile(`(?i)studio[-_ ]?toolbar`)

// maxHandHook: a startup script someone added by hand that loads the toolbar (not the installer's own file).
func maxHandHook(dirs []string) (string, string) {
	for _, d := range dirs {
		for _, pat := range []string{"*.ms", "*.mse", "*.mcr", "*.py"} {
			for _, f := range glob(filepath.Join(d, pat)) {
				text, ok := readText(f)
				if !ok || strings.HasPrefix(text, msMark) || !maxHookRe.MatchString(text) {
					continue
				}
				return f, text
			}
		}
	}
	return "", ""
}

func maxTargets(env Env, root string) []Target {
	var out []Target
	want := appDir(root, findApp("max"))
	for _, y := range maxVersions(env) {
		user := maxStartups(env, y)
		// by hand in Max's own scripts\Startup: counts for every language of that version
		if f, text := maxHandHook(maxPFStartups(env, y)); f != "" {
			t := Target{DCC: "max", Label: y, Path: f, State: "other root", Note: "added by hand — reads the toolbar from another folder"}
			if pointsTo(text, want) {
				t.State, t.Note = "installed", "added by hand"
			}
			out = append(out, t)
			continue
		}
		for _, st := range user {
			p := filepath.Join(st, "StudioToolbar-max_Start.ms")
			lang := filepath.Base(filepath.Dir(filepath.Dir(st)))
			label := y
			if lang != "ENU" {
				label = y + " " + lang
			}
			t := Target{DCC: "max", Label: label, Path: p, State: "missing"}
			if text, ok := readText(p); ok {
				t.State = "other root"
				if m := msReadRe.FindStringSubmatch(text); m != nil && normPath(filepath.Dir(strings.ReplaceAll(m[1], `\`, "/"))) == normPath(want) {
					t.State = "installed"
				} else if !strings.HasPrefix(text, msMark) && pointsTo(text, want) {
					t.State, t.Note = "installed", "added by hand"
				}
			} else if f, text := maxHandHook([]string{st}); f != "" {
				t.Path, t.State, t.Note = f, "other root", "added by hand — reads the toolbar from another folder"
				if pointsTo(text, want) {
					t.State, t.Note = "installed", "added by hand"
				}
			}
			out = append(out, t)
		}
	}
	return out
}

// ── Nuke ─────────────────────────────────────────────────────────────────────

var nukeDirRe = regexp.MustCompile(`^Nuke(\d+\.\d+)`)
var nukeByHand = regexp.MustCompile(`(?i)pluginAddPath\([^)]*studio-toolbar[/\\]+nuke`)
var nukeLineRe = regexp.MustCompile(`(?i)(pluginAddPath\(\s*r?["'])([^"']*studio-toolbar[/\\]+nuke)(["'])`)

func nukeVersions(env Env) []string {
	vers := map[string]bool{}
	for _, pf := range env.ProgramFiles {
		for _, d := range glob(filepath.Join(pf, "Nuke*")) {
			if m := nukeDirRe.FindStringSubmatch(filepath.Base(d)); m != nil {
				vers[m[1]] = true
			}
		}
	}
	return sortedKeys(vers, verLess)
}

func nukeInit(env Env) string { return filepath.Join(env.Home, ".nuke", "init.py") }
func nukeMenu(env Env) string { return filepath.Join(env.Home, ".nuke", "menu.py") }

func nukeBlock(root string) string {
	return fmt.Sprintf("%s\nimport nuke\nnuke.pluginAddPath(%q)\n%s\n", markBegin, fwd(appDir(root, findApp("nuke"))), markEnd)
}

var blockRe = regexp.MustCompile(`(?s)\n?` + regexp.QuoteMeta(markBegin) + `.*?` + regexp.QuoteMeta(markEnd) + `\n?`)

func stripBlock(text string) string {
	out := strings.TrimRight(blockRe.ReplaceAllString(text, "\n"), "\n")
	if strings.TrimSpace(out) == "" {
		return ""
	}
	return out + "\n"
}

// nukeHand: where the toolbar is loaded without the installer — a pluginAddPath line in init.py or
// menu.py, or NUKE_PATH. Returns the file (or "NUKE_PATH") and whether it is this drive's toolbar.
func nukeHand(env Env, root string) (string, bool) {
	want := appDir(root, findApp("nuke"))
	for _, p := range []string{nukeInit(env), nukeMenu(env)} {
		text, _ := readText(p)
		for _, m := range nukeByHand.FindAllString(stripBlock(text), -1) {
			if pointsTo(m, want) {
				return p, true
			}
		}
		if nukeByHand.MatchString(stripBlock(text)) {
			return p, false
		}
	}
	for _, part := range filepath.SplitList(os.Getenv("NUKE_PATH")) {
		if part != "" && normPath(part) == normPath(want) {
			return "NUKE_PATH", true
		}
	}
	return "", false
}

func nukeTargets(env Env, root string) []Target {
	vers := nukeVersions(env)
	text, _ := readText(nukeInit(env))
	label := strings.Join(vers, ", ")
	if label == "" {
		label = "all versions"
	}
	if f, ok := nukeHand(env, root); f != "" {
		t := Target{DCC: "nuke", Label: label, Path: f, State: "other root", Note: "added by hand in " + filepath.Base(f) + " — reads the toolbar from another folder"}
		if ok {
			t.State, t.Note = "installed", "added by hand in "+filepath.Base(f)
		}
		return []Target{t}
	}
	switch {
	case strings.Contains(text, markBegin):
		state := "other root"
		if strings.Contains(text, fwd(appDir(root, findApp("nuke")))) {
			state = "installed"
		}
		return []Target{{DCC: "nuke", Label: label, Path: nukeInit(env), State: state}}
	case len(vers) == 0:
		return nil
	}
	return []Target{{DCC: "nuke", Label: label, Path: nukeInit(env), State: "missing"}}
}

// ── Maya ─────────────────────────────────────────────────────────────────────

func mayaVersions(env Env) []string {
	years := map[string]bool{}
	for _, pf := range env.ProgramFiles {
		for _, d := range glob(filepath.Join(pf, "Autodesk", "Maya20[0-9][0-9]")) {
			if isFile(filepath.Join(d, "bin", "maya.exe")) {
				years[d[len(d)-4:]] = true
			}
		}
	}
	for _, d := range glob(filepath.Join(env.Documents, "maya", "20[0-9][0-9]")) {
		if isDir(d) {
			years[filepath.Base(d)] = true
		}
	}
	for y := range years {
		if y < "2022" {
			delete(years, y)
		}
	}
	return sortedKeys(years, func(a, b string) bool { return a < b })
}

func mayaMod(env Env) string {
	return filepath.Join(env.Documents, "maya", "modules", "StudioToolbar.mod")
}

const mayaShelfText = "global proc shelf_StudioToolbar () {\n" +
	"    global string $gBuffStr;\n    global string $gBuffStr0;\n    global string $gBuffStr1;\n\n" +
	"    shelfButton -enableCommandRepeat 1 -enable 1 -width 35 -height 35 -manage 1 -visible 1\n" +
	"        -preventOverride 0 -annotation \"Studio Toolbar - pipeline\" -enableBackground 0\n" +
	"        -align \"center\" -label \"Studio Toolbar\" -labelOffset 0 -font \"plainLabelFont\"\n" +
	"        -imageOverlayLabel \"STM\" -overlayLabelColor 0.8 0.8 0.8 -overlayLabelBackColor 0 0 0 0.5\n" +
	"        -image \"pythonFamily.png\" -image1 \"pythonFamily.png\" -style \"iconOnly\"\n" +
	"        -marginWidth 1 -marginHeight 1\n" +
	"        -command \"import studiotoolbar_maya; studiotoolbar_maya.show()\"\n" +
	"        -sourceType \"python\" -commandRepeatable 1 -flat 1\n    ;\n}\n"

var modRe = regexp.MustCompile(`(?m)^(\+\s+StudioToolbar\s+\S+\s+)(.+?)\s*$`)

func mayaTargets(env Env, root string) []Target {
	vers := mayaVersions(env)
	if len(vers) == 0 && !isFile(mayaMod(env)) {
		return nil
	}
	state := "missing"
	if text, ok := readText(mayaMod(env)); ok {
		state = "other root"
		if m := modRe.FindStringSubmatch(text); m != nil && normPath(m[2]) == normPath(appDir(root, findApp("maya"))) {
			state = "installed"
		}
	}
	out := []Target{{DCC: "maya", Label: "module", Path: mayaMod(env), State: state}}
	for _, y := range vers {
		prefs := filepath.Join(env.Documents, "maya", y, "prefs")
		p := filepath.Join(prefs, "shelves", mayaShelf)
		t := Target{DCC: "maya", Label: y + " shelf", Path: p, State: "missing"}
		switch {
		case isFile(p):
			t.State = "installed"
		case !isDir(prefs):
			t.State, t.Note = "needs first run", "open Maya "+y+" once, then Install again for the shelf"
		}
		out = append(out, t)
	}
	return out
}

// ── Houdini ──────────────────────────────────────────────────────────────────

var houDirRe = regexp.MustCompile(`^Houdini (\d+\.\d+)`)
var houDocRe = regexp.MustCompile(`^houdini(\d+\.\d+)$`)

func houdiniVersions(env Env) []string {
	vers := map[string]bool{}
	for _, pf := range env.ProgramFiles {
		for _, d := range glob(filepath.Join(pf, "Side Effects Software", "Houdini *")) {
			if m := houDirRe.FindStringSubmatch(filepath.Base(d)); m != nil {
				vers[m[1]] = true
			}
		}
	}
	for _, d := range glob(filepath.Join(env.Documents, "houdini*")) {
		if m := houDocRe.FindStringSubmatch(filepath.Base(d)); m != nil && isDir(d) {
			vers[m[1]] = true
		}
	}
	for v := range vers {
		if major, _ := strconv.Atoi(strings.Split(v, ".")[0]); major < 20 {
			delete(vers, v)
		}
	}
	return sortedKeys(vers, verLess)
}

func houdiniJSON(env Env, v string) string {
	return filepath.Join(env.Documents, "houdini"+v, "packages", "StudioToolbar.json")
}

type houPkg struct {
	Env  []map[string]string `json:"env"`
	Path string              `json:"path"`
}

func houdiniTargets(env Env, root string) []Target {
	var out []Target
	want := normPath(appDir(root, findApp("houdini")))
	for _, v := range houdiniVersions(env) {
		p := houdiniJSON(env, v)
		state := "missing"
		if text, ok := readText(p); ok {
			state = "other root"
			var pk houPkg
			if json.Unmarshal([]byte(text), &pk) == nil {
				for _, e := range pk.Env {
					if g, ok := e["STUDIOTOOLBAR_HOUDINI"]; ok && normPath(g) == want {
						state = "installed"
					}
				}
			}
		}
		out = append(out, Target{DCC: "houdini", Label: v, Path: p, State: state})
	}
	return out
}

// ── Blender ──────────────────────────────────────────────────────────────────

const blenderScript = `
import bpy, os, sys, json
args = sys.argv[sys.argv.index("--") + 1:]
mode, root = args[0], args[1]
norm = lambda p: os.path.normcase(os.path.normpath(bpy.path.abspath(p))).rstrip("\\/")
prefs = bpy.context.preferences
repos = prefs.extensions.repos
mine = [r for r in repos if r.use_custom_directory and norm(r.custom_directory) == norm(root)]
out = {"ok": True, "had": bool(mine)}
if mode == "check":
    out["enabled"] = bool(mine) and ("bl_ext.%s.studio_toolbar" % mine[0].module) in prefs.addons
elif mode == "install":
    r = mine[0] if mine else repos.new(name="Studio Toolbar", module="studio_toolbar_studio", custom_directory=root)
    r.use_custom_directory = True
    r.custom_directory = root
    r.enabled = True
    try:
        bpy.ops.extensions.repo_refresh_all()
    except Exception as exc:
        out["refresh"] = str(exc)
    bpy.ops.preferences.addon_enable(module="bl_ext.%s.studio_toolbar" % r.module)
    bpy.ops.wm.save_userpref()
    out["enabled"] = ("bl_ext.%s.studio_toolbar" % r.module) in prefs.addons
elif mode == "remove":
    for r in mine:
        try:
            bpy.ops.preferences.addon_disable(module="bl_ext.%s.studio_toolbar" % r.module)
        except Exception:
            pass
        repos.remove(r)
    bpy.ops.wm.save_userpref()
print("STINSTALLER " + json.dumps(out))
`

var blDirRe = regexp.MustCompile(`(?i)^Blender[ _-]?(\d+\.\d+)`)
var blVerRe = regexp.MustCompile(`^(\d+)\.(\d+)`)

type blender struct{ Version, Exe string }

// blenderExeVersion: "4.5" from the folder name, else from blender.exe's own version.
func blenderExeVersion(exe string) string {
	if m := blDirRe.FindStringSubmatch(filepath.Base(filepath.Dir(exe))); m != nil {
		return m[1]
	}
	if m := blVerRe.FindStringSubmatch(exeVersion(exe)); m != nil {
		return m[1] + "." + m[2]
	}
	return ""
}

// blenderCandidates: every blender.exe this PC has where people put it — Program Files (any folder
// name), Steam, LocalAppData\Programs, and the one Windows opens .blend files with.
func blenderCandidates(env Env) []string {
	var out []string
	for _, pf := range env.ProgramFiles {
		out = append(out, glob(filepath.Join(pf, "Blender Foundation", "*", "blender.exe"))...)
		out = append(out, glob(filepath.Join(pf, "Blender*", "blender.exe"))...)
		out = append(out, glob(filepath.Join(pf, "Steam", "steamapps", "common", "Blender", "blender.exe"))...)
	}
	if env.LocalAppData != "" {
		out = append(out, glob(filepath.Join(env.LocalAppData, "Programs", "Blender Foundation", "*", "blender.exe"))...)
	}
	out = append(out, blenderFromSystem()...)
	return out
}

func blenders(env Env) []blender {
	found := map[string]string{}
	for _, exe := range blenderCandidates(env) {
		if !isFile(exe) {
			continue
		}
		v := blenderExeVersion(exe)
		if v == "" || verLess(v, "4.2") {
			continue
		}
		if _, ok := found[v]; !ok {
			found[v] = exe
		}
	}
	keys := map[string]bool{}
	for k := range found {
		keys[k] = true
	}
	var out []blender
	for _, v := range sortedKeys(keys, verLess) {
		out = append(out, blender{v, found[v]})
	}
	return out
}

// blenderConfig: <AppData>\Blender Foundation\Blender\<ver> (or the portable one next to blender.exe).
func blenderConfig(env Env, b blender) string {
	portable := filepath.Join(filepath.Dir(b.Exe), "portable")
	if isDir(portable) {
		return portable
	}
	return filepath.Join(env.AppData, "Blender Foundation", "Blender", b.Version)
}

// blenderHooked: without starting Blender — the preferences name the drive's repository, or the add-on
// was put in by hand (extensions / scripts\addons).
func blenderHooked(env Env, b blender, repo string) (state, note string) {
	cfg := blenderConfig(env, b)
	if prefs, err := os.ReadFile(filepath.Join(cfg, "config", "userpref.blend")); err == nil {
		low := strings.ToLower(strings.ReplaceAll(string(prefs), `\`, "/"))
		if strings.Contains(low, normPath(repo)) {
			return "installed", ""
		}
	}
	for _, d := range append(glob(filepath.Join(cfg, "extensions", "*", "studio_toolbar")),
		filepath.Join(cfg, "scripts", "addons", "studio_toolbar")) {
		if isDir(d) {
			return "other root", "added by hand in " + d
		}
	}
	if !isDir(cfg) {
		return "missing", "not opened yet on this PC — Install works anyway"
	}
	return "missing", ""
}

var blOutRe = regexp.MustCompile(`(?m)^STINSTALLER (.*)$`)

func runBlender(exe, mode, repo string, timeout time.Duration) (map[string]any, error) {
	f, err := os.CreateTemp("", "stinstaller_bl_*.py")
	if err != nil {
		return nil, err
	}
	f.WriteString(blenderScript)
	f.Close()
	defer os.Remove(f.Name())
	cmd := exec.Command(exe, "--background", "--python", f.Name(), "--", mode, repo)
	hideWindow(cmd)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("Blender: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(timeout):
		cmd.Process.Kill()
		return nil, errors.New("Blender didn't finish in time")
	}
	m := blOutRe.FindStringSubmatch(stdout.String())
	if m == nil {
		lines := strings.Split(strings.TrimSpace(stderr.String()+stdout.String()), "\n")
		if len(lines) > 3 {
			lines = lines[len(lines)-3:]
		}
		return nil, fmt.Errorf("Blender didn't answer: %s", strings.Join(lines, " / "))
	}
	var res map[string]any
	if err := json.Unmarshal([]byte(m[1]), &res); err != nil {
		return nil, err
	}
	return res, nil
}

func blenderRepo(root string) string { return filepath.Dir(appDir(root, findApp("blender"))) }

func blenderTargets(env Env, root string, check bool) []Target {
	var out []Target
	for _, b := range blenders(env) {
		t := Target{DCC: "blender", Label: b.Version, Path: b.Exe}
		t.State, t.Note = blenderHooked(env, b, blenderRepo(root))
		if check {
			if r, err := runBlender(b.Exe, "check", blenderRepo(root), 2*time.Minute); err == nil {
				t.State, t.Note = "missing", ""
				if r["enabled"] == true {
					t.State = "installed"
				}
			} else {
				t.Note = err.Error()
			}
		}
		out = append(out, t)
	}
	return out
}

// ── public ───────────────────────────────────────────────────────────────────

var allDCCs = []string{"max", "nuke", "maya", "houdini", "blender"}

func localTargets(root string, env Env, dccs []string, checkBlender bool) []Target {
	if dccs == nil {
		dccs = allDCCs
	}
	var out []Target
	for _, d := range dccs {
		switch d {
		case "max":
			out = append(out, maxTargets(env, root)...)
		case "nuke":
			out = append(out, nukeTargets(env, root)...)
		case "maya":
			out = append(out, mayaTargets(env, root)...)
		case "houdini":
			out = append(out, houdiniTargets(env, root)...)
		case "blender":
			out = append(out, blenderTargets(env, root, checkBlender)...)
		}
	}
	return out
}

// localInstall hooks one toolbar into every version of its program on this PC.
func localInstall(root, dcc string, env Env) ([]Done, error) {
	var done []Done
	switch dcc {
	case "max":
		text, err := maxScript(root)
		if err != nil {
			return nil, err
		}
		for _, t := range maxTargets(env, root) {
			if strings.HasPrefix(t.Note, "added by hand") {
				if t.State == "installed" {
					done = append(done, Done{t.Label, "already in " + t.Path + " (added by hand) — left as it is"})
					continue
				}
				// by hand, to another folder: point it here when it's a copy of the toolbar's script
				if old, ok := readText(t.Path); ok && msPathRe.MatchString(old) {
					py := filepath.Join(appDir(root, findApp("max")), "StudioToolbar-max.py")
					fixed := msPathRe.ReplaceAllStringFunc(old, func(m string) string { return msPathRe.FindStringSubmatch(m)[1] + `@"` + py + `"` })
					if err := os.WriteFile(t.Path, []byte(fixed), 0o644); err != nil {
						return done, fmt.Errorf("3ds Max %s: %s loads the toolbar from another folder and can't be changed (%v) — run Studio Installer as administrator once, or delete that file", t.Label, t.Path, err)
					}
					done = append(done, Done{t.Label, "pointed " + filepath.Base(t.Path) + " to this drive"})
					continue
				}
				return done, fmt.Errorf("3ds Max %s: %s loads a toolbar from another folder — delete it, then Install on this PC", t.Label, t.Path)
			}
			if err := writeText(t.Path, text); err != nil {
				return done, err
			}
			done = append(done, Done{t.Label, "startup script"})
		}
	case "nuke":
		p := nukeInit(env)
		old, _ := readText(p)
		if f, ok := nukeHand(env, root); f != "" && !ok && f != "NUKE_PATH" {
			txt, _ := readText(f)
			if nukeLineRe.MatchString(txt) {
				fixed := nukeLineRe.ReplaceAllString(txt, "${1}"+fwd(appDir(root, findApp("nuke")))+"${3}")
				if err := writeText(f, fixed); err != nil {
					return nil, err
				}
				if strings.Contains(old, markBegin) && f != p {
					writeText(p, stripBlock(old))
				}
				done = append(done, Done{"all versions", "pointed " + filepath.Base(f) + " to this drive"})
				break
			}
		}
		if f, ok := nukeHand(env, root); f != "" && ok {
			if strings.Contains(old, markBegin) { // both: the installer's block would load it twice
				writeText(p, stripBlock(old))
			}
			done = append(done, Done{"all versions", "already in " + filepath.Base(f) + " (added by hand) — left as it is"})
			break
		}
		base := stripBlock(old)
		if base != "" && !strings.HasSuffix(base, "\n") {
			base += "\n"
		}
		if err := writeText(p, base+nukeBlock(root)); err != nil {
			return nil, err
		}
		done = append(done, Done{"all versions", "init.py"})
	case "maya":
		src, err := srcFile(root, "maya", "modules", "StudioToolbar.mod")
		if err != nil {
			return nil, err
		}
		text, _ := readText(src)
		path := fwd(appDir(root, findApp("maya")))
		replaced := false
		text = modRe.ReplaceAllStringFunc(text, func(m string) string {
			if replaced {
				return m
			}
			replaced = true
			return modRe.FindStringSubmatch(m)[1] + path
		})
		if err := writeText(mayaMod(env), text); err != nil {
			return nil, err
		}
		done = append(done, Done{"module", "StudioToolbar.mod"})
		for _, t := range mayaTargets(env, root) {
			if !strings.HasSuffix(t.Label, "shelf") {
				continue
			}
			if t.State == "needs first run" {
				done = append(done, Done{t.Label, t.Note})
				continue
			}
			if !isFile(t.Path) {
				if err := writeText(t.Path, mayaShelfText); err != nil {
					return done, err
				}
			}
			done = append(done, Done{t.Label, "shelf"})
		}
	case "houdini":
		src, err := srcFile(root, "houdini", "packages", "StudioToolbar.json")
		if err != nil {
			return nil, err
		}
		text, _ := readText(src)
		var pk map[string]any
		if err := json.Unmarshal([]byte(text), &pk); err != nil {
			return nil, fmt.Errorf("StudioToolbar.json: %v", err)
		}
		if envs, ok := pk["env"].([]any); ok {
			for _, e := range envs {
				if m, ok := e.(map[string]any); ok {
					if _, ok := m["STUDIOTOOLBAR_HOUDINI"]; ok {
						m["STUDIOTOOLBAR_HOUDINI"] = fwd(appDir(root, findApp("houdini")))
					}
				}
			}
		}
		out, _ := json.MarshalIndent(pk, "", "    ")
		for _, t := range houdiniTargets(env, root) {
			if err := writeText(t.Path, string(out)+"\n"); err != nil {
				return done, err
			}
			done = append(done, Done{t.Label, "package"})
		}
	case "blender":
		if _, err := srcFile(root, "blender", "blender_manifest.toml"); err != nil {
			return nil, err
		}
		for _, b := range blenders(env) {
			r, err := runBlender(b.Exe, "install", blenderRepo(root), 3*time.Minute)
			if err != nil {
				return done, err
			}
			msg := "repository added — enable Studio Toolbar in Preferences ▸ Add-ons"
			if r["enabled"] == true {
				msg = "extension enabled"
			}
			done = append(done, Done{b.Version, msg})
		}
	default:
		return nil, fmt.Errorf("unknown program %s", dcc)
	}
	if len(done) == 0 {
		return nil, fmt.Errorf("%s isn't installed on this PC", labelOfDCC(dcc))
	}
	return done, nil
}

func labelOfDCC(dcc string) string {
	for _, a := range Apps {
		if a.DCC == dcc {
			return a.Label
		}
	}
	return dcc
}

// localUninstall takes the hooks out (only the installer's files / marked lines).
func localUninstall(root, dcc string, env Env) ([]Done, error) {
	var done []Done
	switch dcc {
	case "max":
		for _, t := range maxTargets(env, root) {
			if strings.HasPrefix(t.Note, "added by hand") {
				done = append(done, Done{t.Label, "added by hand in " + t.Path + " — left as it is"})
				continue
			}
			if os.Remove(t.Path) == nil {
				done = append(done, Done{t.Label, "startup script removed"})
			}
		}
	case "nuke":
		p := nukeInit(env)
		if old, ok := readText(p); ok && strings.Contains(old, markBegin) {
			if err := writeText(p, stripBlock(old)); err != nil {
				return nil, err
			}
			done = append(done, Done{"all versions", "removed from init.py"})
		}
	case "maya":
		for _, t := range mayaTargets(env, root) {
			if os.Remove(t.Path) == nil {
				done = append(done, Done{t.Label, "removed"})
			}
		}
	case "houdini":
		for _, t := range houdiniTargets(env, root) {
			if os.Remove(t.Path) == nil {
				done = append(done, Done{t.Label, "package removed"})
			}
		}
	case "blender":
		for _, b := range blenders(env) {
			if _, err := runBlender(b.Exe, "remove", blenderRepo(root), 3*time.Minute); err != nil {
				return done, err
			}
			done = append(done, Done{b.Version, "repository removed"})
		}
	}
	return done, nil
}
