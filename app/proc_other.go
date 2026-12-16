//go:build !windows

package main

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}

func execCommand(name string, args ...string) *exec.Cmd { return exec.Command(name, args...) }
