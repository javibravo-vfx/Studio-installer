package main

import "os"
import "path/filepath"

// Tools of a program's toolbar (<program>\tools\<name>): how the window names each program.

func toolHost(host string) string {
	if host == "nuke" {
		return "Nuke"
	}
	return "3ds Max"
}

func toolWhere(host string) string {
	if host == "nuke" {
		return "the Nuke toolbar loads it"
	}
	return "shows in the toolbar's TOOLS ▾"
}

// nukeLoadsTools: the Nuke toolbar on the drive is one that loads nuke\tools (0.8.0+: it has an init.py for that).
func nukeLoadsTools(root string) bool {
	a := findApp("nuke")
	if a == nil {
		return false
	}
	st, err := os.Stat(filepath.Join(appDir(root, a), "init.py"))
	return err == nil && !st.IsDir()
}
