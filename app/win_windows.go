package main

// Win32 / GDI helpers, in the style of Photo Lite Fast (no dependencies).

import (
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

func ask(h uintptr, title, msg string) bool {
	return call(user, "MessageBoxW", h, u(msg), u(title), 0x4|0x20) == 6 // MB_YESNO|MB_ICONQUESTION → IDYES
}

func tell(h uintptr, title, msg string) {
	call(user, "MessageBoxW", h, u(msg), u(title), 0x40)
}

type browseInfo struct {
	Owner, Root, Display, Title uintptr
	Flags                       uint32
	Fn, Param                   uintptr
	Image                       int32
}

func pickFolder(h uintptr, title string) string {
	call(ole, "CoInitializeEx", 0, 2)
	buf := make([]uint16, 260)
	bi := browseInfo{Owner: h, Display: uintptr(unsafe.Pointer(&buf[0])), Title: u(title), Flags: 0x41 | 0x200}
	pidl := call(shell, "SHBrowseForFolderW", ptr(&bi))
	if pidl == 0 {
		return ""
	}
	out := make([]uint16, 32768)
	call(shell, "SHGetPathFromIDListEx", pidl, uintptr(unsafe.Pointer(&out[0])), 32768, 0)
	call(ole, "CoTaskMemFree", pidl)
	return syscall.UTF16ToString(out)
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

// pickZips: release ZIPs, filtered by pattern first (e.g. VFXExplorer_*_Windows_x64_Portable.zip).
func pickZips(h uintptr, dir, label, pattern string) []string {
	buf := make([]uint16, 65536)
	filter := syscall.StringToUTF16(label + "\x00" + pattern + "\x00ZIP (*.zip)\x00*.zip\x00\x00")
	o := openFileName{Owner: h, Filter: uintptr(unsafe.Pointer(&filter[0])), File: uintptr(unsafe.Pointer(&buf[0])),
		MaxFile: uint32(len(buf)), Title: u("Install from a file"), InitialDir: u(dir),
		Flags: 0x80000 | 0x1000 | 0x800 | 0x02000000} // explorer, file must exist, path must exist, no recent
	o.Size = uint32(unsafe.Sizeof(o))
	if call(comdlg, "GetOpenFileNameW", ptr(&o)) == 0 {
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
	if len(parts) == 1 {
		return parts
	}
	var out []string
	for _, f := range parts[1:] {
		out = append(out, parts[0]+`\`+f)
	}
	return out
}

// pickExe: one file, the exe named name.
func pickExe(h uintptr, title, name, dir string) string {
	buf := make([]uint16, 32768)
	filter := syscall.StringToUTF16(name + "\x00" + name + "\x00Programs (*.exe)\x00*.exe\x00\x00")
	o := openFileName{Owner: h, Filter: uintptr(unsafe.Pointer(&filter[0])), File: uintptr(unsafe.Pointer(&buf[0])),
		MaxFile: uint32(len(buf)), Title: u(title), InitialDir: u(dir), Flags: 0x80000 | 0x1000 | 0x800 | 0x02000000}
	o.Size = uint32(unsafe.Sizeof(o))
	if call(comdlg, "GetOpenFileNameW", ptr(&o)) == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func openURL(url string) {
	call(shell, "ShellExecuteW", 0, u("open"), u(url), 0, 0, 1)
}
