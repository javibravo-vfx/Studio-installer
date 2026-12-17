package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

func mkzip(t *testing.T, dir, name, prefix string, files map[string]string) string {
	t.Helper()
	p := filepath.Join(dir, "zips", name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		n := k
		if prefix != "" {
			n = prefix + "/" + k
		}
		w, _ := z.Create(n)
		w.Write([]byte(files[k]))
	}
	z.Close()
	f.Close()
	return p
}

const msText = "-- StudioToolbar-max_Start.ms\r\n(\r\n    local TOOLBAR_PATH = @\"T:\\.studio-toolbar\\max\\StudioToolbar-max.py\"\r\n" +
	"    if doesFileExist TOOLBAR_PATH then python.ExecuteFile TOOLBAR_PATH\r\n)\r\n"

func maxFiles(v string, extra map[string]string, drop ...string) map[string]string {
	f := map[string]string{
		"StudioToolbar-max.py":               "VERSION = \"" + v + "\"\nprint(\"max\")\n",
		"startup/StudioToolbar-max_Start.ms": msText,
		"pipeline/stm_pipeline.py":           "# pipeline " + v + "\n",
		"tools/STM_SuperAttach.ms":           "-- superattach\n",
		"maintools/old_tool.py":              "# old\n",
	}
	for k, v := range extra {
		f[k] = v
	}
	for _, d := range drop {
		delete(f, d)
	}
	return f
}

func tree(t *testing.T, d string) map[string]string {
	out := map[string]string{}
	filepath.Walk(d, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			b, _ := os.ReadFile(p)
			h := sha256.Sum256(b)
			rel, _ := filepath.Rel(d, p)
			out[filepath.ToSlash(rel)] = hex.EncodeToString(h[:])
		}
		return nil
	})
	return out
}

