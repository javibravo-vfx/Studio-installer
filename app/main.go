// Studio Toolbar Installer — installs and updates the Studio Toolbars on the studio drive and
// hooks them into 3ds Max, Nuke, Maya, Houdini and Blender on this PC.
//
//	StudioToolbarInstaller.exe                   the window
//	StudioToolbarInstaller.exe --update          updates every app already on the drive (scheduled task)
//	StudioToolbarInstaller.exe --install-local   hooks every toolbar on the drive into this PC
//	StudioToolbarInstaller.exe --status          versions on the drive, GitHub and this PC
//	StudioToolbarInstaller.exe --zip a.zip,b.zip installs release ZIPs downloaded by hand (no internet)
//	--root <folder>   another drive folder (default: the one saved in the window, else T:\.studio-toolbar)
//	--apps max,nuke   only these apps
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	fs := flag.NewFlagSet("StudioToolbarInstaller", flag.ContinueOnError)
	upd := fs.Bool("update", false, "update every app already on the drive")
	inst := fs.Bool("install-local", false, "hook every toolbar on the drive into this PC")
	status := fs.Bool("status", false, "versions on the drive, GitHub and this PC")
	ver := fs.Bool("version", false, "print the version")
	root := fs.String("root", "", "studio drive folder")
	appsArg := fs.String("apps", "", "only these apps (comma separated)")
	zips := fs.String("zip", "", "release ZIPs to install on the drive (comma separated)")
	after := fs.String("after-update", "", "")
	cli := false
	for _, a := range os.Args[1:] {
		for _, f := range []string{"--update", "--install-local", "--status", "--version", "--zip", "-h", "--help", "-help"} {
			if a == f {
				cli = true
			}
		}
	}
	if cli {
		attachConsole()
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if *after != "" {
		for i := 0; i < 20; i++ { // the old exe may still be closing
			if os.Remove(*after) == nil || !isFile(*after) {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	r := *root
	if r == "" {
		r = currentRoot()
	}
	switch {
	case *ver:
		fmt.Println(Version)
	case *upd:
		os.Exit(cliUpdate(r, *appsArg))
	case *inst:
		os.Exit(cliInstallLocal(r, *appsArg))
	case *status:
		os.Exit(cliStatus(r))
	case *zips != "":
		os.Exit(cliZips(r, *zips))
	default:
		uiRoot = r
		runUI()
	}
}

// uiRoot: the drive the window opens on (--root, else the saved one).
var uiRoot string

func pickApps(arg string, def []*App) ([]*App, error) {
	if arg == "" {
		return def, nil
	}
	var out []*App
	for _, k := range strings.Split(arg, ",") {
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "" {
			continue
		}
		a := findApp(k)
		if a == nil {
			return nil, fmt.Errorf("unknown app %q (known: shared, max, nuke, maya, houdini, blender)", k)
		}
		out = append(out, a)
	}
	return out, nil
}

func cliUpdate(root, arg string) int {
	var def []*App
	for i := range Apps {
		if installedOn(root, &Apps[i]) != nil {
			def = append(def, &Apps[i])
		}
	}
	list, err := pickApps(arg, def)
	if err != nil {
		fmt.Println(err)
		return 2
	}
	if len(list) == 0 {
		fmt.Printf("Nothing installed in %s — run the window (or --apps) first\n", root)
		return 1
	}
	code := 0
	for _, a := range list {
		r, err := available(a)
		if err == nil {
			if in := installedOn(root, a); in != nil && !isNewer(r.Version, in.Version) {
				fmt.Printf("%-8s %s  up to date\n", a.Key, in.Version)
				continue
			}
			var rep *Report
			if rep, err = update(root, a, r, nil); err == nil {
				fmt.Printf("%-8s %s -> %s  (%d written, %d kept)\n", a.Key, orDash(rep.Previous), rep.Version,
					len(rep.Written), len(rep.Kept))
				continue
			}
		}
		fmt.Printf("%-8s ERROR %v\n", a.Key, err)
		logLine(root, fmt.Sprintf("%s ERROR %v", a.Key, err))
		code = 2
	}
	return code
}

func cliInstallLocal(root, arg string) int {
	var def []*App
	for i := range Apps {
		if Apps[i].DCC != "" && installedOn(root, &Apps[i]) != nil {
			def = append(def, &Apps[i])
		}
	}
	list, err := pickApps(arg, def)
	if err != nil {
		fmt.Println(err)
		return 2
	}
	code := 0
	env := defaultEnv()
	for _, a := range list {
		if a.DCC == "" {
			continue
		}
		done, err := localInstall(root, a.DCC, env)
		for _, d := range done {
			fmt.Printf("%-8s %-22s %s\n", a.Key, d.Label, d.Msg)
		}
		if err != nil {
			fmt.Printf("%-8s %v\n", a.Key, err)
			code = 2
		}
	}
	setRootEnv(root)
	return code
}

func cliZips(root, list string) int {
	code := 0
	for _, p := range strings.Split(list, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		k, v, ok := identifyZip(p)
		a := findApp(k)
		if !ok || a == nil {
			fmt.Printf("%s: not a Studio Toolbar release (StudioToolbar-<app>-<version>.zip)\n", p)
			code = 2
			continue
		}
		rep, err := installZip(root, a, p, v, nil)
		if err != nil {
			fmt.Printf("%-8s ERROR %v\n", a.Key, err)
			code = 2
			continue
		}
		fmt.Printf("%-8s %s -> %s  (%d written, %d kept)\n", a.Key, orDash(rep.Previous), rep.Version, len(rep.Written), len(rep.Kept))
	}
	return code
}

func cliStatus(root string) int {
	fmt.Printf("Studio drive: %s\n", root)
	tg := map[string][]Target{}
	for _, t := range localTargets(root, defaultEnv(), nil, false) {
		tg[t.DCC] = append(tg[t.DCC], t)
	}
	for i := range Apps {
		a := &Apps[i]
		drive := "-"
		if in := installedOn(root, a); in != nil {
			drive = in.Version
		}
		gh := ""
		if r, err := available(a); err == nil {
			gh = r.Version
		} else {
			gh = "? (" + err.Error() + ")"
		}
		var pc []string
		for _, t := range tg[a.DCC] {
			pc = append(pc, t.Label+" "+t.State)
		}
		fmt.Printf("%-8s drive %-10s github %-10s %s\n", a.Key, drive, gh, strings.Join(pc, ", "))
	}
	return 0
}
