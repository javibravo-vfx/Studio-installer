package main

// Commercial add-ons use a separate distribution service. The service exposes
// metadata publicly but requires a per-user access key for the ZIP. No GitHub
// credential is ever stored on or sent from a Studio Installer PC.
import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type privateAccess struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

var updateAccess privateAccess
var privateHTTP = &http.Client{
	Timeout: 5 * time.Minute,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}
var privateVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+){1,3}$`)
var privateKey = regexp.MustCompile(`^[A-Za-z0-9_-]{32,256}$`)
var errPrivateNotConfigured = errors.New("private updates not configured — use Settings or Update from ZIP")

func (c privateAccess) valid() bool {
	u, err := url.Parse(c.URL)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" &&
		u.User == nil && u.RawQuery == "" && u.Fragment == "" &&
		(u.Path == "" || u.Path == "/") && privateKey.MatchString(c.Key)
}

// needsZip: a private app that isn't here can only come from its ZIP — unless this PC has an access
// key: then it installs directly, like a public one (the service decides what the key may download).
func needsZip(a *App, installed bool) bool {
	return a.Paid && !installed && !updateAccess.valid()
}

func accessPath() string {
	return filepath.Join(filepath.Dir(settingsPath), "update-access.dat")
}

func loadPrivateAccess() {
	updateAccess = privateAccess{}
	if c := (privateAccess{URL: os.Getenv("STUDIO_UPDATES_URL"), Key: os.Getenv("STUDIO_UPDATES_KEY")}); c.valid() {
		updateAccess = c
		return
	}
	if b, err := os.ReadFile(accessPath()); err == nil {
		if b, err = unprotectAccess(b); err == nil {
			var c privateAccess
			if json.Unmarshal(b, &c) == nil && c.valid() {
				updateAccess = c
			}
		}
	}
}

func savePrivateAccess(c privateAccess) error {
	if !c.valid() {
		return errors.New("invalid HTTPS service URL or access key")
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	b, err = protectAccess(b)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(accessPath()), 0o700); err != nil {
		return err
	}
	if err = os.WriteFile(accessPath(), b, 0o600); err != nil {
		return err
	}
	updateAccess = c
	return nil
}

func privateRequest(c privateAccess, endpoint string, authorized bool) (*http.Response, error) {
	if !c.valid() {
		return nil, errPrivateNotConfigured
	}
	req, err := http.NewRequest("GET", strings.TrimRight(c.URL, "/")+endpoint, nil)
	if err != nil {
		return nil, errors.New("invalid private update request")
	}
	req.Header.Set("User-Agent", userAgent)
	if authorized {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	res, err := privateHTTP.Do(req)
	if err != nil {
		// Do not print credentials or server response bodies to the shared log.
		return nil, errors.New("private update service unreachable")
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
			return nil, errors.New("private update access rejected — check Settings")
		}
		return nil, fmt.Errorf("private update service: HTTP %d", res.StatusCode)
	}
	return res, nil
}

func checkPrivateAccess(c privateAccess) error {
	res, err := privateRequest(c, "/v1/access", true)
	if err == nil {
		res.Body.Close()
	}
	return err
}

type privateRelease struct {
	App string `json:"app"`
	Version string `json:"version"`
	Notes string `json:"notes"`
	Size int64 `json:"size"`
	SHA256 string `json:"sha256"`
}

func availablePrivate(a *App) (Remote, error) {
	res, err := privateRequest(updateAccess, "/v1/catalog/"+a.Key, false)
	if err != nil {
		return Remote{}, err
	}
	defer res.Body.Close()
	var p privateRelease
	if err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&p); err != nil {
		return Remote{}, errors.New("invalid private update catalog")
	}
	digest, err := hex.DecodeString(p.SHA256)
	if p.App != a.Key || !privateVersion.MatchString(p.Version) || p.Size <= 0 || err != nil || len(digest) != 32 {
		return Remote{}, errors.New("invalid private release metadata")
	}
	return Remote{Version: p.Version, Notes: p.Notes, Size: p.Size,
		SHA256: strings.ToLower(p.SHA256), PrivateApp: a.Key}, nil
}

func downloadPrivate(r Remote, progress func(done, total int64)) (string, error) {
	a := findApp(r.PrivateApp)
	if a == nil || a.Disabled || !a.Paid || !privateVersion.MatchString(r.Version) || r.Size <= 0 {
		return "", errors.New("invalid private download")
	}
	res, err := privateRequest(updateAccess, "/v1/download/"+r.PrivateApp+"/"+r.Version, true)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	f, err := os.CreateTemp("", "stinstaller_private_*.zip")
	if err != nil { return "", err }
	p := f.Name()
	success := false
	defer func() { f.Close(); if !success { os.Remove(p) } }()
	buf := make([]byte, 64<<10)
	var done int64
	for {
		n, readErr := res.Body.Read(buf)
		if n > 0 {
			done += int64(n)
			if done > r.Size { return "", errors.New("private download exceeds published size") }
			if _, err = f.Write(buf[:n]); err != nil { return "", err }
			if progress != nil { progress(done, r.Size) }
		}
		if readErr == io.EOF { break }
		if readErr != nil { return "", readErr }
	}
	if err = f.Close(); err != nil { return "", err }
	if done != r.Size { return "", errors.New("private download incomplete") }
	if h, err := fileSHA256(p); err != nil || h != r.SHA256 {
		return "", errors.New("private download checksum mismatch")
	}
	success = true
	return p, nil
}
