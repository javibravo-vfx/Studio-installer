package main

// GitHub's API allows 60 requests an hour per network without an account, and a studio shares
// one network. So:
//   - every API answer is cached (~/.studio-toolbar/installer-cache.json) and asked again with
//     its ETag: "not modified" answers don't count against the limit;
//   - when the limit is reached, the cached answer is used, or the version is read from the
//     release page (github.com/<repo>/releases/latest, not the API);
//   - the shared library's last commit comes from its Atom feed (not the API).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type cacheEntry struct {
	ETag string    `json:"etag"`
	Body string    `json:"body"`
	Time time.Time `json:"time"`
}

var (
	cacheMu   sync.Mutex
	cacheData map[string]cacheEntry
	cachePath = func() string {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".studio-toolbar", "installer-cache.json")
	}()
	// rateLimitReset: set when GitHub said the limit was reached (shown in the window).
	rateLimitReset time.Time
)

type rateLimitError struct{ reset time.Time }

func (e *rateLimitError) Error() string {
	if e.reset.IsZero() {
		return "GitHub's limit for this network was reached — try again in a while"
	}
	return "GitHub's limit for this network was reached — try again at " + e.reset.Format("15:04")
}

func cacheGet(url string) (cacheEntry, bool) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if cacheData == nil {
		cacheData = map[string]cacheEntry{}
		if b, err := os.ReadFile(cachePath); err == nil {
			json.Unmarshal(b, &cacheData)
		}
	}
	e, ok := cacheData[url]
	return e, ok
}

func cachePut(url string, e cacheEntry) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	cacheData[url] = e
	if b, err := json.Marshal(cacheData); err == nil {
		os.MkdirAll(filepath.Dir(cachePath), 0o755)
		os.WriteFile(cachePath+".tmp", b, 0o644)
		os.Rename(cachePath+".tmp", cachePath)
	}
}

// apiGet: a GitHub API URL, with the cache / ETag / limit handling above.
func apiGet(url string) ([]byte, error) {
	cached, has := cacheGet(url)
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	if has && cached.ETag != "" {
		req.Header.Set("If-None-Match", cached.ETag)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		// Go can't connect: curl.exe (no ETag), else the cached answer
		out, cerr := getCurl(url, "")
		if cerr == nil {
			lastVia = "curl"
			cachePut(url, cacheEntry{Body: string(out), Time: time.Now()})
			return out, nil
		}
		if has {
			lastVia = "cache"
			return []byte(cached.Body), nil
		}
		return nil, fmt.Errorf("no connection to GitHub (%v; %v)", shortErr(err), cerr)
	}
	defer resp.Body.Close()
	lastVia = "go"
	switch {
	case resp.StatusCode == 304 && has:
		return []byte(cached.Body), nil
	case resp.StatusCode == 200:
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		cachePut(url, cacheEntry{ETag: resp.Header.Get("ETag"), Body: string(b), Time: time.Now()})
		return b, nil
	case resp.StatusCode == 403 || resp.StatusCode == 429:
		rl := &rateLimitError{}
		if s, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			rl.reset = time.Unix(s, 0)
		}
		if resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.StatusCode == 429 || rl.reset.After(time.Now()) {
			rateLimitReset = rl.reset
			if rateLimitReset.IsZero() {
				rateLimitReset = time.Now().Add(time.Hour)
			}
			if has {
				return []byte(cached.Body), nil
			}
			return nil, rl
		}
	}
	return nil, &httpStatusError{url, resp.StatusCode}
}

var noRedirect = &http.Client{Timeout: 30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

var tagRe = regexp.MustCompile(`/releases/tag/([^/?#]+)`)

// releaseTagFromPage: the latest release's tag from github.com/<repo>/releases/latest (a redirect
// to .../releases/tag/<tag>) — no API, no limit.
func releaseTagFromPage(repo string) (string, error) {
	url := "https://github.com/" + repo + "/releases/latest"
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", userAgent)
	loc := ""
	if resp, err := noRedirect.Do(req); err == nil {
		loc = resp.Header.Get("Location")
		resp.Body.Close()
	} else if exe := curlPath(); exe != "" {
		cmd := execCommand(exe, "-s", "-o", os.DevNull, "-w", "%{redirect_url}", "-A", userAgent, url)
		if out, err := cmd.Output(); err == nil {
			loc = strings.TrimSpace(string(out))
		}
	}
	if m := tagRe.FindStringSubmatch(loc); m != nil {
		return m[1], nil
	}
	return "", errors.New("can't read the latest release of " + repo)
}

var (
	atomEntry = regexp.MustCompile(`(?s)<entry>.*?</entry>`)
	atomSHA   = regexp.MustCompile(`Commit/([0-9a-f]{40})`)
	atomDate  = regexp.MustCompile(`<updated>([^<]+)</updated>`)
	atomTitle = regexp.MustCompile(`(?s)<title>\s*(.*?)\s*</title>`)
)

// latestCommitAtom: the branch's last commit from its Atom feed (github.com, not the API).
func latestCommitAtom(repo, branch string) (Remote, error) {
	var sb strings.Builder
	if err := getGo(fmt.Sprintf("https://github.com/%s/commits/%s.atom", repo, branch), &sb, nil); err != nil {
		out, cerr := getCurl(fmt.Sprintf("https://github.com/%s/commits/%s.atom", repo, branch), "")
		if cerr != nil {
			return Remote{}, err
		}
		sb.Reset()
		sb.Write(out)
	}
	e := atomEntry.FindString(sb.String())
	m := atomSHA.FindStringSubmatch(e)
	if m == nil {
		return Remote{}, errors.New("no commits in the feed of " + repo)
	}
	date := ""
	if d := atomDate.FindStringSubmatch(e); d != nil && len(d[1]) >= 10 {
		date = d[1][:10]
	}
	title := ""
	if t := atomTitle.FindStringSubmatch(e); t != nil {
		title = htmlUnescape(t[1])
	}
	return Remote{Version: m[1][:7], Notes: date + "  ·  " + title, URL: "https://github.com/" + repo + "/commit/" + m[1],
		DownloadURL: fmt.Sprintf("https://codeload.github.com/%s/zip/%s", repo, m[1])}, nil
}

func htmlUnescape(s string) string {
	return strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'").Replace(s)
}
