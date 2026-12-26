// Studio Installer — installs and updates the Studio Toolbars on the studio drive (and hooks them
// into 3ds Max, Nuke, Maya, Houdini and Blender on this PC), and VFX Explorer, Photo Lite Fast and
// 3D Lite Fast on this PC.
//
//	StudioInstaller.exe                   the window
//	StudioInstaller.exe --update          updates everything already installed (drive + this PC's apps)
//	StudioInstaller.exe --install-local   hooks every toolbar on the drive into this PC
//	StudioInstaller.exe --status          versions on the drive, GitHub and this PC
//	StudioInstaller.exe --zip a.zip,b.zip installs release ZIPs downloaded by hand (no internet)
//	--root <folder>   another drive folder (default: the one saved in the window, else T:\.studio-toolbar)
//	--apps max,nuke   only these (shared, max, nuke, maya, houdini, blender, vfxexplorer, photolitefast, 3dlitefast)
//	--apps-root <folder>  this PC's apps folder (default: the saved one, else %LOCALAPPDATA%\Programs\StudioTools)
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	fs := flag.NewFlagSet("StudioInstaller", flag.ContinueOnError)
	upd := fs.Bool("update", false, "update every app already on the drive")
	inst := fs.Bool("install-local", false, "hook every toolbar on the drive into this PC")
	status := fs.Bool("status", false, "versions on the drive, GitHub and this PC")
	ver := fs.Bool("version", false, "print the version")
	root := fs.String("root", "", "studio drive folder")
	appsArg := fs.String("apps", "", "only these apps (comma separated)")
	zips := fs.String("zip", "", "release ZIPs to install (comma separated)")
	appsRootArg := fs.String("apps-root", "", "this PC's apps folder")
	after := fs.String("after-update", "", "")
	sel := fs.String("select", "", "")
	loadAppPaths()
	loadPrivateAccess()
	loadCachedCatalog()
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
	ar := *appsRootArg
	if ar == "" {
		ar = currentAppsRoot()
	}
	cliApps = ar
	if (*upd || *status || *inst) && os.Getenv("STINSTALLER_OFFLINE") == "" {
		if next, err := fetchCatalog(Apps); err == nil { Apps = next }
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
		if *appsRootArg != "" {
			uiAppsRoot = *appsRootArg
		}
		uiSelect = *sel
		runUI()
	}
}

// uiRoot: the drive the window opens on (--root, else the saved one).
var uiRoot string

// cliApps: this PC's apps folder for the command line; uiAppsRoot: for the window (--apps-root).
var cliApps, uiAppsRoot, uiSelect string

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
			return nil, fmt.Errorf("unknown app %q (use --status to list known apps)", k)
		}
		out = append(out, a)
	}
	return out, nil
}

func cliUpdate(root, arg string) int {
	var def []*App
	for i := range Apps {
		if !Apps[i].Disabled && installedOn(rootFor(&Apps[i], root, cliApps), &Apps[i]) != nil {
			def = append(def, &Apps[i])
		}
	}
	list, err := pickApps(arg, def)
	if err != nil {
		fmt.Println(err)
		return 2
	}
	if len(list) == 0 {
		fmt.Printf("Nothing installed in %s or %s — run the window (or --apps) first\n", root, cliApps)
		return 1
	}
	code := 0
	for _, a := range list {
		if a.Disabled { fmt.Printf("%-13s retired; no downloads\n", a.Key); continue }
		if a.Paid {
			if needsZip(a, installedOn(rootFor(a, root, cliApps), a) != nil) {
				fmt.Printf("%-13s install from ZIP (no private update access here)\n", a.Key)
				continue
			}
			if !updateAccess.valid() {
				fmt.Printf("%-13s private updates not configured; use ZIP\n", a.Key)
				continue
			}
		}
		r, err := available(a)
		if err == nil {
			if in := installedOn(rootFor(a, root, cliApps), a); in != nil && !isNewer(r.Version, in.Version) {
				fmt.Printf("%-13s %s  up to date\n", a.Key, in.Version)
				continue
			}
			var rep *Report
			if rep, err = installRemoteCLI(a, r, root); err == nil {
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

func installRemoteCLI(a *App, r Remote, root string) (*Report, error) {
	dest := rootFor(a, root, cliApps)
	if a.PC {
		os.MkdirAll(dest, 0o755)
	}
	rep, err := update(dest, a, r, nil)
	if err == nil && a.PC {
		afterAppInstall(dest, a)
	}
	return rep, err
}

func cliInstallLocal(root, arg string) int {
	var def []*App
	for i := range Apps {
		if !Apps[i].Disabled && Apps[i].DCC != "" && installedOn(root, &Apps[i]) != nil {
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
		if a.Disabled { continue }
		if a.PC {
			if installedOn(cliApps, a) != nil {
				fmt.Printf("%-8s already installed in %s\n", a.Key, appDir(cliApps, a))
				continue
			}
			r, err := available(a)
			if err == nil {
				_, err = installRemoteCLI(a, r, root)
			}
			if err != nil {
				fmt.Printf("%-8s %v\n", a.Key, err)
				code = 2
			} else {
				fmt.Printf("%-8s installed in %s\n", a.Key, appDir(cliApps, a))
			}
			continue
		}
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
			if info, rep, err := installAddonZip(root, p, nil); info != nil {
				if err != nil {
					fmt.Printf("%-8s ERROR %v\n", info.Name, err)
					code = 2
				} else {
					fmt.Printf("%-8s %s -> %s  (add-on, %d written)\n", info.Name, orDash(rep.Previous), rep.Version, len(rep.Written))
				}
				continue
			}
			fmt.Printf("%s: not a release ZIP of these apps, nor an add-on\n", p)
			code = 2
			continue
		}
		dest := rootFor(a, root, cliApps)
		if a.PC {
			os.MkdirAll(dest, 0o755)
		}
		rep, err := installZip(dest, a, p, v, nil)
		if err == nil && a.PC {
			afterAppInstall(dest, a)
		}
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
	fmt.Printf("Studio drive: %s\nApps on this PC: %s\n", root, cliApps)
	tg := map[string][]Target{}
	for _, t := range localTargets(root, defaultEnv(), nil, false) {
		tg[t.DCC] = append(tg[t.DCC], t)
	}
	for i := range Apps {
		a := &Apps[i]
		drive := "-"
		if in := installedOn(rootFor(a, root, cliApps), a); in != nil {
			drive = in.Version
		}
		gh := ""
		if a.Disabled {
			if drive == "-" { continue }
			gh = "retired"
		} else if a.Paid && !updateAccess.valid() {
			gh = "from ZIP"
		} else if r, err := available(a); err == nil {
			gh = r.Version
		} else {
			gh = "? (" + err.Error() + ")"
		}
		var pc []string
		for _, t := range tg[a.DCC] {
			pc = append(pc, t.Label+" "+t.State)
		}
		where := "drive"
		if a.PC {
			where = "PC   "
		}
		fmt.Printf("%-13s %s %-10s github %-10s %s\n", a.Key, where, drive, gh, strings.Join(pc, ", "))
	}
	return 0
}
