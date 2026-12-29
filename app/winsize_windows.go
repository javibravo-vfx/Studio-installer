package main

import "unsafe"

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}

type windowPlacement struct {
	Length, Flags, ShowCmd uint32
	Min, Max               point
	Normal                 rect
}

func monitorOf(hwnd uintptr) monitorInfo {
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	call(user, "GetMonitorInfoW", call(user, "MonitorFromWindow", hwnd, 2), ptr(&mi)) // the nearest one
	return mi
}

// saveWindow keeps the size and the place. Maximized or minimized: the ones it goes back to.
func saveWindow(hwnd uintptr) {
	pl := windowPlacement{}
	pl.Length = uint32(unsafe.Sizeof(pl))
	if call(user, "GetWindowPlacement", hwnd, ptr(&pl)) == 0 {
		return
	}
	max := pl.ShowCmd == 3 || (pl.ShowCmd == 2 && pl.Flags&2 != 0)
	r := pl.Normal
	if pl.ShowCmd == 1 {
		call(user, "GetWindowRect", hwnd, ptr(&r))
	} else { // Normal counts from the work area
		mi := monitorOf(hwnd)
		dx, dy := mi.Work.L-mi.Monitor.L, mi.Work.T-mi.Monitor.T
		r = rect{r.L + dx, r.T + dy, r.R + dx, r.B + dy}
	}
	if r.w() < 100 || r.h() < 100 {
		return
	}
	st := loadSettings()
	now := WindowState{X: int(r.L), Y: int(r.T), W: r.w(), H: r.h(), DPI: dpi, Maximized: max}
	if st.Window != nil && *st.Window == now {
		return
	}
	st.Window = &now
	saveSettings(st)
}

// restoreWindow puts the hidden window as it was left. Returns how to show it.
func restoreWindow(hwnd uintptr) uintptr {
	st := loadSettings().Window
	if st == nil || st.W < 100 || st.H < 100 {
		return 5 // SW_SHOW
	}
	// first to its monitor (which can have another DPI: WM_DPICHANGED), then its size there
	call(user, "SetWindowPos", hwnd, 0, n(st.X), n(st.Y), n(st.W), n(st.H), 0x14)
	if d := call(user, "GetDpiForWindow", hwnd); d != 0 {
		dpi = int(d)
	}
	wk := monitorOf(hwnd).Work
	x, y, w, h := fitWindow(*st, int(wk.L), int(wk.T), int(wk.R), int(wk.B), dpi)
	call(user, "SetWindowPos", hwnd, 0, n(x), n(y), n(w), n(h), 0x14)
	if st.Maximized {
		return 3 // SW_SHOWMAXIMIZED
	}
	return 5
}
