package main

import (
	"os/exec"
	"syscall"
)

// hideWindow: no console window flashing for curl.exe / blender.exe.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
