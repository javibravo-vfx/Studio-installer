package main

import "strings"

// plainNotesPortable: release notes (Markdown) as plain text — bullets, no ** or `.
func plainNotesPortable(md string) string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(md, "\r", ""), "\n") {
		t := strings.TrimRight(l, " ")
		ind := len(t) - len(strings.TrimLeft(t, " "))
		t = strings.TrimLeft(t, " ")
		switch {
		case strings.HasPrefix(t, "## ") || strings.HasPrefix(t, "# "):
			t = strings.ToUpper(strings.TrimLeft(t, "# "))
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* "):
			t = strings.Repeat("    ", ind/2) + "•  " + t[2:]
		}
		for _, m := range []string{"**", "`"} {
			t = strings.ReplaceAll(t, m, "")
		}
		out = append(out, t)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