func read(p string) string { b, _ := os.ReadFile(p); return string(b) }

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestDrive(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "T", ".studio-toolbar")
	os.MkdirAll(root, 0o755)
	amax := findApp("max")
	z1 := mkzip(t, tmp, "StudioToolbar-max-2.21.0.zip", "StudioToolbar-max", maxFiles("2.21.0", nil))
	rep, err := installZip(root, amax, z1, "2.21.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	dmax := appDir(root, amax)
	if len(rep.Written) != 5 || rep.Previous != "" || !isFile(filepath.Join(dmax, "StudioToolbar-max.py")) {
		t.Fatalf("install: %+v", rep)
	}
	if in := installedOn(root, amax); in == nil || in.Version != "2.21.0" || !in.Stamped {
		t.Fatalf("installed: %+v", in)
	}
	os.WriteFile(filepath.Join(dmax, "tools", "my_own_script.ms"), []byte("-- mine\n"), 0o644)
	f, _ := os.OpenFile(filepath.Join(dmax, "pipeline", "stm_pipeline.py"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("# hand edit\n")
	f.Close()
	v1 := tree(t, dmax)
	z2 := mkzip(t, tmp, "StudioToolbar-max-2.22.0.zip", "StudioToolbar-max",
		maxFiles("2.22.0", map[string]string{"maintools/new_tool.py": "# new\n"}, "maintools/old_tool.py"))
	rep, err = installZip(root, amax, z2, "2.22.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(rep.Written)
	if strings.Join(rep.Written, ",") != "StudioToolbar-max.py,maintools/new_tool.py,pipeline/stm_pipeline.py" ||
		!has(rep.Unchanged, "tools/STM_SuperAttach.ms") || rep.Previous != "2.21.0" {
		t.Fatalf("update: %+v", rep)
	}
	if isFile(filepath.Join(dmax, "maintools", "old_tool.py")) || strings.Join(rep.Removed, ",") != "maintools/old_tool.py" {
		t.Fatal("stale file not removed")
	}
	if read(filepath.Join(dmax, "tools", "my_own_script.ms")) != "-- mine\n" {
		t.Fatal("user's script touched")
	}
	if strings.Contains(read(filepath.Join(dmax, "pipeline", "stm_pipeline.py")), "hand edit") ||
		!strings.Contains(read(filepath.Join(root, metaDir, "previous", "max", "files", "pipeline", "stm_pipeline.py")), "hand edit") {
		t.Fatal("edited code: replaced, kept in the backup")
	}
	if b := backupInfo(root, amax); b == nil || b.From != "2.21.0" || b.To != "2.22.0" {
		t.Fatalf("backup: %+v", b)
	}
	v, err := rollback(root, amax)
	if err != nil || v != "2.21.0" {
		t.Fatal(v, err)
	}
	got := tree(t, dmax)
	if len(got) != len(v1) {
		t.Fatalf("rollback: %d files, want %d", len(got), len(v1))
	}
	for k, h := range v1 {
		if got[k] != h {
			t.Fatalf("rollback: %s differs", k)
		}
	}
	if backupInfo(root, amax) != nil {
		t.Fatal("rollback: one level only")
	}
	installZip(root, amax, z2, "2.22.0", nil)
	rep, _ = installZip(root, amax, z2, "2.22.0", nil)
	if len(rep.Written) != 0 || len(rep.Removed) != 0 {
		t.Fatalf("same version again: %+v", rep)
	}
	if !strings.Contains(read(filepath.Join(root, metaDir, "install.log")), "max 2.21.0 -> 2.22.0") {
		t.Fatal("log")
	}

	// shared: edited presets kept, HDRIs untouched, top folder of a branch zip
	ash := findApp("shared")
	sh1 := map[string]string{"python/studio_lookdev/core.py": "# core 1\n", "lookdev/presets/turntable_default.json": "{\"a\": 1}\n",
		"lookdev/presets/turntable_cw.json": "{\"cw\": 1}\n", "README.md": "shared\n"}
	if _, err := installZip(root, ash, mkzip(t, tmp, "s1.zip", "StudioToolbar-shared-0123abc", sh1), "0123abc", nil); err != nil {
		t.Fatal(err)
	}
	dsh := appDir(root, ash)
	if !isFile(filepath.Join(dsh, "python", "studio_lookdev", "core.py")) {
		t.Fatal("shared: top folder")
	}
	os.MkdirAll(filepath.Join(dsh, "lookdev", "hdri"), 0o755)
	os.WriteFile(filepath.Join(dsh, "lookdev", "hdri", "studio.exr"), []byte("EXR"), 0o644)
	os.WriteFile(filepath.Join(dsh, "lookdev", "presets", "turntable_default.json"), []byte("{\"mine\": 1}\n"), 0o644)
	sh2 := map[string]string{}
	for k, v := range sh1 {
		sh2[k] = v
	}
	sh2["python/studio_lookdev/core.py"] = "# core 2\n"
	sh2["lookdev/presets/turntable_default.json"] = "{\"a\": 2}\n"
	sh2["lookdev/presets/turntable_cw.json"] = "{\"cw\": 2}\n"
	rep, err = installZip(root, ash, mkzip(t, tmp, "s2.zip", "StudioToolbar-shared-4567def", sh2), "4567def", nil)
	if err != nil {
		t.Fatal(err)
	}
	if read(filepath.Join(dsh, "lookdev", "presets", "turntable_default.json")) != "{\"mine\": 1}\n" || !has(rep.Kept, "lookdev/presets/turntable_default.json") {
		t.Fatalf("shared: edited preset kept %+v", rep.Kept)
	}
	if read(filepath.Join(dsh, "lookdev", "presets", "turntable_cw.json")) != "{\"cw\": 2}\n" || read(filepath.Join(dsh, "python", "studio_lookdev", "core.py")) != "# core 2\n" {
		t.Fatal("shared: untouched preset / code updated")
	}
	if read(filepath.Join(dsh, "lookdev", "hdri", "studio.exr")) != "EXR" {
		t.Fatal("shared: HDRI touched")
	}
	sh2["lookdev/presets/turntable_default.json"] = "{\"a\": 3}\n"
	rep, _ = installZip(root, ash, mkzip(t, tmp, "s3.zip", "x", sh2), "89abcde", nil)
	if !has(rep.Kept, "lookdev/presets/turntable_default.json") {
		t.Fatal("shared: kept again")
	}

	// unsafe zip, lock
	if _, err := installZip(root, amax, mkzip(t, tmp, "bad.zip", "", map[string]string{"../evil.py": "x"}), "6.6.6", nil); err == nil {
		t.Fatal("unsafe path accepted")
	}
	lockp := filepath.Join(root, metaDir, "lock")
	os.WriteFile(lockp, []byte("ana@PC-07"), 0o644)
	if _, err := installZip(root, amax, z2, "2.22.0", nil); err == nil || !strings.Contains(err.Error(), "ana@PC-07") {
		t.Fatalf("lock: %v", err)
	}
	old := time.Now().Add(-time.Hour)
	os.Chtimes(lockp, old, old)
	if _, err := installZip(root, amax, z2, "2.22.0", nil); err != nil || isFile(lockp) {
		t.Fatalf("stale lock: %v", err)
	}
	// no stamp → VERSION
	os.MkdirAll(filepath.Join(root, "nuke", "python"), 0o755)
	os.WriteFile(filepath.Join(root, "nuke", "python", "studiotoolbar_nuke.py"), []byte("VERSION = \"0.7.2\"\n"), 0o644)
	if in := installedOn(root, findApp("nuke")); in == nil || in.Version != "0.7.2" || in.Stamped {
		t.Fatalf("no stamp: %+v", in)
	}
}

func TestNamesAndVersions(t *testing.T) {
	for _, c := range []struct{ in, k, v string }{
		{`C:\dl\StudioToolbar-max-2.22.0.zip`, "max", "2.22.0"},
		{"StudioToolbar-shared-main (1).zip", "shared", "main"},
		{"StudioToolbar-blender-0.4.0.zip", "blender", "0.4.0"},
	} {
		if k, v, ok := identifyZip(c.in); !ok || k != c.k || v != c.v {
			t.Errorf("identify %s: %s %s", c.in, k, v)
		}
	}
	if _, _, ok := identifyZip("photos.zip"); ok {
		t.Error("photos.zip")
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"2.22.0", "2.21.9", true}, {"2.9.0", "2.10.0", false}, {"0.10.0", "0.9.0", true}, {"4567def", "0123abc", true}, {"3abc123", "7def456", true}, {"0469002", "7e1bb4f", true}, {"7e1bb4f", "7e1bb4f", false},
		{"abc1234", "abc1234", false}, {"1.0.0", "", true}, {"1.0.0", "1.0.0b1", true}, {"1.0.0b1", "1.0.0", false}, {"2.22.0", "2.22.0", false}} {
		if isNewer(c.a, c.b) != c.want {
			t.Errorf("isNewer(%s, %s) != %v", c.a, c.b, c.want)
		}
	}
	got := plainNotesPortable("- **Lookdev** size: Small\n  and Large\n- `dev/test.py` ok\n\n## Install\n\n1. Download it\n")
	if got != "•  Lookdev size: Small and Large\n•  dev/test.py ok" {
		t.Errorf("notes: %q", got)
	}
}

func touch(t *testing.T, data string, parts ...string) string {
	p := filepath.Join(parts...)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(data), 0o755)
	return p
}

func TestThisPC(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "T", ".studio-toolbar")
	pc := filepath.Join(tmp, "pc")
	env := Env{Home: filepath.Join(pc, "home"), Documents: filepath.Join(pc, "Documents"),
		LocalAppData: filepath.Join(pc, "LocalAppData"), AppData: filepath.Join(pc, "AppData"),
		ProgramFiles: []string{filepath.Join(pc, "Program Files")}}
	pf := env.ProgramFiles[0]
	for _, y := range []string{"2025", "2026", "2022"} {
		touch(t, "", pf, "Autodesk", "3ds Max "+y, "3dsmax.exe")
	}
	os.MkdirAll(filepath.Join(env.LocalAppData, "Autodesk", "3dsMax", "2026 - 64bit", "ENU", "scripts"), 0o755)
	touch(t, "", pf, "Nuke17.0v2", "Nuke17.0.exe")
	touch(t, "", pf, "Autodesk", "Maya2025", "bin", "maya.exe")
	touch(t, "", pf, "Autodesk", "Maya2026", "bin", "maya.exe")
	os.MkdirAll(filepath.Join(env.Documents, "maya", "2025", "prefs", "shelves"), 0o755)
	touch(t, "", pf, "Side Effects Software", "Houdini 21.0.440", "bin", "houdini.exe")
	os.MkdirAll(filepath.Join(env.Documents, "houdini21.0"), 0o755)

	for _, c := range []struct {
		key, pre string
		files    map[string]string
	}{
		{"max", "StudioToolbar-max", maxFiles("2.22.0", nil)},
		{"nuke", "StudioToolbar-nuke", map[string]string{"menu.py": "#", "python/studiotoolbar_nuke.py": "VERSION = \"0.7.2\"\n"}},
		{"maya", "StudioToolbar-maya", map[string]string{"modules/StudioToolbar.mod": "+ StudioToolbar 0.1.0 T:/.studio-toolbar/maya\n",
			"scripts/studiotoolbar_maya.py": "VERSION = \"0.2.0\"\n"}},
		{"houdini", "StudioToolbar-houdini", map[string]string{"packages/StudioToolbar.json": "{\"env\": [{\"STUDIOTOOLBAR_HOUDINI\": \"T:/.studio-toolbar/houdini\"}], \"path\": \"$STUDIOTOOLBAR_HOUDINI\"}",
			"scripts/python/studiotoolbar_houdini.py": "VERSION = \"0.5.0\"\n"}},
		{"blender", "", map[string]string{"blender_manifest.toml": "id = \"studio_toolbar\"\nversion = \"0.4.0\"\n", "__init__.py": "VERSION = \"0.4.0\"\n"}},
	} {
		if _, err := installZip(root, findApp(c.key), mkzip(t, tmp, c.key+".zip", c.pre, c.files), "x", nil); err != nil {
			t.Fatal(err)
		}
	}
	if !isFile(filepath.Join(root, "blender", "studio_toolbar", "blender_manifest.toml")) {
		t.Fatal("blender folder")
	}

	mx := maxTargets(env, root)
	if len(mx) != 2 || mx[0].Label != "2025" || mx[1].Label != "2026" || mx[0].State != "missing" {
		t.Fatalf("max targets %+v", mx)
	}
	if done, err := localInstall(root, "max", env); err != nil || len(done) != 2 {
		t.Fatal(done, err)
	}
	ms := read(mx[1].Path)
	if !strings.HasPrefix(ms, msMark) || !strings.Contains(ms, `@"`+filepath.Join(root, "max", "StudioToolbar-max.py")+`"`) {
		t.Fatalf("max script: %s", ms)
	}
	for _, x := range maxTargets(env, root) {
		if x.State != "installed" {
			t.Fatalf("max: %+v", x)
		}
	}
	for _, x := range maxTargets(env, filepath.Join(tmp, "other")) {
		if x.State != "other root" {
			t.Fatalf("max other root: %+v", x)
		}
	}

	init := touch(t, "import os\nnuke.pluginAddPath('C:/mine')\n", env.Home, ".nuke", "init.py")
	localInstall(root, "nuke", env)
	localInstall(root, "nuke", env)
	if txt := read(init); strings.Count(txt, markBegin) != 1 || !strings.Contains(txt, "C:/mine") || !strings.Contains(txt, fwd(appDir(root, findApp("nuke")))) {
		t.Fatalf("nuke: %s", txt)
	}
	if tg := nukeTargets(env, root); len(tg) != 1 || tg[0].Label != "17.0" || tg[0].State != "installed" {
		t.Fatalf("nuke targets %+v", tg)
	}
	localUninstall(root, "nuke", env)
	if read(init) != "import os\nnuke.pluginAddPath('C:/mine')\n" {
		t.Fatalf("nuke uninstall: %q", read(init))
	}
	// by hand in menu.py (how it's done on the studio PCs) — to this drive: left as it is
	menu := touch(t, "import animatedSnap3D\n\nnuke.pluginAddPath(\""+fwd(appDir(root, findApp("nuke")))+"\")\n", env.Home, ".nuke", "menu.py")
	if tg := nukeTargets(env, root); len(tg) != 1 || tg[0].State != "installed" || tg[0].Path != menu || !strings.Contains(tg[0].Note, "menu.py") {
		t.Fatalf("nuke menu.py %+v", tg)
	}
	if d, _ := localInstall(root, "nuke", env); !strings.Contains(d[0].Msg, "by hand") || strings.Contains(read(init), markBegin) {
		t.Fatalf("nuke by hand %+v", d)
	}
	// by hand to another drive: that line is pointed here, nothing else in the file changes
	os.WriteFile(menu, []byte("import animatedSnap3D\nnuke.pluginAddPath(\"T:/.studio-toolbar/nuke\")\n"), 0o644)
	if tg := nukeTargets(env, root); tg[0].State != "other root" {
		t.Fatalf("nuke menu other %+v", tg)
	}
	if d, err := localInstall(root, "nuke", env); err != nil || !strings.Contains(d[0].Msg, "pointed menu.py") ||
		read(menu) != "import animatedSnap3D\nnuke.pluginAddPath(\""+fwd(appDir(root, findApp("nuke")))+"\")\n" {
		t.Fatalf("nuke repoint %+v %v %q", d, err, read(menu))
	}
	if tg := nukeTargets(env, root); tg[0].State != "installed" {
		t.Fatalf("nuke after repoint %+v", tg)
	}
	os.Remove(menu)
	os.Remove(init)

	// 3ds Max: a hook added by hand in Max's own scripts\Startup
	pfStart := filepath.Join(pf, "Autodesk", "3ds Max 2027", "scripts", "Startup")
	touch(t, "", pf, "Autodesk", "3ds Max 2027", "3dsmax.exe")
	hand := touch(t, "-- studio\n(\n\tlocal TOOLBAR_PATH = @\""+filepath.Join(root, "max", "StudioToolbar-max.py")+"\"\n\tpython.ExecuteFile TOOLBAR_PATH\n)\n", pfStart, "StudioToolbar-max_Start.ms")
	var t27 *Target
	for _, x := range maxTargets(env, root) {
		if x.Label == "2027" {
			x := x
			t27 = &x
		}
	}
	if t27 == nil || t27.State != "installed" || t27.Path != hand || t27.Note != "added by hand" {
		t.Fatalf("max PF hook %+v", t27)
	}
	if d, err := localInstall(root, "max", env); err != nil || isFile(filepath.Join(env.LocalAppData, "Autodesk", "3dsMax", "2027 - 64bit", "ENU", "scripts", "startup", "StudioToolbar-max_Start.ms")) {
		t.Fatalf("max: hooked twice %+v %v", d, err)
	}
	other := strings.ReplaceAll(read(hand), root, `T:\.studio-toolbar`)
	os.WriteFile(hand, []byte(other), 0o644)
	for _, x := range maxTargets(env, root) {
		if x.Label == "2027" && x.State != "other root" {
			t.Fatalf("max PF other %+v", x)
		}
	}
	if d, err := localInstall(root, "max", env); err != nil || !strings.Contains(read(hand), filepath.Join(root, "max", "StudioToolbar-max.py")) {
		t.Fatalf("max PF repoint %+v %v", d, err)
	}
	localUninstall(root, "max", env)
	if !isFile(hand) {
		t.Fatal("uninstall removed a hook added by hand")
	}
	os.RemoveAll(filepath.Join(pf, "Autodesk", "3ds Max 2027"))

	done, err := localInstall(root, "maya", env)
	if err != nil {
		t.Fatal(err)
	}
	mod := read(filepath.Join(env.Documents, "maya", "modules", "StudioToolbar.mod"))
	if !strings.HasSuffix(strings.TrimSpace(mod), fwd(appDir(root, findApp("maya")))) {
		t.Fatalf("maya mod: %s", mod)
	}
	shelf := filepath.Join(env.Documents, "maya", "2025", "prefs", "shelves", mayaShelf)
	firstRun := false
	for _, d := range done {
		if d.Label == "2026" && strings.Contains(d.Msg, "open Maya 2026 once") {
			firstRun = true
		}
	}
	if !isFile(shelf) || isDir(filepath.Join(env.Documents, "maya", "2026")) || !firstRun || !strings.Contains(read(shelf), "studiotoolbar_maya.show()") {
		t.Fatalf("maya shelf %+v", done)
	}

	// unticked versions: Maya 2025 left out → one MAYAVERSION line for 2026, 2025's shelf removed
	skipHooks = map[string]bool{"maya:2025": true}
	if _, err := localInstall(root, "maya", env); err != nil {
		t.Fatal(err)
	}
	mod = read(filepath.Join(env.Documents, "maya", "modules", "StudioToolbar.mod"))
	if strings.TrimSpace(mod) != "+ MAYAVERSION:2026 StudioToolbar 0.1.0 "+fwd(appDir(root, findApp("maya"))) || isFile(shelf) {
		t.Fatalf("maya skip 2025: %q", mod)
	}
	for _, x := range mayaTargets(env, root) {
		if (x.Label == "2025") != (x.State == "missing") {
			t.Fatalf("maya targets after skip %+v", x)
		}
	}
	skipHooks = map[string]bool{"maya:2025": true, "maya:2026": true}
	localInstall(root, "maya", env)
	if isFile(filepath.Join(env.Documents, "maya", "modules", "StudioToolbar.mod")) {
		t.Fatal("maya: every version unticked, module still there")
	}
	skipHooks = map[string]bool{}
	localInstall(root, "maya", env)

	// Nuke: some versions → a block that checks the version; a line added by hand is commented out
	touch(t, "", pf, "Nuke17.1v1", "Nuke17.1.exe")
	menu2 := touch(t, "import x\nnuke.pluginAddPath(\"T:/.studio-toolbar/nuke\")\n", env.Home, ".nuke", "menu.py")
	skipHooks = map[string]bool{"nuke:17.0": true}
	if _, err := localInstall(root, "nuke", env); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(menu2), "# (versions chosen in Studio Installer) nuke.pluginAddPath") ||
		!strings.Contains(read(init), `in ("17.1",):`) {
		t.Fatalf("nuke skip: %q / %q", read(menu2), read(init))
	}
	for _, x := range nukeTargets(env, root) {
		if (x.Label == "17.1") != (x.State == "installed") {
			t.Fatalf("nuke targets after skip %+v", x)
		}
	}
	skipHooks = map[string]bool{}
	localInstall(root, "nuke", env)
	if strings.Contains(read(init), "NUKE_VERSION") {
		t.Fatalf("nuke all again: %q", read(init))
	}
	os.Remove(menu2)
	os.RemoveAll(filepath.Join(pf, "Nuke17.1v1"))

	// 3ds Max: 2025 unticked → its script removed, 2026 kept
	skipHooks = map[string]bool{"max:2025": true}
	localInstall(root, "max", env)
	for _, x := range maxTargets(env, root) {
		if (x.Label == "2025") != (x.State == "missing") {
			t.Fatalf("max skip %+v", x)
		}
	}
	skipHooks = map[string]bool{}

	localInstall(root, "houdini", env)
	var pk houPkg
	json.Unmarshal([]byte(read(houdiniJSON(env, "21.0"))), &pk)
	if pk.Env[0]["STUDIOTOOLBAR_HOUDINI"] != fwd(appDir(root, findApp("houdini"))) || pk.Path != "$STUDIOTOOLBAR_HOUDINI" {
		t.Fatalf("houdini %+v", pk)
	}

	if runtime.GOOS != "windows" {
		calls := filepath.Join(tmp, "blender_calls.txt")
		touch(t, "#!/bin/sh\nmode=\"\"; for a in \"$@\"; do if [ \"$prev\" = \"--\" ]; then mode=$a; fi; prev=$a; done\n"+
			"echo \"$mode $(eval echo \\${$#})\" >> "+calls+"\necho 'Blender 4.5 (fake)'\n"+
			"if [ \"$mode\" = remove ]; then e=false; else e=true; fi\necho \"STINSTALLER {\\\"ok\\\": true, \\\"enabled\\\": $e}\"\n",
			pf, "Blender Foundation", "Blender 4.5", "blender.exe")
		touch(t, "", pf, "Blender Foundation", "Blender 4.1", "blender.exe")
		if tg := blenderTargets(env, root, false); len(tg) != 1 || tg[0].Label != "4.5" || tg[0].State != "missing" {
			t.Fatalf("blender targets %+v", tg)
		}
		// any folder name / Steam
		touch(t, "", pf, "Steam", "steamapps", "common", "Blender", "blender.exe")
		touch(t, "", pf, "Blender Foundation", "Blender5.0", "blender.exe")
		if tg := blenderTargets(env, root, false); len(tg) != 2 || tg[1].Label != "5.0" {
			t.Fatalf("blender any folder %+v", tg)
		}
		os.RemoveAll(filepath.Join(pf, "Blender Foundation", "Blender5.0"))
		// hooked: Blender's preferences name the drive's repository (no need to start Blender)
		prefs := touch(t, "BLENDER-v405 ... "+strings.ToUpper(filepath.Join(root, "blender"))+"\x00 ...", env.AppData, "Blender Foundation", "Blender", "4.5", "config", "userpref.blend")
		if tg := blenderTargets(env, root, false); tg[0].State != "installed" {
			t.Fatalf("blender prefs %+v", tg)
		}
		os.Remove(prefs)
		d, err := localInstall(root, "blender", env)
		if err != nil || len(d) != 1 || d[0].Msg != "extension enabled" {
			t.Fatal(d, err)
		}
		if got := strings.TrimSpace(read(calls)); got != "install "+filepath.Join(root, "blender") {
			t.Fatalf("blender call: %q", got)
		}
		if tg := blenderTargets(env, root, true); tg[0].State != "installed" {
			t.Fatalf("blender check %+v", tg)
		}
	}

	for _, d := range []string{"max", "maya", "houdini"} {
		localUninstall(root, d, env)
	}
	for _, x := range localTargets(root, env, []string{"max", "maya", "houdini"}, false) {
		if x.State == "installed" {
			t.Fatalf("uninstall left %+v", x)
		}
	}
	if !isDir(filepath.Join(env.Documents, "maya", "2025", "prefs", "shelves")) {
		t.Fatal("maya prefs removed")
	}
	if _, err := localInstall(filepath.Join(tmp, "empty"), "max", env); err == nil || !strings.Contains(err.Error(), "install it there first") {
		t.Fatalf("empty drive: %v", err)
	}
}

