package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modShell32  = syscall.NewLazyDLL("shell32.dll")
	modOle32    = syscall.NewLazyDLL("ole32.dll")
	modAdvapi32 = syscall.NewLazyDLL("advapi32.dll")
)

// documentsDir: the Documents folder as Windows has it (OneDrive redirection included).
func documentsDir(home string) string {
	// FOLDERID_Documents {FDD39AD0-238F-46AF-ADB4-6C85480369C7}
	id := [16]byte{0xD0, 0x9A, 0xD3, 0xFD, 0x8F, 0x23, 0xAF, 0x46, 0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}
	var out *uint16
	r, _, _ := modShell32.NewProc("SHGetKnownFolderPath").Call(uintptr(unsafe.Pointer(&id[0])), 0, 0, uintptr(unsafe.Pointer(&out)))
	if r == 0 && out != nil {
		p := syscall.UTF16ToString((*[32768]uint16)(unsafe.Pointer(out))[:])
		modOle32.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(out)))
		if p != "" {
			return p
		}
	}
	return filepath.Join(home, "Documents")
}

// setRootEnv: STUDIO_TOOLBAR_ROOT for this user (the toolbars read it to find the shared library);
// removed when the root is the default T:\.studio-toolbar. Returns true when it changed.
func setRootEnv(root string) (bool, error) {
	const hkcu = 0x80000001
	const keyAll = 0xF003F
	var key syscall.Handle
	sub, _ := syscall.UTF16PtrFromString("Environment")
	if r, _, _ := modAdvapi32.NewProc("RegOpenKeyExW").Call(hkcu, uintptr(unsafe.Pointer(sub)), 0, keyAll, uintptr(unsafe.Pointer(&key))); r != 0 {
		return false, syscall.Errno(r)
	}
	defer syscall.RegCloseKey(key)
	name, _ := syscall.UTF16PtrFromString("STUDIO_TOOLBAR_ROOT")
	cur := ""
	var typ, size uint32
	if syscall.RegQueryValueEx(key, name, nil, &typ, nil, &size) == nil && size > 0 {
		buf := make([]uint16, size/2+1)
		if syscall.RegQueryValueEx(key, name, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) == nil {
			cur = syscall.UTF16ToString(buf)
		}
	}
	if normPath(root) == normPath(defaultRoot) {
		if cur == "" {
			return false, nil
		}
		modAdvapi32.NewProc("RegDeleteValueW").Call(uintptr(key), uintptr(unsafe.Pointer(name)))
	} else {
		if cur != "" && normPath(cur) == normPath(root) {
			return false, nil
		}
		val, _ := syscall.UTF16FromString(root)
		if r, _, _ := modAdvapi32.NewProc("RegSetValueExW").Call(uintptr(key), uintptr(unsafe.Pointer(name)), 0, 1,
			uintptr(unsafe.Pointer(&val[0])), uintptr(len(val)*2)); r != 0 {
			return false, syscall.Errno(r)
		}
	}
	env, _ := syscall.UTF16PtrFromString("Environment")
	syscall.NewLazyDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(0xFFFF, 0x1A, 0, uintptr(unsafe.Pointer(env)), 2, 2000, 0)
	return true, nil
}

// blenderFromSystem: the blender.exe Windows opens .blend files with (and the App Paths entry).
func blenderFromSystem() []string {
	var out []string
	for _, k := range []struct {
		root syscall.Handle
		path string
	}{
		{syscall.HKEY_CLASSES_ROOT, `blendfile\shell\open\command`},
		{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\blender.exe`},
		{syscall.HKEY_CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\blender.exe`},
	} {
		if v := regDefault(k.root, k.path); v != "" {
			v = strings.TrimSpace(v)
			if strings.HasPrefix(v, `"`) {
				if i := strings.Index(v[1:], `"`); i >= 0 {
					v = v[1 : i+1]
				}
			} else if i := strings.Index(strings.ToLower(v), ".exe"); i >= 0 {
				v = v[:i+4]
			}
			if strings.EqualFold(filepath.Base(v), "blender.exe") || strings.EqualFold(filepath.Base(v), "blender-launcher.exe") {
				out = append(out, filepath.Join(filepath.Dir(v), "blender.exe"))
			}
		}
	}
	return out
}

func regDefault(root syscall.Handle, path string) string {
	var key syscall.Handle
	p, _ := syscall.UTF16PtrFromString(path)
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &key) != nil {
		return ""
	}
	defer syscall.RegCloseKey(key)
	var typ, size uint32
	if syscall.RegQueryValueEx(key, nil, nil, &typ, nil, &size) != nil || size == 0 {
		return ""
	}
	buf := make([]uint16, size/2+1)
	if syscall.RegQueryValueEx(key, nil, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
