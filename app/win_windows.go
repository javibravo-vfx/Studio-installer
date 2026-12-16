package main

// Win32 / GDI helpers, in the style of Photo Lite Fast (no dependencies).

import (
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user   = syscall.NewLazyDLL("user32.dll")
	gdi    = syscall.NewLazyDLL("gdi32.dll")
	kernel = syscall.NewLazyDLL("kernel32.dll")
	dwm    = syscall.NewLazyDLL("dwmapi.dll")
	comdlg = syscall.NewLazyDLL("comdlg32.dll")
	shell  = syscall.NewLazyDLL("shell32.dll")
	ole    = syscall.NewLazyDLL("ole32.dll")
)

var procs = map[string]*syscall.LazyProc{}

func call(d *syscall.LazyDLL, name string, a ...uintptr) uintptr {
	key := d.Name + "!" + name
	p, ok := procs[key]
	if !ok {
		p = d.NewProc(name)
		procs[key] = p
	}
	r, _, _ := p.Call(a...)
	return r
}

var keep [512]unsafe.Pointer
var keepI uint16

// ptr keeps the pointee alive until a few hundred calls later (enough for the call using it).
func ptr[T any](p *T) uintptr {
	keep[keepI%512] = unsafe.Pointer(p)
	keepI++
	return uintptr(unsafe.Pointer(p))
}

func u(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return ptr(p) }
func n(v int) uintptr    { return uintptr(int64(v)) }
func rgb(r, g, b int) uintptr {
	return uintptr(r | g<<8 | b<<16)
}

var dpi = 96

func S(v int) int { return (v*dpi + 48) / 96 }

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }

