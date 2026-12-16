package main

// Antialiased icons: masks rendered from the SVG (app/icons/gear<size>.png, white + alpha) at the
// sizes of 100 / 125 / 150 / 200 % scaling, tinted and drawn with AlphaBlend — GDI alone can't
// antialias. The gear is 3D Lite Fast's (assets/gear.svg).

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/png"
	"unsafe"
)

//go:embed icons/*.png
var iconFS embed.FS

var msimg = syscallDLL("msimg32.dll")

type iconKey struct {
	name string
	size int
	col  uintptr
}

type iconBmp struct {
	dc, bmp, old uintptr
	w, h         int
}

var iconCache = map[iconKey]*iconBmp{}

func loadMask(name string, size int) image.Image {
	for _, s := range []int{size, 22, 28, 33, 44} {
		b, err := iconFS.ReadFile(fmt.Sprintf("icons/%s%d.png", name, s))
		if err != nil {
			continue
		}
		if im, err := png.Decode(bytes.NewReader(b)); err == nil {
			return im
		}
	}
	return nil
}

// iconSize: the mask size for this DPI (22 px at 100 %).
func iconSize() int {
	want := S(22)
	best := 22
	for _, s := range []int{22, 28, 33, 44} {
		if s <= want+1 {
			best = s
		}
	}
	return best
}

type bitmapInfoHeader struct {
	Size                         uint32
	Width, Height                int32
	Planes, BitCount             uint16
	Compression, SizeImage       uint32
	XPelsPerMeter, YPelsPerMeter int32
	ClrUsed, ClrImportant        uint32
}

func iconBitmap(name string, col uintptr) *iconBmp {
	size := iconSize()
	k := iconKey{name, size, col}
	if b, ok := iconCache[k]; ok {
		return b
	}
	im := loadMask(name, size)
	if im == nil {
		return nil
	}
	w, h := im.Bounds().Dx(), im.Bounds().Dy()
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	screen := call(user, "GetDC", 0)
	bmp := call(gdi, "CreateDIBSection", screen, ptr(&bi), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	call(user, "ReleaseDC", 0, screen)
	if bmp == 0 || bits == nil {
		return nil
	}
	px := unsafe.Slice((*byte)(bits), w*h*4)
	cr, cg, cb := uint32(col&0xFF), uint32((col>>8)&0xFF), uint32((col>>16)&0xFF)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			_, _, _, a := im.At(im.Bounds().Min.X+x, im.Bounds().Min.Y+y).RGBA()
			a8 := a >> 8
			i := (y*w + x) * 4
			px[i+0] = byte(cb * a8 / 255) // premultiplied BGRA
			px[i+1] = byte(cg * a8 / 255)
			px[i+2] = byte(cr * a8 / 255)
			px[i+3] = byte(a8)
		}
	}
	mdc := call(gdi, "CreateCompatibleDC", 0)
	old := call(gdi, "SelectObject", mdc, bmp)
	b := &iconBmp{mdc, bmp, old, w, h}
	iconCache[k] = b
	return b
}

// drawIcon: the icon centered in r, in colour col.
func drawIcon(dc uintptr, r rect, name string, col uintptr) {
	b := iconBitmap(name, col)
	if b == nil {
		return
	}
	x, y := int(r.L)+(r.w()-b.w)/2, int(r.T)+(r.h()-b.h)/2
	blend := uintptr(0) | uintptr(0)<<8 | uintptr(255)<<16 | uintptr(1)<<24 // AC_SRC_OVER, alpha 255, AC_SRC_ALPHA
	msimg.call("AlphaBlend", dc, n(x), n(y), n(b.w), n(b.h), b.dc, 0, 0, n(b.w), n(b.h), blend)
}

// resetIcons: after a DPI change.
func resetIcons() {
	for k, b := range iconCache {
		call(gdi, "SelectObject", b.dc, b.old)
		call(gdi, "DeleteObject", b.bmp)
		call(gdi, "DeleteDC", b.dc)
		delete(iconCache, k)
	}
}

// iconButton: an icon-only button like 3D Lite Fast's (.ib): no border, a soft fill on hover.
func iconButton(dc uintptr, r rect, act, icon, tip string, en bool) {
	addHit(r, act, tip, en)
	c := cFg
	if !en {
		c = cOff
	}
	if en && ui.hover == act {
		roundBox(dc, r, int64(cHover), int64(cHover), 5)
	}
	drawIcon(dc, r, icon, c)
}