func TestPCApps(t *testing.T) {
	for _, c := range []struct{ in, k, v string }{
		{`C:\dl\VFXExplorer_0.69.3_Windows_x64_Portable.zip`, "vfxexplorer", "0.69.3"},
		{"PhotoLiteFast_0.42.0_Windows_x64_Portable (1).zip", "photolitefast", "0.42.0"},
		{"3DLiteFast-v0.5.8-win64.zip", "3dlitefast", "0.5.8"},
		{"StudioToolbar-max-2.22.0.zip", "max", "2.22.0"},
	} {
		if k, v, ok := identifyZip(c.in); !ok || k != c.k || v != c.v {
			t.Errorf("identify %s: %s %s %v", c.in, k, v, ok)
		}
	}
	tmp := t.TempDir()
	apps := filepath.Join(tmp, "StudioTools")
	a := findApp("vfxexplorer")
	if rootFor(a, "T:", apps) != apps || rootFor(findApp("max"), "T:", apps) != "T:" {
		t.Fatal("rootFor")
	}
	z := mkzip(t, tmp, "VFXExplorer_0.69.2_Windows_x64_Portable.zip", "VFXExplorer",
		map[string]string{"VFXExplorer.exe": "exe 1", "_internal/lib.dll": "dll", "README.md": "r"})
	if _, err := installZip(apps, a, z, "0.69.2", nil); err != nil {
		t.Fatal(err)
	}
	d := appDir(apps, a)
	if in := installedOn(apps, a); in == nil || in.Version != "0.69.2" || !isFile(filepath.Join(d, "VFXExplorer.exe")) {
		t.Fatalf("installed %+v", in)
	}
	if backupInfo(apps, a) != nil {
		t.Fatal("first install: no rollback")
	}
	// the app updates itself and records it
	os.MkdirAll(filepath.Join(d, "VFXExplorer_data", "update"), 0o755)
	os.WriteFile(filepath.Join(d, "VFXExplorer_data", "workspaces.json"), []byte("{}"), 0o644)
	later := time.Now().Add(time.Minute)
	st := filepath.Join(d, "VFXExplorer_data", "update", "state.json")
	os.WriteFile(st, []byte(`{"status": "ok", "version": "0.69.3"}`), 0o644)
	os.Chtimes(st, later, later)
	if in := installedOn(apps, a); in.Version != "0.69.3" || in.By != "the app itself" {
		t.Fatalf("self-updated %+v", in)
	}
	if in := installedOn(apps, findApp("photolitefast")); in != nil {
		t.Fatal("not installed = nil")
	}
	kept, err := uninstallApp(apps, a)
	if err != nil {
		t.Fatal(err)
	}
	if isFile(filepath.Join(d, "VFXExplorer.exe")) || isDir(filepath.Join(d, "_internal")) ||
		read(filepath.Join(d, "VFXExplorer_data", "workspaces.json")) != "{}" || len(kept) != 1 || kept[0] != "VFXExplorer_data" {
		t.Fatalf("uninstall kept %v", kept)
	}
	if _, err := uninstallApp(apps, findApp("3dlitefast")); err == nil {
		t.Fatal("uninstall without stamp must refuse")
	}
}

