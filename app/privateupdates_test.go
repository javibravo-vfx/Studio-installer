package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateUpdate(t *testing.T) {
	root, tmp := t.TempDir(), t.TempDir()
	a := findApp("addon-drivinglab")
	old := mkzip(t, tmp, "old.zip", "DrivingLab", map[string]string{
		"addon.json": `{"name":"DrivingLab","version":"2.7.1","entry":"DrivingLab.ms"}`,
		"DrivingLab.ms": "-- old\n", "old.txt": "old",
	})
	next := mkzip(t, tmp, "next.zip", "DrivingLab", map[string]string{
		"addon.json": `{"name":"DrivingLab","version":"2.7.2","entry":"DrivingLab.ms"}`,
		"DrivingLab.ms": "-- new\n",
	})
	payload, err := os.ReadFile(next)
	if err != nil { t.Fatal(err) }
	hash, _ := fileSHA256(next)
	key := strings.Repeat("a", 48)
	meta := privateRelease{App:a.Key, Version:"2.7.2", Size:int64(len(payload)), SHA256:hash}
	previousAccess, previousHTTP := updateAccess, privateHTTP
	t.Cleanup(func(){ updateAccess, privateHTTP = previousAccess, previousHTTP })
	var downloads int
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request){
		switch r.URL.Path {
		case "/v1/catalog/"+a.Key:
			if r.Header.Get("Authorization") != "" { t.Error("catalog received secret") }
			json.NewEncoder(w).Encode(meta)
		case "/v1/download/"+a.Key+"/2.7.2":
			if r.Header.Get("Authorization") != "Bearer "+key { http.Error(w,"no",401); return }
			downloads++
			w.Write(payload)
		case "/v1/access":
			if r.Header.Get("Authorization") != "Bearer "+key { http.Error(w,"no",401); return }
			w.Write([]byte("ok"))
		default:
			http.NotFound(w,r)
		}
	}))
	defer s.Close()
	privateHTTP = s.Client()
	updateAccess = privateAccess{URL:s.URL, Key:key}
	if err := checkPrivateAccess(updateAccess); err != nil { t.Fatal(err) }
	r, err := available(a)
	if err != nil || r.Version != "2.7.2" || r.PrivateApp != a.Key { t.Fatal(r,err) }
	// Without an access key the first installation is the ZIP; nothing is requested.
	withKey := updateAccess
	updateAccess = privateAccess{}
	if _, err = update(root,a,r,nil); err == nil || downloads != 0 || installedOn(root,a) != nil {
		t.Fatal("first installation without access must be refused")
	}
	// A key the service rejects installs nothing.
	updateAccess = privateAccess{URL:s.URL, Key:strings.Repeat("c",48)}
	if _, err = update(root,a,r,nil); err == nil || installedOn(root,a) != nil {
		t.Fatal("first installation with a rejected key must fail")
	}
	// With it: installs directly, and again after the plugin was removed.
	updateAccess = withKey
	fresh := t.TempDir()
	for i := 0; i < 2; i++ {
		rep, err := update(fresh,a,r,nil)
		if err != nil || rep.Version != "2.7.2" || rep.Previous != "" { t.Fatal(rep,err) }
		if read(filepath.Join(appDir(fresh,a),"DrivingLab.ms")) != "-- new\n" { t.Fatal("not installed") }
		if rep, err = update(fresh,a,r,nil); err != nil || rep.Previous != "2.7.2" { t.Fatal("reinstall", rep, err) }
		older := r
		older.Version = "2.7.1"
		if _, err = update(fresh,a,older,nil); err == nil { t.Fatal("downgraded") }
		if err = os.RemoveAll(appDir(fresh,a)); err != nil { t.Fatal(err) }
	}
	if _, _, err = installAddonZip(root, old, nil); err != nil { t.Fatal(err) }
	p := filepath.Join(appDir(root,a),"my_notes.txt")
	os.WriteFile(p,[]byte("mine"),0o644)
	// A damaged ZIP must not touch installed files.
	bad := r
	bad.SHA256 = strings.Repeat("0",64)
	if _, err = update(root,a,bad,nil); err == nil || read(filepath.Join(appDir(root,a),"DrivingLab.ms")) != "-- old\n" {
		t.Fatal("bad digest accepted or installation touched")
	}
	rep, err := update(root,a,r,nil)
	if err != nil || rep.Version != "2.7.2" { t.Fatal(rep,err) }
	if !bytes.Equal([]byte(read(p)),[]byte("mine")) || isFile(filepath.Join(appDir(root,a),"old.txt")) {
		t.Fatal("user data or obsolete package files not handled correctly")
	}
	if v, err := rollback(root,a); v != "2.7.1" || err != nil {
		t.Fatal(v,err)
	}
	if read(filepath.Join(appDir(root,a),"DrivingLab.ms")) != "-- old\n" { t.Fatal("rollback content wrong") }
	updateAccess.Key = strings.Repeat("b",48)
	if _, err := update(root,a,r,nil); err == nil { t.Fatal("unauthorized download succeeded") }
}
