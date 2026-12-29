package main

import (
	"path/filepath"
	"testing"
)

func TestFitWindow(t *testing.T) {
	for _, c := range []struct {
		name             string
		s                WindowState
		l, t, r, b, dpi  int
		x, y, w, h       int
	}{
		{"as it was left", WindowState{X: 300, Y: 120, W: 1500, H: 1100, DPI: 96}, 0, 0, 2560, 1400, 96, 300, 120, 1500, 1100},
		{"second monitor", WindowState{X: 2700, Y: 50, W: 1500, H: 1000, DPI: 96}, 2560, 0, 5120, 1400, 96, 2700, 50, 1500, 1000},
		{"monitor on the left", WindowState{X: -1800, Y: 50, W: 1500, H: 1000, DPI: 96}, -1920, 0, 0, 1040, 96, -1800, 40, 1500, 1000},
		{"its monitor was unplugged", WindowState{X: 2700, Y: 50, W: 1500, H: 1000, DPI: 96}, 0, 0, 2560, 1400, 96, 1060, 50, 1500, 1000},
		{"a smaller screen", WindowState{X: 100, Y: 100, W: 2400, H: 1300, DPI: 96}, 0, 0, 1920, 1040, 96, 0, 0, 1920, 1040},
		{"another scale", WindowState{X: 100, Y: 100, W: 1200, H: 800, DPI: 96}, 0, 0, 3840, 2100, 144, 100, 100, 1800, 1200},
	} {
		x, y, w, h := fitWindow(c.s, c.l, c.t, c.r, c.b, c.dpi)
		if x != c.x || y != c.y || w != c.w || h != c.h {
			t.Errorf("%s: %d,%d %dx%d, want %d,%d %dx%d", c.name, x, y, w, h, c.x, c.y, c.w, c.h)
		}
	}
}

func TestWindowKeepsOtherSettings(t *testing.T) {
	old := settingsPath
	defer func() { settingsPath = old }()
	settingsPath = filepath.Join(t.TempDir(), "installer.json")
	saveSettings(Settings{Root: "T:\\x", SkipHooks: []string{"max:2025"}})
	st := loadSettings()
	if st.Window != nil {
		t.Fatal("a window nobody saved")
	}
	st.Window = &WindowState{X: 1, Y: 2, W: 1500, H: 1000, DPI: 96, Maximized: true}
	saveSettings(st)
	setHookSkipped("max", "2026", true)
	st = loadSettings()
	if st.Root != "T:\\x" || len(st.SkipHooks) != 2 || st.Window == nil || *st.Window != (WindowState{1, 2, 1500, 1000, 96, true}) {
		t.Fatalf("%+v %+v", st, st.Window)
	}
	loadAppPaths()
	skipHooks = map[string]bool{}
}
