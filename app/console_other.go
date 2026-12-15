//go:build !windows

package main

import "fmt"

func attachConsole() {}

func runUI() { fmt.Println("The window is Windows only — use --status / --update / --install-local") }
