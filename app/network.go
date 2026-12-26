package main

// Install / update / roll back an app on the studio drive: <root>\<app.Folder>.
//
// Each install leaves a stamp (.stinstaller.json) with the version and the sha256 of every file
// it wrote, so the next update knows which files are its own (replaced / removed) and which are
// the user's (never touched), and which of its own the user edited (kept, in KeepEdited paths).
// Before writing, every file that will be replaced or removed is copied to
// <root>\.stinstaller\previous\<app>\, so Rollback puts the previous version back.

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	osuser "os/user"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const stampName = ".stinstaller.json"
const metaDir = ".stinstaller"
const lockStale = 15 * time.Minute

type Stamp struct {
	App     string            `json:"app"`
	Version string            `json:"version"`
	Date    string            `json:"date"`
	By      string            `json:"by"`
	Files   map[string]string `json:"files"`
}

type Installed struct {
	Version, Date, By string
	Stamped           bool
}

type Report struct {
	Version, Previous                 string
	Written, Removed, Kept, Unchanged []string
	Moved                             []string // the user's scripts moved from max\tools to scripts\ (3.0)
}

type Backup struct {
	App     string   `json:"app"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Date    string   `json:"date"`
	Restore []string `json:"restore"`
	Added   []string `json:"added"`
}

// appPaths: apps located by hand (Locate…), key → their folder; they live there instead of
// <apps folder>\<Folder>.
var appPaths = map[string]string{}

func appDir(root string, a *App) string {
	if a.PC {
		if p := appPaths[a.Key]; p != "" {
			return p
		}
	}
	return filepath.Join(append([]string{root}, strings.Split(a.Folder, "/")...)...)
}

func meta(root string, parts ...string) string {
	return filepath.Join(append([]string{root, metaDir}, parts...)...)
}

func who() string {
	name := "someone"
	if u, err := osuser.Current(); err == nil {
		name = u.Username
		if i := strings.LastIndexAny(name, `\/`); i >= 0 {
			name = name[i+1:]
		}
	}
	host, _ := os.Hostname()
	return name + "@" + host
}

func now() string { return time.Now().Format("2006-01-02 15:04") }

func logLine(root, line string) {
	os.MkdirAll(meta(root), 0o755)
	f, err := os.OpenFile(meta(root, "install.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s  %s  %s\r\n", time.Now().Format("2006-01-02 15:04:05"), who(), line)
}

func readStamp(root string, a *App) *Stamp {
	b, err := os.ReadFile(filepath.Join(appDir(root, a), stampName))
	if err != nil {
		return nil
	}
	var s Stamp
	if json.Unmarshal(b, &s) != nil {
		return nil
	}
	return &s
}

var pyVersion = regexp.MustCompile(`(?m)^\s*VERSION\s*=\s*["']([^"']+)["']`)
var tomlVersion = regexp.MustCompile(`(?m)^\s*version\s*=\s*["']([^"']+)["']`)

// installedOn: the app on the drive, or nil when it isn't there.
func installedOn(root string, a *App) *Installed {
	d := appDir(root, a)
	if st, err := os.Stat(d); err != nil || !st.IsDir() {
		return nil
	}
	if a.PC {
		return installedApp(root, a)
	}
	if s := readStamp(root, a); s != nil {
		return &Installed{s.Version, s.Date, s.By, true}
	}
	if a.Plugin != "" { // a plugin put there by hand (or adopted): its addon.json says the version
		if v := pluginVersion(d); v != "" {
			return &Installed{Version: v}
		}
		return nil
	}
	ver := ""
	for _, c := range []struct {
		name string
		re   *regexp.Regexp
	}{{a.VersionFile, pyVersion}, {"blender_manifest.toml", tomlVersion}} {
		if c.name == "" {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(c.name))); err == nil {
			if m := c.re.FindSubmatch(b); m != nil {
				ver = string(m[1])
				break
			}
		}
	}
	if ver == "" {
		if ents, _ := os.ReadDir(d); len(ents) == 0 {
			return nil
		}
		ver = "?"
	}
	return &Installed{Version: ver}
}

// available: what GitHub has for the app.
func available(a *App) (Remote, error) {
	if a.Disabled { return Remote{}, errors.New("retired from catalogue") }
	if a.Paid {
		return availablePrivate(a)
	}
	if a.Kind == "branch" {
		return latestCommit(a.Repo)
	}
	base, assets, err := latestRelease(a.Repo)
	if err != nil {
		return Remote{}, err
	}
	name := strings.ReplaceAll(a.Asset, "{v}", base.Version)
	r, ok := assetOf(a.Repo, base, assets, name)
	if !ok {
		return Remote{}, fmt.Errorf("%s: release v%s has no %s", a.Label, base.Version, name)
	}
	return r, nil
}

// ── lock ─────────────────────────────────────────────────────────────────────

func lockDrive(root string) (func(), error) {
	p := meta(root, "lock")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, fmt.Errorf("can't write to %s (%v)", filepath.Dir(p), errText(err))
	}
	if st, err := os.Stat(p); err == nil && time.Since(st.ModTime()) > lockStale {
		os.Remove(p)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			by, _ := os.ReadFile(p)
			w := strings.TrimSpace(string(by))
			if w == "" {
				w = "someone"
			}
			return nil, fmt.Errorf("the drive is being updated by %s — try again in a minute", w)
		}
		return nil, fmt.Errorf("can't write to %s (%v)", filepath.Dir(p), errText(err))
	}
	f.WriteString(who())
	f.Close()
	return func() { os.Remove(p) }, nil
}

func errText(err error) string {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// ── zip ──────────────────────────────────────────────────────────────────────

func zipFiles(zr *zip.Reader, prefix string) (map[string]*zip.File, error) {
	var files []*zip.File
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, "/") {
			files = append(files, f)
		}
	}
	if prefix == "*" {
		tops := map[string]bool{}
		for _, f := range files {
			n := strings.ReplaceAll(f.Name, `\`, "/")
			if i := strings.Index(n, "/"); i > 0 {
				tops[n[:i]] = true
			}
		}
		prefix = ""
		if len(tops) == 1 {
			for t := range tops {
				prefix = t
			}
		}
	}
	pre := ""
	if prefix != "" {
		pre = strings.Trim(prefix, "/") + "/"
	}
	out := map[string]*zip.File{}
	for _, f := range files {
		n := strings.ReplaceAll(f.Name, `\`, "/")
		if pre != "" && !strings.HasPrefix(n, pre) {
			continue
		}
		rel := strings.TrimPrefix(n, pre)
		if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, ":") || path.Clean(rel) != rel ||
			strings.HasPrefix(rel, "../") || rel == ".." {
			return nil, fmt.Errorf("unsafe path in the zip: %s", f.Name)
		}
		if rel == stampName {
			continue
		}
		out[rel] = f
	}
	if len(out) == 0 {
		where := prefix
		if where == "" {
			where = "its top"
		}
		return nil, fmt.Errorf("the zip has no files under %s", where)
	}
	return out, nil
}

var zipNameRe = regexp.MustCompile(`(?i)^StudioToolbar-([a-z]+)-(.+?)(?: ?\(\d+\))?\.zip$`)

// identifyZip: app key and version from a release zip downloaded by hand.
func identifyZip(p string) (string, string, bool) {
	p = strings.ReplaceAll(p, `\`, "/")
	base := path.Base(p)
	for i := range Apps {
		a := &Apps[i]
		if a.Asset == "" || a.Plugin != "" || !strings.Contains(a.Asset, "{v}") {
			continue
		}
		parts := strings.SplitN(a.Asset, "{v}", 2)
		re := regexp.MustCompile(`(?i)^` + regexp.QuoteMeta(parts[0]) + `(.+?)` + regexp.QuoteMeta(strings.TrimSuffix(parts[1], ".zip")) +
			`(?: ?\(\d+\))?\.zip$`)
		if m := re.FindStringSubmatch(base); m != nil {
			return a.Key, m[1], true
		}
	}
	m := zipNameRe.FindStringSubmatch(base)
	if m == nil {
		return "", "", false
	}
	return strings.ToLower(m[1]), m[2], true
}

// ── install ──────────────────────────────────────────────────────────────────

func keepEdited(a *App, rel string) bool {
	for _, p := range a.KeepEdited {
		if strings.HasPrefix(rel, p) {
			return true
		}
	}
	return false
}

func hashOf(p string) string {
	h, err := fileSHA256(p)
	if err != nil {
		return ""
	}
	return h
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".stinstaller-new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func prune(dir, stop string) {
	stop = filepath.Clean(stop)
	for d := filepath.Clean(dir); strings.HasPrefix(d, stop) && d != stop; d = filepath.Dir(d) {
		if os.Remove(d) != nil {
			return
		}
	}
}

type progressFn func(done, total int, msg string)

// installZip puts the zip's files in <root>\<app.Folder>.
func installZip(root string, a *App, zipPath, version string, progress progressFn) (*Report, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("not a valid zip: %v", err)
	}
	defer zr.Close()
	unlock, err := lockDrive(root)
	if err != nil {
		return nil, err
	}
	defer unlock()
	files, err := zipFiles(&zr.Reader, a.ZipPrefix)
	if err != nil {
		return nil, err
	}
	dest := appDir(root, a)
	if a.PC && a.Exe != "" && fileInUse(filepath.Join(dest, a.Exe)) {
		return nil, fmt.Errorf("%s is open — close it and try again", a.Label)
	}
	old := map[string]string{}
	if s := readStamp(root, a); s != nil && s.Files != nil {
		old = s.Files
	}
	prev := installedOn(root, a)
	staging, err := os.MkdirTemp("", "stinstaller_")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(staging)
	backup := meta(root, "previous", a.Key)

	type write struct {
		rel, src, target string
		exists           bool
	}
	rels := make([]string, 0, len(files))
	for r := range files {
		rels = append(rels, r)
	}
	sort.Strings(rels)
	rep := &Report{Version: version}
	if prev != nil {
		rep.Previous = prev.Version
	}
	newHash := map[string]string{}
	var plan []write
	for i, rel := range rels {
		src := filepath.Join(staging, filepath.FromSlash(rel))
		if err := extract(files[rel], src); err != nil {
			return nil, err
		}
		h := hashOf(src)
		target := filepath.Join(dest, filepath.FromSlash(rel))
		cur := ""
		if st, err := os.Stat(target); err == nil && !st.IsDir() {
			cur = hashOf(target)
		}
		switch {
		case cur == h:
			rep.Unchanged = append(rep.Unchanged, rel)
			newHash[rel] = h
		case cur != "" && keepEdited(a, rel) && cur != old[rel]:
			rep.Kept = append(rep.Kept, rel) // edited by the user: theirs
			if o, ok := old[rel]; ok {
				newHash[rel] = o
			}
		default:
			plan = append(plan, write{rel, src, target, cur != ""})
			newHash[rel] = h
		}
		if progress != nil {
			progress(i+1, len(rels)*2, "Reading "+rel)
		}
	}
	var remove []string
	oldRels := make([]string, 0, len(old))
	for r := range old {
		oldRels = append(oldRels, r)
	}
	sort.Strings(oldRels)
	for _, rel := range oldRels {
		if _, ok := files[rel]; ok {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if st, err := os.Stat(target); err == nil && !st.IsDir() {
			if hashOf(target) == old[rel] {
				remove = append(remove, rel)
			} else {
				rep.Kept = append(rep.Kept, rel)
			}
		}
	}

	// backup of what is replaced / removed (one level: the last version). A first install has
	// nothing to go back to: no backup, no Rollback.
	stampPath := filepath.Join(dest, stampName)
	os.RemoveAll(backup)
	if prev != nil {
		if err := os.MkdirAll(backup, 0o755); err != nil {
			return nil, permErr(err, backup)
		}
		b := Backup{App: a.Key, To: version, Date: now(), Restore: []string{}, Added: []string{}}
		b.From = prev.Version
		for _, w := range plan {
			if w.exists {
				if err := copyFile(w.target, filepath.Join(backup, "files", filepath.FromSlash(w.rel))); err != nil {
					return nil, permErr(err, backup)
				}
				b.Restore = append(b.Restore, w.rel)
			} else {
				b.Added = append(b.Added, w.rel)
			}
		}
		for _, rel := range remove {
			if err := copyFile(filepath.Join(dest, filepath.FromSlash(rel)), filepath.Join(backup, "files", filepath.FromSlash(rel))); err != nil {
				return nil, permErr(err, backup)
			}
			b.Restore = append(b.Restore, rel)
		}
		if _, err := os.Stat(stampPath); err == nil {
			copyFile(stampPath, filepath.Join(backup, stampName))
		}
		bj, _ := json.MarshalIndent(b, "", " ")
		if err := os.WriteFile(filepath.Join(backup, "backup.json"), bj, 0o644); err != nil {
			return nil, permErr(err, backup)
		}
	}

	// write

	for i, w := range plan {
		if err := copyFile(w.src, w.target); err != nil {
			return nil, permErr(err, w.target)
		}
		rep.Written = append(rep.Written, w.rel)
		if progress != nil {
			progress(len(rels)+i+1, len(rels)+len(plan), "Writing "+w.rel)
		}
	}
	for _, rel := range remove {
		t := filepath.Join(dest, filepath.FromSlash(rel))
		if err := os.Remove(t); err != nil {
			return nil, permErr(err, t)
		}
		prune(filepath.Dir(t), dest)
		rep.Removed = append(rep.Removed, rel)
	}
	os.MkdirAll(dest, 0o755)
	sj, _ := json.MarshalIndent(Stamp{App: a.Key, Version: version, Date: now(), By: who(), Files: newHash}, "", " ")
	if err := os.WriteFile(stampPath, sj, 0o644); err != nil {
		return nil, permErr(err, stampPath)
	}
	logLine(root, fmt.Sprintf("%s %s -> %s  (%d written, %d removed, %d kept)", a.Key, orDash(rep.Previous),
		version, len(rep.Written), len(rep.Removed), len(rep.Kept)))
	if !a.PC {
		afterDriveInstall(root, a, newHash, rep)
	}
	return rep, nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func permErr(err error, where string) error {
	if errors.Is(err, os.ErrPermission) {
		return fmt.Errorf("no permission to write %s", where)
	}
	return err
}

func extract(f *zip.File, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, rc)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// update downloads the latest version from GitHub and installs it.
func update(root string, a *App, r Remote, progress progressFn) (*Report, error) {
	if a.Disabled { return nil, errors.New("retired from catalogue") }
	var dl func(d, t int64)
	if progress != nil {
		dl = func(d, t int64) { progress(int(d>>10), int(t>>10), "Downloading "+a.Label) }
	}
	var p string
	var err error
	if a.Paid {
		in := installedOn(root, a)
		if needsZip(a, in != nil) { return nil, fmt.Errorf("%s: install from ZIP, or import private update access", a.Label) }
		if r.PrivateApp != a.Key || (in != nil && in.Version != r.Version && !isNewer(r.Version, in.Version)) {
			return nil, fmt.Errorf("%s: no newer authorized release", a.Label)
		}
		p, err = downloadPrivate(r, dl)
	} else {
		if r.PrivateApp != "" { return nil, errors.New("update channel changed; check again") }
		p, err = download(r, dl)
	}
	if err != nil { return nil, err }
	defer os.Remove(p)
	if a.Plugin != "" {
		info, err := identifyAddonZip(p)
		if err != nil { return nil, err }
		if addonApp(info).Key != a.Key || info.Version != r.Version {
			return nil, fmt.Errorf("%s: downloaded ZIP does not match the catalog", a.Label)
		}
		_, rep, err := installAddonZip(root, p, progress)
		if err == nil && info.Kind == maxPackageKind && len(maxTargets(defaultEnv(), root)) > 0 {
			if _, e := syncMaxPackages(root, defaultEnv()); e != nil {
				return rep, fmt.Errorf("drive updated; local plugin sync failed: %v", e)
			}
		}
		return rep, err
	}
	// Any new private portable app/toolbar still uses the existing ZIP
	// installer, but require the expected main file before touching disk.
	if a.Paid || a.PC {
		required := a.VersionFile
		if a.PC { required = a.Exe }
		zr, e := zip.OpenReader(p)
		if e != nil { return nil, e }
		files,e := zipFiles(&zr.Reader,a.ZipPrefix)
		zr.Close()
		if e != nil { return nil,e }
		found := false
		for path := range files { if strings.EqualFold(path,required) { found=true; break } }
		if !found { return nil,fmt.Errorf("%s: ZIP missing %s",a.Label,required) }
	}
	return installZip(root, a, p, r.Version, progress)
}

func backupInfo(root string, a *App) *Backup {
	bj, err := os.ReadFile(meta(root, "previous", a.Key, "backup.json"))
	if err != nil {
		return nil
	}
	var b Backup
	if json.Unmarshal(bj, &b) != nil {
		return nil
	}
	return &b
}

// rollback puts the version before the last install back. Returns that version.
func rollback(root string, a *App) (string, error) {
	b := backupInfo(root, a)
	if b == nil {
		return "", fmt.Errorf("%s: no previous version saved", a.Label)
	}
	unlock, err := lockDrive(root)
	if err != nil {
		return "", err
	}
	defer unlock()
	dest, base := appDir(root, a), meta(root, "previous", a.Key)
	for _, rel := range b.Added {
		p := filepath.Join(dest, filepath.FromSlash(rel))
		if os.Remove(p) == nil {
			prune(filepath.Dir(p), dest)
		}
	}
	for _, rel := range b.Restore {
		if err := copyFile(filepath.Join(base, "files", filepath.FromSlash(rel)), filepath.Join(dest, filepath.FromSlash(rel))); err != nil {
			return "", permErr(err, dest)
		}
	}
	if _, err := os.Stat(filepath.Join(base, stampName)); err == nil {
		copyFile(filepath.Join(base, stampName), filepath.Join(dest, stampName))
	} else {
		os.Remove(filepath.Join(dest, stampName))
	}
	os.RemoveAll(base)
	logLine(root, fmt.Sprintf("%s rollback %s -> %s", a.Key, b.To, orDash(b.From)))
	return b.From, nil
}
