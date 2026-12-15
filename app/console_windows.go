package main

import (
	"os"
	"syscall"
)

// attachConsole: the exe is a windowed app; with command-line flags it writes to the console
// that started it (cmd / PowerShell). From a scheduled task there is none: output is dropped and
// everything goes to <drive>\.stinstaller\install.log anyway.
func attachConsole() {
	k := syscall.NewLazyDLL("kernel32.dll")
	if r, _, _ := k.NewProc("AttachConsole").Call(uintptr(^uint32(0))); r == 0 { // ATTACH_PARENT_PROCESS
		return
	}
	name, _ := syscall.UTF16PtrFromString("CONOUT$")
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return
	}
	f := os.NewFile(uintptr(h), "CONOUT$")
	os.Stdout, os.Stderr = f, f
	os.Stdout.WriteString("\r\n")
}
