package main

// GitHub: latest release / branch commit, and downloads.
// Go's own HTTPS first; if it can't connect (a firewall that only lets some programs out, a
// proxy…) the same request goes through Windows' curl.exe. Every download is checked against the
// size and sha256 GitHub publishes for the asset.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const apiBase = "https://api.github.com"

// apiBaseURL / pageBaseURL: GitHub (tests point them at a local server).
var apiBaseURL, pageBaseURL = apiBase, "https://github.com"

const userAgent = "Studio-installer"

var httpClient = &http.Client{Timeout: 60 * time.Second}

// lastVia: "go" or "curl" — how the last request went out (shown in the window).
var lastVia = "go"

// httpStatusError: the server answered (curl would get the same answer).
type httpStatusError struct {
	URL  string
	Code int
}

func (e *httpStatusError) Error() string { return fmt.Sprintf("%s — HTTP %d", e.URL, e.Code) }

func curlPath() string {
	if p, err := exec.LookPath("curl.exe"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		p := filepath.Join(os.Getenv("SystemRoot"), "System32", "curl.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("curl"); err == nil {
		return p
	}
	return ""
}

func getGo(url string, w io.Writer, progress func(done, total int64)) error {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	if strings.HasPrefix(url, apiBase) {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return &httpStatusError{url, resp.StatusCode}
	}
	total, done := resp.ContentLength, int64(0)
	buf := make([]byte, 64<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return werr
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
	}
}

func getCurl(url, dest string) ([]byte, error) {
	exe := curlPath()
	if exe == "" {
		return nil, errors.New("curl.exe not found")
	}
	args := []string{"-fsSL", "--retry", "2", "--connect-timeout", "30", "-A", userAgent}
	if dest != "" {
		args = append(args, "-o", dest)
	}
	args = append(args, url)
	cmd := exec.Command(exe, args...)
	hideWindow(cmd)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New("curl: " + msg)
	}
	return out, nil
}

// fetch returns the body of url (Go first, curl.exe when Go can't connect).
func fetch(url string) ([]byte, error) {
	var sb strings.Builder
	err := getGo(url, &sb, nil)
	if err == nil {
		lastVia = "go"
		return []byte(sb.String()), nil
	}
	var he *httpStatusError
	if errors.As(err, &he) {
		return nil, err
	}
	out, cerr := getCurl(url, "")
	if cerr != nil {
		return nil, fmt.Errorf("no connection to GitHub (%v; %v)", shortErr(err), cerr)
	}
	lastVia = "curl"
	return out, nil
}

func shortErr(err error) string {
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i > 0 && len(s) > 90 {
		s = s[i+2:]
	}
	return s
}

