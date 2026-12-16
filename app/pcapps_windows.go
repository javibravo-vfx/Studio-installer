package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var modVersion = syscall.NewLazyDLL("version.dll")

// exeVersion: the exe's file version (a.b.c, a trailing .0 dropped), "" when it has none.
func exeVersion(path string) string {
	p, _ := syscall.UTF16PtrFromString(path)
	size, _, _ := modVersion.NewProc("GetFileVersionInfoSizeW").Call(uintptr(unsafe.Pointer(p)), 0)
	if size == 0 {
		return ""
	}
	buf := make([]byte, size)
	if r, _, _ := modVersion.NewProc("GetFileVersionInfoW").Call(uintptr(unsafe.Pointer(p)), 0, size, uintptr(unsafe.Pointer(&buf[0]))); r == 0 {
		return ""
	}
	root, _ := syscall.UTF16PtrFromString(`\`)
	var fi *[13]uint32
	var n uint32
	if r, _, _ := modVersion.NewProc("VerQueryValueW").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(root)),
		uintptr(unsafe.Pointer(&fi)), uintptr(unsafe.Pointer(&n))); r == 0 || fi == nil || fi[0] != 0xFEEF04BD {
		return ""
	}
	ms, ls := fi[2], fi[3]
	v := fmt.Sprintf("%d.%d.%d", ms>>16, ms&0xFFFF, ls>>16)
	if ls&0xFFFF != 0 {
		v += fmt.Sprintf(".%d", ls&0xFFFF)
	}
	if v == "0.0.0" {
		return ""
	}
	return v
}

// fileInUse: the exe is running (Windows won't open a running exe for writing).
func fileInUse(path string) bool {
	if !isFile(path) {
		return false
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err == nil {
		f.Close()
		return false
	}
	var errno syscall.Errno
	return errors.As(err, &errno) && (errno == 32 || errno == 33) // sharing / lock violation
}

// makeShortcut: a .lnk through Windows' own WScript.Shell.
func makeShortcut(lnk, target string) error {
	if err := os.MkdirAll(filepath.Dir(lnk), 0o755); err != nil {
		return err
	}
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	ps := "$s=(New-Object -ComObject WScript.Shell).CreateShortcut(" + q(lnk) + ");$s.TargetPath=" + q(target) +
		";$s.WorkingDirectory=" + q(filepath.Dir(target)) + ";$s.IconLocation=" + q(target+",0") + ";$s.Save()"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", ps)
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("shortcut: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
