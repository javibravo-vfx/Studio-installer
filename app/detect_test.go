package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Plugins installed before Studio Installer knew them: loose on the drive, or by their own installer on this PC.
func TestFindAndAdoptPlugins(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, ".studio-toolbar")
	smax := filepath.Join(root, "scripts", "max")
	os.MkdirAll(smax, 0o755)
	os.WriteFile(filepath.Join(smax, "STM_DrivingLab.ms"), []byte("-- DL\nglobal CR_version = \"2.7.1\"\n"), 0o644)
	os.WriteFile(filepath.Join(smax, "drivinglab_ui.py"), []byte("# ui\n"), 0o644)
	os.WriteFile(filepath.Join(smax, "Max2ALL.ms"), []byte("-- Max2ALL 1.0.0 (portable)\n(\n)\n"), 0o644)
	os.WriteFile(filepath.Join(smax, "Rename.ms"), []byte("-- mine\n"), 0o644)
	env := Env{AppData: filepath.Join(tmp, "Roaming"), LocalAppData: filepath.Join(tmp, "Local")}
	pd := filepath.Join(tmp, "ProgramData")
	t.Setenv("ProgramData", pd)
	outl := filepath.Join(pd, "Autodesk", "ApplicationPlugins", "StudioOutliner")
	os.MkdirAll(outl, 0o755)
	os.WriteFile(filepath.Join(outl, "PackageContents.xml"), []byte(`<ApplicationPackage AppVersion="0.3.1" Name="Studio Outliner"/>`), 0o644)

	dl, m2a, so := findApp("addon-drivinglab"), findApp("addon-max2all"), findApp("addon-studiooutliner")
	if installedOn(root, dl) != nil {
		t.Fatal("DrivingLab shouldn't read as installed yet")
	}
	f := findPlugin(root, env, dl)
	if f == nil || f.Version != "2.7.1" || len(f.Files) != 2 {
		t.Fatalf("DrivingLab loose: %+v", f)
	}
	if f := findPlugin(root, env, m2a); f == nil || f.Version != "1.0.0" || f.Entry != "Max2ALL.ms" {
		t.Fatalf("Max2ALL loose: %+v", f)
	}
	if f := findPlugin(root, env, so); f == nil || f.Version != "0.3.1" || !f.OnPC || len(f.Files) != 0 {
		t.Fatalf("Studio Outliner on this PC (Install.bat): %+v", f)
	}
	adopted := adoptLoosePlugins(root, env)
	if len(adopted) != 2 {
		t.Errorf("adopted %v", adopted)
	}
	mt := filepath.Join(root, "max", "tools")
	if !isFile(filepath.Join(smax, "Rename.ms")) {
		t.Error("your script moved")
	}
	for _, rel := range []string{"DrivingLab/STM_DrivingLab.ms", "DrivingLab/drivinglab_ui.py", "DrivingLab/addon.json",
		"Max2ALL/Max2ALL.ms", "Max2ALL/addon.json"} {
		if !isFile(filepath.Join(mt, filepath.FromSlash(rel))) {
			t.Errorf("missing %s", rel)
		}
	}
	if in := installedOn(root, dl); in == nil || in.Version != "2.7.1" {
		t.Errorf("DrivingLab row after adopting: %+v", in)
	}
	if in := installedOn(root, m2a); in == nil || in.Version != "1.0.0" {
		t.Errorf("Max2ALL row after adopting: %+v", in)
	}
	list := installedAddons(root)
	if len(list) != 2 {
		t.Errorf("toolbar's plugins: %+v", list)
	}
	// a DrivingLab folder in scripts\max without addon.json: adopted into max\tools, its empty folder removed
	root4 := filepath.Join(tmp, "r4")
	old := filepath.Join(root4, "scripts", "max", "DrivingLab")
	os.MkdirAll(old, 0o755)
	os.WriteFile(filepath.Join(old, "DrivingLab.ms"), []byte("global CR_version = \"2.7.2\"\n"), 0o644)
	adoptLoosePlugins(root4, env)
	if isDir(old) || !isFile(filepath.Join(root4, "max", "tools", "DrivingLab", "addon.json")) || !isDir(filepath.Join(root4, "scripts", "max")) {
		t.Error("scripts\\max\\DrivingLab without addon.json → max\\tools\\DrivingLab")
	}
	// DrivingLab 2.7.2+: DrivingLab.ms (no STM_)
	root3 := filepath.Join(tmp, "r3")
	os.MkdirAll(filepath.Join(root3, "scripts", "max"), 0o755)
	os.WriteFile(filepath.Join(root3, "scripts", "max", "DrivingLab.ms"), []byte("global CR_version = \"2.7.2\"\n"), 0o644)
	if f := findPlugin(root3, env, dl); f == nil || f.Version != "2.7.2" || f.Entry != "DrivingLab.ms" {
		t.Errorf("DrivingLab.ms: %+v", f)
	}
	// a DrivingLab folder without addon.json: only the addon.json is added, the files stay put
	os.RemoveAll(filepath.Join(mt, "DrivingLab", addonManifest))
	if f := findPlugin(root, env, dl); f == nil || adoptPlugin(root, dl, f) != nil ||
		!isFile(filepath.Join(mt, "DrivingLab", "STM_DrivingLab.ms")) || isFile(filepath.Join(mt, "DrivingLab", "STM_DrivingLab (2).ms")) {
		t.Errorf("folder without addon.json: %+v", f)
	}
	// Max2ALL installed on this PC by its own installer
	core := filepath.Join(env.LocalAppData, "Autodesk", "3dsMax", "2027 - 64bit", "ENU", "scripts", "Max2ALL", "max2all", "core.py")
	os.MkdirAll(filepath.Dir(core), 0o755)
	os.WriteFile(core, []byte("VERSION = \"1.0.0\"\n"), 0o644)
	root2 := filepath.Join(tmp, "other")
	if f := findPlugin(root2, env, m2a); f == nil || !f.OnPC || f.Version != "1.0.0" {
		t.Errorf("Max2ALL on this PC: %+v", f)
	}
}
