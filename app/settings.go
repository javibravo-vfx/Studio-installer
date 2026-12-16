package main

// Per-user settings: ~/.studio-toolbar/installer.json (next to the toolbars' own settings).

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Settings struct {
	Root     string `json:"root,omitempty"`
	AppsRoot string `json:"apps_root,omitempty"`
}

var settingsPath = func() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".studio-toolbar", "installer.json")
}()

func loadSettings() Settings {
	var s Settings
	if b, err := os.ReadFile(settingsPath); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func saveSettings(s Settings) {
	os.MkdirAll(filepath.Dir(settingsPath), 0o755)
	b, _ := json.MarshalIndent(s, "", " ")
	os.WriteFile(settingsPath, b, 0o644)
}

func currentRoot() string {
	if r := loadSettings().Root; r != "" {
		return r
	}
	return defaultRoot
}
