//go:build !windows

package main

import "errors"

func protectAccess(_ []byte) ([]byte, error) {
	return nil, errors.New("private access storage requires Windows; use environment variables for testing")
}
func unprotectAccess(b []byte) ([]byte, error) { return protectAccess(b) }
