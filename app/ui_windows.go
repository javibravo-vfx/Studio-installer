package main

// The window: a list of the apps (drive / GitHub / this PC), the details of the selected one and
// the actions — painted with GDI like Photo Lite Fast. Work runs in goroutines; their results come
// back to the window thread through post() (WM_APP).

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const wmRun = 0x8001

type hit struct {
	r       rect
	act     string
	tip     string
	enabled bool
}

type row struct {
	app     *App
	found   *Found // a plugin installed before Studio Installer knew it (detect.go)
	inst    *Installed
	remote  *Remote
	rerr    string
	checked bool
	native bool
	nativeInfo *AddonInfo
	nativeYears []string
	nativeActive []string
	nativeExternal bool
	nativeManual map[string]bool
}

var ui struct {
	hwnd        uintptr
	root        string
	appsRoot    string
	env         Env
	rows        []*row
	sel         int
	targets     map[string][]Target
	busy        bool
	status      string
	statusCol   uintptr
	prog, progT int
	self        *Remote
	hover       string
	hits        []hit
	notesScroll int
	notesMax    int
	listScroll, listMax int
	listRect rect
	rowTop []int
	revealSelection bool
	detailsRect rect
	checked     bool // GitHub was checked at least once
	queue       []func()
	mu          sync.Mutex
}

func post(f func()) {
	ui.mu.Lock()
	ui.queue = append(ui.queue, f)
	ui.mu.Unlock()
	call(user, "PostMessageW", ui.hwnd, wmRun, 0, 0)
}

func drain() {
	ui.mu.Lock()
	q := ui.queue
	ui.queue = nil
	ui.mu.Unlock()
	for _, f := range q {
		f()
	}
}

func redraw() { call(user, "InvalidateRect", ui.hwnd, 0, 0) }

func setStatus(msg string, c uintptr) {
	ui.status, ui.statusCol = msg, c
	redraw()
}

// background runs work in a goroutine with the window busy; done runs on the window thread.
func background(label string, work func(progress progressFn) (any, error), done func(any)) {
	ui.busy = true
	ui.prog, ui.progT = 0, 0
	setStatus(label, cFg)
	go func() {
		res, err := work(func(d, t int, m string) {
			post(func() {
				ui.prog, ui.progT = d, t
				if m != "" {
					ui.status, ui.statusCol = m, cFg
				}
				redraw()
			})
		})
		post(func() {
			ui.busy = false
			ui.progT = 0
			if err != nil {
				setStatus(err.Error(), cErr)
			} else {
				done(res)
			}
			redraw()
		})
	}()
}

// ── data ─────────────────────────────────────────────────────────────────────

// Rebuild from the current catalogue, keeping installed retired apps visible
// without checking or downloading them. Preserve selection by stable key.
func rebuildRows() {
	selected := ""
	if r := current(); r != nil { selected = r.app.Key }
	old := map[string]*row{}
	for _, r := range ui.rows { old[r.app.Key] = r }
	ui.rows = nil
	for i := range Apps {
		a := &Apps[i]
		if a.Disabled && installedOn(rootOf(a), a) == nil {
			if a.Plugin == "" || findPlugin(ui.root, ui.env, a) == nil { continue }
		}
		r := old[a.Key]
		if r == nil || r.app != a { r = &row{app:a} }
		ui.rows = append(ui.rows,r)
	}
	ui.sel = 0
	for i,r := range ui.rows { if r.app.Key == selected { ui.sel=i; break } }
}

func refreshLocal() {
	rebuildRows()
	ui.targets = map[string][]Target{}
	for _, t := range localTargets(ui.root, ui.env, nil, false) {
		ui.targets[t.DCC] = append(ui.targets[t.DCC], t)
	}
	addons:=map[string]AddonInfo{}
	for _, a:=range installedAddons(ui.root){if a.Host=="nuke"{continue};addons["addon-"+strings.ToLower(a.Slug)]=a}
	maxYears:=maxVersions(ui.env)
	for _, r := range ui.rows {
		r.inst = installedOn(rootOf(r.app), r.app)
		r.native,r.nativeInfo,r.nativeYears,r.nativeActive,r.nativeExternal=false,nil,nil,nil,false
		r.nativeManual=nil
		if r.app.Plugin=="max"{
			if a,ok:=addons[r.app.Key];ok && a.Kind==maxPackageKind{
				r.native=true
				r.nativeInfo=&a
				if years,err:=nativeAvailableYears(a.Dir,maxYears);err==nil{r.nativeYears=years}
			} else if len(r.app.MaxVersions)>0{
				r.native=true
				for _,year:=range maxYears{if containsNativeYear(r.app.MaxVersions,year){r.nativeYears=append(r.nativeYears,year)}}
			}
			if r.native{
				slug:=filepath.Base(r.app.Folder)
				r.nativeExternal=nativePackageExternal(ui.env,slug)
				if r.app.Key=="addon-overscanmodifier"{
					r.nativeManual=map[string]bool{}
					for _,year:=range r.nativeYears{r.nativeManual[year]=legacyOverscanPath(ui.env,year)!=""}
				}
				if ui.env.AppData!=""{
					dir:=filepath.Join(maxPackagesDir(ui.env),slug)
					if isFile(filepath.Join(dir,pkgMark)){
						r.nativeActive,_=nativeAvailableYears(dir,maxYears)
					}
				}
			}
		}
		if r.app.Disabled || needsZip(r.app, r.inst != nil) { r.remote, r.checked = nil, false }
		r.found = nil
		if r.app.Plugin != "" && r.inst == nil {
			r.found = findPlugin(ui.root, ui.env, r.app)
		}
	}
	redraw()
}

func rootOf(a *App) string { return rootFor(a, ui.root, ui.appsRoot) }

func current() *row {
	if ui.sel >= 0 && ui.sel < len(ui.rows) {
		return ui.rows[ui.sel]
	}
	return nil
}

// checkedRows: the ticked rows; localOnly = the ones "this PC" acts on (toolbars and apps).
func checkedRows(localOnly bool) []*row {
	var out []*row
	for _, r := range ui.rows {
		if !r.app.Disabled && r.checked && (!localOnly || r.app.DCC != "" || r.app.PC) {
			out = append(out, r)
		}
	}
	return out
}

// canTick: every row has its box; it is off only when nothing can be done with it here (a private app
// that needs its ZIP, or a retired one).
func canTick(r *row) bool {
	return !r.app.Disabled && !(r.app.Paid && !updateAccess.valid() && r.app.Plugin != "") && !needsZip(r.app, r.inst != nil)
}

func canRollback(r *row) bool {
	if r == nil || r.inst == nil { return false }
	b := backupInfo(rootOf(r.app), r.app)
	return b != nil && b.From != r.inst.Version // a reinstall leaves nothing to go back to
}

// toolPC: where a script tool of a program works on this PC — the versions with the toolbar, which loads it.
func toolPC(host string) (string, uintptr) {
	name := toolHost(host)
	var on []string
	for _, t := range ui.targets[host] {
		if t.State == "installed" { on = append(on, t.Label) }
	}
	if host == "nuke" && len(on) > 0 && !nukeLoadsTools(ui.root) { return "update the Nuke toolbar", cWarn }
	if len(on) > 0 { return "✓  " + strings.Join(on, "  "), cOK }
	if len(ui.targets[host]) == 0 { return "not on this PC", cDim }
	return "needs the "+name+" toolbar", cWarn
}

func newer(r *row) bool {
	return !r.app.Disabled && r.remote != nil && r.inst != nil && isNewer(r.remote.Version, r.inst.Version)
}

func pluginKind(r *row) string {
	for _, a := range installedAddons(ui.root) {
		if strings.EqualFold("addon-"+a.Slug, r.app.Key) {
			return a.Kind
		}
	}
	return ""
}

func pcSummary(r *row) (string, uintptr) {
	if r.app.Plugin != "" {
		if r.found != nil && r.found.OnPC {
			return "✓  " + r.found.Version + "  · its own installer", cOK
		}
		if r.inst == nil && r.native && !r.nativeExternal && len(r.nativeActive) > 0 {
			return "still here: " + strings.Join(r.nativeActive, " "), cWarn // taken off the drive from another PC
		}
		if r.inst == nil {
			return "—", cDim
		}
		if r.native {
			if r.nativeExternal{return "installed by hand",cWarn}
			if len(r.nativeActive)>0{return "✓  "+strings.Join(r.nativeActive,"  "),cOK}
			if len(r.nativeYears)==0{return "no compatible Max",cDim}
			for _,year:=range r.nativeYears{if !hookSkipped(r.app.Key,year){return "choose Max versions",cWarn}}
			return "all versions unticked",cDim
		}
		return toolPC(r.app.Plugin)
	}
	if r.app.PC {
		if r.inst == nil {
			return "not installed", cDim
		}
		if fileInUse(filepath.Join(appDir(ui.appsRoot, r.app), r.app.Exe)) {
			return "✓  open now", cOK
		}
		return "✓  installed", cOK
	}
	if r.app.DCC == "" {
		return "used by every toolbar", cDim
	}
	all := ui.targets[r.app.DCC]
	if len(all) == 0 {
		return "not on this PC", cDim
	}
	var tl []Target
	for _, t := range all {
		if !hookSkipped(t.DCC, t.Label) {
			tl = append(tl, t)
		}
	}
	if len(tl) == 0 {
		return "every version unticked", cDim
	}
	var on []Target
	other := false
	for _, t := range tl {
		if t.State == "installed" {
			on = append(on, t)
		}
		if t.State == "other root" {
			other = true
		}
	}
	switch {
	case len(on) == len(tl):
		var labels []string
		for _, t := range tl {
			labels = append(labels, t.Label)
		}
		return "✓  " + strings.Join(labels, "  "), cOK
	case len(on) > 0:
		return fmt.Sprintf("partly · %d of %d", len(on), len(tl)), cWarn
	case other:
		return "points to another drive", cWarn
	}
	var v []string
	for _, t := range tl {
		v = append(v, t.Label)
	}
	return "found " + strings.Join(v, ", ") + " · not hooked", cDim
}

// latestLink: what a click on the LATEST column does, when its text asks for something.
func latestLink(r *row) (string, string) {
	if r.app.Disabled || !r.app.Paid || updateAccess.valid() { return "", "" }
	if r.inst == nil { return "zipof", "Pick "+r.app.Label+"'s ZIP" }
	return "accessof", "Import this studio's private update access file, to update "+r.app.Label+" from here"
}

