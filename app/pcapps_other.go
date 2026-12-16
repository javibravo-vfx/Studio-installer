//go:build !windows

package main

func exeVersion(path string) string         { return "" }
func fileInUse(path string) bool            { return false }
func makeShortcut(lnk, target string) error { return nil }
