package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// 2.x → 3.x: the user's scripts in max\tools go to scripts\max, the toolbar's own files are replaced.
func TestMaxScriptsMigration(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, ".studio-toolbar")
	a := findApp("max")
	v2 := map[string]string{"StudioToolbar-max.py": "VERSION = \"2.24.2\"\n", "maintools/STM_Overscan.ms": "-- 2\n",
		"tools/STM_MagicTools.ms": "-- 2\n", "tools/STM_SuperAttach.ms": "-- 2\n"}
	if _, err := installZip(root, a, mkzip(t, tmp, "StudioToolbar-max-2.24.2.zip", "StudioToolbar-max", v2), "2.24.2", nil); err != nil {
		t.Fatal(err)
	}
	maxTools := filepath.Join(root, "max", "tools")
	// the user's things in max\tools: loose scripts, DrivingLab, a folder of their own
	os.WriteFile(filepath.Join(maxTools, "Rename.ms"), []byte("-- mine\n"), 0o644)
	os.WriteFile(filepath.Join(maxTools, "STM_DrivingLab.ms"), []byte("-- dl\n"), 0o644)
	os.WriteFile(filepath.Join(maxTools, "drivinglab_ui.py"), []byte("# dl\n"), 0o644)
	os.MkdirAll(filepath.Join(maxTools, "MyStuff"), 0o755)
	os.WriteFile(filepath.Join(maxTools, "MyStuff", "a.ms"), []byte("-- a\n"), 0o644)
	// a file of the same name already in scripts\max is not overwritten
	os.MkdirAll(filepath.Join(root, "scripts", "max"), 0o755)
	os.WriteFile(filepath.Join(root, "scripts", "max", "Rename.ms"), []byte("-- other\n"), 0o644)
	if !exists(filepath.Join(root, "scripts", "max")) {
		t.Error("scripts\\max created with the first toolbar install")
	}

	v3 := map[string]string{"StudioToolbar-max.py": "VERSION = \"3.0.0\"\n", "tools/overscan/overscan.ms": "-- 3\n",
		"tools/overscan/ui.py": "# 3\n", "tools/magictools/magictools.ms": "-- 3\n", "tools/superattach/superattach.ms": "-- 3\n"}
	rep, err := installZip(root, a, mkzip(t, tmp, "StudioToolbar-max-3.0.0.zip", "StudioToolbar-max", v3), "3.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"maintools/STM_Overscan.ms", "tools/STM_MagicTools.ms", "tools/STM_SuperAttach.ms"} {
		if exists(filepath.Join(root, "max", filepath.FromSlash(rel))) {
			t.Errorf("old toolbar file left: %s", rel)
		}
	}
	if exists(filepath.Join(root, "max", "maintools")) {
		t.Error("empty maintools\\ left")
	}
	for _, rel := range []string{"tools/overscan/overscan.ms", "tools/overscan/ui.py", "tools/magictools/magictools.ms"} {
		if !exists(filepath.Join(root, "max", filepath.FromSlash(rel))) {
			t.Errorf("new toolbar file missing: %s", rel)
		}
	}
	for _, rel := range []string{"DrivingLab/STM_DrivingLab.ms", "DrivingLab/drivinglab_ui.py", "DrivingLab/addon.json"} {
		if !exists(filepath.Join(maxTools, filepath.FromSlash(rel))) {
			t.Errorf("DrivingLab not a plugin in max\\tools: %s (moved %v)", rel, rep.Moved)
		}
	}
	for _, rel := range []string{"Rename (2).ms", "MyStuff/a.ms"} {
		if !exists(filepath.Join(root, "scripts", "max", filepath.FromSlash(rel))) {
			t.Errorf("not moved to scripts\\max: %s (moved %v)", rel, rep.Moved)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "scripts", "max", "Rename.ms")); string(b) != "-- other\n" {
		t.Error("a script already in scripts\\ was overwritten")
	}
	for _, n := range []string{"Rename.ms", "STM_DrivingLab.ms", "drivinglab_ui.py", "MyStuff"} {
		if exists(filepath.Join(maxTools, n)) {
			t.Errorf("%s still in max\\tools", n)
		}
	}
	if len(rep.Moved) != 5 { // 4 moved + DrivingLab recognized as a plugin
		t.Errorf("moved %v", rep.Moved)
	}
	// a second update moves nothing more and keeps the toolbar's tool folders
	os.WriteFile(filepath.Join(root, "scripts", "max", "new.ms"), []byte("x"), 0o644)
	v31 := map[string]string{"StudioToolbar-max.py": "VERSION = \"3.0.1\"\n", "tools/overscan/overscan.ms": "-- 31\n",
		"tools/overscan/ui.py": "# 3\n", "tools/magictools/magictools.ms": "-- 3\n", "tools/superattach/superattach.ms": "-- 3\n"}
	rep, err = installZip(root, a, mkzip(t, tmp, "StudioToolbar-max-3.0.1.zip", "StudioToolbar-max", v31), "3.0.1", nil)
	if err != nil || len(rep.Moved) != 0 || !exists(filepath.Join(maxTools, "overscan", "overscan.ms")) {
		t.Errorf("second update: %v moved=%v", err, rep.Moved)
	}
	// a plugin in max\tools survives the toolbar's updates and isn't moved out
	pl := filepath.Join(maxTools, "Max2ALL")
	os.MkdirAll(pl, 0o755)
	os.WriteFile(filepath.Join(pl, "addon.json"), []byte(`{"name":"Max2ALL","version":"1.0.0","entry":"Max2ALL.ms"}`), 0o644)
	os.WriteFile(filepath.Join(pl, "Max2ALL.ms"), []byte("--"), 0o644)
	v32 := map[string]string{"StudioToolbar-max.py": "VERSION = \"3.3.0\"\n", "tools/overscan/overscan.ms": "-- 33\n",
		"tools/overscan/ui.py": "# 3\n", "tools/magictools/magictools.ms": "-- 3\n"}
	rep, err = installZip(root, a, mkzip(t, tmp, "StudioToolbar-max-3.3.0.zip", "StudioToolbar-max", v32), "3.3.0", nil)
	if err != nil || !exists(filepath.Join(pl, "Max2ALL.ms")) || !exists(filepath.Join(pl, "addon.json")) || exists(filepath.Join(maxTools, "superattach")) {
		t.Errorf("toolbar update and the plugins in max\\tools: %v moved=%v", err, rep.Moved)
	}
}

