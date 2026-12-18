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

// nukeBlock: the installer's block in init.py; vers = the Nuke versions that load it (nil: every version).
func nukeBlock(root string, vers []string) string {
	add := fmt.Sprintf("nuke.pluginAddPath(%q)", fwd(appDir(root, findApp("nuke"))))
	if vers != nil {
		q := make([]string, len(vers))
		for i, v := range vers {
			q[i] = fmt.Sprintf("%q", v)
		}
		add = fmt.Sprintf("if \"%%d.%%d\" %% (nuke.NUKE_VERSION_MAJOR, nuke.NUKE_VERSION_MINOR) in (%s,):\n    %s", strings.Join(q, ", "), add)
	}
	return fmt.Sprintf("%s\nimport nuke\n%s\n%s\n", markBegin, add, markEnd)
}

var blockRe = regexp.MustCompile(`(?s)\n?` + regexp.QuoteMeta(markBegin) + `.*?` + regexp.QuoteMeta(markEnd) + `\n?`)
var blockVersRe = regexp.MustCompile(`NUKE_VERSION_MINOR\)\s+in\s+\(([^)]*)\)`)
var quotedRe = regexp.MustCompile(`"([^"]*)"`)

func stripBlock(text string) string {
	out := strings.TrimRight(blockRe.ReplaceAllString(text, "\n"), "\n")
	if strings.TrimSpace(out) == "" {
		return ""
	}
	return out + "\n"
}

// activeLines: the lines that aren't comments.
func activeLines(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
			out = append(out, l)
		}
	}
	return out
}

