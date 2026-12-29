package main

// Size and place of the window, as it was left. Screen pixels, with the DPI they were measured at.

type WindowState struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	W         int  `json:"w"`
	H         int  `json:"h"`
	DPI       int  `json:"dpi"`
	Maximized bool `json:"maximized,omitempty"`
}

// fitWindow: the saved window at this monitor's DPI, inside its work area (l, t, r, b). A monitor that was unplugged or
// has a lower resolution never leaves it out of reach.
func fitWindow(s WindowState, l, t, r, b, dpi int) (x, y, w, h int) {
	w, h = s.W, s.H
	if s.DPI > 0 && dpi > 0 && s.DPI != dpi {
		w, h = (w*dpi+s.DPI/2)/s.DPI, (h*dpi+s.DPI/2)/s.DPI
	}
	inside := func(p, size, lo, hi int) (int, int) {
		if size > hi-lo {
			size = hi - lo
		}
		if p+size > hi {
			p = hi - size
		}
		if p < lo {
			p = lo
		}
		return p, size
	}
	x, w = inside(s.X, w, l, r)
	y, h = inside(s.Y, h, t, b)
	return
}