// 3.0 → 3.1: the plugins of addons\ and the loose files of scripts\ go to scripts\max; other programs' folders stay
func TestScriptsLayoutMigration(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, ".studio-toolbar")
	os.MkdirAll(filepath.Join(root, "scripts", "max", "Max2ALL"), 0o755)
	os.WriteFile(filepath.Join(root, "scripts", "max", "Max2ALL", "addon.json"), []byte(`{"name":"Max2ALL","version":"1.0.0"}`), 0o644)
	os.WriteFile(filepath.Join(root, "scripts", "max", "Max2ALL", stampName), []byte(`{"app":"addon-max2all","version":"1.0.0"}`), 0o644)
	os.MkdirAll(filepath.Join(root, "scripts", "blender"), 0o755)
	os.WriteFile(filepath.Join(root, "scripts", "blender", "b.py"), []byte("#"), 0o644)
	os.WriteFile(filepath.Join(root, "scripts", "Rename.ms"), []byte("-- mine"), 0o644)
	os.MkdirAll(filepath.Join(root, "scripts", "MyStuff"), 0o755)
	moved := migrateScriptsLayout(root)
	if !exists(filepath.Join(root, "max", "tools", "Max2ALL", "addon.json")) || exists(filepath.Join(root, "scripts", "max", "Max2ALL")) {
		t.Errorf("plugin of scripts\\max not moved to max\\tools (moved %v)", moved)
	}
	for _, rel := range []string{"Rename.ms", "MyStuff"} {
		if !exists(filepath.Join(root, "scripts", "max", filepath.FromSlash(rel))) {
			t.Errorf("not in scripts\\max: %s (moved %v)", rel, moved)
		}
	}
	if !exists(filepath.Join(root, "scripts", "blender", "b.py")) || exists(filepath.Join(root, "scripts", "max", "blender")) {
		t.Error("Blender's folder moved")
	}
	if exists(filepath.Join(root, "addons")) {
		t.Error("empty addons\\ left")
	}
	a := findApp("addon-max2all")
	if in := installedOn(root, a); in == nil || in.Version != "1.0.0" {
		t.Errorf("Max2ALL row after the move: %+v", in)
	}
	if len(migrateScriptsLayout(root)) != 0 {
		t.Error("second run moved something")
	}
}