func ghText(r *row) (string, uintptr) {
	if r.app.Disabled { return "Retired", cDim }
	if r.app.Paid {
		if needsZip(r.app, r.inst != nil) { return "Install from ZIP…", cAccent }
		if !updateAccess.valid() { return "Set update access…", cDim }
		if r.rerr != "" { return "can't check", cWarn }
	}
	switch {
	case r.rerr != "":
		return "can't reach", cErr
	case r.remote == nil:
		if ui.busy && !ui.checked {
			return "…", cDim
		}
		return "", cDim
	case r.inst == nil:
		return r.remote.Version + "  available", cFg
	case newer(r):
		return "↑ " + r.remote.Version, cNew
	}
	return "up to date", cOK
}

// ── GitHub ───────────────────────────────────────────────────────────────────

type ghResult struct {
	apps []App
	catalogErr bool
	remotes map[string]Remote
	errs    map[string]string
	self    *Remote
}

func checkGitHub() {
	previous := append([]App(nil), Apps...)
	background("Checking for updates…", func(progress progressFn) (any, error) {
		res := ghResult{remotes: map[string]Remote{}, errs: map[string]string{}}
		res.apps = previous
		if next, err := fetchCatalog(previous); err == nil { res.apps = next } else { res.catalogErr = true }
		var mu sync.Mutex
		var wg sync.WaitGroup
		for i := range res.apps {
			a := &res.apps[i]
			if a.Disabled || (a.Paid && !updateAccess.valid()) {
				continue // retired, or private without an access key
			}
			wg.Add(1)
			go func(a *App) {
				defer wg.Done()
				r, err := available(a)
				mu.Lock()
				if err != nil {
					res.errs[a.Key] = err.Error()
				} else {
					res.remotes[a.Key] = r
				}
				mu.Unlock()
			}(&res.apps[i])
		}
		wg.Wait()
		if s, err := checkSelf(); err == nil {
			res.self = s
		}
		return res, nil
	}, func(v any) {
		res := v.(ghResult)
		Apps = res.apps
		refreshLocal()
		ui.checked = true
		n := 0
		for _, r := range ui.rows {
			r.remote, r.rerr = nil, res.errs[r.app.Key]
			if x, ok := res.remotes[r.app.Key]; ok {
				x := x
				r.remote = &x
			}
			r.checked = newer(r)
			if r.checked {
				n++
			}
		}
		ui.self = res.self
		via := ""
		if lastVia == "curl" {
			via = "  ·  via curl.exe"
		}
		if res.catalogErr { via += "  ·  saved app list" }
		if rateLimitReset.After(time.Now()) {
			via = "  ·  GitHub's limit for this network until " + rateLimitReset.Format("15:04") + ": last known versions"
		}
		switch {
		case len(res.remotes) == 0 && rateLimitReset.After(time.Now()):
			setStatus("GitHub's limit for this network (60 checks an hour, shared by the studio) was reached — check again at "+
				rateLimitReset.Format("15:04")+", or use Install from ZIP…", cWarn)
		case len(res.remotes) == 0:
			setStatus("Can't reach GitHub from this PC — select an app and use Install from ZIP… with its release", cErr)
		case n > 0:
			setStatus(fmt.Sprintf("%d update%s available — ticked, click Update%s", n, plural(n), via), cNew)
		case len(res.errs) > 0:
			setStatus(fmt.Sprintf("Checked · %d app%s unreachable%s", len(res.errs), plural(len(res.errs)), via), cWarn)
		default:
			setStatus("Everything installed is up to date"+via, cOK)
		}
	})
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ── actions ──────────────────────────────────────────────────────────────────

func ensureRoot() bool {
	if isDir(ui.root) {
		return true
	}
	if !ask(ui.hwnd, "Studio drive", ui.root+" doesn't exist.\n\nCreate it?") {
		return false
	}
	if err := os.MkdirAll(ui.root, 0o755); err != nil {
		setStatus("Can't create "+ui.root+": "+errText(err), cErr)
		return false
	}
	return true
}

// withShared: a toolbar needs the shared library — added when it isn't on the drive or is old.
func withShared(list []*row) []*row {
	hasTB, hasShared := false, false
	for _, r := range list {
		if r.app.DCC != "" {
			hasTB = true
		}
		if r.app.Key == "shared" {
			hasShared = true
		}
	}
	if hasTB && !hasShared {
		for _, sh := range ui.rows {
			if sh.app.Key == "shared" && !sh.app.Disabled && sh.remote != nil && (sh.inst == nil || newer(sh)) {
				list = append([]*row{sh}, list...)
				break
			}
		}
	}
	return list
}

// install one app from GitHub where it lives (the drive, or this PC + its shortcut).
func installRemote(a *App, r Remote, drive, apps string, progress progressFn) (*Report, error) {
	root := rootFor(a, drive, apps)
	if a.PC {
		os.MkdirAll(root, 0o755)
	}
	rep, err := update(root, a, r, progress)
	if err == nil && a.PC {
		if serr := afterAppInstall(root, a); serr != nil {
			logLine(root, a.Key+" "+serr.Error())
		}
	}
	return rep, err
}

// ticked: the ticked rows the main button acts on, and what each one is.
func ticked() ([]*row, []jobKind) {
	rows := checkedRows(false)
	all := make([]jobKind, len(rows))
	for i, r := range rows {
		all[i] = jobOf(r.app, r.inst, r.remote)
	}
	var list []*row
	var kinds []jobKind
	for _, i := range pickJobs(all) {
		list, kinds = append(list, rows[i]), append(kinds, all[i])
	}
	return list, kinds
}

func updateDrive() {
	list, kinds := ticked()
	_, doing := jobLabel(kinds)
	updateRows(list, doing)
}

// updateSelected: Install / Update in the details — only that one, ticked or not.
func updateSelected() {
	if r := current(); !ui.busy && r != nil && canGet(r) {
		_, doing := jobLabel([]jobKind{jobOf(r.app, r.inst, r.remote)})
		updateRows([]*row{r}, doing)
	}
}

// canGet: there is something to download for it (not installed yet, or a newer version).
func canGet(r *row) bool {
	k := jobOf(r.app, r.inst, r.remote)
	return k == jobInstall || k == jobUpdate
}

// getButton: Install 1.2.0 / Update to 1.2.0 of an app's details.
func getButton(r *row) (string, string) {
	where := "the studio drive"
	if r.app.PC {
		where = "this PC"
	}
	if r.inst == nil {
		return "Install " + r.remote.Version, "Downloads " + r.app.Label + " " + r.remote.Version + " to " + where
	}
	return "Update to " + r.remote.Version, "Updates " + r.app.Label + " on " + where + " from " + r.inst.Version + " to " + r.remote.Version
}

func updateRows(list []*row, doing string) {
	list = withShared(list)
	if len(list) == 0 {
		return
	}
	for _, r := range list {
		if !r.app.PC && !ensureRoot() {
			return
		}
	}
	drive, apps := ui.root, ui.appsRoot
	type job struct {
		a *App
		r Remote
	}
	var jobs []job
	for _, r := range list {
		jobs = append(jobs, job{r.app, *r.remote})
	}
	background(doing, func(progress progressFn) (any, error) {
		var out []updRes
		for _, j := range jobs {
			rep, err := installRemote(j.a, j.r, drive, apps, progress)
			out = append(out, updRes{j.a, rep, err})
		}
		return out, nil
	}, updateDone)
}

func updateDone(v any) {
	res := v.([]updRes)
	refreshLocal()
	var bad []string
	kept, drive := 0, false
	for _, x := range res {
		if x.err != nil {
			bad = append(bad, x.app.Label+": "+x.err.Error())
			continue
		}
		kept += len(x.rep.Kept)
		drive = drive || !x.app.PC
		for _, r := range ui.rows {
			if r.app == x.app {
				r.checked = false
			}
		}
	}
	// the toolbars just put on the drive: hook them here too where their program has no hook yet
	var hook []*App
	for _, x := range res {
		if x.err == nil && x.app.DCC != "" && needsHook(x.app.DCC) {
			hook = append(hook, x.app)
		}
	}
	msg := doneText(res)
	moved := 0
	for _, x := range res {
		if x.err == nil && x.rep != nil {
			moved += len(x.rep.Moved)
		}
	}
	if moved > 0 {
		msg += fmt.Sprintf("  ·  %d of your scripts moved from max\\tools to scripts\\", moved)
	}
	switch {
	case len(bad) > 0 && msg == "":
		setStatus(strings.Join(bad, "  ·  "), cErr)
	case len(bad) > 0:
		setStatus(msg+"  ·  "+strings.Join(bad, "  ·  "), cWarn)
	case kept > 0:
		setStatus(fmt.Sprintf("%s  ·  %d edited file%s kept as you left them", msg, kept, plural(kept)), cWarn)
	case drive && nativeOnly(res):
		setStatus(msg+"  ·  restart 3ds Max to load it", cOK)
	case drive:
		setStatus(msg+"  ·  every PC gets it the next time the program starts", cOK)
	default:
		setStatus(msg, cOK)
	}
	if len(hook) > 0 {
		autoHook(hook, msg)
	}
}

// nativeOnly: everything just installed is a native 3ds Max plugin (copied to this PC, not read from the drive).
func nativeOnly(res []updRes) bool {
	for _, x := range res {
		if x.err == nil && pluginKind(&row{app: x.app}) != maxPackageKind {
			return false
		}
	}
	return true
}

// needsHook: the program is on this PC and some version of it has no hook yet.
func needsHook(dcc string) bool {
	for _, t := range ui.targets[dcc] {
		if t.State == "missing" && !hookSkipped(t.DCC, t.Label) {
			return true
		}
	}
	return false
}

// autoHook: hooks toolbars into this PC's programs without asking (the installer's own files only).
func autoHook(apps []*App, before string) {
	drive, env := ui.root, ui.env
	type hres struct {
		a    *App
		done []Done
		err  error
	}
	background("Hooking into the programs on this PC…", func(progress progressFn) (any, error) {
		var out []hres
		for i, a := range apps {
			progress(i, len(apps), "Hooking "+a.Label+" into this PC…")
			d, err := localInstall(drive, a.DCC, env)
			out = append(out, hres{a, d, err})
		}
		setRootEnv(drive)
		return out, nil
	}, func(v any) {
		refreshLocal()
		var ok, bad []string
		for _, x := range v.([]hres) {
			if x.err != nil {
				bad = append(bad, x.a.Label+": "+x.err.Error())
				continue
			}
			var l []string
			for _, d := range x.done {
				l = append(l, d.Label)
			}
			ok = append(ok, labelOfDCC(x.a.DCC)+" "+strings.Join(l, ", "))
		}
		msg := before
		if len(ok) > 0 {
			msg += "  ·  hooked into " + strings.Join(ok, "  ·  ") + " — restart the program to load it"
		}
		if len(bad) > 0 {
			setStatus(msg+"  ·  "+strings.Join(bad, "  ·  "), cWarn)
		} else {
			setStatus(msg, cOK)
		}
	})
}

func containsNativeYear(list []string,year string)bool{
	for _,y:=range list{if y==year{return true}}
	return false
}

// The same per-version checkbox behaviour as a toolbar, but scoped to a
// single plugin and this Windows user. It never removes the shared package.
func applyNativeSelection(){
	r:=current()
	if ui.busy || r==nil || !r.native || r.nativeInfo==nil || r.nativeExternal{return}
	a,env:=*r.nativeInfo,ui.env
	background("Applying "+a.Name+" to selected Max versions…",func(progress progressFn)(any,error){
		return syncOneNativePackage(env,a)
	},func(v any){
		refreshLocal()
		setStatus(a.Name+" · "+v.(Done).Msg,cOK)
	})
}
func toggleNativeVersion(year string){
	r:=current()
	if ui.busy || r==nil || !r.native || r.nativeExternal || !containsNativeYear(r.nativeYears,year){return}
	skip:=!hookSkipped(r.app.Key,year)
	setHookSkipped(r.app.Key,year,skip)
	if r.nativeInfo!=nil{applyNativeSelection()}else{
		refreshLocal()
		setStatus(r.app.Label+" · Max "+year+" selection saved for first installation",cOK)
	}
}

// toggleHook: tick / untick one version of the selected toolbar's program — hooks it or takes the hook
// out right away (when the toolbar is on the drive), and remembers it for Hook on this PC.
func toggleHook(i int) {
	r := current()
	if r == nil || r.app.DCC == "" || i < 0 || i >= len(ui.targets[r.app.DCC]) {
		return
	}
	t := ui.targets[r.app.DCC][i]
	skip := !hookSkipped(t.DCC, t.Label)
	name := labelOfDCC(t.DCC) + " " + t.Label
	if skip && strings.HasPrefix(t.Note, "added by hand") {
		msg := "The toolbar is loaded in " + name + " by a hook added by hand:\n" + t.Path + "\n\n"
		switch t.DCC {
		case "max":
			msg += "Turn it off? The file is renamed to .disabled (nothing is deleted)."
		case "nuke":
			msg += "That line loads it in every Nuke version. Comment it out so Studio Installer chooses the versions?"
		default:
			msg += "Studio Installer won't change it."
		}
		if !ask(ui.hwnd, "Studio Installer", msg) {
			return
		}
	}
	setHookSkipped(t.DCC, t.Label, skip)
	if r.inst == nil { // not on the drive yet: just remembered
		refreshLocal()
		setStatus(name+" "+map[bool]string{true: "unticked", false: "ticked"}[skip]+" — used when the toolbar is installed", cOK)
		return
	}
	drive, env, dcc := ui.root, ui.env, t.DCC
	background(map[bool]string{true: "Taking the toolbar out of ", false: "Hooking the toolbar into "}[skip]+name+"…", func(progress progressFn) (any, error) {
		return localInstall(drive, dcc, env)
	}, func(v any) {
		refreshLocal()
		for _, d := range v.([]Done) {
			if d.Label == t.Label {
				setStatus(name+"  ·  "+d.Msg, cOK)
				return
			}
		}
		setStatus(name+"  ·  "+map[bool]string{true: "unticked", false: "hooked"}[skip], cOK)
	})
}

// hookRows: the ticked toolbars whose program is on this PC.
func hookRows() []*row {
	var out []*row
	for _, r := range checkedRows(true) {
		if r.app.DCC != "" && len(ui.targets[r.app.DCC]) > 0 {
			out = append(out, r)
		}
	}
	return out
}

// onThisPC: Uninstall from this PC has something to take out.
func onThisPC(r *row) bool {
	if r.app.PC {
		return r.inst != nil
	}
	for _, t := range ui.targets[r.app.DCC] {
		if t.State == "installed" || t.State == "other root" {
			return true
		}
	}
	return false
}

func installLocal() {
	var missing []*row
	var hooks []*App
	for _, r := range hookRows() {
		hooks = append(hooks, r.app)
		if r.inst == nil {
			missing = append(missing, r)
		}
	}
	if len(hooks) == 0 {
		return
	}
	if len(missing) > 0 {
		var names []string
		for _, r := range missing {
			names = append(names, r.app.Label)
			if r.remote == nil {
				setStatus(r.app.Label+" isn't on the drive yet — Check GitHub, or use Install from ZIP… first", cWarn)
				return
			}
		}
		if !ask(ui.hwnd, "Hook on this PC", strings.Join(names, ", ")+" isn't on the studio drive yet.\n\nInstall it there first?") || !ensureRoot() {
			return
		}
	}
	drive, appsRoot, env := ui.root, ui.appsRoot, ui.env
	type job struct {
		a *App
		r Remote
	}
	var first []job
	for _, r := range withShared(missing) {
		first = append(first, job{r.app, *r.remote})
	}
	type lres struct {
		a    *App
		done []Done
		err  error
	}
	background("Hooking into the programs on this PC…", func(progress progressFn) (any, error) {
		var out []lres
		for _, j := range first {
			if _, err := installRemote(j.a, j.r, drive, appsRoot, progress); err != nil {
				return nil, fmt.Errorf("%s: %v", j.a.Label, err)
			}
		}
		for i, a := range hooks {
			progress(i, len(hooks), "Hooking "+a.Label+" on this PC…")
			d, err := localInstall(drive, a.DCC, env)
			out = append(out, lres{a, d, err})
		}
		setRootEnv(drive)
		return out, nil
	}, func(v any) {
		refreshLocal()
		var ok, bad []string
		for _, x := range v.([]lres) {
			if x.err != nil {
				bad = append(bad, x.a.Label+": "+x.err.Error())
				continue
			}
			var l []string
			for _, d := range x.done {
				l = append(l, d.Label)
			}
			ok = append(ok, x.a.Label+" ("+strings.Join(l, ", ")+")")
			for _, r := range ui.rows {
				if r.app == x.a {
					r.checked = false
				}
			}
		}
		switch {
		case len(bad) > 0 && len(ok) > 0:
			setStatus("Hooked on this PC  ·  "+strings.Join(ok, "  ·  ")+"  ·  "+strings.Join(bad, "  ·  "), cWarn)
		case len(bad) > 0:
			setStatus(strings.Join(bad, "  ·  "), cErr)
		default:
			setStatus("Hooked on this PC  ·  "+strings.Join(ok, "  ·  ")+"  ·  restart the programs to load the toolbars", cOK)
		}
	})
}

func uninstallLocal() {
	var list []*row
	for _, r := range checkedRows(true) {
		if onThisPC(r) {
			list = append(list, r)
		}
	}
	if len(list) == 0 {
		return
	}
	var names []string
	var targets []*App
	data := false
	for _, r := range list {
		names = append(names, r.app.Label)
		targets = append(targets, r.app)
		data = data || r.app.PC
	}
	msg := "Take " + strings.Join(names, ", ") + " out of this PC?\n\nOnly what Studio Installer added is removed; the studio drive is not touched."
	if data {
		msg += "\nThe apps' own data (settings, workspaces, caches) stays in their folder."
	}
	if !ask(ui.hwnd, "Uninstall from this PC", msg) {
		return
	}
	drive, appsRoot, env := ui.root, ui.appsRoot, ui.env
	background("Uninstalling…", func(progress progressFn) (any, error) {
		var errs []string
		for _, a := range targets {
			var err error
			if a.PC {
				_, err = uninstallApp(appsRoot, a)
			} else {
				_, err = localUninstall(drive, a.DCC, env)
			}
			if err != nil {
				errs = append(errs, err.Error())
			}
		}
		if len(errs) > 0 {
			return nil, errors.New(strings.Join(errs, "  ·  "))
		}
		return nil, nil
	}, func(any) {
		refreshLocal()
		setStatus("Removed from this PC  ·  "+strings.Join(names, ", "), cOK)
	})
}

func doRollback() {
	r := current()
	if r == nil {
		return
	}
	root := rootOf(r.app)
	b := backupInfo(root, r.app)
	if b == nil {
		return
	}
	where := "on the drive"
	after := "Every PC gets the previous version the next time it starts the toolbar."
	if r.app.PC {
		where, after = "on this PC", "Close it first if it is open."
	}
	if !ask(ui.hwnd, "Rollback", fmt.Sprintf("%s %s: back from %s to %s?\n\n%s", r.app.Label, where, b.To, orDash(b.From), after)) {
		return
	}
	a := r.app
	nativePackage := pluginKind(r) == maxPackageKind
	background("Rolling back…", func(progress progressFn) (any, error) {
		if a.PC && fileInUse(filepath.Join(appDir(root, a), a.Exe)) {
			return nil, &appOpenError{a.Label}
		}
		v, err := rollback(root, a)
		if err == nil && nativePackage && len(maxTargets(defaultEnv(), root)) > 0 {
			_, err = syncMaxPackages(root, defaultEnv())
		}
		return v, err
	}, func(v any) {
		refreshLocal()
		setStatus(fmt.Sprintf("%s rolled back to %s", a.Label, orDash(v.(string))), cOK)
	})
}

// installFromFile: the selected app from a release ZIP downloaded by hand (no internet here).
func installFromFile() {
	r := current()
	if r == nil {
		return
	}
	a := r.app
	home, _ := os.UserHomeDir()
	pattern := "StudioToolbar-" + a.Key + "-*.zip"
	if a.Asset != "" {
		pattern = strings.ReplaceAll(a.Asset, "{v}", "*")
	}
	paths := pickZips(ui.hwnd, filepath.Join(home, "Downloads"), a.Label+" release ("+pattern+")", pattern)
	if len(paths) == 0 {
		return
	}
	p := paths[0]
	k, v, ok := identifyZip(p)
	if !ok || k != a.Key {
		other := "not a release ZIP of these apps"
		if ok && findApp(k) != nil {
			other = "the " + findApp(k).Label + " one"
		}
		setStatus(filepath.Base(p)+" is "+other+" — pick a "+pattern, cWarn)
		return
	}
	if !a.PC && !ensureRoot() {
		return
	}
	drive, apps := ui.root, ui.appsRoot
	background("Installing "+a.Label+" "+v+" from the file…", func(progress progressFn) (any, error) {
		root := rootFor(a, drive, apps)
		if a.PC {
			os.MkdirAll(root, 0o755)
		}
		rep, err := installZip(root, a, p, v, progress)
		if err == nil && a.PC {
			afterAppInstall(root, a)
		}
		return []updRes{{a, rep, err}}, nil
	}, updateDone)
}

func pickRoot() {
	d := pickFolder(ui.hwnd, "Studio drive: the folder of the toolbars (every PC reads them from here)", ui.root)
	if d == "" {
		return
	}
	ui.root = d
	st := loadSettings()
	st.Root = d
	saveSettings(st)
	settleMaxPlugins(d)
	refreshLocal()
	setStatus("Studio drive: "+d, cOK)
}

// locateApp: an app already somewhere on this PC — pick its exe; from then on it is updated there.
func locateApp() {
	r := current()
	if r == nil || !r.app.PC {
		return
	}
	start := appDir(ui.appsRoot, r.app)
	if r.inst != nil {
		start = appDir(rootOf(r.app), r.app)
	}
	p := pickExe(ui.hwnd, "Where is "+r.app.Label+"? Pick its "+r.app.Exe, r.app.Exe, start)
	if p == "" {
		return
	}
	if !strings.EqualFold(filepath.Base(p), r.app.Exe) {
		setStatus("That isn't "+r.app.Exe+" — pick the "+r.app.Label+" exe", cWarn)
		return
	}
	dir := filepath.Dir(p)
	if strings.EqualFold(filepath.Clean(dir), filepath.Clean(filepath.Join(ui.appsRoot, r.app.Folder))) {
		setAppPath(r.app.Key, "")
	} else {
		setAppPath(r.app.Key, dir)
	}
	// the other apps next to it, found right away
	sib := siblingsOf(r.app, dir, func(b *App) bool { return installedOn(rootOf(b), b) != nil })
	var also []string
	for i := range Apps {
		b := &Apps[i]
		d, ok := sib[b.Key]
		if !ok {
			continue
		}
		if strings.EqualFold(filepath.Clean(d), filepath.Clean(filepath.Join(ui.appsRoot, b.Folder))) {
			setAppPath(b.Key, "")
		} else {
			setAppPath(b.Key, d)
		}
		also = append(also, b.Label)
	}
	refreshLocal()
	v := "?"
	if r.inst != nil {
		v = r.inst.Version
	}
	msg := fmt.Sprintf("%s %s found in %s — updates go there from now on", r.app.Label, v, dir)
	if len(also) > 0 {
		msg = fmt.Sprintf("%s %s found in %s, and next to it %s — they're updated there from now on",
			r.app.Label, v, dir, strings.Join(also, " and "))
	}
	setStatus(msg, cOK)
}

func pickAppsRoot() {
	d := pickFolder(ui.hwnd, "Apps folder on this PC (each app in its own subfolder)", ui.appsRoot)
	if d == "" {
		return
	}
	ui.appsRoot = d
	st := loadSettings()
	st.AppsRoot = d
	saveSettings(st)
	refreshLocal()
	setStatus("Apps folder on this PC: "+d, cOK)
}

func gearMenu() {
	var r rect
	call(user, "GetClientRect", ui.hwnd, ptr(&r))
	p := point{int32(r.R) - int32(S(16)), int32(S(44))}
	call(user, "ClientToScreen", ui.hwnd, ptr(&p))
	st := loadSettings()
	auto := "*Check for updates when it opens"
	if st.NoAutoCheck {
		auto = "Check for updates when it opens"
	}
	upd := "Check for updates of Studio Installer"
	if ui.self != nil {
		upd = "Update Studio Installer to " + ui.self.Version
	}
	if ui.busy {
		upd = "-" + upd
	}
	addons := "Plugins on the drive: none yet"
	if list := installedAddons(ui.root); len(list) > 0 {
		var names []string
		for _, a := range list {
			names = append(names, strings.TrimSpace(a.Name+" "+a.Version))
		}
		addons = "Plugins on the drive: " + strings.Join(names, ", ")
	}
	importAccess, forgetAccess := "Import private update access…", "Forget private update access"
	if ui.busy { importAccess, forgetAccess = "-"+importAccess, "-"+forgetAccess }
	choice := popupMenu(ui.hwnd, int(p.X), int(p.Y), []string{upd, auto, "", "Install log (drive)", "Install log (this PC's apps)",
		"", "Studio Installer on GitHub", "-Studio Installer " + Version,
		"", "Install a plugin from a ZIP…", "Open the 3ds Max tools folder", "Open the 3ds Max scripts folder", "-", "-" + addons, "", importAccess, forgetAccess})
	switch choice {
	case 1:
		if ui.self != nil {
			selfUpdate()
		} else {
			checkSelfOnly()
		}
	case 2:
		st.NoAutoCheck = !st.NoAutoCheck
		saveSettings(st)
		if st.NoAutoCheck {
			setStatus("Won't look at GitHub when it opens — use Check GitHub", cMuted)
		} else {
			setStatus("Looks at GitHub every time it opens", cMuted)
		}
	case 4:
		openLog(ui.root)
	case 5:
		openLog(ui.appsRoot)
	case 7:
		openURL("https://github.com/" + Repo)
	case 10:
		installAddonFromFile()
	case 16:
		importUpdateAccess()
	case 17:
		if !ui.busy && ask(ui.hwnd, "Private updates", "Forget this PC's access key? Existing tools will keep working.") {
			if err := os.Remove(accessPath()); err != nil && !os.IsNotExist(err) {
				setStatus("Could not remove private update access", cErr)
				break
			}
			loadPrivateAccess()
			checkGitHub()
		}
	case 11, 12:
		dir := filepath.Join(ui.root, scriptsFolder, "max")
		if choice == 11 {
			dir = filepath.Join(ui.root, filepath.FromSlash(maxTools))
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			setStatus("Can't create "+dir+": "+errText(err), cErr)
			break
		}
		openURL(dir)
	}
	redraw()
}

// Import once from a small JSON access file supplied by the studio. Windows DPAPI
// stores the key under this Windows user, outside the shared drive.
func importUpdateAccess() {
	if ui.busy { return }
	home, _ := os.UserHomeDir()
	paths := openFile(ui.hwnd, "Import private update access", "Access JSON (*.json)\x00*.json\x00", filepath.Join(home, "Downloads"), false)
	if len(paths) == 0 { return }
	b, err := os.ReadFile(paths[0])
	var c privateAccess
	if err != nil || len(b) > 16384 || json.Unmarshal(b, &c) != nil || !c.valid() {
		setStatus("Invalid private update access file", cWarn)
		return
	}
	background("Validating private update access…", func(_ progressFn) (any, error) {
		return c, checkPrivateAccess(c)
	}, func(v any) {
		if err := savePrivateAccess(v.(privateAccess)); err != nil {
			setStatus(err.Error(), cErr)
			return
		}
		checkGitHub()
	})
}

// installAddonFromFile: an add-on from the ZIP its seller / the studio gave (addon.json inside).
func installAddonFromFile() {
	if !ensureRoot() {
		return
	}
	home, _ := os.UserHomeDir()
	paths := pickZips(ui.hwnd, filepath.Join(home, "Downloads"), "Add-on ZIP (*.zip)", "*.zip")
	if len(paths) == 0 {
		return
	}
	p := paths[0]
	info, err := identifyAddonZip(p)
	if err != nil {
		setStatus(filepath.Base(p)+": "+err.Error(), cWarn)
		return
	}
	drive := ui.root
	background("Installing "+info.Name+" "+info.Version+"…", func(progress progressFn) (any, error) {
		_, rep, err := installAddonZip(drive, p, progress)
		if err == nil && info.Kind == maxPackageKind {
			// a plugin: on this PC right away when 3ds Max is hooked here; other PCs get it with Hook on this PC
			if len(maxTargets(defaultEnv(), drive)) > 0 {
				if _, perr := syncMaxPackages(drive, defaultEnv()); perr != nil {
					err = perr
				}
			}
		}
		return []updRes{{addonApp(info), rep, err}}, nil
	}, func(v any) {
		updateDone(v)
		if updateAccess.valid() && !ui.busy { checkGitHub() }
	})
}

// removePlugin: a plugin off the drive (and, for a 3ds Max plugin package, off this PC's ApplicationPlugins).
func removePlugin() {
	r := current()
	if r == nil || r.app.Plugin == "" || r.inst == nil {
		return
	}
	dir := appDir(ui.root, r.app)
	back := "Its ZIP brings it back."
	if r.remote != nil { back = "Install brings it back." }
	if !ask(ui.hwnd, "Remove "+r.app.Label, "Take "+r.app.Label+" off the drive?\n\n"+dir+"\n\nEvery PC loses it from "+toolHost(r.app.Plugin)+". "+
		back) {
		return
	}
	if err := os.RemoveAll(dir); err != nil {
		setStatus(r.app.Label+": "+errText(err)+" — close "+toolHost(r.app.Plugin)+" and try again", cErr)
		return
	}
	if r.app.Plugin == "max" && len(maxTargets(ui.env, ui.root)) > 0 {
		syncMaxPackages(ui.root, ui.env)
	}
	os.RemoveAll(meta(ui.root, "previous", r.app.Key)) // nothing left to roll back
	logLine(ui.root, "plugin removed: "+r.app.Label)
	refreshLocal()
	setStatus(r.app.Label+" removed from the drive", cOK)
}

func openLog(root string) {
	p := filepath.Join(root, metaDir, "install.log")
	if !isFile(p) {
		setStatus("No install log yet in "+root, cMuted)
		return
	}
	openURL(p)
}

func checkSelfOnly() {
	background("Checking for a new Studio Installer…", func(progress progressFn) (any, error) {
		return checkSelf()
	}, func(v any) {
		ui.self = v.(*Remote)
		if ui.self == nil {
			if rateLimitReset.After(time.Now()) {
				setStatus("Studio Installer "+Version+" is the latest the release page shows (GitHub's limit for this network until "+
					rateLimitReset.Format("15:04")+")", cOK)
				return
			}
			setStatus("Studio Installer "+Version+" is the latest", cOK)
			return
		}
		if ask(ui.hwnd, "Studio Installer", "Studio Installer "+ui.self.Version+" is out (you have "+Version+").\n\nUpdate now? It restarts by itself.") {
			selfUpdate()
		}
	})
}

func selfUpdate() {
	if ui.self == nil {
		return
	}
	r := *ui.self
	saveWindow(ui.hwnd) // the new one opens before this one closes
	background("Updating the installer…", func(progress progressFn) (any, error) {
		return nil, applySelf(r, func(d, t int64) { progress(int(d>>10), int(t>>10), "Downloading the installer…") })
	}, func(any) { call(user, "DestroyWindow", ui.hwnd) })
}

func actTest(a string) {
	if a == "repaint-during-folder" {
		go func() {
			for i := 0; i < 200; i++ {
				time.Sleep(20 * time.Millisecond)
				post(redraw)
			}
		}()
		a = "approot"
	}
	if a == "repaint-during-dialog" {
		go func() {
			for i := 0; i < 200; i++ {
				time.Sleep(20 * time.Millisecond)
				post(redraw)
			}
		}()
		a = "locate"
	}
	act(a)
}

func act(a string) {
	switch {
	case a == "root":
		pickRoot()
	case a == "approot":
		pickAppsRoot()
	case a == "locate":
		locateApp()
	case a == "unlocate":
		if r := current(); r != nil {
			setAppPath(r.app.Key, "")
			refreshLocal()
			setStatus(r.app.Label+" back to the apps folder: "+appDir(ui.appsRoot, r.app), cOK)
		}
	case a == "open":
		if r := current(); r != nil && r.app.PC && r.inst != nil {
			openURL(filepath.Join(appDir(ui.appsRoot, r.app), r.app.Exe))
		}
	case a == "check":
		checkGitHub()
	case a == "listup":
		ui.listScroll = imax(0,ui.listScroll-ui.listRect.h())
	case a == "listdown":
		ui.listScroll = imin(ui.listMax,ui.listScroll+ui.listRect.h())
	case a == "update":
		updateDrive()
	case a == "getone":
		updateSelected()
	case a == "local":
		installLocal()
	case a == "unlocal":
		uninstallLocal()
	case a == "rollback":
		doRollback()
	case a == "zip":
		installFromFile()
	case a == "pluginzip":
		installAddonFromFile()
	case a == "plugdir", a == "nukedir", a == "plugfolder":
		dir := filepath.Join(ui.root, filepath.FromSlash(maxTools))
		if a == "nukedir" { dir = filepath.Join(ui.root, filepath.FromSlash(nukeTools)) }
		if r := current(); a == "plugfolder" && r != nil && r.app.Plugin != "" {
			dir = appDir(ui.root, r.app)
		}
		os.MkdirAll(dir, 0o755)
		openURL(dir)
	case a == "pluginrm":
		removePlugin()
	case a == "adopt":
		if r := current(); r != nil && r.found != nil {
			if err := adoptPlugin(ui.root, r.app, r.found); err != nil {
				setStatus(r.app.Label+": "+errText(err), cErr)
			} else {
				logLine(ui.root, "recognized as a plugin: "+r.app.Label+" "+r.found.Version)
				setStatus(r.app.Label+" "+r.found.Version+" is a plugin now — the toolbar's TOOLS ▾", cOK)
			}
			refreshLocal()
		}
	case a == "self":
		selfUpdate()
	case a == "gear":
		gearMenu()
	case a == "repo":
		if r := current(); r != nil && r.app.Repo != "" {
			openURL("https://github.com/" + r.app.Repo)
		}
	case a == "log":
		openURL(filepath.Join(ui.root, metaDir, "install.log"))
	case a=="pluginapply":
		applyNativeSelection()
	case strings.HasPrefix(a,"pluginyear:"):
		toggleNativeVersion(strings.TrimPrefix(a,"pluginyear:"))
	case strings.HasPrefix(a, "hook:"):
		var i int
		fmt.Sscanf(a, "hook:%d", &i)
		toggleHook(i)
	case strings.HasPrefix(a, "chk:"):
		var i int
		fmt.Sscanf(a, "chk:%d", &i)
		if i < 0 || i >= len(ui.rows) || !canTick(ui.rows[i]) || ui.busy { return }
		ui.rows[i].checked = !ui.rows[i].checked
		ui.sel = i
		ui.notesScroll = 0
	case strings.HasPrefix(a, "zipof:"), strings.HasPrefix(a, "accessof:"):
		var i int
		fmt.Sscanf(a[strings.Index(a, ":"):], ":%d", &i)
		if ui.busy || i < 0 || i >= len(ui.rows) { return }
		ui.sel, ui.notesScroll = i, 0
		switch {
		case strings.HasPrefix(a, "accessof:"):
			importUpdateAccess()
		case ui.rows[i].app.Plugin != "":
			installAddonFromFile()
		default:
			installFromFile()
		}
	case strings.HasPrefix(a, "row:"):
		var i int
		fmt.Sscanf(a, "row:%d", &i)
		if i >= 0 && i < len(ui.rows) && ui.sel != i {
			ui.sel, ui.notesScroll = i, 0
		}
	}
	redraw()
}

// ── paint ────────────────────────────────────────────────────────────────────

func addHit(r rect, a, tip string, en bool) { ui.hits = append(ui.hits, hit{r, a, tip, en}) }

func button(dc uintptr, r rect, a, label, tip string, en, primary bool) {
	addHit(r, a, tip, en)
	c := cFg
	switch {
	case !en:
		roundBox(dc, r, int64(rgb(30, 30, 30)), int64(cLine2), 6)
		c = cOff
	case primary:
		roundBox(dc, r, int64(cActive), int64(cAccent), 6)
		c = cAccent
		if ui.hover == a {
			roundBox(dc, r, int64(rgb(37, 70, 80)), int64(cAccent), 6)
		}
	case ui.hover == a:
		roundBox(dc, r, int64(cHover), int64(rgb(80, 80, 84)), 6)
	default:
		roundBox(dc, r, int64(rgb(36, 36, 38)), int64(cLine), 6)
	}
	text(dc, r, label, c, fontUI, dtCenter)
}

func checkbox(dc uintptr, r rect, on bool) {
	if on {
		roundBox(dc, r, int64(cAccent), int64(cAccent), 3)
		checkMark(dc, r, rgb(16, 16, 16))
	} else {
		roundBox(dc, r, int64(cBg), int64(rgb(96, 96, 96)), 3)
	}
}

func paint(dc uintptr, w, h int) {
	ui.hits = ui.hits[:0]
	fill(dc, R(0, 0, w, h), cBg)

	// top bar
	top := S(52)
	fill(dc, R(0, 0, w, top), cBar)
	fill(dc, R(0, top-1, w, 1), cLine)
	logo(dc, S(16), (top-S(26))/2, S(26))
	tw := textWidth(dc, "Studio Installer", fontTitle)
	text(dc, R(S(52), 0, tw+S(4), top), "Studio Installer", cFg, fontTitle, dtLeft)
	text(dc, R(S(58)+tw, S(2), S(60), top), "v"+Version, cDim, fontSmall, dtLeft)
	gx := w - S(16) - S(32)
	gr := R(gx, S(10), S(32), S(32))
	iconButton(dc, gr, "gear", "gear", "Settings and updates", true)
	if ui.self != nil {
		roundBox(dc, R(int(gr.R)-S(10), int(gr.T)+S(4), S(7), S(7)), int64(cNew), int64(cNew), 8)
	}
	bx := gx - S(8) - S(118)
	button(dc, R(bx, S(10), S(118), S(32)), "check", "Check GitHub", "Looks for new versions of everything (also done when the window opens)", !ui.busy, false)

	y := top
	if ui.self != nil {
		bh := S(38)
		fill(dc, R(0, y, w, bh), rgb(43, 40, 24))
		fill(dc, R(0, y+bh-1, w, 1), rgb(74, 69, 40))
		text(dc, R(S(18), y, w-S(200), bh), fmt.Sprintf("Installer %s is out — you have %s", ui.self.Version, Version), cNew, fontBold, dtLeft)
		button(dc, R(w-S(16)-S(150), y+S(5), S(150), S(28)), "self", "Update installer", "Downloads the new installer and restarts it", !ui.busy, true)
		y += bh
	}

	statusH, actH := S(30), S(60)
	bottom := h - statusH - actH
	leftW := imax(S(560), w*64/100)
	if w-leftW < S(300) {
		leftW = w - S(300)
	}

	// list: the studio toolbars (on the drive), then the apps (on this PC)
	rowH := S(40)
	cols := []int{S(18), S(48), leftW * 36 / 100, leftW * 53 / 100, leftW * 72 / 100}
	ui.listRect = R(0,y,leftW,imax(0,bottom-y))
	ui.rowTop = make([]int,len(ui.rows))
	contentH := 0
	for i,r := range ui.rows {
		if i == 0 || appGroup(r.app) != appGroup(ui.rows[i-1].app) {
			if i > 0 { contentH += S(10) }
			contentH += S(52)
		}
		ui.rowTop[i] = contentH
		contentH += rowH
	}
	ui.listMax = imax(0,contentH-ui.listRect.h())
	if ui.revealSelection && ui.sel >= 0 && ui.sel < len(ui.rowTop) {
		at := ui.rowTop[ui.sel]
		if at < ui.listScroll { ui.listScroll=at }
		if at+rowH > ui.listScroll+ui.listRect.h() { ui.listScroll=at+rowH-ui.listRect.h() }
		ui.revealSelection=false
	}
	ui.listScroll=imax(0,imin(ui.listScroll,ui.listMax))
	ry := y-ui.listScroll
	clip := call(gdi,"SaveDC",dc)
	call(gdi,"IntersectClipRect",dc,0,n(y),n(leftW),n(bottom))
	listHitStart := len(ui.hits)
	// group header: the group's name and where it lives (click to change), then the column labels
	group := func(title, path, pathAct, pathTip string, pathCol uintptr, labels []string) {
		th, lh := S(30), S(22)
		fill(dc, R(0, ry, leftW, th+lh), cBg)
		tw := textWidth(dc, title, fontBold)
		text(dc, R(cols[1], ry+S(4), tw+S(4), th), title, cFg, fontBold, dtLeft)
		px := cols[1] + tw + S(14)
		pw := imin(textWidth(dc, path, fontSmall)+S(6), leftW-px-S(14))
		pr := R(px, ry+S(4), pw, th)
		addHit(pr, pathAct, pathTip, !ui.busy)
		c := pathCol
		if ui.hover == pathAct {
			c = cAccent
		}
		text(dc, pr, path, c, fontSmall, dtLeft|dtPathEll)
		if ui.hover == pathAct {
			fill(dc, R(px, ry+th-S(5), pw-S(6), 1), cAccent)
		}
		for i, t := range labels {
			if t != "" {
				text(dc, R(cols[i+2], ry+th, cols[imin(i+3, 4)]-cols[i+2]+S(60), lh), t, cDim, fontHead, dtLeft)
			}
		}
		fill(dc, R(0, ry+th+lh-1, leftW, 1), cLine2)
		ry += th + lh
	}
	for i, r := range ui.rows {
		groupStart := i == 0 || appGroup(r.app) != appGroup(ui.rows[i-1].app)
		if groupStart && i > 0 { ry += S(10) }
		if groupStart && appGroup(r.app) == 0 {
			dc2 := cMuted
			if !isDir(ui.root) {
				dc2 = cErr
			}
			group("Studio Toolbars", "Studio drive  "+ui.root, "root",
				"The studio drive: the toolbars live here for everyone (every PC reads them from here) — click to pick another folder",
				dc2, []string{"ON THE DRIVE", "LATEST", "THIS PC"})
		} else if groupStart && appGroup(r.app) == 1 {
			group("Tools for 3ds Max", "no folder to choose — 3ds Max finds them by itself", "plugdir",
				"Kept in the studio drive, max\\tools — click to open it. Your own scripts go in scripts\\max (SCRIPTS ▾)",
				cMuted, []string{"ON THE DRIVE", "LATEST", "THIS PC"})
		} else if groupStart && appGroup(r.app) == 2 {
			group("Tools for Nuke", "no folder to choose — the Nuke toolbar loads them", "nukedir",
				"Kept in the studio drive, nuke\\tools — click to open it. The Studio Toolbar for Nuke loads them when Nuke starts",
				cMuted, []string{"ON THE DRIVE", "LATEST", "THIS PC"})
		} else if groupStart && appGroup(r.app) == 3 {
			group("Apps", "This PC  "+ui.appsRoot, "approot",
				"Where new apps are installed on this PC — click to pick another folder. An app you already have elsewhere: select it and Locate…",
				cMuted, []string{"ON THIS PC", "LATEST", ""})
		}
		rr := R(0, ry, leftW, rowH)
		if i == ui.sel {
			fill(dc, rr, cSel)
			fill(dc, R(0, ry, S(3), rowH), cAccent)
		} else if ui.hover == fmt.Sprintf("row:%d", i) {
			fill(dc, rr, rgb(30, 30, 32))
		}
		addHit(rr, fmt.Sprintf("row:%d", i), "", true)
		cb := R(cols[0], ry+(rowH-S(15))/2, S(15), S(15))
		if canTick(r) {
			addHit(R(0, ry, cols[1]-S(4), rowH), fmt.Sprintf("chk:%d", i), "Tick it for the buttons below", !ui.busy)
			checkbox(dc, cb, r.checked)
		} else {
			tip := "Needs its ZIP, or private update access (gear menu)"
			if r.app.Disabled { tip = "Retired from the catalogue: no more downloads" }
			addHit(R(0, ry, cols[1]-S(4), rowH), fmt.Sprintf("row:%d", i), tip, true)
			roundBox(dc, cb, int64(cBg), int64(cLine), 3)
		}
		text(dc, R(cols[1], ry, cols[2]-cols[1]-S(8), rowH), r.app.Label, cFg, fontBold, dtLeft)
		dv, dc2 := "—", cDim
		if r.inst != nil {
			dv, dc2 = r.inst.Version, cFg
		} else if r.found != nil && len(r.found.Files) > 0 {
			dv, dc2 = r.found.Version+"  · loose", cWarn
		}
		text(dc, R(cols[2], ry, cols[3]-cols[2]-S(8), rowH), dv, dc2, fontUI, dtLeft)
		gt, gc := ghText(r)
		gr := R(cols[3], ry, cols[4]-cols[3]-S(8), rowH)
		if la, tip := latestLink(r); la != "" { // the text is a link: it does what it says
			la = fmt.Sprintf("%s:%d", la, i)
			addHit(R(cols[3], ry, imin(textWidth(dc, gt, fontUI)+S(6), gr.w()), rowH), la, tip, !ui.busy)
			gc = cAccent
			if ui.hover == la { gc = rgb(120, 225, 245) }
		}
		text(dc, gr, gt, gc, fontUI, dtLeft)
		pt, pc := pcSummary(r)
		text(dc, R(cols[4], ry, leftW-cols[4]-S(12), rowH), pt, pc, fontUI, dtLeft)
		fill(dc, R(S(12), ry+rowH-1, leftW-S(24), 1), cLine2)
		ry += rowH
	}

	call(gdi,"RestoreDC",dc,clip)
	// Clip clickable list regions as well as pixels, so scrolled rows never
	// obscure the Settings button or action bar.
	hits := ui.hits[:listHitStart]
	for _, ht := range ui.hits[listHitStart:] {
		if int(ht.r.T)<y { ht.r.T=int32(y) }
		if int(ht.r.B)>bottom { ht.r.B=int32(bottom) }
		if ht.r.T<ht.r.B && ht.r.L<ht.r.R { hits=append(hits,ht) }
	}
	ui.hits=hits
	if ui.listMax>0 && ui.listRect.h()>0 {
		track := R(leftW-S(7),y,S(5),ui.listRect.h())
		fill(dc,track,cLine)
		thumbH := imax(S(22),ui.listRect.h()*ui.listRect.h()/contentH)
		thumbY := y+(ui.listRect.h()-thumbH)*ui.listScroll/ui.listMax
		fill(dc,R(leftW-S(7),thumbY,S(5),thumbH),cMuted)
		addHit(R(leftW-S(11),y,S(11),thumbY-y),"listup","Scroll apps up",true)
		addHit(R(leftW-S(11),thumbY+thumbH,S(11),bottom-thumbY-thumbH),"listdown","Scroll apps down",true)
	}
	// action buttons
	ay := bottom + (actH-S(34))/2
	idle := !ui.busy
	cur := current()
	list, kinds := ticked()
	label, _ := jobLabel(kinds)
	nHook, nHere := len(hookRows()), 0
	for _, r := range checkedRows(true) {
		if onThisPC(r) {
			nHere++
		}
	}
	x := S(16)
	bw := func(s string) int { return textWidth(dc, s, fontUI) + S(32) }
	for _, b := range []struct {
		a, l, tip string
		en, prim  bool
	}{
		{"update", label, "Downloads the ticked ones: toolbars and plugins to the studio drive, apps to this PC", idle && len(list) > 0, len(kinds) == 0 || kinds[0] != jobReinstall},
		{"local", "Hook on this PC", "Hooks the ticked toolbars into their programs on this PC (done by itself the first time they are installed)", idle && nHook > 0, false},
		{"unlocal", "Uninstall from this PC…", "Takes the ticked ones out of this PC (the drive is not touched; the apps' data stays)", idle && nHere > 0, false},
		{"rollback", "Rollback…", "Puts back the version before the last update (selected one)", idle && canRollback(cur), false},
	} {
		wd := bw(b.l)
		button(dc, R(x, ay, wd, S(34)), b.a, b.l, b.tip, b.en, b.prim)
		x += wd + S(8)
	}
	fill(dc, R(0, bottom, leftW, 1), cLine2)

	// details
	dx := leftW
	fill(dc, R(dx, y, w-dx, bottom+actH-y), cPanel)
	fill(dc, R(dx, y, 1, bottom+actH-y), cLine)
	ui.detailsRect = R(dx, y, w-dx, bottom+actH-y)
	if cur != nil {
		paintDetails(dc, cur, R(dx+S(20), y+S(16), w-dx-S(40), bottom+actH-y-S(28)))
	}

	// status
	sy := h - statusH
	fill(dc, R(0, sy, w, statusH), rgb(20, 20, 20))
	fill(dc, R(0, sy, w, 1), cLine)
	msg, mc := ui.status, ui.statusCol
	for _, ht := range ui.hits {
		if ht.act == ui.hover && ht.tip != "" {
			msg, mc = ht.tip, cMuted
		}
	}
	dot := R(S(14), sy+statusH/2-S(4), S(8), S(8))
	if msg != "" {
		roundBox(dc, dot, int64(mc), int64(mc), 8)
	}
	pw := 0
	if ui.busy {
		pw = S(180)
		pr := R(w-S(16)-pw, sy+statusH/2-S(2), pw, S(4))
		roundBox(dc, pr, int64(cLine), -1, 4)
		if ui.progT > 0 {
			fw := pr.w() * imin(ui.prog, ui.progT) / ui.progT
			roundBox(dc, R(int(pr.L), int(pr.T), imax(fw, S(4)), pr.h()), int64(cAccent), -1, 4)
		} else {
			roundBox(dc, R(int(pr.L), int(pr.T), pr.w()/3, pr.h()), int64(cAccent), -1, 4)
		}
	}
	text(dc, R(S(30), sy, w-S(60)-pw, statusH), msg, mc, fontUI, dtLeft)
}

// paintPluginDetails: a plugin of the 3ds Max or Nuke section — its ZIP, its folder, remove.
func paintPluginDetails(dc uintptr, r *row, box rect) {
	x, y, w := int(box.L), int(box.T), box.w()
	text(dc, R(x, y, w, S(26)), r.app.Label, cFg, fontTitle, dtLeft)
	y += S(30)
	if r.app.About != "" {
		y += textWrap(dc, R(x, y, w, S(200)), r.app.About, cMuted, fontUI, true) + S(6)
	}
	lines := []string{"Studio drive  " + appDir(ui.root, r.app)}
	if r.inst != nil {
		s := "Installed " + r.inst.Version
		if r.inst.Date != "" {
			s += "  ·  " + r.inst.Date
		}
		lines = append(lines, s)
	} else {
		lines = append(lines, "Not on the drive yet")
	}
	if f := r.found; f != nil {
		if len(f.Files) > 0 {
			lines = append(lines, "Found "+r.app.Label+" "+f.Version+" loose in "+f.Where+" — the toolbar lists it as one of your scripts. "+
				"Make it a plugin: it moves to its own folder with an addon.json (max\\tools) and shows in the toolbar's TOOLS ▾")
		} else if f.OnPC {
			lines = append(lines, "On this PC: "+r.app.Label+" "+f.Version+", installed by its own installer ("+f.Where+"). "+
				"To have it on the drive for every PC (and in TOOLS ▾), install it here")
		}
	}
	if r.app.Disabled {
		lines = append(lines,"Retired from the catalogue. Installed files are left intact.")
	} else if r.app.Paid && !updateAccess.valid() {
		lines = append(lines, "Install it from its ZIP. With private update access (gear menu › Import private update access…) it installs and updates from here, without the ZIP.")
	} else if r.app.Paid && r.rerr != "" {
		lines = append(lines, "Can't check: "+r.rerr)
	}
	for _, l := range lines {
		y += textWrap(dc, R(x, y, w, S(400)), l, cMuted, fontUI, true) + S(3)
	}
	y += S(10)
	bx := x
	btn := func(act, label, tip string, en, prim bool) {
		bw := textWidth(dc, label, fontUI) + S(24)
		if bx > x && bx+bw > x+w {
			bx, y = x, y+S(34)
		}
		button(dc, R(bx, y, bw, S(28)), act, label, tip, en, prim)
		bx += bw + S(6)
	}
	zl := "Install from ZIP…"
	if r.inst != nil {
		zl = "Update from ZIP…"
	}
	if r.found != nil && len(r.found.Files) > 0 {
		btn("adopt", "Make it a plugin", "Moves "+r.app.Label+"'s files to "+appDir(ui.root, r.app)+" with an addon.json (nothing deleted)", !ui.busy, true)
	}
	if canGet(r) {
		gl, tip := getButton(r)
		btn("getone", gl, tip, !ui.busy, true)
	}
	btn("pluginzip", zl, "Pick "+r.app.Label+"'s ZIP: it goes to "+appDir(ui.root, r.app)+" and "+toolWhere(r.app.Plugin), !ui.busy, r.inst == nil && !canGet(r))
	btn("plugfolder", "Open folder", appDir(ui.root, r.app), r.inst != nil, false)
	btn("pluginrm", "Remove…", "Takes it off the drive (every PC loses it from "+toolHost(r.app.Plugin)+")", !ui.busy && r.inst != nil, false)
	y += S(42)
	y = section(dc, x, y, w, "THIS PC")
	pt, pc := pcSummary(r)
	if r.native {
		if r.nativeExternal {
			textWrap(dc,R(x,y,w,S(140)),"Installed outside Studio Installer — managed selection won't change this copy.",cWarn,fontSmall,true)
			return
		}
		if len(r.nativeYears)==0{
			textWrap(dc,R(x,y,w,S(100)),"No compatible 3ds Max versions detected on this PC.",cDim,fontUI,true)
			return
		}
		y+=textWrap(dc,R(x,y,w,S(100)),"Tick the 3ds Max versions that load it. Close Max before changing them.",cDim,fontSmall,true)+S(6)
		pending:=false
		for _,year:=range r.nativeYears{
			skip:=hookSkipped(r.app.Key,year)
			if !r.nativeManual[year] && containsNativeYear(r.nativeActive,year)==skip{pending=true}
			checkbox(dc,R(x,y+S(2),S(16),S(16)),!skip)
			addHit(R(x-S(2),y,w,S(23)),"pluginyear:"+year,"Install or remove this plugin for Max "+year+" only",!ui.busy)
			s,c:="not installed",cDim
			if containsNativeYear(r.nativeActive,year){s,c="✓  installed",cOK}
			if skip {s,c="unticked",cDim;if containsNativeYear(r.nativeActive,year){s,c="pending removal",cWarn}}
			// Do not automatically replace a previous standalone .dlm.
			if r.nativeManual[year]{s,c="manual .dlm",cWarn}
			text(dc,R(x+S(24),y,w-S(24),S(23)),"3ds Max "+year,cFg,fontUI,dtLeft)
			text(dc,R(x+S(24),y,w-S(24),S(23)),s,c,fontSmall,dtRight)
			y+=S(25)
		}
		y+=S(5)
		if r.inst!=nil {
			if pending { // a tick applies by itself; this is for when it couldn't (Max was open)
				button(dc,R(x,y,imin(w,S(175)),S(28)),"pluginapply","Apply to 3ds Max","Close 3ds Max first: copies it for the ticked versions, takes it out of the others",!ui.busy,true)
				y+=S(38)
			}
			textWrap(dc,R(x,y,w,S(200)),"Native plugin, copied to "+filepath.Join(maxPackagesDir(ui.env),filepath.Base(r.app.Folder))+
				"\n3ds Max loads it from there when it starts. Nothing goes in Max's own plugins folder (Program Files).",cDim,fontSmall,true)
		} else {
			text(dc,R(x,y,w,S(24)),"Selection saved for the first installation",cDim,fontSmall,dtLeft)
		}
		return
	} else if r.inst != nil && r.app.Plugin == "nuke" {
		switch {
		case pc == cOK:
			pt += "\nThe Studio Toolbar loads it from the studio drive when Nuke starts: press Tab in the node graph and type its name. Nothing is copied to this PC."
		case !nukeLoadsTools(ui.root):
			pt = "It needs Studio Toolbar for Nuke 0.8.0 or newer on the drive: install or update Nuke in the list."
		default:
			pt = "The Studio Toolbar for Nuke loads it — hook the Nuke toolbar on this PC to have it."
		}
	} else if r.inst != nil {
		if pc == cOK {
			pt += "\nThe Studio Toolbar loads it from the studio drive: in 3ds Max, TOOLS ▾. Nothing is copied to this PC."
		} else {
			pt = "It opens from the Studio Toolbar's TOOLS ▾ in 3ds Max — hook the 3ds Max toolbar on this PC to have it."
		}
	}
	textWrap(dc, R(x, y, w, S(200)), pt, pc, fontUI, true)
}

func section(dc uintptr, x, y, w int, s string) int {
	text(dc, R(x, y, w, S(18)), s, cDim, fontHead, dtLeft)
	return y + S(24)
}

func paintDetails(dc uintptr, r *row, box rect) {
	x, y, w := int(box.L), int(box.T), box.w()
	if r.app.Plugin != "" {
		paintPluginDetails(dc, r, box)
		return
	}
	title := "Studio Toolbar for " + r.app.Label
	switch {
	case r.app.PC:
		title = r.app.Label
	case r.app.DCC == "":
		title = "Studio Toolbar · " + r.app.Label
	}
	text(dc, R(x, y, w, S(26)), title, cFg, fontTitle, dtLeft)
	y += S(30)
	if r.app.Paid {
		text(dc,R(x,y,w,S(20)),"Private app",cMuted,fontUI,dtLeft)
		y += S(22)
	} else if r.app.Repo != "" {
		rw := textWidth(dc, r.app.Repo, fontUI)
		rr := R(x, y, imin(rw, w), S(20))
		addHit(rr, "repo", "Open on GitHub", true)
		rc := cAccent
		if ui.hover == "repo" { rc = rgb(120, 225, 245) }
		text(dc, rr, r.app.Repo, rc, fontUI, dtLeft)
		y += S(22)
	}
	lines := []string{"Studio drive  " + appDir(ui.root, r.app)}
	if r.app.PC {
		lines = []string{"Folder  " + appDir(rootOf(r.app), r.app)}
		if appPaths[r.app.Key] != "" {
			lines[0] += "  (located by hand)"
		}
	}
	if r.inst != nil {
		s := "Installed " + r.inst.Version
		if r.inst.Date != "" {
			s += "  ·  " + r.inst.Date
		}
		if r.inst.By != "" {
			s += "  ·  by " + r.inst.By
		}
		if !r.inst.Stamped {
			s += "  ·  copied by hand (the first update takes it over)"
		}
		if r.app.PC && r.inst.By == "the app itself" {
			s = "Installed " + r.inst.Version + "  ·  updated by the app itself"
		}
		lines = append(lines, s)
	} else {
		if r.app.PC {
			lines = append(lines, "Not installed on this PC yet")
		} else {
			lines = append(lines, "Not on the drive yet")
		}
	}
	if r.app.Disabled { lines = append(lines,"Retired from the catalogue. Installed files are left intact.")
	} else if r.app.Paid && !updateAccess.valid() { lines = append(lines,"Install it from its ZIP, or import private update access (gear menu).") }
	if b := backupInfo(rootOf(r.app), r.app); b != nil {
		lines = append(lines, "Rollback available: back to "+orDash(b.From))
	}
	for _, l := range lines {
		y += textWrap(dc, R(x, y, w, S(400)), l, cMuted, fontUI, true) + S(3)
	}
	// actions of this app
	y += S(10)
	bx := x
	btn := func(act, label, tip string, en, prim bool) {
		bw := textWidth(dc, label, fontUI) + S(24)
		if bx > x && bx+bw > x+w {
			bx, y = x, y+S(34)
		}
		button(dc, R(bx, y, bw, S(28)), act, label, tip, en, prim)
		bx += bw + S(6)
	}
	if canGet(r) {
		gl, tip := getButton(r)
		btn("getone", gl, tip, !ui.busy, true)
	}
	if r.app.PC {
		if r.inst != nil {
			btn("open", "Open", "Starts "+r.app.Exe, true, false)
		}
		btn("locate", "Locate…", "Already have "+r.app.Label+" somewhere on this PC? Pick its "+r.app.Exe+" — from then on it is updated there", !ui.busy, false)
		if appPaths[r.app.Key] != "" {
			btn("unlocate", "Use the apps folder", "Forget the located folder: "+r.app.Label+" goes back to "+filepath.Join(ui.appsRoot, r.app.Folder), !ui.busy, false)
		}
	}
	offline := r.rerr != "" && !strings.Contains(r.rerr, "limit")
	zl := "Install from ZIP…"
	if r.inst != nil {
		zl = "Update from ZIP…"
	}
	btn("zip", zl, "No internet here? Download the "+r.app.Label+" release ZIP on another machine and pick it here", !ui.busy, offline)
	y += S(28)
	if offline {
		y += S(6)
		y += textWrap(dc, R(x, y, w, S(200)), "Can't reach GitHub from this PC — download the ZIP of the release on another machine and use "+zl, cWarn, fontSmall, true)
	}
	y += S(14)
	y = section(dc, x, y, w, "THIS PC")
	if r.app.PC {
		if r.inst == nil {
			y += textWrap(dc, R(x, y, w, S(200)), "Not found here — Install puts it in Start menu ▸ Studio Tools; or Locate… the one you already have", cDim, fontUI, true)
		} else {
			y += textWrap(dc, R(x, y, w, S(200)), "✓  Start menu ▸ Studio Tools ▸ "+r.app.Label+"  ·  it updates itself too", cOK, fontUI, true)
		}
	} else if r.app.DCC == "" {
		y += textWrap(dc, R(x, y, w, S(200)), "Nothing to hook — the toolbars read it from the drive", cDim, fontUI, true)
	} else if tl := ui.targets[r.app.DCC]; len(tl) == 0 {
		y += textWrap(dc, R(x, y, w, S(200)), r.app.Label+" isn't installed on this PC", cDim, fontUI, true)
	} else {
		y += textWrap(dc, R(x, y, w, S(200)), "Untick a version to leave it without the toolbar", cDim, fontSmall, true) + S(6)
		for i, t := range tl {
			skip := hookSkipped(t.DCC, t.Label)
			cb := R(x, y+S(2), S(16), S(16))
			checkbox(dc, cb, !skip)
			addHit(R(x-S(2), y, S(20), S(20)), fmt.Sprintf("hook:%d", i), "Hook the toolbar into this version (untick: leave it out)", !ui.busy)
			x += S(24)
			w -= S(28) // the long paths wrap at \ — keep them off the panel's edge
			sym, c := "—", cDim
			note := t.Note
			switch t.State {
			case "installed":
				sym, c = "✓", cOK
			case "other root":
				sym, c = "≠", cWarn
				if note == "" {
					note = "reads the toolbar from another folder"
				}
			case "needs first run":
				sym, c = "…", cWarn
			case "missing":
				if note == "" {
					note = "not hooked yet"
				}
			case "unknown":
				sym = "?"
			}
			lc := cFg
			if skip {
				sym, c, lc = "", cDim, cDim
				note = "unticked — left without the toolbar"
				if t.State == "installed" {
					note = "unticked — still hooked (added by hand)"
				}
			}
			text(dc, R(x, y, S(16), S(20)), sym, c, fontBold, dtLeft)
			lbl := labelOfDCC(t.DCC) + " " + t.Label
			if note != "" {
				lbl += "  ·  " + note
			}
			y += textWrap(dc, R(x+S(18), y+S(1), w-S(18), S(200)), lbl, lc, fontUI, true)
			y += textWrap(dc, R(x+S(18), y, w-S(18), S(200)), t.Path, cDim, fontSmall, true) + S(6)
			x -= S(24)
			w += S(28)
		}
	}
	y += S(12)
	y = section(dc, x, y, w, "WHAT'S NEW")
	notes := "Check GitHub to see the latest version."
	nc := cDim
	switch {
	case r.app.Paid && !updateAccess.valid():
		notes = "Needs private update access (gear menu) to see the latest version."
	case r.remote != nil:
		notes, nc = r.remote.Version+"\n\n"+plainNotesPortable(r.remote.Notes), cFg
	case r.rerr != "":
		notes, nc = r.rerr, cDim
	}
	nb := R(x, y, w, int(box.B)-y)
	fill(dc, nb, cBg)
	frame(dc, nb, cLine2)
	inner := R(x+S(12), y+S(10), w-S(24), nb.h()-S(20))
	full := textWrap(dc, R(0, 0, inner.w(), 100000), notes, nc, fontUI, false)
	ui.notesMax = imax(0, full-inner.h())
	if ui.notesScroll > ui.notesMax {
		ui.notesScroll = ui.notesMax
	}
	rgn := call(gdi, "CreateRectRgn", n(int(inner.L)), n(int(inner.T)), n(int(inner.R)), n(int(inner.B)))
	call(gdi, "SelectClipRgn", dc, rgn)
	textWrap(dc, R(int(inner.L), int(inner.T)-ui.notesScroll, inner.w(), full+S(4)), notes, nc, fontUI, true)
	call(gdi, "SelectClipRgn", dc, 0)
	call(gdi, "DeleteObject", rgn)
	if ui.notesMax > 0 {
		th := imax(S(24), inner.h()*inner.h()/(full))
		ty := int(inner.T) + (inner.h()-th)*ui.notesScroll/ui.notesMax
		roundBox(dc, R(int(nb.R)-S(7), ty, S(4), th), int64(cAccent), -1, 4)
	}
}

// ── window ───────────────────────────────────────────────────────────────────

type wndClassEx struct {
	Size, Style                uint32
	Proc                       uintptr
	ClsExtra, WndExtra         int32
	Instance, Icon, Cursor, Bg uintptr
	Menu, Class                uintptr
	IconSm                     uintptr
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	Pt      point
	_       uint32
}

type paintStruct struct {
	DC                 uintptr
	Erase              int32
	Paint              rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}

type minMaxInfo struct {
	Reserved, MaxSize, MaxPos, MinTrack, MaxTrack point
}

type trackMouse struct {
	Size, Flags uint32
	Hwnd        uintptr
	Hover       uint32
}

func hitAt(p point) *hit {
	for i := len(ui.hits) - 1; i >= 0; i-- {
		if ui.hits[i].r.in(p) {
			return &ui.hits[i]
		}
	}
	return nil
}

func clientSize() (int, int) {
	var r rect
	call(user, "GetClientRect", ui.hwnd, ptr(&r))
	return r.w(), r.h()
}

func wndProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x0014: // WM_ERASEBKGND
		return 1
	case 0x000F: // WM_PAINT
		var ps paintStruct
		dc := call(user, "BeginPaint", h, ptr(&ps))
		cw, ch := clientSize()
		mem := call(gdi, "CreateCompatibleDC", dc)
		bmp := call(gdi, "CreateCompatibleBitmap", dc, n(cw), n(ch))
		old := call(gdi, "SelectObject", mem, bmp)
		paint(mem, cw, ch)
		call(gdi, "BitBlt", dc, 0, 0, n(cw), n(ch), mem, 0, 0, 0x00CC0020)
		call(gdi, "SelectObject", mem, old)
		call(gdi, "DeleteObject", bmp)
		call(gdi, "DeleteDC", mem)
		call(user, "EndPaint", h, ptr(&ps))
		return 0
	case 0x0005: // WM_SIZE
		redraw()
		return 0
	case 0x0024: // WM_GETMINMAXINFO
		mm := (*minMaxInfo)(unsafe.Pointer(l))
		mm.MinTrack = point{int32(S(900)), int32(S(700))}
		return 0
	case 0x02E0: // WM_DPICHANGED
		dpi = int(w & 0xFFFF)
		makeFonts()
		resetIcons()
		r := (*rect)(unsafe.Pointer(l))
		call(user, "SetWindowPos", h, 0, n(int(r.L)), n(int(r.T)), n(r.w()), n(r.h()), 0x14)
		redraw()
		return 0
	case 0x0200: // WM_MOUSEMOVE
		tm := trackMouse{Flags: 2, Hwnd: h}
		tm.Size = uint32(unsafe.Sizeof(tm))
		call(user, "TrackMouseEvent", ptr(&tm))
		a := ""
		if ht := hitAt(xy(l)); ht != nil && ht.enabled {
			a = ht.act
		}
		if a != ui.hover {
			ui.hover = a
			cur := uintptr(32512) // IDC_ARROW
			if a != "" && !strings.HasPrefix(a, "row:") {
				cur = 32649 // IDC_HAND
			}
			call(user, "SetCursor", call(user, "LoadCursorW", 0, cur))
			redraw()
		}
		return 0
	case 0x02A3: // WM_MOUSELEAVE
		if ui.hover != "" {
			ui.hover = ""
			redraw()
		}
		return 0
	case 0x0020: // WM_SETCURSOR
		if l&0xFFFF == 1 && ui.hover != "" && !strings.HasPrefix(ui.hover, "row:") {
			call(user, "SetCursor", call(user, "LoadCursorW", 0, 32649))
			return 1
		}
	case 0x0201: // WM_LBUTTONDOWN
		if ht := hitAt(xy(l)); ht != nil && ht.enabled {
			act(ht.act)
		}
		return 0
	case 0x0203: // WM_LBUTTONDBLCLK on a row = tick it
		if ht := hitAt(xy(l)); ht != nil && ht.enabled && strings.HasPrefix(ht.act, "row:") && !ui.busy {
			act("chk:" + strings.TrimPrefix(ht.act, "row:"))
		}
		return 0
	case 0x020A: // WM_MOUSEWHEEL
		var p point
		p.X, p.Y = int32(int16(l&0xFFFF)), int32(int16(l>>16))
		call(user, "ScreenToClient", h, ptr(&p))
		if ui.listRect.in(p) && ui.listMax > 0 {
			ui.listScroll=imax(0,imin(ui.listMax,ui.listScroll-int(int16(w>>16))*S(90)/120))
			redraw()
		} else if ui.detailsRect.in(p) && ui.notesMax > 0 {
			ui.notesScroll -= int(int16(w>>16)) * S(40) / 120
			ui.notesScroll = imax(0, imin(ui.notesScroll, ui.notesMax))
			redraw()
		}
		return 0
	case 0x0100: // WM_KEYDOWN
		switch w {
		case 0x26: // up
			if ui.sel > 0 {
				ui.sel--
				ui.revealSelection=true
				ui.notesScroll = 0
			}
		case 0x28: // down
			if ui.sel < len(ui.rows)-1 {
				ui.sel++
				ui.revealSelection=true
				ui.notesScroll = 0
			}
		case 0x20: // space
			if !ui.busy {
				act(fmt.Sprintf("chk:%d", ui.sel))
			}
		case 0x74: // F5
			if !ui.busy {
				checkGitHub()
			}
		}
		redraw()
		return 0
	case wmRun:
		drain()
		return 0
	case 0x0010: // WM_CLOSE
		if ui.busy && !ask(h, "Studio Installer", "Still working — close anyway?\n\nAn update stopped halfway can be finished by running it again.") {
			return 0
		}
	case 0x0232: // WM_EXITSIZEMOVE: moved or resized by hand
		saveWindow(h)
		return 0
	case 0x0002: // WM_DESTROY
		saveWindow(h)
		call(user, "PostQuitMessage", 0)
		return 0
	}
	return call(user, "DefWindowProcW", h, m, w, l)
}