func TestLocatedApp(t *testing.T) {
	tmp := t.TempDir()
	settingsPath = filepath.Join(tmp, "installer.json")
	defer func() { appPaths = map[string]string{} }()
	a := findApp("photolitefast")
	mine := filepath.Join(tmp, "D", "Tools", "Photo Lite Fast 0.41")
	z1 := mkzip(t, tmp, "PhotoLiteFast_0.41.0_Windows_x64_Portable.zip", "PhotoLiteFast", map[string]string{"PhotoLiteFast.exe": "v41", "x.dll": "d"})
	os.MkdirAll(mine, 0o755)
	os.WriteFile(filepath.Join(mine, "PhotoLiteFast.exe"), []byte("by hand"), 0o644)
	os.WriteFile(filepath.Join(mine, "notes.txt"), []byte("mine"), 0o644)
	setAppPath(a.Key, mine)
	if loadSettings().AppPaths[a.Key] != mine || appPaths[a.Key] != mine {
		t.Fatal("saved")
	}
	apps := filepath.Join(tmp, "StudioTools")
	root := rootFor(a, "T:", apps)
	if root != filepath.Dir(mine) || appDir(root, a) != mine {
		t.Fatalf("located: %s %s", root, appDir(root, a))
	}
	if in := installedOn(root, a); in == nil || in.Version != "?" {
		t.Fatalf("found by hand: %+v", in)
	}
	rep, err := installZip(root, a, z1, "0.41.0", nil)
	if err != nil || read(filepath.Join(mine, "PhotoLiteFast.exe")) != "v41" || read(filepath.Join(mine, "notes.txt")) != "mine" ||
		rep.Previous != "?" || isDir(apps) {
		t.Fatalf("update in place: %+v %v", rep, err)
	}
	if b := backupInfo(root, a); b == nil || b.From != "?" {
		t.Fatalf("rollback to the hand copy: %+v", b)
	}
	setAppPath(a.Key, "")
	if appDir(rootFor(a, "T:", apps), a) != filepath.Join(apps, "PhotoLiteFast") || len(loadSettings().AppPaths) != 0 {
		t.Fatal("back to the apps folder")
	}
}

