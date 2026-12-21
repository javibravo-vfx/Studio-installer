//go:build windows

package main

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

// DPAPI uses the current Windows account; the encrypted file never lives on
// the studio's network drive. No external Go module or registry dependency.
type dataBlob struct {
	Size uint32
	Data *byte
}

var crypt32Access = syscall.NewLazyDLL("crypt32.dll")
var localFreeAccess = syscall.NewLazyDLL("kernel32.dll").NewProc("LocalFree")

func cryptAccess(proc string, b []byte) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("empty private access data")
	}
	in := dataBlob{uint32(len(b)), &b[0]}
	var out dataBlob
	p := crypt32Access.NewProc(proc)
	ok, _, _ := p.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(b)
	if ok == 0 || out.Data == nil {
		return nil, errors.New("Windows could not protect or unlock the update access")
	}
	defer localFreeAccess.Call(uintptr(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...), nil
}

func protectAccess(b []byte) ([]byte, error) { return cryptAccess("CryptProtectData", b) }
func unprotectAccess(b []byte) ([]byte, error) { return cryptAccess("CryptUnprotectData", b) }