func runUI() {
	runtime.LockOSThread()
	call(user, "SetProcessDpiAwarenessContext", ^uintptr(3)) // PER_MONITOR_AWARE_V2 (manifest sets it too)
	inst := call(kernel, "GetModuleHandleW", 0)
	icon := call(user, "LoadIconW", inst, 1)
	if icon == 0 {
		icon = call(user, "LoadIconW", 0, 32512)
	}
	cls := wndClassEx{Style: 0x3 | 0x8, Proc: syscall.NewCallback(wndProc), Instance: inst, Icon: icon, IconSm: icon,
		Cursor: call(user, "LoadCursorW", 0, 32512), Bg: 0, Class: u("StudioInstaller")}
	cls.Size = uint32(unsafe.Sizeof(cls))
	call(user, "RegisterClassExW", ptr(&cls))
	if d := call(user, "GetDpiForSystem"); d != 0 {
		dpi = int(d)
	}
	ui.root, ui.env, ui.appsRoot = uiRoot, defaultEnv(), currentAppsRoot()
	if uiAppsRoot != "" {
		ui.appsRoot = uiAppsRoot
	}
	if ui.root == "" {
		ui.root = currentRoot()
	}
	settleMaxPlugins(ui.root)
	rebuildRows()
	ui.sel = 0
	if len(ui.rows)>1 { ui.sel=1 }
	for i, r := range ui.rows {
		if r.app.Key == uiSelect {
			ui.sel = i
			ui.revealSelection=true
		}
	}
	ui.hwnd = call(user, "CreateWindowExW", 0, u("StudioInstaller"), u("Studio Installer"),
		0x00CF0000, 0x80000000, 0x80000000, n(S(1140)), n(S(760)), 0, 0, inst, 0)
	if d := call(user, "GetDpiForWindow", ui.hwnd); d != 0 && int(d) != dpi {
		dpi = int(d)
		call(user, "SetWindowPos", ui.hwnd, 0, 0, 0, n(S(1140)), n(S(760)), 0x16)
	}
	show := restoreWindow(ui.hwnd)
	makeFonts()
	dark := int32(1)
	call(dwm, "DwmSetWindowAttribute", ui.hwnd, 20, ptr(&dark), 4)
	refreshLocal()
	ui.status, ui.statusCol = "Studio drive  "+ui.root, cMuted
	call(user, "ShowWindow", ui.hwnd, show)
	call(user, "UpdateWindow", ui.hwnd)
	if os.Getenv("STINSTALLER_OFFLINE") == "" && !loadSettings().NoAutoCheck {
		checkGitHub()
	}
	if act := os.Getenv("STINSTALLER_TEST_ACT"); act != "" { // CI: open a dialog while the GC runs hard
		go func() {
			time.Sleep(4 * time.Second)
			post(func() { actTest(act) })
		}()
		go func() {
			for {
				runtime.GC()
				time.Sleep(50 * time.Millisecond)
			}
		}()
	}
	var mm msg
	for call(user, "GetMessageW", ptr(&mm), 0, 0, 0) > 0 {
		call(user, "TranslateMessage", ptr(&mm))
		call(user, "DispatchMessageW", ptr(&mm))
	}
}