// before 3.0 max\tools is the user's folder: nothing moves
func TestNoMigrationBefore3(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, ".studio-toolbar")
	a := findApp("max")
	os.MkdirAll(filepath.Join(root, "max", "tools"), 0o755)
	os.WriteFile(filepath.Join(root, "max", "tools", "Rename.ms"), []byte("-- mine\n"), 0o644)
	v2 := map[string]string{"StudioToolbar-max.py": "VERSION = \"2.24.2\"\n", "maintools/STM_Overscan.ms": "-- 2\n",
		"tools/STM_SuperAttach.ms": "-- 2\n"}
	rep, err := installZip(root, a, mkzip(t, tmp, "StudioToolbar-max-2.24.2.zip", "StudioToolbar-max", v2), "2.24.2", nil)
	if err != nil || len(rep.Moved) != 0 || !exists(filepath.Join(root, "max", "tools", "Rename.ms")) {
		t.Errorf("2.x moved scripts: %v %v", err, rep.Moved)
	}
}

func TestAddonZip(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, ".studio-toolbar")
	// addon.json inside the zip's single top folder (as GitHub / Gumroad zips come)
	z1 := mkzip(t, tmp, "Max2ALL-1.2.0.zip", "Max2ALL", map[string]string{
		"addon.json": `{"name": "Max2ALL", "version": "1.2.0", "entry": "Max2ALL.ms"}`, "Max2ALL.ms": "-- 1\n", "README.md": "x"})
	info, err := identifyAddonZip(z1)
	if err != nil || info.Name != "Max2ALL" || info.Version != "1.2.0" || info.Prefix != "Max2ALL" || info.Slug != "Max2ALL" {
		t.Fatalf("identify: %+v %v", info, err)
	}
	if _, rep, err := installAddonZip(root, z1, nil); err != nil || len(rep.Written) != 3 {
		t.Fatalf("install: %v %+v", err, rep)
	}
	if !exists(filepath.Join(root, "max", "tools", "Max2ALL", "Max2ALL.ms")) || !exists(filepath.Join(root, "max", "tools", "Max2ALL", "addon.json")) {
		t.Fatal("add-on files not in max\\tools\\Max2ALL")
	}
	// update: a file that left the add-on is removed, the user's own file next to it stays
	os.WriteFile(filepath.Join(root, "max", "tools", "Max2ALL", "my_notes.txt"), []byte("mine"), 0o644)
	z2 := mkzip(t, tmp, "Max2ALL-1.3.0.zip", "", map[string]string{
		"addon.json": `{"name": "Max2ALL", "version": "1.3.0", "entry": "Max2ALL.ms"}`, "Max2ALL.ms": "-- 2\n"})
	_, rep, err := installAddonZip(root, z2, nil)
	if err != nil || rep.Previous != "1.2.0" || rep.Version != "1.3.0" {
		t.Fatalf("update: %v %+v", err, rep)
	}
	if exists(filepath.Join(root, "max", "tools", "Max2ALL", "README.md")) || !exists(filepath.Join(root, "max", "tools", "Max2ALL", "my_notes.txt")) {
		t.Error("update: old file left or user file removed")
	}
	list := installedAddons(root)
	if len(list) != 1 || list[0].Name != "Max2ALL" || list[0].Version != "1.3.0" {
		t.Errorf("installed: %+v", list)
	}
	// a name with spaces becomes the folder without them; not an add-on → clear error
	z3 := mkzip(t, tmp, "outliner.zip", "", map[string]string{"addon.json": `{"name": "Studio Outliner", "version": "0.9"}`, "a.gup": "x"})
	if info, _, err := installAddonZip(root, z3, nil); err != nil || info.Slug != "StudioOutliner" ||
		!exists(filepath.Join(root, "max", "tools", "StudioOutliner", "a.gup")) {
		t.Errorf("spaces: %+v %v", info, err)
	}
	z4 := mkzip(t, tmp, "photos.zip", "", map[string]string{"a.jpg": "x"})
	if _, err := identifyAddonZip(z4); err == nil || !strings.Contains(err.Error(), "not an add-on") {
		t.Errorf("not an add-on: %v", err)
	}
}

