package main

import (
	"regexp"
	"strconv"
	"strings"
)

var verRe = regexp.MustCompile(`^v?(\d+(?:\.\d+)*)(.*)$`)
var digitStart = regexp.MustCompile(`^\d`)
var commitRe = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

type vkey struct {
	nums  [6]int
	final int
	rest  string
}

func versionKey(v string) (vkey, bool) {
	m := verRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(v)))
	if m == nil {
		return vkey{}, false
	}
	var k vkey
	for i, p := range strings.Split(m[1], ".") {
		if i < 6 {
			k.nums[i], _ = strconv.Atoi(p)
		}
	}
	k.rest = strings.TrimLeft(m[2], "-._")
	if k.rest == "" {
		k.final = 1
	}
	return k, true
}

// isNewer: available newer than current? ("" / "?" current = always). Commits (not numbers):
// different = newer. A final release is newer than its betas (1.0.0 > 1.0.0b1).
func isNewer(available, current string) bool {
	if current == "" || current == "?" {
		return true
	}
	// a commit (shared library) that starts with digits must not be read as a number: 3abc123 after 7def456
	if commitRe.MatchString(available) || commitRe.MatchString(current) {
		return available != current
	}
	if !digitStart.MatchString(available) || !digitStart.MatchString(current) {
		return available != current
	}
	a, _ := versionKey(available)
	c, _ := versionKey(current)
	for i := range a.nums {
		if a.nums[i] != c.nums[i] {
			return a.nums[i] > c.nums[i]
		}
	}
	if a.final != c.final {
		return a.final > c.final
	}
	return a.rest > c.rest
}
