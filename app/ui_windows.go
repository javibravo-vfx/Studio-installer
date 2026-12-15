package main

// The window: a list of the apps (drive / GitHub / this PC), the details of the selected one and
// the actions — painted with GDI like Photo Lite Fast. Work runs in goroutines; their results come
// back to the window thread through post() (WM_APP).

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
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
	inst    *Installed
	remote  *Remote
	rerr    string
	checked bool
}

var ui struct {
	hwnd        uintptr
	root        string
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

func refreshLocal() {
	ui.targets = map[string][]Target{}
	for _, t := range localTargets(ui.root, ui.env, nil, false) {
		ui.targets[t.DCC] = append(ui.targets[t.DCC], t)
	}
	for _, r := range ui.rows {
		r.inst = installedOn(ui.root, r.app)
	}
	redraw()
}

func current() *row {
	if ui.sel >= 0 && ui.sel < len(ui.rows) {
		return ui.rows[ui.sel]
	}
	return nil
}

func checkedRows(toolbarsOnly bool) []*row {
	var out []*row
	for _, r := range ui.rows {
		if r.checked && (!toolbarsOnly || r.app.DCC != "") {
			out = append(out, r)
		}
	}
	return out
}

func newer(r *row) bool {
	return r.remote != nil && r.inst != nil && isNewer(r.remote.Version, r.inst.Version)
}

func pcSummary(r *row) (string, uintptr) {
	if r.app.DCC == "" {
		return "used by every toolbar", cDim
	}
	tl := ui.targets[r.app.DCC]
	if len(tl) == 0 {
		return "not on this PC", cDim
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
			if t.Label != "module" {
				labels = append(labels, strings.TrimSuffix(t.Label, " shelf"))
			}
		}
		return "✓  " + strings.Join(labels, "  "), cOK
	case len(on) > 0:
		return fmt.Sprintf("partly · %d of %d", len(on), len(tl)), cWarn
	case other:
		return "points to another drive", cWarn
	case r.app.DCC == "blender":
		var v []string
		for _, t := range tl {
			v = append(v, t.Label)
		}
		return "found " + strings.Join(v, ", "), cDim
	}
	return "not installed", cDim
}

func ghText(r *row) (string, uintptr) {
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
	remotes map[string]Remote
	errs    map[string]string
	self    *Remote
}

