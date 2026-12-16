package main

// The installer updating itself: the new exe is downloaded next to the running one, the running
// one is renamed (Windows allows it), the new one takes its name and is started.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

const selfAsset = "StudioInstaller.exe"
const selfAssetOld = "StudioToolbarInstaller.exe" // before the rename (0.1 / 0.2)

func checkSelf() (*Remote, error) {
	base, assets, err := latestRelease(Repo)
	if err != nil {
		return nil, err
	}
	if !isNewer(base.Version, Version) {
		return nil, nil
	}
	a, ok := assets[selfAsset]
	if !ok {
		if a, ok = assets[selfAssetOld]; !ok {
			return nil, nil
		}
	}
	return &a, nil
}

func applySelf(r Remote, progress func(d, t int64)) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	tmp, err := download(r, progress)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return errors.New("can't replace the running installer: " + err.Error())
	}
	if err := copyPlain(tmp, exe); err != nil {
		os.Rename(old, exe)
		return err
	}
	cmd := exec.Command(exe, "--after-update", old)
	cmd.Dir = filepath.Dir(exe)
	return cmd.Start()
}

func copyPlain(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o755)
}
