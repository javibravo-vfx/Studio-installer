package main

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var versionFile string

// Version of the installer (app/VERSION).
var Version = strings.TrimSpace(versionFile)

const Repo = "javibravo-vfx/StudioToolbar-installer"