func checkGitHub() {
	background("Checking GitHub…", func(progress progressFn) (any, error) {
		res := ghResult{remotes: map[string]Remote{}, errs: map[string]string{}}
		var mu sync.Mutex
		var wg sync.WaitGroup
		for i := range Apps {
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
			}(&Apps[i])
		}
		wg.Wait()
		if s, err := checkSelf(); err == nil {
			res.self = s
		}
		return res, nil
	}, func(v any) {
		res := v.(ghResult)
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
		switch {
		case len(res.remotes) == 0:
			setStatus("Can't reach GitHub from this PC — Install from ZIP works without internet", cErr)
		case n > 0:
			setStatus(fmt.Sprintf("%d update%s on GitHub — ticked, click Update drive%s", n, plural(n), via), cNew)
		case len(res.errs) > 0:
			setStatus(fmt.Sprintf("Checked · %d app%s unreachable%s", len(res.errs), plural(len(res.errs)), via), cWarn)
		default:
			setStatus("Everything on the drive is up to date"+via, cOK)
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
		sh := ui.rows[0]
		if sh.remote != nil && (sh.inst == nil || newer(sh)) {
			list = append([]*row{sh}, list...)
		}
	}
	return list
}

type updRes struct {
	app *App
	rep *Report
}

func updateDrive() {
	var list []*row
	for _, r := range withShared(checkedRows(false)) {
		if r.remote != nil {
			list = append(list, r)
		}
	}
	if len(list) == 0 || !ensureRoot() {
		return
	}
	root := ui.root
	type job struct {
		a *App
		r Remote
	}
	var jobs []job
	for _, r := range list {
		jobs = append(jobs, job{r.app, *r.remote})
	}
	background("Updating the drive…", func(progress progressFn) (any, error) {
		var out []updRes
		for _, j := range jobs {
			rep, err := update(root, j.a, j.r, progress)
			if err != nil {
				return out, fmt.Errorf("%s: %v", j.a.Label, err)
			}
			out = append(out, updRes{j.a, rep})
		}
		return out, nil
	}, updateDone)
}

func updateDone(v any) {
	res := v.([]updRes)
	refreshLocal()
	var names []string
	kept := 0
	for _, x := range res {
		names = append(names, x.app.Label+" "+x.rep.Version)
		kept += len(x.rep.Kept)
	}
	msg := "Drive updated  ·  " + strings.Join(names, ", ")
	if kept > 0 {
		setStatus(fmt.Sprintf("%s  ·  %d edited file%s kept as you left them", msg, kept, plural(kept)), cWarn)
	} else {
		setStatus(msg+"  ·  every PC gets it the next time the program starts", cOK)
	}
	for _, r := range ui.rows {
		r.checked = false
	}
}

func installLocal() {
	list := checkedRows(true)
	if len(list) == 0 {
		return
	}
	var missing []*row
	for _, r := range list {
		if r.inst == nil {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		var names []string
		for _, r := range missing {
			names = append(names, r.app.Label)
			if r.remote == nil {
				setStatus(strings.Join(names, ", ")+" isn't on the drive yet — Update drive (or Install from ZIP) first", cWarn)
				return
			}
		}
		if !ask(ui.hwnd, "Install on this PC", strings.Join(names, ", ")+" isn't on the studio drive yet.\n\nInstall it there first?") || !ensureRoot() {
			return
		}
	}
	root, env := ui.root, ui.env
	type job struct {
		a *App
		r Remote
	}
	var first []job
	for _, r := range withShared(missing) {
		first = append(first, job{r.app, *r.remote})
	}
	var apps []*App
	for _, r := range list {
		apps = append(apps, r.app)
	}
	type lres struct {
		a    *App
		done []Done
		err  error
	}
	background("Installing on this PC…", func(progress progressFn) (any, error) {
		for _, j := range first {
			if _, err := update(root, j.a, j.r, progress); err != nil {
				return nil, fmt.Errorf("%s: %v", j.a.Label, err)
			}
		}
		var out []lres
		for i, a := range apps {
			progress(i, len(apps), "Installing "+a.Label+" on this PC…")
			d, err := localInstall(root, a.DCC, env)
			out = append(out, lres{a, d, err})
		}
		setRootEnv(root)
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
		}
		for _, r := range ui.rows {
			r.checked = false
		}
		switch {
		case len(bad) > 0 && len(ok) > 0:
			setStatus("Installed  ·  "+strings.Join(ok, "  ·  ")+"  ·  "+strings.Join(bad, "  ·  "), cWarn)
		case len(bad) > 0:
			setStatus(strings.Join(bad, "  ·  "), cErr)
		default:
			setStatus("Installed on this PC  ·  "+strings.Join(ok, "  ·  ")+"  ·  restart the programs to load them", cOK)
		}
	})
}

func uninstallLocal() {
	list := checkedRows(true)
	if len(list) == 0 {
		return
	}
	var names []string
	var dccs []string
	for _, r := range list {
		names = append(names, r.app.Label)
		dccs = append(dccs, r.app.DCC)
	}
	if !ask(ui.hwnd, "Uninstall from this PC", "Take Studio Toolbar out of "+strings.Join(names, ", ")+
		" on this PC?\n\nOnly what the installer added is removed; the studio drive is not touched.") {
		return
	}
	root, env := ui.root, ui.env
	background("Uninstalling…", func(progress progressFn) (any, error) {
		for _, d := range dccs {
			if _, err := localUninstall(root, d, env); err != nil {
				return nil, err
			}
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
	b := backupInfo(ui.root, r.app)
	if b == nil {
		return
	}
	if !ask(ui.hwnd, "Rollback", fmt.Sprintf("%s on the drive: back from %s to %s?\n\nEvery PC gets the previous version the next time it starts the toolbar.",
		r.app.Label, b.To, orDash(b.From))) {
		return
	}
	root, a := ui.root, r.app
	background("Rolling back…", func(progress progressFn) (any, error) {
		return rollback(root, a)
	}, func(v any) {
		refreshLocal()
		setStatus(fmt.Sprintf("%s rolled back to %s", a.Label, orDash(v.(string))), cOK)
	})
}

func installFromZip() {
	home, _ := os.UserHomeDir()
	paths := pickZips(ui.hwnd, filepath.Join(home, "Downloads"))
	if len(paths) == 0 || !ensureRoot() {
		return
	}
	type job struct {
		a    *App
		p, v string
	}
	var jobs []job
	var unknown []string
	for _, p := range paths {
		k, v, ok := identifyZip(p)
		if !ok || findApp(k) == nil {
			unknown = append(unknown, filepath.Base(p))
			continue
		}
		jobs = append(jobs, job{findApp(k), p, v})
	}
	if len(unknown) > 0 {
		setStatus("Not a Studio Toolbar release: "+strings.Join(unknown, ", "), cWarn)
	}
	if len(jobs) == 0 {
		return
	}
	root := ui.root
	background("Installing from ZIP…", func(progress progressFn) (any, error) {
		var out []updRes
		for _, j := range jobs {
			rep, err := installZip(root, j.a, j.p, j.v, progress)
			if err != nil {
				return out, fmt.Errorf("%s: %v", filepath.Base(j.p), err)
			}
			out = append(out, updRes{j.a, rep})
		}
		return out, nil
	}, updateDone)
}

func pickRoot() {
	d := pickFolder(ui.hwnd, "Folder of the toolbars on the studio drive (every PC reads them from here)")
	if d == "" {
		return
	}
	ui.root = d
	saveSettings(Settings{Root: d})
	refreshLocal()
	setStatus("Studio drive: "+d, cOK)
}

func selfUpdate() {
	if ui.self == nil {
		return
	}
	r := *ui.self
	background("Updating the installer…", func(progress progressFn) (any, error) {
		return nil, applySelf(r, func(d, t int64) { progress(int(d>>10), int(t>>10), "Downloading the installer…") })
	}, func(any) { call(user, "DestroyWindow", ui.hwnd) })
}

func act(a string) {
	switch {
	case a == "root":
		pickRoot()
	case a == "check":
		checkGitHub()
	case a == "update":
		updateDrive()
	case a == "local":
		installLocal()
	case a == "unlocal":
		uninstallLocal()
	case a == "rollback":
		doRollback()
	case a == "zip":
		installFromZip()
	case a == "self":
		selfUpdate()
	case a == "repo":
		if r := current(); r != nil {
			openURL("https://github.com/" + r.app.Repo)
		}
	case a == "log":
		openURL(filepath.Join(ui.root, metaDir, "install.log"))
	case strings.HasPrefix(a, "chk:"):
		var i int
		fmt.Sscanf(a, "chk:%d", &i)
		ui.rows[i].checked = !ui.rows[i].checked
		ui.sel = i
		ui.notesScroll = 0
	case strings.HasPrefix(a, "row:"):
		var i int
		fmt.Sscanf(a, "row:%d", &i)
		if ui.sel != i {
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
	tw := textWidth(dc, "Studio Toolbar Installer", fontTitle)
	text(dc, R(S(52), 0, tw+S(4), top), "Studio Toolbar Installer", cFg, fontTitle, dtLeft)
	text(dc, R(S(58)+tw, S(2), S(60), top), "v"+Version, cDim, fontSmall, dtLeft)
	bx := w - S(16) - S(118)
	button(dc, R(bx, S(10), S(118), S(32)), "check", "Check GitHub", "Looks for new versions (also done when the window opens)", !ui.busy, false)
	zw := textWidth(dc, "Install from ZIP…", fontUI) + S(32)
	bx -= zw + S(8)
	button(dc, R(bx, S(10), zw, S(32)), "zip", "Install from ZIP…",
		"No internet here? Download the release ZIPs on another machine (StudioToolbar-max-2.22.0.zip…) and install them from here", !ui.busy, false)
	dw := imin(S(340), imax(S(160), bx-S(420)))
	dr := R(bx-S(10)-dw, S(10), dw, S(32))
	addHit(dr, "root", "Where the toolbars live for the whole studio — click to pick another folder", !ui.busy)
	bc := cLine
	if ui.hover == "root" {
		bc = rgb(90, 90, 94)
	}
	roundBox(dc, dr, int64(cBg), int64(bc), 6)
	rc := cFg
	if !isDir(ui.root) {
		rc = cErr
	}
	text(dc, R(int(dr.L)+S(10), int(dr.T), dr.w()-S(20), dr.h()), ui.root, rc, fontUI, dtLeft|dtPathEll)
	text(dc, R(int(dr.L)-S(96), 0, S(88), top), "Studio drive", cMuted, fontUI, dtRight)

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
	leftW := imax(S(520), w*57/100)
	if w-leftW < S(300) {
		leftW = w - S(300)
	}

	// list
	headH, rowH := S(34), S(44)
	cols := []int{S(18), S(48), leftW * 36 / 100, leftW * 53 / 100, leftW * 72 / 100}
	fill(dc, R(0, y, leftW, headH), cBg)
	for i, t := range []string{"APP", "ON THE DRIVE", "GITHUB", "THIS PC"} {
		x := cols[i+1]
		if i == 0 {
			x = cols[1]
		}
		text(dc, R(x, y, S(150), headH), t, cDim, fontHead, dtLeft)
	}
	fill(dc, R(0, y+headH-1, leftW, 1), cLine2)
	ry := y + headH
	for i, r := range ui.rows {
		rr := R(0, ry, leftW, rowH)
		if i == ui.sel {
			fill(dc, rr, cSel)
			fill(dc, R(0, ry, S(3), rowH), cAccent)
		} else if ui.hover == fmt.Sprintf("row:%d", i) {
			fill(dc, rr, rgb(30, 30, 32))
		}
		addHit(rr, fmt.Sprintf("row:%d", i), "", true)
		cb := R(cols[0], ry+(rowH-S(15))/2, S(15), S(15))
		addHit(R(0, ry, cols[1]-S(4), rowH), fmt.Sprintf("chk:%d", i), "Tick for Update drive / Install on this PC", !ui.busy)
		checkbox(dc, cb, r.checked)
		text(dc, R(cols[1], ry, cols[2]-cols[1]-S(8), rowH), r.app.Label, cFg, fontBold, dtLeft)
		dv, dc2 := "—", cDim
		if r.inst != nil {
			dv, dc2 = r.inst.Version, cFg
		}
		text(dc, R(cols[2], ry, cols[3]-cols[2]-S(8), rowH), dv, dc2, fontUI, dtLeft)
		gt, gc := ghText(r)
		text(dc, R(cols[3], ry, cols[4]-cols[3]-S(8), rowH), gt, gc, fontUI, dtLeft)
		pt, pc := pcSummary(r)
		text(dc, R(cols[4], ry, leftW-cols[4]-S(12), rowH), pt, pc, fontUI, dtLeft)
		fill(dc, R(S(12), ry+rowH-1, leftW-S(24), 1), cLine2)
		ry += rowH
	}

	// action buttons
	ay := bottom + (actH-S(34))/2
	nCheck := len(checkedRows(false))
	nTB := len(checkedRows(true))
	idle := !ui.busy
	cur := current()
	label := "Update drive"
	if nCheck > 0 {
		label = fmt.Sprintf("Update drive  ·  %d", nCheck)
	}
	anyRemote := false
	for _, r := range ui.rows {
		if r.remote != nil {
			anyRemote = true
		}
	}
	x := S(16)
	bw := func(s string) int { return textWidth(dc, s, fontUI) + S(32) }
	for _, b := range []struct {
		a, l, tip string
		en, prim  bool
	}{
		{"update", label, "Downloads the ticked apps from GitHub and installs them on the studio drive — every PC gets them the next time the program starts the toolbar", idle && nCheck > 0 && anyRemote, true},
		{"local", "Install on this PC", "Hooks the ticked toolbars into every version of the programs installed on this PC", idle && nTB > 0, false},
		{"unlocal", "Uninstall from this PC…", "Takes the ticked toolbars out of this PC's programs (the drive is not touched)", idle && nTB > 0, false},
		{"rollback", "Rollback…", "Puts back the version on the drive before the last update (selected app)", idle && cur != nil && backupInfo(ui.root, cur.app) != nil, false},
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

func section(dc uintptr, x, y, w int, s string) int {
	text(dc, R(x, y, w, S(18)), s, cDim, fontHead, dtLeft)
	return y + S(24)
}

func paintDetails(dc uintptr, r *row, box rect) {
	x, y, w := int(box.L), int(box.T), box.w()
	title := "Studio Toolbar for " + r.app.Label
	if r.app.DCC == "" {
		title = "Studio Toolbar · " + r.app.Label
	}
	text(dc, R(x, y, w, S(26)), title, cFg, fontTitle, dtLeft)
	y += S(30)
	rw := textWidth(dc, r.app.Repo, fontUI)
	rr := R(x, y, imin(rw, w), S(20))
	addHit(rr, "repo", "Open on GitHub", true)
	rc := cAccent
	if ui.hover == "repo" {
		rc = rgb(120, 225, 245)
	}
	text(dc, rr, r.app.Repo, rc, fontUI, dtLeft)
	y += S(22)
	lines := []string{"Drive  " + appDir(ui.root, r.app)}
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
		lines = append(lines, s)
	} else {
		lines = append(lines, "Not on the drive yet")
	}
	if b := backupInfo(ui.root, r.app); b != nil {
		lines = append(lines, "Rollback available: back to "+orDash(b.From))
	}
	for _, l := range lines {
		y += textWrap(dc, R(x, y, w, S(400)), l, cMuted, fontUI, true) + S(3)
	}
	y += S(14)
	y = section(dc, x, y, w, "THIS PC")
	if r.app.DCC == "" {
		y += textWrap(dc, R(x, y, w, S(200)), "Nothing to hook — the toolbars read it from the drive", cDim, fontUI, true)
	} else if tl := ui.targets[r.app.DCC]; len(tl) == 0 {
		y += textWrap(dc, R(x, y, w, S(200)), r.app.Label+" isn't installed on this PC", cDim, fontUI, true)
	} else {
		for _, t := range tl {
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
			text(dc, R(x, y, S(16), S(20)), sym, c, fontBold, dtLeft)
			lbl := t.Label
			if note != "" {
				lbl += "  ·  " + note
			}
			y += textWrap(dc, R(x+S(18), y+S(1), w-S(18), S(200)), lbl, cFg, fontUI, true)
			y += textWrap(dc, R(x+S(18), y, w-S(18), S(200)), t.Path, cDim, fontSmall, true) + S(6)
		}
	}
	y += S(12)
	y = section(dc, x, y, w, "WHAT'S NEW")
	notes := "Check GitHub to see the latest version."
	nc := cDim
	switch {
	case r.remote != nil:
		notes, nc = r.remote.Version+"\n\n"+plainNotesPortable(r.remote.Notes), cFg
	case r.rerr != "":
		notes, nc = "Can't reach GitHub: "+r.rerr+"\n\nUse Install from ZIP… with a ZIP downloaded on another machine.", cWarn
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
		mm.MinTrack = point{int32(S(880)), int32(S(560))}
		return 0
	case 0x02E0: // WM_DPICHANGED
		dpi = int(w & 0xFFFF)
		makeFonts()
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
		if ui.detailsRect.in(p) && ui.notesMax > 0 {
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
				ui.notesScroll = 0
			}
		case 0x28: // down
			if ui.sel < len(ui.rows)-1 {
				ui.sel++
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
		if ui.busy && !ask(h, "Studio Toolbar Installer", "Still working — close anyway?\n\nAn update stopped halfway can be finished by running it again.") {
			return 0
		}
	case 0x0002: // WM_DESTROY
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
		Cursor: call(user, "LoadCursorW", 0, 32512), Bg: 0, Class: u("StudioToolbarInstaller")}
	cls.Size = uint32(unsafe.Sizeof(cls))
	call(user, "RegisterClassExW", ptr(&cls))
	if d := call(user, "GetDpiForSystem"); d != 0 {
		dpi = int(d)
	}
	ui.root, ui.env = uiRoot, defaultEnv()
	if ui.root == "" {
		ui.root = currentRoot()
	}
	for i := range Apps {
		ui.rows = append(ui.rows, &row{app: &Apps[i]})
	}
	ui.sel = 1
	ui.hwnd = call(user, "CreateWindowExW", 0, u("StudioToolbarInstaller"), u("Studio Toolbar Installer"),
		0x00CF0000, 0x80000000, 0x80000000, n(S(1120)), n(S(680)), 0, 0, inst, 0)
	if d := call(user, "GetDpiForWindow", ui.hwnd); d != 0 && int(d) != dpi {
		dpi = int(d)
		call(user, "SetWindowPos", ui.hwnd, 0, 0, 0, n(S(1120)), n(S(680)), 0x16)
	}
	makeFonts()
	dark := int32(1)
	call(dwm, "DwmSetWindowAttribute", ui.hwnd, 20, ptr(&dark), 4)
	refreshLocal()
	ui.status, ui.statusCol = "Studio drive  "+ui.root, cMuted
	call(user, "ShowWindow", ui.hwnd, 5)
	call(user, "UpdateWindow", ui.hwnd)
	if os.Getenv("STINSTALLER_OFFLINE") == "" {
		checkGitHub()
	}
	var mm msg
	for call(user, "GetMessageW", ptr(&mm), 0, 0, 0) > 0 {
		call(user, "TranslateMessage", ptr(&mm))
		call(user, "DispatchMessageW", ptr(&mm))
	}
}