func TestMaxPackageAddon(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, ".studio-toolbar")
	env := Env{AppData: filepath.Join(tmp, "AppData", "Roaming")}
	z := mkzip(t, tmp, "StudioOutliner-v0.3.1.zip", "StudioOutliner", map[string]string{
		"addon.json":              `{"name": "Studio Outliner", "version": "0.3.1", "kind": "max-package", "command": "StudioOutliner.toggle()"}`,
		"PackageContents.xml":     "<x/>",
		"Contents/2026/Outl.gup":  "v1",
		"Contents/2027/Outl.gup":  "v1",
		"Contents/scripts/SO.mcr": "-- m",
	})
	info, _, err := installAddonZip(root, z, nil)
	if err != nil || info.Kind != "max-package" {
		t.Fatalf("install: %+v %v", info, err)
	}
	pk := filepath.Join(env.AppData, "Autodesk", "ApplicationPlugins", "StudioOutliner")
	// a package someone installed by hand with another name stays
	hand := filepath.Join(env.AppData, "Autodesk", "ApplicationPlugins", "OtherPlugin")
	os.MkdirAll(hand, 0o755)
	done, err := syncMaxPackages(root, env)
	if err != nil || !isFile(filepath.Join(pk, "Contents", "2027", "Outl.gup")) || !isFile(filepath.Join(pk, "PackageContents.xml")) {
		t.Fatalf("sync: %v %v", done, err)
	}
	if n, _ := mirrorDir(filepath.Join(root, "max", "tools", "StudioOutliner"), pk); n != 0 {
		t.Errorf("second sync should change nothing, changed %d", n)
	}
	// update on the drive: a version dropped, a file changed
	z2 := mkzip(t, tmp, "StudioOutliner-v0.4.0.zip", "StudioOutliner", map[string]string{
		"addon.json":              `{"name": "Studio Outliner", "version": "0.4.0", "kind": "max-package"}`,
		"PackageContents.xml":     "<x/>",
		"Contents/2027/Outl.gup":  "v2",
		"Contents/scripts/SO.mcr": "-- m",
	})
	installAddonZip(root, z2, nil)
	syncMaxPackages(root, env)
	if isFile(filepath.Join(pk, "Contents", "2026", "Outl.gup")) || read(filepath.Join(pk, "Contents", "2027", "Outl.gup")) != "v2" {
		t.Error("update not mirrored")
	}
	if strings.TrimSpace(read(filepath.Join(pk, pkgMark))) != "0.4.0" {
		t.Error("marker version")
	}
	// a folder of the same name put there by hand is left alone
	os.RemoveAll(pk)
	os.MkdirAll(pk, 0o755)
	os.WriteFile(filepath.Join(pk, "mine.txt"), []byte("x"), 0o644)
	done, _ = syncMaxPackages(root, env)
	if isFile(filepath.Join(pk, "PackageContents.xml")) || !strings.Contains(done[0].Msg, "by hand") {
		t.Errorf("by hand: %v", done)
	}
	os.RemoveAll(pk)
	syncMaxPackages(root, env)
	// gone from the drive → removed from the PC; uninstall removes ours, never the others
	os.RemoveAll(filepath.Join(root, "max", "tools", "StudioOutliner"))
	syncMaxPackages(root, env)
	if isDir(pk) || !isDir(hand) {
		t.Error("removal: ours removed, others kept")
	}
	installAddonZip(root, z2, nil)
	syncMaxPackages(root, env)
	removeMaxPackages(env)
	if isDir(pk) || !isDir(hand) {
		t.Error("uninstall")
	}
	// installed for all users with Install.bat (ProgramData): not copied again
	pd := filepath.Join(tmp, "ProgramData")
	os.MkdirAll(filepath.Join(pd, "Autodesk", "ApplicationPlugins", "StudioOutliner"), 0o755)
	t.Setenv("ProgramData", pd)
	done, _ = syncMaxPackages(root, env)
	if isDir(pk) || len(done) == 0 || !strings.Contains(done[0].Msg, "all users") {
		t.Errorf("ProgramData: %v", done)
	}
}
