package main

// The installer updating itself from its release ZIP (StudioInstaller_<v>_Windows_x64_Portable.zip):
// the ZIP is downloaded and checked, StudioInstaller.exe is taken out of it, the running exe is
// renamed (Windows allows it), the new one takes its name and is started.

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const selfZip = "StudioInstaller_{v}_Windows_x64_Portable.zip"
const selfExe = "StudioInstaller.exe"

func checkSelf() (*Remote, error) {
	base, assets, err := latestRelease(Repo)
	if err != nil {
		return nil, err
	}
	if !isNewer(base.Version, Version) {
		return nil, nil
	}
	a, ok := assetOf(Repo, base, assets, strings.ReplaceAll(selfZip, "{v}", base.Version))
	if !ok {
		return nil, nil
	}
	return &a, nil
}

// exeFromZip: StudioInstaller.exe out of the release ZIP, into a temp file.
func exeFromZip(zipPath string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if strings.EqualFold(filepath.Base(strings.ReplaceAll(f.Name, `\`, "/")), selfExe) {
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			defer rc.Close()
			out, err := os.CreateTemp("", "StudioInstaller_*.exe")
			if err != nil {
				return "", err
			}
			_, err = io.Copy(out, rc)
			if cerr := out.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				os.Remove(out.Name())
				return "", err
			}
			return out.Name(), nil
		}
	}
	return "", errors.New("the release ZIP has no " + selfExe)
}

func applySelf(r Remote, progress func(d, t int64)) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	zipPath, err := download(r, progress)
	if err != nil {
		return err
	}
	defer os.Remove(zipPath)
	tmp, err := exeFromZip(zipPath)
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
