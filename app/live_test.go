package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLiveGitHub(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("LIVE=1")
	}
	cachePath = filepath.Join(t.TempDir(), "c.json")
	tag, err := releaseTagFromPage("javibravo-vfx/StudioToolbar-max")
	t.Log("tag from page:", tag, err)
	r, err := available(findApp("max"))
	t.Log("api:", r.Version, r.DownloadURL, r.Size, r.SHA256 != "", err)
	r2, err := available(findApp("max"))
	t.Log("api again (etag):", r2.Version, err, lastVia)
	c, err := latestCommitAtom("javibravo-vfx/Studio-installer", "main")
	t.Log("atom:", c.Version, c.Notes, err)
}
