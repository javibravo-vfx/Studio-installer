package main

import (
	"fmt"
	"strings"
)

// What the window calls each thing, in one place: "Install" is what isn't here yet, "Update" a newer
// version of what is, "Reinstall" the same version again. Hooking a toolbar into this PC's programs is
// "Hook", never "Install".

type jobKind int

const (
	jobNone      jobKind = iota // nothing to download
	jobInstall                  // not here yet
	jobUpdate                   // a newer version
	jobReinstall                // the same version
)

func jobOf(a *App, in *Installed, r *Remote) jobKind {
	switch {
	case a.Disabled || r == nil:
		return jobNone
	case in == nil:
		return jobInstall
	case isNewer(r.Version, in.Version):
		return jobUpdate
	case isNewer(in.Version, r.Version):
		return jobNone // what is here is newer than what is published
	}
	return jobReinstall
}

// pickJobs: which of the ticked ones the main button acts on. What is up to date is left alone when
// something else has to be installed or updated; ticked alone, it is a reinstall.
func pickJobs(kinds []jobKind) []int {
	var get, again []int
	for i, k := range kinds {
		switch k {
		case jobInstall, jobUpdate:
			get = append(get, i)
		case jobReinstall:
			again = append(again, i)
		}
	}
	if len(get) > 0 {
		return get
	}
	return again
}

// jobLabel: the main button, and what the status line says while it works.
func jobLabel(kinds []jobKind) (button, doing string) {
	n := map[jobKind]int{}
	for _, k := range kinds {
		n[k]++
	}
	switch {
	case n[jobInstall] > 0 && n[jobUpdate] > 0:
		button, doing = "Install + update", "Installing and updating…"
	case n[jobInstall] > 0:
		button, doing = "Install", "Installing…"
	case n[jobUpdate] > 0:
		button, doing = "Update", "Updating…"
	case n[jobReinstall] > 0:
		button, doing = "Reinstall", "Reinstalling…"
	default:
		return "Install / Update", ""
	}
	return fmt.Sprintf("%s  ·  %d", button, len(kinds)), doing
}

// doneText: "Installed Maya 0.2.4  ·  Updated 3ds Max 3.3.0".
func doneText(res []updRes) string {
	var in, up, again []string
	for _, x := range res {
		if x.err != nil || x.rep == nil {
			continue
		}
		s := x.app.Label + " " + x.rep.Version
		switch x.rep.Previous {
		case "":
			in = append(in, s)
		case x.rep.Version:
			again = append(again, s)
		default:
			up = append(up, s)
		}
	}
	var out []string
	for _, g := range []struct {
		verb string
		l    []string
	}{{"Installed", in}, {"Updated", up}, {"Reinstalled", again}} {
		if len(g.l) > 0 {
			out = append(out, g.verb+" "+strings.Join(g.l, ", "))
		}
	}
	return strings.Join(out, "  ·  ")
}

type updRes struct {
	app *App
	rep *Report
	err error
}