func R(x, y, w, h int) rect    { return rect{int32(x), int32(y), int32(x + w), int32(y + h)} }
func (r rect) w() int          { return int(r.R - r.L) }
func (r rect) h() int          { return int(r.B - r.T) }
func (r rect) in(p point) bool { return p.X >= r.L && p.X < r.R && p.Y >= r.T && p.Y < r.B }
func xy(l uintptr) point       { return point{int32(int16(l & 0xFFFF)), int32(int16((l >> 16) & 0xFFFF))} }
func imax(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func imin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Photo Lite Fast palette
var (
	cBg     = rgb(24, 24, 24)
	cBar    = rgb(32, 32, 32)
	cPanel  = rgb(28, 28, 28)
	cLine   = rgb(58, 58, 58)
	cLine2  = rgb(40, 40, 40)
	cFg     = rgb(242, 242, 242)
	cMuted  = rgb(164, 164, 164)
	cDim    = rgb(110, 110, 110)
	cAccent = rgb(36, 199, 230)
	cActive = rgb(31, 57, 65)
	cHover  = rgb(43, 43, 46)
	cSel    = rgb(36, 40, 43)
	cOK     = rgb(112, 190, 120)
	cWarn   = rgb(222, 180, 74)
	cErr    = rgb(232, 96, 96)
	cNew    = rgb(244, 196, 67)
	cOff    = rgb(100, 100, 100)
)

func fill(dc uintptr, r rect, c uintptr) {
	if r.w() <= 0 || r.h() <= 0 {
		return
	}
	b := call(gdi, "CreateSolidBrush", c)
	call(user, "FillRect", dc, ptr(&r), b)
	call(gdi, "DeleteObject", b)
}

func frame(dc uintptr, r rect, c uintptr) {
	b := call(gdi, "CreateSolidBrush", c)
	call(user, "FrameRect", dc, ptr(&r), b)
	call(gdi, "DeleteObject", b)
}

// roundBox: rounded rectangle filled with f (or none when f < 0) and outlined with s (or none).
func roundBox(dc uintptr, r rect, f, s int64, rad int) {
	var pen, brush uintptr
	if s >= 0 {
		pen = call(gdi, "CreatePen", 0, 1, uintptr(s))
	} else {
		pen = call(gdi, "GetStockObject", 8) // NULL_PEN
	}
	if f >= 0 {
		brush = call(gdi, "CreateSolidBrush", uintptr(f))
	} else {
		brush = call(gdi, "GetStockObject", 5) // NULL_BRUSH
	}
	op := call(gdi, "SelectObject", dc, pen)
	ob := call(gdi, "SelectObject", dc, brush)
	call(gdi, "RoundRect", dc, n(int(r.L)), n(int(r.T)), n(int(r.R)), n(int(r.B)), n(S(rad)), n(S(rad)))
	call(gdi, "SelectObject", dc, op)
	call(gdi, "SelectObject", dc, ob)
	if s >= 0 {
		call(gdi, "DeleteObject", pen)
	}
	if f >= 0 {
		call(gdi, "DeleteObject", brush)
	}
}

const (
	dtLeft     = 0
	dtCenter   = 1
	dtRight    = 2
	dtVCenter  = 4
	dtWord     = 0x10
	dtSingle   = 0x20
	dtCalc     = 0x400
	dtNoPrefix = 0x800
	dtEndEll   = 0x8000
	dtPathEll  = 0x4000
)

func text(dc uintptr, r rect, s string, c, ft uintptr, align uintptr) {
	if r.w() <= 0 || r.h() <= 0 || s == "" {
		return
	}
	call(gdi, "SelectObject", dc, ft)
	call(gdi, "SetTextColor", dc, c)
	call(gdi, "SetBkMode", dc, 1)
	call(user, "DrawTextW", dc, u(s), n(-1), ptr(&r), align|dtSingle|dtVCenter|dtEndEll|dtNoPrefix)
}

// textWrap draws wrapped text and returns its height.
func textWrap(dc uintptr, r rect, s string, c, ft uintptr, draw bool) int {
	if s == "" {
		return 0
	}
	call(gdi, "SelectObject", dc, ft)
	call(gdi, "SetTextColor", dc, c)
	call(gdi, "SetBkMode", dc, 1)
	m := r
	call(user, "DrawTextW", dc, u(s), n(-1), ptr(&m), dtWord|dtCalc|dtNoPrefix)
	if draw {
		call(user, "DrawTextW", dc, u(s), n(-1), ptr(&r), dtWord|dtNoPrefix)
	}
	return m.h()
}

func textWidth(dc uintptr, s string, ft uintptr) int {
	call(gdi, "SelectObject", dc, ft)
	var r rect
	call(user, "DrawTextW", dc, u(s), n(-1), ptr(&r), dtSingle|dtCalc|dtNoPrefix)
	return r.w()
}

func line(dc uintptr, c uintptr, th int, ps ...point) {
	if len(ps) < 2 {
		return
	}
	pen := call(gdi, "CreatePen", 0, n(imax(1, S(th))), c)
	old := call(gdi, "SelectObject", dc, pen)
	call(gdi, "MoveToEx", dc, n(int(ps[0].X)), n(int(ps[0].Y)), 0)
	for _, p := range ps[1:] {
		call(gdi, "LineTo", dc, n(int(p.X)), n(int(p.Y)))
	}
	call(gdi, "SelectObject", dc, old)
	call(gdi, "DeleteObject", pen)
}

var fontUI, fontBold, fontTitle, fontSmall, fontHead uintptr

func makeFonts() {
	for _, f := range []uintptr{fontUI, fontBold, fontTitle, fontSmall, fontHead} {
		if f != 0 {
			call(gdi, "DeleteObject", f)
		}
	}
	mk := func(h, w int) uintptr {
		return call(gdi, "CreateFontW", n(-S(h)), 0, 0, 0, n(w), 0, 0, 0, 1, 0, 0, 5, 0, u("Segoe UI"))
	}
	fontUI = mk(12, 400)
	fontBold = mk(12, 600)
	fontTitle = mk(16, 600)
	fontSmall = mk(11, 400)
	fontHead = mk(10, 700)
}

// logo: the Studio Toolbar box with a yellow arrow down (install), size s px, top-left x,y.
func logo(dc uintptr, x, y, s int) {
	f := func(v float64) int32 { return int32(float64(s) * v / 256) }
	p := func(a, b float64) point { return point{int32(x) + f(a), int32(y) + f(b)} }
	th := imax(1, s*15/256)
	pen := func(c uintptr, ps ...point) {
		pn := call(gdi, "CreatePen", 0, n(th), c)
		o := call(gdi, "SelectObject", dc, pn)
		call(gdi, "MoveToEx", dc, n(int(ps[0].X)), n(int(ps[0].Y)), 0)
		for _, q := range ps[1:] {
			call(gdi, "LineTo", dc, n(int(q.X)), n(int(q.Y)))
		}
		call(gdi, "SelectObject", dc, o)
		call(gdi, "DeleteObject", pn)
	}
	grey, light, yellow := rgb(110, 110, 110), rgb(189, 189, 189), rgb(244, 196, 67)
	pn := call(gdi, "CreatePen", 0, n(th), grey)
	o := call(gdi, "SelectObject", dc, pn)
	ob := call(gdi, "SelectObject", dc, call(gdi, "GetStockObject", 5))
	call(gdi, "RoundRect", dc, n(x+int(f(9))), n(y+int(f(49))), n(x+int(f(247))), n(y+int(f(224))), n(int(f(36))), n(int(f(36))))
	call(gdi, "SelectObject", dc, o)
	call(gdi, "SelectObject", dc, ob)
	call(gdi, "DeleteObject", pn)
	pen(grey, p(9, 98), p(247, 98))
	pen(yellow, p(128, 122), p(128, 186))
	pen(yellow, p(100, 160), p(128, 188), p(156, 160))
	pen(light, p(84, 204), p(172, 204))
}

func checkMark(dc uintptr, r rect, c uintptr) {
	x, y, w := int(r.L), int(r.T), r.w()
	line(dc, c, 2, point{int32(x + w*22/100), int32(y + w*52/100)}, point{int32(x + w*42/100), int32(y + w*72/100)},
		point{int32(x + w*78/100), int32(y + w*30/100)})
}

// ── dialogs ──────────────────────────────────────────────────────────────────
//
// A native dialog runs its own message loop: while it is open our window keeps painting, and
// painting cycles the short-lived ptr()/u() pins. Everything a dialog points to is therefore kept
// in locals and held with runtime.KeepAlive until the dialog returns (Locate… crashed without it).

func wstr(s string) []uint16 { w, _ := syscall.UTF16FromString(s); return w }

// dlgPin: what an open dialog points to. Storing it here also puts it on the heap: a struct on
// the goroutine's stack could move while the dialog's loop calls back into our window procedure.
var dlgPin []any

func ask(h uintptr, title, msg string) bool {
	t, m := wstr(title), wstr(msg)
	dlgPin = []any{t, m}
	r := call(user, "MessageBoxW", h, uintptr(unsafe.Pointer(&m[0])), uintptr(unsafe.Pointer(&t[0])), 0x4|0x20)
	runtime.KeepAlive(t)
	runtime.KeepAlive(m)
	return r == 6 // MB_YESNO|MB_ICONQUESTION → IDYES
}

func tell(h uintptr, title, msg string) {
	t, m := wstr(title), wstr(msg)
	dlgPin = []any{t, m}
	call(user, "MessageBoxW", h, uintptr(unsafe.Pointer(&m[0])), uintptr(unsafe.Pointer(&t[0])), 0x40)
	runtime.KeepAlive(t)
	runtime.KeepAlive(m)
}

type browseInfo struct {
	Owner, Root, Display, Title uintptr
	Flags                       uint32
	Fn, Param                   uintptr
	Image                       int32
}

// pickFolder: the modern Explorer dialog (IFileOpenDialog, folders), like the Open dialog of
// Locate…; the old tree dialog only if COM can't give it.
func pickFolder(h uintptr, title, start string) string {
	if p, ok := pickFolderModern(h, title, start); ok {
		return p
	}
	call(ole, "CoInitializeEx", 0, 2)
	buf := make([]uint16, 260)
	t := wstr(title)
	bi := &browseInfo{Owner: h, Display: uintptr(unsafe.Pointer(&buf[0])), Title: uintptr(unsafe.Pointer(&t[0])), Flags: 0x41 | 0x200}
	dlgPin = []any{bi, buf, t}
	pidl := call(shell, "SHBrowseForFolderW", uintptr(unsafe.Pointer(bi)))
	runtime.KeepAlive(bi)
	runtime.KeepAlive(t)
	runtime.KeepAlive(buf)
	if pidl == 0 {
		return ""
	}
	out := make([]uint16, 32768)
	call(shell, "SHGetPathFromIDListEx", pidl, uintptr(unsafe.Pointer(&out[0])), 32768, 0)
	call(ole, "CoTaskMemFree", pidl)
	return syscall.UTF16ToString(out)
}

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	clsidFileOpenDialog = &guid{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidFileOpenDialog   = &guid{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidShellItem        = &guid{0x43826D1E, 0xE718, 0x42EE, [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

// comCall: method n of a COM object's vtable.
func comCall(obj uintptr, n int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(n)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

// pickFolderModern: ok=false when the dialog isn't available (then the old one is used);
// ok=true with "" when the user cancelled.
func pickFolderModern(h uintptr, title, start string) (string, bool) {
	call(ole, "CoInitializeEx", 0, 2) // apartment-threaded, on the window thread
	var dlg uintptr
	if r := call(ole, "CoCreateInstance", uintptr(unsafe.Pointer(clsidFileOpenDialog)), 0, 1|4,
		uintptr(unsafe.Pointer(iidFileOpenDialog)), uintptr(unsafe.Pointer(&dlg))); r != 0 || dlg == 0 {
		return "", false
	}
	defer comCall(dlg, 2) // Release
	var opts uint32
	comCall(dlg, 10, uintptr(unsafe.Pointer(&opts))) // GetOptions
	comCall(dlg, 9, uintptr(opts|0x20|0x40|0x800))   // SetOptions: PICKFOLDERS | FORCEFILESYSTEM | PATHMUSTEXIST
	t := wstr(title)
	dlgPin = []any{t}
	comCall(dlg, 17, uintptr(unsafe.Pointer(&t[0]))) // SetTitle
	for d := start; d != "" && d != filepath.Dir(d); d = filepath.Dir(d) {
		if isDir(d) {
			w := wstr(d)
			var item uintptr
			if call(shell, "SHCreateItemFromParsingName", uintptr(unsafe.Pointer(&w[0])), 0,
				uintptr(unsafe.Pointer(iidShellItem)), uintptr(unsafe.Pointer(&item))) == 0 && item != 0 {
				comCall(dlg, 12, item) // SetFolder
				comCall(item, 2)
			}
			break
		}
	}
	hr := comCall(dlg, 3, h) // Show
	runtime.KeepAlive(t)
	if hr != 0 {
		return "", true // cancelled
	}
	var item uintptr
	if comCall(dlg, 20, uintptr(unsafe.Pointer(&item))) != 0 || item == 0 { // GetResult
		return "", true
	}
	defer comCall(item, 2)
	var p *uint16
	if comCall(item, 5, 0x80058000, uintptr(unsafe.Pointer(&p))) != 0 || p == nil { // GetDisplayName(FILESYSPATH)
		return "", true
	}
	defer call(ole, "CoTaskMemFree", uintptr(unsafe.Pointer(p)))
	return syscall.UTF16ToString((*[32768]uint16)(unsafe.Pointer(p))[:]), true
}

type openFileName struct {
	Size                                         uint32
	Owner, Instance, Filter, Custom              uintptr
	MaxCustom, FilterIndex                       uint32
	File                                         uintptr
	MaxFile                                      uint32
	FileTitle                                    uintptr
	MaxFileTitle                                 uint32
	InitialDir, Title                            uintptr
	Flags                                        uint32
	FileOffset, FileExtension                    uint16
	DefExt, CustomData, Hook, Template, Reserved uintptr
	Reserved2, FlagsEx                           uint32
}

// openFile: the Open dialog; filter is "label\x00pattern\x00…". Returns the selected path(s).
func openFile(h uintptr, title, filter, dir string, multi bool) []string {
	buf := make([]uint16, 65536)
	f, _ := syscall.UTF16FromString(strings.TrimRight(filter, "\x00"))
	f = append(f, 0) // double NUL at the end
	t, d := wstr(title), wstr(dir)
	o := &openFileName{Owner: h, Filter: uintptr(unsafe.Pointer(&f[0])), File: uintptr(unsafe.Pointer(&buf[0])),
		MaxFile: uint32(len(buf)), Title: uintptr(unsafe.Pointer(&t[0])), InitialDir: uintptr(unsafe.Pointer(&d[0])),
		Flags: 0x80000 | 0x1000 | 0x800 | 0x02000000} // explorer, file must exist, path must exist, no recent
	if multi {
		o.Flags |= 0x200
	}
	o.Size = uint32(unsafe.Sizeof(*o))
	dlgPin = []any{o, buf, f, t, d}
	r := call(comdlg, "GetOpenFileNameW", uintptr(unsafe.Pointer(o)))
	runtime.KeepAlive(o)
	runtime.KeepAlive(f)
	runtime.KeepAlive(t)
	runtime.KeepAlive(d)
	if r == 0 {
		return nil
	}
	var parts []string
	start := 0
	for i, c := range buf {
		if c == 0 {
			if i == start {
				break
			}
			parts = append(parts, syscall.UTF16ToString(buf[start:i]))
			start = i + 1
		}
	}
	if len(parts) <= 1 {
		return parts
	}
	var out []string
	for _, p := range parts[1:] {
		out = append(out, parts[0]+`\`+p)
	}
	return out
}

// pickZips: release ZIPs, filtered by pattern first (e.g. VFXExplorer_*_Windows_x64_Portable.zip).
func pickZips(h uintptr, dir, label, pattern string) []string {
	return openFile(h, "Install from a file", label+"\x00"+pattern+"\x00ZIP (*.zip)\x00*.zip\x00", dir, false)
}

// pickExe: one file, the exe named name.
func pickExe(h uintptr, title, name, dir string) string {
	r := openFile(h, title, name+"\x00"+name+"\x00Programs (*.exe)\x00*.exe\x00", dir, false)
	if len(r) == 0 {
		return ""
	}
	return r[0]
}

// popupMenu: a native menu at x, y (screen); items "" = separator, "*text" = checked,
// "-text" = greyed. Returns the 1-based index of the chosen item, 0 if none.
func popupMenu(h uintptr, x, y int, items []string) int {
	m := call(user, "CreatePopupMenu")
	defer call(user, "DestroyMenu", m)
	var pins []any
	for i, it := range items {
		if it == "" {
			call(user, "AppendMenuW", m, 0x800, 0, 0)
			continue
		}
		flags := uintptr(0)
		switch it[0] {
		case '*':
			flags, it = 0x8, it[1:]
		case '-':
			flags, it = 0x1, it[1:]
		}
		w := wstr(it)
		pins = append(pins, w)
		call(user, "AppendMenuW", m, flags, uintptr(i+1), uintptr(unsafe.Pointer(&w[0])))
	}
	dlgPin = pins
	call(user, "SetForegroundWindow", h)
	r := call(user, "TrackPopupMenu", m, 0x100|0x8, n(x), n(y), 0, h, 0) // RETURNCMD | RIGHTALIGN
	runtime.KeepAlive(pins)
	return int(r)
}

func openURL(url string) {
	call(shell, "ShellExecuteW", 0, u("open"), u(url), 0, 0, 1)
}

type lazyDLL struct{ d *syscall.LazyDLL }

func syscallDLL(name string) lazyDLL { return lazyDLL{syscall.NewLazyDLL(name)} }

func (l lazyDLL) call(name string, a ...uintptr) uintptr { return call(l.d, name, a...) }
