package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func appByKey(apps []App,key string) *App {
	for i:=range apps { if apps[i].Key==key {return &apps[i]} }
	return nil
}
func catalogDemo() catalogEntry {
	enabled:=true
	return catalogEntry{App:App{Key:"newapp", Label:"New App",Repo:"javibravo-vfx/NewApp",Folder:"NewApp",Kind:"release",Asset:"NewApp-{v}.zip",ZipPrefix:"NewApp",PC:true,Exe:"NewApp.exe"},Enabled:&enabled,Access:"public"}
}
func TestCatalogChangesAndRetirement(t *testing.T) {
	doc:=cachedDocument(defaultApps)
	enabled:=false
	for i:=range doc.Apps {
		e:=&doc.Apps[i]
		switch e.Key {
		case "photolitefast": e.Access="private"; e.Repo=""
		case "addon-drivinglab": e.Access="public"
		case "vfxexplorer": e.Enabled=&enabled
		}
	}
	doc.Apps=append(doc.Apps,catalogDemo())
	next,err:=mergeCatalog(defaultApps,doc)
	if err!=nil {t.Fatal(err)}
	if !appByKey(next,"photolitefast").Paid || appByKey(next,"addon-drivinglab").Paid ||
		!appByKey(next,"vfxexplorer").Disabled || appByKey(next,"newapp")==nil {t.Fatal("policy changes not applied")}
	root:=t.TempDir()
	a:=appByKey(next,"vfxexplorer")
	if err=os.MkdirAll(appDir(root,a),0755);err!=nil {t.Fatal(err)}
	p:=filepath.Join(appDir(root,a),a.Exe)
	if err=os.WriteFile(p,[]byte("my app"),0644);err!=nil {t.Fatal(err)}
	if _,err=available(a);err==nil {t.Fatal("retired app may query remote")}
	if _,err=update(root,a,Remote{},nil);err==nil || read(p)!="my app" {t.Fatal("retired download or file modification")}
	doc.Apps=doc.Apps[:len(doc.Apps)-1]
	retired,err:=mergeCatalog(next,doc)
	if err!=nil || appByKey(retired,"newapp")==nil || !appByKey(retired,"newapp").Disabled {t.Fatal("missing entry did not become a tombstone",err)}
	reloaded,err:=mergeCatalog(defaultApps,cachedDocument(retired))
	if err!=nil || !appByKey(reloaded,"newapp").Disabled {t.Fatal("retired identity lost after restart",err)}
}
func TestCatalogRejectsUnsafeChanges(t *testing.T) {
	for _,bad:=range []func(*catalogDoc){
		func(d *catalogDoc){e:=catalogDemo();e.Folder="../Other";d.Apps=append(d.Apps,e)},
		func(d *catalogDoc){e:=catalogDemo();e.Key="addon-drivinglab";d.Apps=append(d.Apps,e)},
		func(d *catalogDoc){e:=catalogDemo();e.Folder="PhotoLiteFast";d.Apps=append(d.Apps,e)},
		func(d *catalogDoc){e:=catalogDemo();e.Repo="other/Untrusted";d.Apps=append(d.Apps,e)},
		func(d *catalogDoc){e:=catalogDemo();e.Exe="NUL.exe";d.Apps=append(d.Apps,e)},
		func(d *catalogDoc){for i:=range d.Apps{if d.Apps[i].Key=="max"{d.Apps[i].Folder="new-max"}}},
		func(d *catalogDoc){d.Apps[0].Access="private"},
		func(d *catalogDoc){d.Apps[0].Enabled=nil},
	} {
		d:=cachedDocument(defaultApps);bad(&d)
		if _,err:=mergeCatalog(defaultApps,d);err==nil {t.Fatal("accepted unsafe catalogue")}
	}
}
func TestCatalogFetchAndOfflineCache(t *testing.T) {
	origAccess,origHTTP,origPath,origApps:=updateAccess,catalogHTTP,settingsPath,Apps
	t.Cleanup(func(){updateAccess,catalogHTTP,settingsPath,Apps=origAccess,origHTTP,origPath,origApps})
	settingsPath=filepath.Join(t.TempDir(),"installer.json")
	doc:=cachedDocument(defaultApps);doc.Apps=append(doc.Apps,catalogDemo())
	serve:=true
	s:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path!="/v1/apps" || r.Header.Get("Authorization")!="" {t.Error("wrong endpoint or key leaked")}
		if !serve {http.Error(w,"offline",503);return}
		json.NewEncoder(w).Encode(doc)
	}))
	defer s.Close()
	updateAccess=privateAccess{URL:s.URL,Key:strings.Repeat("a",48)}
	catalogHTTP=s.Client()
	next,err:=fetchCatalog(defaultApps)
	if err!=nil || appByKey(next,"newapp")==nil {t.Fatal(err)}
	serve=false
	if _,err=fetchCatalog(next);err==nil {t.Fatal("expected unavailable service")}
	Apps=append([]App(nil),defaultApps...)
	loadCachedCatalog()
	if appByKey(Apps,"newapp")==nil {t.Fatal("offline cache did not retain new app")}
}

