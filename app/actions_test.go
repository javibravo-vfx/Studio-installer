package main

import (
	"errors"
	"testing"
)

func TestJobs(t *testing.T) {
	pub, paid := &App{Key: "max", Label: "Max"}, &App{Key: "x", Label: "X", Paid: true}
	in, r1, r2 := &Installed{Version: "1.0.0"}, &Remote{Version: "1.0.0"}, &Remote{Version: "1.1.0"}
	for _, c := range []struct {
		a    *App
		in   *Installed
		r    *Remote
		want jobKind
	}{
		{pub, nil, r1, jobInstall}, {paid, nil, r1, jobInstall}, {pub, in, r2, jobUpdate}, {paid, in, r2, jobUpdate},
		{pub, in, r1, jobReinstall}, {paid, in, r1, jobReinstall}, {pub, &Installed{Version: "2.0.0"}, r1, jobNone}, {pub, nil, nil, jobNone},
		{&App{Disabled: true}, nil, r1, jobNone},
	} {
		if g := jobOf(c.a, c.in, c.r); g != c.want {
			t.Errorf("%+v %v %v: %d, want %d", c.a, c.in, c.r, g, c.want)
		}
	}
	for want, k := range map[string][]jobKind{
		"Install  ·  1":          {jobInstall},
		"Update  ·  2":           {jobUpdate, jobUpdate},
		"Install + update  ·  2": {jobInstall, jobUpdate},
		"Reinstall  ·  1":        {jobReinstall},
		"Install / Update":       nil,
	} {
		if g, _ := jobLabel(k); g != want {
			t.Errorf("label %q, want %q", g, want)
		}
	}
	if p := pickJobs([]jobKind{jobReinstall, jobInstall, jobNone, jobUpdate}); len(p) != 2 || p[0] != 1 || p[1] != 3 {
		t.Error("up to date ones must be left alone", p)
	}
	if p := pickJobs([]jobKind{jobReinstall, jobNone}); len(p) != 1 || p[0] != 0 {
		t.Error("reinstall", p)
	}
	got := doneText([]updRes{{pub, &Report{Version: "2", Previous: "1"}, nil}, {paid, &Report{Version: "3"}, nil}, {pub, nil, errors.New("x")}})
	if got != "Installed X 3  ·  Updated Max 2" {
		t.Error(got)
	}
}
