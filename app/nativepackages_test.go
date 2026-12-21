package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func nativeFixture(version string) map[string]string {
	xml := `<?xml version="1.0" encoding="utf-8"?><ApplicationPackage SchemaVersion="1.0" Name="Overscan Modifier" AppVersion="`+version+`"><CompanyDetails Name="Javi Bravo"/>`
	files:=map[string]string{"addon.json":fmt.Sprintf(`{"name":"Overscan Modifier","version":%q,"kind":"max-package"}`,version)}
	for _,year:=range []string{"2025","2026","2027"}{
		xml+=fmt.Sprintf(`<Components Description="plugins parts"><RuntimeRequirements OS="Win64" Platform="3ds Max" SeriesMin="%s" SeriesMax="%s"/><ComponentEntry AppName="OverscanModifier" Version="%s" ModuleName="./Contents/%s/OverscanModifier.dlm"/></Components>`,year,year,version,year)
		files["Contents/"+year+"/OverscanModifier.dlm"]=year+" "+version
	}
	xml+=`<Components Description="macroscripts parts"><RuntimeRequirements OS="Win64" Platform="3ds Max" SeriesMin="2025" SeriesMax="2027"/><ComponentEntry AppName="Shared" ModuleName="./Contents/scripts/Menu.mcr"/></Components></ApplicationPackage>`
	files["PackageContents.xml"]=xml
	files["Contents/scripts/Menu.mcr"]="macro"
	return files
}

func TestNativePluginSelection(t *testing.T){
	tmp:=t.TempDir()
	origSettings,origSkip,origPaths:=settingsPath,skipHooks,appPaths
	t.Cleanup(func(){settingsPath,skipHooks,appPaths=origSettings,origSkip,origPaths})
	settingsPath=filepath.Join(tmp,"settings.json")
	loadAppPaths()
	t.Setenv("ProgramData",filepath.Join(tmp,"ProgramData"))
	root:=filepath.Join(tmp,"studio")
	pf:=filepath.Join(tmp,"ProgramFiles")
	env:=Env{AppData:filepath.Join(tmp,"Roaming"), LocalAppData:filepath.Join(tmp,"Local"),ProgramFiles:[]string{pf}}
	for _,year:=range []string{"2025","2026","2027"}{
		if err:=writeText(filepath.Join(pf,"Autodesk","3ds Max "+year,"3dsmax.exe"),"fake");err!=nil{t.Fatal(err)}
	}
	if _,_,err:=installAddonZip(root,mkzip(t,tmp,"overscan1.zip","OverscanModifier",nativeFixture("0.1.16")),nil);err!=nil{t.Fatal(err)}
	setHookSkipped("addon-overscanmodifier","2026",true)
	setHookSkipped("max","2025",true) // toolbar hooks are independent
	setHookSkipped("addon-studiooutliner","2027",true) // other plugins independent
	loadAppPaths()
	if !hookSkipped("addon-overscanmodifier","2026"){t.Fatal("plugin choice not persisted")}
	dest:=filepath.Join(maxPackagesDir(env),"OverscanModifier")
	drive:=filepath.Join(root,"max","tools","OverscanModifier")
	if _,err:=syncMaxPackages(root,env);err!=nil{t.Fatal(err)}
	years,err:=nativeAvailableYears(dest,maxVersions(env))
	if err!=nil || !reflect.DeepEqual(years,[]string{"2025","2027"}){t.Fatalf("wrong local years: %v %v",years,err)}
	if isFile(filepath.Join(dest,"Contents","2026","OverscanModifier.dlm")) || !isFile(filepath.Join(dest,"Contents","2025","OverscanModifier.dlm")){t.Fatal("incorrect native binaries copied")}
	if !isFile(filepath.Join(dest,"Contents","scripts","Menu.mcr")) || strings.Count(read(filepath.Join(dest,"PackageContents.xml")),`Description="macroscripts parts"`)!=2{t.Fatal("shared macro was not scoped to both chosen versions")}
	if read(filepath.Join(drive,"PackageContents.xml"))!=nativeFixture("0.1.16")["PackageContents.xml"] || !isFile(filepath.Join(drive,"Contents","2026","OverscanModifier.dlm")){t.Fatal("shared package changed")}
	if _,_,err=installAddonZip(root,mkzip(t,tmp,"overscan2.zip","OverscanModifier",nativeFixture("0.1.17")),nil);err!=nil{t.Fatal(err)}
	if _,err=syncMaxPackages(root,env);err!=nil{t.Fatal(err)}
	if read(filepath.Join(dest,"Contents","2025","OverscanModifier.dlm"))!="2025 0.1.17" || isFile(filepath.Join(dest,"Contents","2026","OverscanModifier.dlm")){t.Fatal("update forgot local selection")}
	if _,err=rollback(root,addonApp(&AddonInfo{Name:"Overscan Modifier",Slug:"OverscanModifier"}));err!=nil{t.Fatal(err)}
	if _,err=syncMaxPackages(root,env);err!=nil{t.Fatal(err)}
	if read(filepath.Join(dest,"Contents","2027","OverscanModifier.dlm"))!="2027 0.1.16"{t.Fatal("rollback")}
	setHookSkipped("addon-overscanmodifier","2025",true)
	setHookSkipped("addon-overscanmodifier","2027",true)
	if _,err=syncMaxPackages(root,env);err!=nil{t.Fatal(err)}
	if isDir(dest)||!isDir(drive){t.Fatal("deselecting all must remove local copy only")}
	// Re-enable one year. A hand-installed legacy .dlm must not be duplicated.
	setHookSkipped("addon-overscanmodifier","2027",false)
	legacy:=filepath.Join(pf,"Autodesk","3ds Max 2027","plugins","OverscanModifier-Max2027.dlm")
	if err=writeText(legacy,"manual");err!=nil{t.Fatal(err)}
	if _,err=syncMaxPackages(root,env);err==nil||isDir(dest)||read(legacy)!="manual"{t.Fatal("manual DLM conflict not protected")}
	os.Remove(legacy)
	if _,err=syncMaxPackages(root,env);err!=nil{t.Fatal(err)}
	if years,err=nativeAvailableYears(dest,maxVersions(env));err!=nil||!reflect.DeepEqual(years,[]string{"2027"}){t.Fatal("re-enable selected year",years,err)}
}
func TestNativeCatalogueVersions(t *testing.T){
	d:=cachedDocument(defaultApps)
	for i:=range d.Apps{if d.Apps[i].Plugin=="max"{d.Apps[i].MaxVersions=[]string{"2025","2027"};break}}
	if _,err:=mergeCatalog(defaultApps,d);err!=nil{t.Fatal(err)}
	for i:=range d.Apps{if d.Apps[i].Plugin=="max"{d.Apps[i].MaxVersions=[]string{"2025","2025"};break}}
	if _,err:=mergeCatalog(defaultApps,d);err==nil{t.Fatal("duplicate native version accepted")}
}