func fetchJSON(url string, v any) error {
	b, err := apiGet(url)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Remote: what GitHub has for an app.
type Remote struct {
	Version, Notes, URL string
	Tag                 string
	DownloadURL         string
	Size                int64
	SHA256              string
	PrivateApp          string // commercial distribution service, not a GitHub URL
}

func latestRelease(repo string) (Remote, map[string]Remote, error) {
	var r struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		HTML   string `json:"html_url"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := fetchJSON(fmt.Sprintf("%s/repos/%s/releases/latest", apiBaseURL, repo), &r); err != nil {
		var rl *rateLimitError
		if !errors.As(err, &rl) {
			return Remote{}, nil, err
		}
		// the limit, and nothing cached: the tag from the release page; assets by name (nil map)
		tag, terr := releaseTagFromPage(repo)
		if terr != nil {
			return Remote{}, nil, err
		}
		return Remote{Version: strings.TrimPrefix(tag, "v"), Tag: tag, URL: "https://github.com/" + repo + "/releases/tag/" + tag,
			Notes: "(Release notes not shown: " + rl.Error() + ".)"}, nil, nil
	}
	if rateLimitReset.After(time.Now()) {
		// the limit: that answer may be an old one from the cache — the release page (no limit)
		// says if there is a newer release; then that one, assets by name
		if tag, err := releaseTagFromPage(repo); err == nil && tag != r.Tag {
			return Remote{Version: strings.TrimPrefix(tag, "v"), Tag: tag, URL: "https://github.com/" + repo + "/releases/tag/" + tag,
				Notes: "(Release notes not shown: GitHub's limit for this network was reached — try again at " +
					rateLimitReset.Format("15:04") + ".)"}, nil, nil
		}
	}
	base := Remote{Version: strings.TrimPrefix(r.Tag, "v"), Tag: r.Tag, Notes: r.Body, URL: r.HTML}
	assets := map[string]Remote{}
	for _, a := range r.Assets {
		x := base
		x.DownloadURL, x.Size = a.URL, a.Size
		if strings.HasPrefix(a.Digest, "sha256:") {
			x.SHA256 = strings.TrimPrefix(a.Digest, "sha256:")
		}
		assets[a.Name] = x
	}
	return base, assets, nil
}

func latestCommit(repo string) (Remote, error) {
	if r, err := latestCommitAtom(repo, "main"); err == nil {
		return r, nil
	}
	var info struct {
		Branch string `json:"default_branch"`
	}
	if err := fetchJSON(fmt.Sprintf("%s/repos/%s", apiBase, repo), &info); err != nil {
		return Remote{}, err
	}
	if info.Branch == "" {
		info.Branch = "main"
	}
	var c struct {
		SHA    string `json:"sha"`
		HTML   string `json:"html_url"`
		Commit struct {
			Message   string `json:"message"`
			Committer struct {
				Date string `json:"date"`
			} `json:"committer"`
		} `json:"commit"`
	}
	if err := fetchJSON(fmt.Sprintf("%s/repos/%s/commits/%s", apiBase, repo, info.Branch), &c); err != nil {
		return Remote{}, err
	}
	date := c.Commit.Committer.Date
	if len(date) > 10 {
		date = date[:10]
	}
	first := strings.SplitN(c.Commit.Message, "\n", 2)[0]
	return Remote{Version: c.SHA[:7], Notes: date + "  ·  " + first, URL: c.HTML,
		DownloadURL: fmt.Sprintf("https://codeload.github.com/%s/zip/%s", repo, c.SHA)}, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// download saves url to a temp file and checks it; the caller removes the file.
func download(r Remote, progress func(done, total int64)) (string, error) {
	f, err := os.CreateTemp("", "stinstaller_*.zip")
	if err != nil {
		return "", err
	}
	path := f.Name()
	err = getGo(r.DownloadURL, f, progress)
	f.Close()
	if err != nil {
		var he *httpStatusError
		if errors.As(err, &he) {
			os.Remove(path)
			return "", err
		}
		if _, cerr := getCurl(r.DownloadURL, path); cerr != nil {
			os.Remove(path)
			return "", fmt.Errorf("no connection to GitHub (%v; %v)", shortErr(err), cerr)
		}
		lastVia = "curl"
	}
	if r.Size > 0 {
		if st, _ := os.Stat(path); st == nil || st.Size() != r.Size {
			os.Remove(path)
			return "", errors.New("download incomplete")
		}
	}
	if r.SHA256 != "" {
		if h, _ := fileSHA256(path); h != r.SHA256 {
			os.Remove(path)
			return "", errors.New("download corrupted (sha256 does not match GitHub's)")
		}
	}
	return path, nil
}

// assetOf: the named asset of a release; when the assets weren't listed (the API limit), its
// download URL by name (no size / sha256 to check — the ZIP is still checked when opened).
func assetOf(repo string, base Remote, assets map[string]Remote, name string) (Remote, bool) {
	if assets == nil {
		r := base
		r.DownloadURL = pageBaseURL + "/" + repo + "/releases/download/" + base.Tag + "/" + name
		return r, true
	}
	a, ok := assets[name]
	return a, ok
}
