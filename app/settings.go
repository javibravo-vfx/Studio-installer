package main

// Per-user settings: ~/.studio-toolbar/installer.json (next to the toolbars' own settings).

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Settings struct {
	Root        string            `json:"root,omitempty"`
	AppsRoot    string            `json:"apps_root,omitempty"`
	AppPaths    map[string]string `json:"app_paths,omitempty"`     // an app located by hand: its folder
	NoAutoCheck bool              `json:"no_auto_check,omitempty"` // don't look at GitHub when the window opens
	SkipHooks   []string          `json:"skip_hooks,omitempty"`    // versions not to hook, "maya:2025"
	Window      *WindowState      `json:"window,omitempty"`        // size and place, as it was left
}

// skipHooks: program versions the user unticked — Hook on this PC leaves them out.
var skipHooks = map[string]bool{}

func hookSkipped(dcc, label string) bool { return skipHooks[dcc+":"+label] }

func setHookSkipped(dcc, label string, skip bool) {
	st := loadSettings()
	var out []string
	for _, k := range st.SkipHooks {
		if k != dcc+":"+label {
			out = append(out, k)
		}
	}
	if skip {
		out = append(out, dcc+":"+label)
	}
	st.SkipHooks = out
	saveSettings(st)
	loadAppPaths()
}

// loadAppPaths: the apps located by hand (Locate…) — used by appDir / rootFor.
func loadAppPaths() {
	appPaths = map[string]string{}
	skipHooks = map[string]bool{}
	for _, k := range loadSettings().SkipHooks {
		skipHooks[k] = true
	}
	for k, v := range loadSettings().AppPaths {
		if v != "" {
			appPaths[k] = v
		}
	}
}

func setAppPath(key, dir string) {
	st := loadSettings()
	if st.AppPaths == nil {
		st.AppPaths = map[string]string{}
	}
	if dir == "" {
		delete(st.AppPaths, key)
	} else {
		st.AppPaths[key] = dir
	}
	saveSettings(st)
	loadAppPaths()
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