func TestSelfUpdateZip(t *testing.T) {
	tmp := t.TempDir()
	z := mkzip(t, tmp, "StudioInstaller_9.9.9_Windows_x64_Portable.zip", "StudioInstaller",
		map[string]string{"StudioInstaller.exe": "new exe", "README.txt": "r"})
	p, err := exeFromZip(z)
	if err != nil || read(p) != "new exe" {
		t.Fatal(p, err)
	}
	os.Remove(p)
	if _, err := exeFromZip(mkzip(t, tmp, "x.zip", "", map[string]string{"a.txt": "a"})); err == nil {
		t.Fatal("zip without the exe")
	}
}

func TestAPICacheAndLimit(t *testing.T) {
	cachePath = filepath.Join(t.TempDir(), "cache.json")
	cacheData = nil
	mode := "ok"
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		switch {
		case mode == "limit":
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", fmt.Sprint(time.Now().Add(30*time.Minute).Unix()))
			w.WriteHeader(403)
		case r.Header.Get("If-None-Match") == `"v1"`:
			w.WriteHeader(304)
		default:
			w.Header().Set("ETag", `"v1"`)
			w.Write([]byte(`{"tag_name": "v1.0.0"}`))
		}
	}))
	defer srv.Close()
	b, err := apiGet(srv.URL + "/a")
	if err != nil || !strings.Contains(string(b), "v1.0.0") {
		t.Fatal(string(b), err)
	}
	cacheData = nil // as if the window was opened again: read from disk
	b, err = apiGet(srv.URL + "/a")
	if err != nil || !strings.Contains(string(b), "v1.0.0") {
		t.Fatal("304 → cached body", string(b), err)
	}
	mode = "limit"
	b, err = apiGet(srv.URL + "/a")
	if err != nil || !strings.Contains(string(b), "v1.0.0") || rateLimitReset.Before(time.Now()) {
		t.Fatal("limit with cache → cached body", err)
	}
	_, err = apiGet(srv.URL + "/never-cached")
	var rl *rateLimitError
	if !errors.As(err, &rl) || !strings.Contains(err.Error(), "try again at") {
		t.Fatalf("limit without cache: %v", err)
	}
	if hits != 4 {
		t.Fatalf("hits %d", hits)
	}
	rateLimitReset = time.Time{}
}

