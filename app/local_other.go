//go:build !windows

package main

import "path/filepath"

func documentsDir(home string) string { return filepath.Join(home, "Documents") }

// setRootEnv: Windows only (STUDIO_TOOLBAR_ROOT in the user's environment).
func setRootEnv(root string) (bool, error) { return false, nil }

func blenderFromSystem() []string { return nil }
