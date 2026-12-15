package main

import "strings"

// plainNotesPortable: release notes (Markdown) as plain text — bullets, no ** or `, the lines of
// a paragraph / bullet joined (the CHANGELOG wraps them), and no Install / Download section
// (the installer does that part).
func plainNotesPortable(md string) string {
	var out []string
	skip := false
	for _, l := range strings.Split(strings.ReplaceAll(md, "\r", ""), "\n") {
		t := strings.TrimRight(l, " ")
		ind := len(t) - len(strings.TrimLeft(t, " "))
		t = strings.TrimLeft(t, " ")
		if strings.HasPrefix(t, "#") {
			h := strings.ToLower(strings.TrimSpace(strings.TrimLeft(t, "#")))
			skip = strings.HasPrefix(h, "install") || strings.HasPrefix(h, "download")
			if skip {
				continue
			}
			out = append(out, "", strings.ToUpper(h))
			continue
		}
		if skip {
			continue
		}
		for _, m := range []string{"**", "`"} {
			t = strings.ReplaceAll(t, m, "")
		}
		switch {
		case t == "":
			out = append(out, "")
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* "):
			out = append(out, strings.Repeat("     ", ind/2)+"•  "+t[2:])
		case len(out) > 0 && out[len(out)-1] != "":
			out[len(out)-1] += " " + t // a wrapped line: same paragraph / bullet
		default:
			out = append(out, t)
		}
	}
	s := strings.Join(out, "\n")
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return strings.TrimSpace(s)
}