// nukeHand: where the toolbar is loaded without the installer — a pluginAddPath line in init.py or
// menu.py, or NUKE_PATH. Returns the file (or "NUKE_PATH") and whether it is this drive's toolbar.
func nukeHand(env Env, root string) (string, bool) {
	want := appDir(root, findApp("nuke"))
	for _, p := range []string{nukeInit(env), nukeMenu(env)} {
		text, _ := readText(p)
		found := false
		for _, l := range activeLines(stripBlock(text)) {
			if nukeByHand.MatchString(l) {
				if pointsTo(l, want) {
					return p, true
				}
				found = true
			}
		}
		if found {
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

// nukeBlockState: the installer's block — which versions load it (all = every version) and from where.
func nukeBlockState(env Env, root string) (has, all, here bool, vers map[string]bool) {
	text, _ := readText(nukeInit(env))
	m := blockRe.FindString(text)
	if m == "" {
		return
	}
	has, here, vers = true, strings.Contains(m, fwd(appDir(root, findApp("nuke")))), map[string]bool{}
	if v := blockVersRe.FindStringSubmatch(m); v != nil {
		for _, q := range quotedRe.FindAllStringSubmatch(v[1], -1) {
			vers[q[1]] = true
		}
	} else {
		all = true
	}
	return
}

func nukeTargets(env Env, root string) []Target {
	vers := nukeVersions(env)
	labels := vers
	if len(labels) == 0 {
		labels = []string{"all versions"}
	}
	f, ok := nukeHand(env, root)
	has, all, here, bv := nukeBlockState(env, root)
	if len(vers) == 0 && f == "" && !has {
		return nil
	}
	var out []Target
	for _, v := range labels {
		t := Target{DCC: "nuke", Label: v, Path: nukeInit(env), State: "missing"}
		switch {
		case f != "":
			t.Path, t.State, t.Note = f, "other root", "added by hand in "+filepath.Base(f)+" — reads the toolbar from another folder"
			if ok {
				t.State, t.Note = "installed", "added by hand in "+filepath.Base(f)
			}
		case has && (all || bv[v]):
			t.State = "other root"
			if here {
				t.State = "installed"
			}
		}
		out = append(out, t)
	}
	return out
}

var nukeHandLineRe = regexp.MustCompile(`(?im)^([ \t]*)([^#\n]*pluginAddPath\([^)\n]*studio-toolbar[/\\]+nuke[^\n]*)$`)

// nukeSync: the hook in init.py for the ticked versions; a line added by hand is left, pointed here,
// or — when only some versions are wanted — commented out so the installer's block can choose them.
func nukeSync(root string, env Env) ([]Done, error) {
	p := nukeInit(env)
	old, _ := readText(p)
	vers := nukeVersions(env)
	var on []string
	var done []Done
	for _, v := range vers {
		if hookSkipped("nuke", v) {
			done = append(done, Done{v, "skipped (unticked)"})
		} else {
			on = append(on, v)
		}
	}
	some := len(on) < len(vers)
	f, ok := nukeHand(env, root)
	if f == "NUKE_PATH" && some {
		return nil, errors.New("Nuke: NUKE_PATH loads the toolbar for every version — take it out of NUKE_PATH to choose the versions")
	}
	if f != "" && !some {
		switch {
		case ok:
			if strings.Contains(old, markBegin) { // both would load it twice
				writeText(p, stripBlock(old))
			}
			return []Done{{"all versions", "already in " + filepath.Base(f) + " (added by hand) — left as it is"}}, nil
		case f != "NUKE_PATH":
			txt, _ := readText(f)
			if nukeLineRe.MatchString(txt) {
				if err := writeText(f, nukeLineRe.ReplaceAllString(txt, "${1}"+fwd(appDir(root, findApp("nuke")))+"${3}")); err != nil {
					return nil, err
				}
				if strings.Contains(old, markBegin) && f != p {
					writeText(p, stripBlock(old))
				}
				return []Done{{"all versions", "pointed " + filepath.Base(f) + " to this drive"}}, nil
			}
		}
	}
	if f != "" && f != "NUKE_PATH" {
		txt, _ := readText(f)
		txt = nukeHandLineRe.ReplaceAllString(txt, "${1}# (versions chosen in Studio Installer) ${2}")
		if err := writeText(f, txt); err != nil {
			return nil, err
		}
		done = append(done, Done{"all versions", "line in " + filepath.Base(f) + " commented out — Studio Installer chooses the versions now"})
		if f == p {
			old = txt
		}
	}
	base := stripBlock(old)
	if len(on) == 0 && len(vers) > 0 {
		if strings.Contains(old, markBegin) {
			if err := writeText(p, base); err != nil {
				return nil, err
			}
		}
		return done, nil
	}
	var which []string
	if some {
		which = on
	}
	if err := writeText(p, base+nukeBlock(root, which)); err != nil {
		return nil, err
	}
	if len(vers) == 0 {
		return append(done, Done{"all versions", "init.py"}), nil
	}
	for _, v := range on {
		done = append(done, Done{v, "init.py"})
	}
	return done, nil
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

// modLineRe: a module line, with conditions (MAYAVERSION:2026 PLATFORM:win64 …) or without.
var modLineRe = regexp.MustCompile(`(?m)^\+\s+((?:[A-Za-z_]+:\S+\s+)*)StudioToolbar\s+(\S+)\s+(.+?)\s*$`)
var mayaVerCondRe = regexp.MustCompile(`MAYAVERSION:(\d{4})`)

func mayaShelfPath(env Env, y string) string {
	return filepath.Join(env.Documents, "maya", y, "prefs", "shelves", mayaShelf)
}

func mayaTargets(env Env, root string) []Target {
	vers := mayaVersions(env)
	if len(vers) == 0 {
		return nil
	}
	text, _ := readText(mayaMod(env))
	want := normPath(appDir(root, findApp("maya")))
	covered := map[string]string{} // year ("" = every version) → state
	for _, m := range modLineRe.FindAllStringSubmatch(text, -1) {
		state := "other root"
		if normPath(m[3]) == want {
			state = "installed"
		}
		y := ""
		if c := mayaVerCondRe.FindStringSubmatch(m[1]); c != nil {
			y = c[1]
		}
		covered[y] = state
	}
	var out []Target
	for _, y := range vers {
		t := Target{DCC: "maya", Label: y, Path: mayaMod(env), State: "missing"}
		if st, ok := covered[y]; ok {
			t.State = st
		} else if st, ok := covered[""]; ok {
			t.State = st
		}
		if t.State == "installed" && !isFile(mayaShelfPath(env, y)) {
			if !isDir(filepath.Join(env.Documents, "maya", y, "prefs")) {
				t.State, t.Note = "needs first run", "open Maya "+y+" once, then Install again for the shelf"
			} else {
				t.Note = "no shelf yet — Install adds it"
			}
		}
		out = append(out, t)
	}
	return out
}

func mayaSync(root string, env Env) ([]Done, error) {
	src, err := srcFile(root, "maya", "modules", "StudioToolbar.mod")
	if err != nil {
		return nil, err
	}
	text, _ := readText(src)
	m := modRe.FindStringSubmatch(text)
	if m == nil {
		return nil, errors.New("StudioToolbar.mod: no StudioToolbar line")
	}
	head := strings.TrimSpace(m[1]) // "+ StudioToolbar 0.1.0"
	path := fwd(appDir(root, findApp("maya")))
	vers := mayaVersions(env)
	var on []string
	var done []Done
	for _, y := range vers {
		if hookSkipped("maya", y) {
			done = append(done, Done{y, "skipped (unticked)"})
			if sh := mayaShelfPath(env, y); strings.Contains(read0(sh), "studiotoolbar_maya") {
				os.Remove(sh)
			}
		} else {
			on = append(on, y)
		}
	}
	if len(on) == 0 {
		os.Remove(mayaMod(env))
		return done, nil
	}
	var lines string
	if len(on) == len(vers) {
		lines = head + " " + path
	} else {
		var l []string
		for _, y := range on {
			l = append(l, "+ MAYAVERSION:"+y+" "+strings.TrimSpace(strings.TrimPrefix(head, "+"))+" "+path)
		}
		lines = strings.Join(l, "\n")
	}
	replaced := false
	out := modRe.ReplaceAllStringFunc(text, func(x string) string {
		if replaced {
			return x
		}
		replaced = true
		return lines
	})
	if err := writeText(mayaMod(env), out); err != nil {
		return nil, err
	}
	for _, y := range on {
		prefs := filepath.Join(env.Documents, "maya", y, "prefs")
		if !isDir(prefs) {
			done = append(done, Done{y, "module · open Maya " + y + " once, then Install again for the shelf"})
			continue
		}
		if sh := mayaShelfPath(env, y); !isFile(sh) {
			if err := writeText(sh, mayaShelfText); err != nil {
				return done, err
			}
		}
		done = append(done, Done{y, "module + shelf"})
	}
	return done, nil
}

func read0(p string) string { t, _ := readText(p); return t }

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

// localInstall hooks one toolbar into every ticked version of its program on this PC, and takes the
// installer's hook out of the versions that were unticked (Skip in the settings).
func localInstall(root, dcc string, env Env) ([]Done, error) {
	if len(localTargets(root, env, []string{dcc}, false)) == 0 {
		return nil, fmt.Errorf("%s isn't installed on this PC", labelOfDCC(dcc))
	}
	var done []Done
	switch dcc {
	case "max":
		text, err := maxScript(root)
		if err != nil {
			return nil, err
		}
		for _, t := range maxTargets(env, root) {
			hand := strings.HasPrefix(t.Note, "added by hand")
			if hookSkipped("max", t.Label) {
				switch {
				case hand:
					if err := os.Rename(t.Path, t.Path+".disabled"); err != nil {
						return done, fmt.Errorf("3ds Max %s: %s was added by hand and can't be turned off (%v) — run Studio Installer as administrator once, or delete that file", t.Label, t.Path, err)
					}
					done = append(done, Done{t.Label, "turned off — " + filepath.Base(t.Path) + " renamed to .disabled"})
				case t.State != "missing" && os.Remove(t.Path) == nil:
					done = append(done, Done{t.Label, "removed (unticked)"})
				default:
					done = append(done, Done{t.Label, "skipped (unticked)"})
				}
				continue
			}
			if hand {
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
		pk, err := syncMaxPackages(root, env) // plugin add-ons (Studio Outliner…) → this PC's ApplicationPlugins
		done = append(done, pk...)
		if err != nil {
			return done, err
		}
	case "nuke":
		return nukeSync(root, env)
	case "maya":
		return mayaSync(root, env)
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
			if hookSkipped("houdini", t.Label) {
				msg := "skipped (unticked)"
				if os.Remove(t.Path) == nil {
					msg = "removed (unticked)"
				}
				done = append(done, Done{t.Label, msg})
				continue
			}
			if err := writeText(t.Path, string(out)+"\n"); err != nil {
				return done, err
			}
			done = append(done, Done{t.Label, "package"})
		}
	case "blender":
		if _, err := srcFile(root, "blender", "blender_manifest.toml"); err != nil {
			return nil, err
		}
		for _, t := range blenderTargets(env, root, false) {
			if hookSkipped("blender", t.Label) {
				if t.State == "installed" {
					if _, err := runBlender(t.Path, "remove", blenderRepo(root), 3*time.Minute); err != nil {
						return done, err
					}
					done = append(done, Done{t.Label, "removed (unticked)"})
				} else {
					done = append(done, Done{t.Label, "skipped (unticked)"})
				}
				continue
			}
			if t.State == "installed" {
				done = append(done, Done{t.Label, "already hooked"})
				continue
			}
			r, err := runBlender(t.Path, "install", blenderRepo(root), 3*time.Minute)
			if err != nil {
				return done, err
			}
			msg := "repository added — enable Studio Toolbar in Preferences ▸ Add-ons"
			if r["enabled"] == true {
				msg = "extension enabled"
			}
			done = append(done, Done{t.Label, msg})
		}
	default:
		return nil, fmt.Errorf("unknown program %s", dcc)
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
		done = append(done, removeMaxPackages(env)...)
	case "nuke":
		p := nukeInit(env)
		if old, ok := readText(p); ok && strings.Contains(old, markBegin) {
			if err := writeText(p, stripBlock(old)); err != nil {
				return nil, err
			}
			done = append(done, Done{"all versions", "removed from init.py"})
		}
	case "maya":
		if os.Remove(mayaMod(env)) == nil {
			done = append(done, Done{"module", "removed"})
		}
		for _, y := range mayaVersions(env) {
			if sh := mayaShelfPath(env, y); strings.Contains(read0(sh), "studiotoolbar_maya") && os.Remove(sh) == nil {
				done = append(done, Done{y + " shelf", "removed"})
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
