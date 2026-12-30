package main

// The service inventory is independent of the owner's access key. A bounded,
// validated last-known inventory is kept on the PC, so a catalogue outage
// never breaks existing public updates or forgets retired tools.
import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const defaultCatalogOrigin = "https://studio-updates.vfxlab.workers.dev"
const maxCatalogBytes = 256 << 10

var catalogHTTP = &http.Client{
	Timeout: 4 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
}
var catalogKeyRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
var catalogRepoRE = regexp.MustCompile(`(?i)^javibravo-vfx/[a-z0-9_.-]+$`)
var catalogComponentRE = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_. -]{0,100}$`)
var catalogAssetRE = regexp.MustCompile(`(?i)^[a-z0-9_. -]+\{v\}[a-z0-9_. -]*\.zip$`)

type catalogEntry struct {
	App
	Enabled *bool  `json:"enabled"`
	Access  string `json:"access"`
}
type catalogDoc struct {
	Schema int            `json:"schema"`
	Apps   []catalogEntry `json:"apps"`
}
type catalogDisk struct {
	Origin string     `json:"origin"`
	Doc    catalogDoc `json:"catalog"`
}

func catalogOrigin() string {
	if updateAccess.valid() {
		return strings.TrimRight(updateAccess.URL, "/")
	}
	return defaultCatalogOrigin
}

func catalogComponent(s string) bool {
	if !catalogComponentRE.MatchString(s) || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") {
		return false
	}
	base := strings.ToUpper(strings.SplitN(s, ".", 2)[0])
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" ||
		(len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9') {
		return false
	}
	return true
}
func catalogPath(s string) bool {
	if s == "" { return false }
	for _, part := range strings.Split(s, "/") {
		if !catalogComponent(part) { return false }
	}
	return true
}
func appGroup(a *App) int {
	if a.PC { return 3 }
	if a.Plugin == "nuke" { return 2 }
	if a.Plugin != "" { return 1 }
	return 0
}

// builtInTool: a Nuke tool this installer ships with. Installers before 0.7 reject a whole catalogue
// that has one, so it may be missing there: that doesn't retire it (an entry with enabled:false does).
func builtInTool(a App) bool {
	if a.Plugin != "nuke" { return false }
	for _, d := range defaultApps { if d.Key == a.Key { return true } }
	return false
}

// An inventory may add portable PC apps and Max add-ons. Toolbar hooks have
// existing compiled implementations; neither their destination nor identity
// can be redefined by catalogue data. Likewise a previously known app cannot
// silently move its existing files by changing folder/type/executable.
func sameAppLayout(a, old App) bool {
	return strings.EqualFold(a.Folder, old.Folder) && a.Kind == old.Kind &&
		a.DCC == old.DCC && a.PC == old.PC && strings.EqualFold(a.Exe, old.Exe) && a.Plugin == old.Plugin
}
func validCatalogEntry(e catalogEntry, known map[string]App) (App, error) {
	a := e.App
	if e.Enabled == nil || (e.Access != "public" && e.Access != "private") ||
		!catalogKeyRE.MatchString(a.Key) || a.Key == "studioinstaller" || a.Key == "studio-installer" ||
		!catalogComponent(a.Label) || !catalogPath(a.Folder) || len(a.About) > 1024 {
		return App{}, errors.New("invalid app entry")
	}
	a.Disabled, a.Paid = !*e.Enabled, e.Access == "private"
	if a.Repo != "" && (!catalogRepoRE.MatchString(a.Repo) ||
		strings.EqualFold(a.Repo, "javibravo-vfx/Studio-Updates") || strings.EqualFold(a.Repo, "javibravo-vfx/Studio-installer")) {
		return App{}, errors.New("invalid source repository")
	}
	if !a.Paid && a.Repo == "" { return App{}, errors.New("public app needs a GitHub repository") }
	if a.ZipPrefix != "" && a.ZipPrefix != "*" && !catalogPath(a.ZipPrefix) { return App{}, errors.New("invalid ZIP prefix") }
	if a.VersionFile != "" && !catalogPath(a.VersionFile) { return App{}, errors.New("invalid version file") }
	if len(a.KeepEdited) > 16 { return App{}, errors.New("invalid preserved paths") }
	for _, p := range a.KeepEdited {
		if !catalogPath(strings.TrimSuffix(p, "/")) { return App{}, errors.New("invalid preserved path") }
	}
	if a.Kind == "branch" {
		if a.Key != "shared" || a.Paid || a.Asset != "" { return App{}, errors.New("unsupported branch distribution") }
	} else if !catalogAssetRE.MatchString(a.Asset) || len(a.Asset) > 180 {
		return App{}, errors.New("invalid release ZIP pattern")
	}
	switch {
	case a.PC:
		if a.Kind != "release" || a.DCC != "" || a.Plugin != "" || !catalogComponent(a.Folder) ||
			!catalogComponent(a.Exe) || !strings.HasSuffix(strings.ToLower(a.Exe), ".exe") ||
			strings.EqualFold(a.Folder,"StudioInstaller") || strings.EqualFold(a.Exe,"StudioInstaller.exe") ||
			strings.HasPrefix(a.Key,"addon-") { return App{}, errors.New("invalid portable app") }
	case a.Plugin != "":
		base := toolsFolder(a.Plugin)
		if a.Kind != "zip" || (a.Plugin != "max" && a.Plugin != "nuke") || a.DCC != "" || a.Exe != "" ||
			!strings.HasPrefix(a.Folder, base+"/") || !catalogComponent(strings.TrimPrefix(a.Folder,base+"/")) ||
			a.Key != "addon-"+strings.ToLower(strings.TrimPrefix(a.Folder,base+"/")) {
			return App{}, errors.New("invalid add-on identity")
		}
	default:
		if a.Kind != "release" && a.Kind != "branch" { return App{}, errors.New("unsupported toolbar") }
		if _, ok := known[a.Key]; !ok { return App{}, errors.New("new toolbar hooks need installer support") }
	}
	if len(a.MaxVersions)>0 {
		if a.Plugin!="max" || len(a.MaxVersions)>20{return App{},errors.New("invalid native Max versions")}
		seen:=map[string]bool{}
		for _,year:=range a.MaxVersions{
			if !nativeYearRE.MatchString(year)||seen[year]{return App{},errors.New("invalid native Max version")}
			seen[year]=true
		}
	}
	if old, ok := known[a.Key]; ok {
		if len(a.MaxVersions)==0 {a.MaxVersions=old.MaxVersions}
		if !sameAppLayout(a, old) { return App{}, errors.New("installation layout cannot change for an existing key") }
		// Retain canonical path spelling, and existing release metadata for known
		// protected apps whose repository name was intentionally omitted.
		a.Folder, a.Exe = old.Folder, old.Exe
		if old.DCC != "" || old.Key == "shared" { a.VersionFile, a.KeepEdited = old.VersionFile, old.KeepEdited }
		if a.Paid && a.Repo == "" { a.Repo = old.Repo }
		// The label is a Windows shortcut filename for PC apps; preserve its
		// spelling across renames to avoid leaving or removing another shortcut.
		if a.PC { a.Label = old.Label }
	}
	return a, nil
}

func mergeCatalog(previous []App, doc catalogDoc) ([]App, error) {
	if doc.Schema != 1 || doc.Apps == nil || len(doc.Apps) > 100 {
		return nil, errors.New("unsupported app catalogue")
	}
	known := map[string]App{}
	for _, a := range defaultApps { known[a.Key] = a }
	for _, a := range previous { known[a.Key] = a }
	seen := map[string]bool{}
	var out []App
	for _, e := range doc.Apps {
		if seen[e.Key] { return nil, errors.New("duplicate app key") }
		a, err := validCatalogEntry(e, known)
		if err != nil { return nil, fmt.Errorf("invalid catalogue entry %q: %w", e.Key, err) }
		seen[a.Key] = true
		out = append(out, a)
	}
	// Retain tombstones, including previously discovered apps omitted from
	// the latest inventory. Existing installations/backups are never deleted.
	for _, a := range previous {
		if !seen[a.Key] {
			a.Disabled = a.Disabled || !builtInTool(a)
			seen[a.Key] = true
			out = append(out, a)
		}
	}
	for _, a := range defaultApps {
		if !seen[a.Key] { a.Disabled = !builtInTool(a); out = append(out, a) }
	}
	if len(out) > 100 { return nil, errors.New("too many app identities") }
	// A new app cannot steal a folder/executable/shortcut owned by another
	// (including retired) app. Shared and Max toolbar legitimately contain
	// the Max add-ons as nested directories, not identical folders.
	folders, exes, labels := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, a := range out {
		dest := fmt.Sprintf("%t:%s",a.PC,strings.ToLower(a.Folder))
		if folders[dest] { return nil, errors.New("duplicate installation folder") }
		folders[dest] = true
		if a.PC {
			exe, label := strings.ToLower(a.Exe), strings.ToLower(a.Label)
			if exes[exe] || labels[label] { return nil, errors.New("duplicate PC executable or shortcut") }
			exes[exe], labels[label] = true, true
		}
	}
	sort.SliceStable(out,func(i,j int) bool { return appGroup(&out[i]) < appGroup(&out[j]) })
	return out,nil
}

func catalogCachePath() string {
	return filepath.Join(filepath.Dir(settingsPath),"apps-catalog.json")
}
func loadCachedCatalog() {
	if b, err := os.ReadFile(catalogCachePath()); err == nil && len(b) <= maxCatalogBytes*2 {
		var disk catalogDisk
		if json.Unmarshal(b,&disk) == nil && disk.Origin == catalogOrigin() {
			if next,err := mergeCatalog(Apps,disk.Doc); err == nil { Apps = next }
		}
	}
}
func cachedDocument(apps []App) catalogDoc {
	doc := catalogDoc{Schema:1,Apps:make([]catalogEntry,0,len(apps))}
	for _, a := range apps {
		enabled, access := !a.Disabled, "public"
		if a.Paid { access = "private" }
		doc.Apps = append(doc.Apps,catalogEntry{App:a,Enabled:&enabled,Access:access})
	}
	return doc
}
func persistCatalog(origin string, apps []App) {
	b,err := json.Marshal(catalogDisk{Origin:origin,Doc:cachedDocument(apps)})
	if err != nil || len(b)>maxCatalogBytes*2 { return }
	dir := filepath.Dir(catalogCachePath())
	if os.MkdirAll(dir,0o755)!=nil { return }
	f,err := os.CreateTemp(dir,"catalog-*.tmp")
	if err != nil {return}
	p := f.Name()
	defer os.Remove(p)
	_, err = f.Write(b)
	cerr := f.Close()
	if err == nil && cerr == nil { _ = os.Rename(p,catalogCachePath()) }
}
func fetchCatalog(previous []App) ([]App,error) {
	origin := catalogOrigin()
	req,err := http.NewRequest("GET",origin+"/v1/apps",nil)
	if err != nil { return nil,err }
	req.Header.Set("User-Agent",userAgent)
	res,err := catalogHTTP.Do(req)
	if err != nil { return nil,errors.New("app catalogue unavailable") }
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK { return nil,fmt.Errorf("app catalogue HTTP %d",res.StatusCode) }
	b,err := io.ReadAll(io.LimitReader(res.Body,maxCatalogBytes+1))
	if err != nil || len(b)>maxCatalogBytes { return nil,errors.New("invalid app catalogue size") }
	var doc catalogDoc
	if err=json.Unmarshal(b,&doc); err != nil {return nil,errors.New("invalid app catalogue")}
	next,err := mergeCatalog(previous,doc)
	if err==nil { persistCatalog(origin,next) }
	return next,err
}