func TestSiblings(t *testing.T) {
	tmp := t.TempDir()
	tools := filepath.Join(tmp, "Tools")
	touch(t, "x", tools, "PhotoLiteFast", "PhotoLiteFast.exe")
	touch(t, "x", tools, "VFX Explorer 0.69", "VFXExplorer.exe") // another folder name
	touch(t, "x", tools, "3DLiteFast", "readme.txt")             // no exe: not found
	sib := siblingsOf(findApp("photolitefast"), filepath.Join(tools, "PhotoLiteFast"), func(*App) bool { return false })
	if len(sib) != 1 || sib["vfxexplorer"] != filepath.Join(tools, "VFX Explorer 0.69") {
		t.Fatalf("siblings %v", sib)
	}
	if s2 := siblingsOf(findApp("photolitefast"), filepath.Join(tools, "PhotoLiteFast"), func(b *App) bool { return b.Key == "vfxexplorer" }); len(s2) != 0 {
		t.Fatalf("already found ones skipped: %v", s2)
	}
}

func TestStaleCacheUnderLimit(t *testing.T) {
	cachePath = filepath.Join(t.TempDir(), "cache.json")
	cacheData = nil
	rateLimitReset = time.Time{}
	defer func() { rateLimitReset = time.Time{}; apiBaseURL = apiBase; pageBaseURL = "https://github.com" }()
	limited := false
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if limited {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", fmt.Sprint(time.Now().Add(time.Hour).Unix()))
			w.WriteHeader(403)
			return
		}
		w.Header().Set("ETag", `"a"`)
		w.Write([]byte(`{"tag_name": "v0.3.2", "assets": [{"name": "StudioInstaller_0.3.2_Windows_x64_Portable.zip", "browser_download_url": "x"}]}`))
	}))
	defer api.Close()
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/javibravo-vfx/Studio-installer/releases/tag/v0.3.3", 302)
	}))
	defer page.Close()
	apiBaseURL, pageBaseURL = api.URL, page.URL
	base, _, err := latestRelease("javibravo-vfx/Studio-installer")
	if err != nil || base.Version != "0.3.2" {
		t.Fatal(base, err)
	}
	limited = true
	base, assets, err := latestRelease("javibravo-vfx/Studio-installer")
	if err != nil || base.Version != "0.3.3" || assets != nil {
		t.Fatalf("stale cache under the limit must defer to the release page: %+v %v", base, err)
	}
	a, ok := assetOf("javibravo-vfx/Studio-installer", base, assets, "StudioInstaller_0.3.3_Windows_x64_Portable.zip")
	if !ok || !strings.HasSuffix(a.DownloadURL, "/releases/download/v0.3.3/StudioInstaller_0.3.3_Windows_x64_Portable.zip") {
		t.Fatal(a.DownloadURL)
	}
}
