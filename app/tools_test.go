package main

import (
	"os"
	"path/filepath"
	"testing"
)

const flareManifest = `{"name": "Flare Lite Fast", "version": "0.3.0", "host": "nuke"}`

// A Nuke tool goes to nuke\tools, apart from the 3ds Max ones, and survives updating the toolbar around it.
func TestNukeTool(t *testing.T) {
	root, tmp := t.TempDir(), t.TempDir()
	z := mkzip(t, tmp, "FlareLiteFast-v0.3.0.zip", "FlareLiteFast", map[string]string{"addon.json": flareManifest, "menu.py": "# flare"})
	info, rep, err := installAddonZip(root, z, nil)
	if err != nil || info.Host != "nuke" || rep.Version != "0.3.0" {
		t.Fatal(info, rep, err)
	}
	a := findApp("addon-flarelitefast")
	dir := filepath.Join(root, "nuke", "tools", "FlareLiteFast")
	if a == nil || appDir(root, a) != dir || !isFile(filepath.Join(dir, "menu.py")) {
		t.Fatal("not in nuke\\tools")
	}
	if in := installedOn(root, a); in == nil || in.Version != "0.3.0" {
		t.Fatal("version not read")
	}
	if _, err := os.Stat(filepath.Join(root, "max")); err == nil {
		t.Fatal("a Nuke tool made a max folder")
	}
	nk := findApp("nuke")
	if nukeLoadsTools(root) {
		t.Fatal("no toolbar yet")
	}
	for _, v := range []string{"0.8.0", "0.8.1"} {
		tz := mkzip(t, tmp, "tb"+v+".zip", "StudioToolbar-nuke", map[string]string{"init.py": "#" + v, "menu.py": "#", "python/studiotoolbar_nuke.py": "VERSION = \"" + v + "\""})
		if _, err := installZip(root, nk, tz, v, nil); err != nil {
			t.Fatal(err)
		}
	}
	if !nukeLoadsTools(root) || !isFile(filepath.Join(dir, "menu.py")) {
		t.Fatal("updating the toolbar touched its tools")
	}
	if _, err := rollback(root, nk); err != nil || !isFile(filepath.Join(dir, "menu.py")) {
		t.Fatal("rollback of the toolbar touched its tools", err)
	}
	bad := mkzip(t, tmp, "bad.zip", "X", map[string]string{"addon.json": `{"name":"X","version":"1","host":"houdini"}`})
	if _, err := identifyAddonZip(bad); err == nil {
		t.Fatal("unknown host accepted")
	}
}

// Today's catalogue doesn't list Nuke tools (installers before 0.7 would reject it): they stay available.
func TestNukeToolWithoutCatalogEntry(t *testing.T) {
	doc := cachedDocument(defaultApps)
	at := -1
	for i, e := range doc.Apps {
		if e.Key == "addon-flarelitefast" {
			at = i
		}
	}
	full := append([]catalogEntry(nil), doc.Apps...)
	doc.Apps = append(append([]catalogEntry(nil), full[:at]...), full[at+1:]...)
	next, err := mergeCatalog(defaultApps, doc)
	if err != nil || appByKey(next, "addon-flarelitefast") == nil || appByKey(next, "addon-flarelitefast").Disabled {
		t.Fatal("missing from the catalogue retired it", err)
	}
	again, err := mergeCatalog(next, doc)
	if err != nil || appByKey(again, "addon-flarelitefast").Disabled {
		t.Fatal("retired on the second read", err)
	}
	off := false
	doc.Apps = append([]catalogEntry(nil), full...)
	doc.Apps[at].Enabled = &off
	next, err = mergeCatalog(defaultApps, doc)
	if err != nil || !appByKey(next, "addon-flarelitefast").Disabled {
		t.Fatal("the catalogue can't retire it", err)
	}
	group := 0
	for i := range again {
		if g := appGroup(&again[i]); g < group {
			t.Fatal("sections out of order")
		} else {
			group = g
		}
	}
}