func TestPrivatePortableAppUpdate(t *testing.T) {
	origApps,origAccess,origHTTP:=Apps,updateAccess,privateHTTP
	t.Cleanup(func(){Apps,updateAccess,privateHTTP=origApps,origAccess,origHTTP})
	doc:=cachedDocument(defaultApps)
	e:=catalogDemo();e.Access="private";e.Repo=""
	doc.Apps=append(doc.Apps,e)
	next,err:=mergeCatalog(defaultApps,doc)
	if err!=nil {t.Fatal(err)}
	Apps=next
	a:=findApp("newapp")
	root,tmp:=t.TempDir(),t.TempDir()
	old:=mkzip(t,tmp,"old.zip","NewApp",map[string]string{"NewApp.exe":"old","readme.txt":"old"})
	newZip:=mkzip(t,tmp,"new.zip","NewApp",map[string]string{"NewApp.exe":"new"})
	payload,err:=os.ReadFile(newZip);if err!=nil{t.Fatal(err)}
	hash,_:=fileSHA256(newZip)
	meta:=privateRelease{App:a.Key,Version:"2.0.0",Size:int64(len(payload)),SHA256:hash}
	key:=strings.Repeat("a",48)
	s:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/v1/catalog/newapp" {json.NewEncoder(w).Encode(meta);return}
		if r.URL.Path=="/v1/download/newapp/2.0.0" && r.Header.Get("Authorization")=="Bearer "+key {w.Write(payload);return}
		http.Error(w,"unauthorized",401)
	}))
	defer s.Close()
	privateHTTP=s.Client()
	updateAccess=privateAccess{URL:s.URL,Key:key}
	r,err:=available(a);if err!=nil {t.Fatal(err)}
	updateAccess=privateAccess{}
	if _,err=update(root,a,r,nil);err==nil {t.Fatal("private first install permitted without access")}
	updateAccess=privateAccess{URL:s.URL,Key:key}
	fresh:=t.TempDir()
	if _,err=update(fresh,a,r,nil);err!=nil {t.Fatal(err)}
	if read(filepath.Join(appDir(fresh,a),a.Exe))!="new" {t.Fatal("first install with access failed")}
	if _,err=installZip(root,a,old,"1.0.0",nil);err!=nil {t.Fatal(err)}
	if _,err=update(root,a,r,nil);err!=nil {t.Fatal(err)}
	if read(filepath.Join(appDir(root,a),a.Exe))!="new" {t.Fatal("wrong file")}
	if _,err=rollback(root,a);err!=nil {t.Fatal(err)}
	if read(filepath.Join(appDir(root,a),a.Exe))!="old" {t.Fatal("rollback failed")}
}
