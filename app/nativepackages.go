package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Native packages carry separate Autodesk Components for their supported Max
// years. The shared source is immutable; only the local, managed copy is
// filtered. Keep the other package metadata and component contents intact.
var nativeYearRE = regexp.MustCompile(`^20[0-9]{2}$`)

type nativeComponent struct {
	start, end int
	tokens []xml.Token
	min, max string
	plugin bool
	modules []string
}

func xmlAttr(attrs []xml.Attr, name string) string {
	for _, a := range attrs { if a.Name.Local == name { return a.Value } }
	return ""
}
func (c nativeComponent) accepts(year string) bool {
	return (c.min == "" || c.min == "0" || year >= c.min) && (c.max == "" || c.max == "0" || year <= c.max)
}
func nativeComponents(data []byte) ([]nativeComponent, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var groups []nativeComponent
	depth := 0
	root := false
	for {
		before := int(d.InputOffset())
		t, err := d.Token()
		if err == io.EOF { break }
		if err != nil { return nil, err }
		switch v := t.(type) {
		case xml.StartElement:
			if depth == 0 {
				if root || v.Name.Local != "ApplicationPackage" { return nil, fmt.Errorf("expected Autodesk ApplicationPackage") }
				root = true
			}
			if depth == 1 && v.Name.Local == "Components" {
				group := nativeComponent{start: before, plugin: strings.EqualFold(xmlAttr(v.Attr,"Description"),"plugins parts"), tokens: []xml.Token{xml.CopyToken(v)}}
				level, requirements := 1, 0
				for level > 0 {
					t, err = d.Token()
					if err != nil { return nil, err }
					group.tokens = append(group.tokens, xml.CopyToken(t))
					switch el := t.(type) {
					case xml.StartElement:
						if level == 1 && el.Name.Local == "RuntimeRequirements" {
							requirements++
							group.min,group.max = xmlAttr(el.Attr,"SeriesMin"),xmlAttr(el.Attr,"SeriesMax")
							for _, bound := range []string{group.min,group.max} {
								if bound != "" && bound != "0" && !nativeYearRE.MatchString(bound) { return nil,fmt.Errorf("unsupported Max version range %s",bound) }
							}
						}
						if level == 1 && el.Name.Local == "ComponentEntry" {
							group.modules = append(group.modules, xmlAttr(el.Attr,"ModuleName"))
						}
						level++
					case xml.EndElement: level--
					}
				}
				if requirements != 1 || len(group.modules)==0 { return nil,fmt.Errorf("invalid native component") }
				group.end=int(d.InputOffset())
				groups=append(groups,group)
				continue
			}
			depth++
		case xml.EndElement: depth--
		}
	}
	if !root || depth != 0 || len(groups)==0 { return nil,fmt.Errorf("no native package components") }
	return groups,nil
}
func nativeSupports(groups []nativeComponent, year string) bool {
	for _, g := range groups { if g.plugin && g.accepts(year) { return true } }
	return false
}
func nativeAvailableYears(dir string, candidates []string) ([]string, error) {
	b,err:=os.ReadFile(filepath.Join(dir,"PackageContents.xml"))
	if err!=nil {return nil,err}
	groups,err:=nativeComponents(b)
	if err!=nil{return nil,err}
	var years []string
	for _,y:=range candidates {if nativeSupports(groups,y){years=append(years,y)}}
	return years,nil
}
func encodeNativeGroup(c nativeComponent, year string) ([]byte,error) {
	var out bytes.Buffer
	enc:=xml.NewEncoder(&out)
	level:=0
	for _,raw:=range c.tokens {
		t:=xml.CopyToken(raw)
		switch el:=t.(type) {
		case xml.StartElement:
			if level==1 && el.Name.Local=="RuntimeRequirements" {
				attrs:=make([]xml.Attr,0,len(el.Attr)+2)
				for _,a:=range el.Attr {if a.Name.Local!="SeriesMin" && a.Name.Local!="SeriesMax" {attrs=append(attrs,a)}}
				el.Attr=append(attrs,xml.Attr{Name:xml.Name{Local:"SeriesMin"},Value:year},xml.Attr{Name:xml.Name{Local:"SeriesMax"},Value:year})
				t=el
			}
			level++
		case xml.EndElement: level--
		}
		if err:=enc.EncodeToken(t);err!=nil{return nil,err}
	}
	if err:=enc.Flush();err!=nil{return nil,err}
	return out.Bytes(),nil
}

type nativePlan struct {
	xml []byte
	exclude map[string]bool // only unreferenced, year-specific package modules
	years []string
}
func versionModule(name string) string {
	name=strings.ReplaceAll(name,`\`,"/")
	name=strings.TrimPrefix(name,"./")
	parts:=strings.Split(name,"/")
	if len(parts)<3 || !strings.EqualFold(parts[0],"Contents") || !nativeYearRE.MatchString(parts[1]) {return ""}
	for _,p:=range parts {if p=="" || p=="." || p==".." || strings.ContainsAny(p,":*?"){return ""}}
	return strings.ToLower(name)
}
func filterNativePackage(data []byte, candidates []string, skip func(string) bool) (*nativePlan,error) {
	groups,err:=nativeComponents(data)
	if err!=nil{return nil,err}
	p:=&nativePlan{exclude:map[string]bool{}}
	for _,y:=range candidates {
		if nativeYearRE.MatchString(y) && nativeSupports(groups,y) && !skip(y){p.years=append(p.years,y)}
	}
	// A group shared by multiple releases (e.g. macroscripts) is copied once
	// per selected compatible release, with an exact year range.
	var out bytes.Buffer
	kept,excluded:=map[string]bool{},map[string]bool{}
	cursor:=0
	for _,g:=range groups{
		out.Write(data[cursor:g.start])
		used:=false
		for _,y:=range p.years{
			if !g.accepts(y){continue}
			b,err:=encodeNativeGroup(g,y);if err!=nil{return nil,err}
			if used{out.WriteByte('\n')}
			out.Write(b)
			used=true
		}
		for _,module:=range g.modules{
			if path:=versionModule(module);path!=""{if used{kept[path]=true}else{excluded[path]=true}}
		}
		cursor=g.end
	}
	out.Write(data[cursor:])
	for m:=range excluded{if !kept[m]{p.exclude[m]=true}}
	p.xml=out.Bytes()
	return p,nil
}

func nativePackagePlan(a AddonInfo, env Env) (*nativePlan,error) {
	years:=maxVersions(env)
	if len(years)==0 {return nil,nil} // legacy copy for environments without detected installations
	b,err:=os.ReadFile(filepath.Join(a.Dir,"PackageContents.xml"))
	if err!=nil{return nil,err}
	key:="addon-"+strings.ToLower(a.Slug)
	return filterNativePackage(b,years,func(y string)bool{return hookSkipped(key,y)})
}
// Earlier Overscan releases were installed directly into Max's plugins
// directory. Never let a managed copy load alongside these old class IDs.
func legacyOverscanPath(env Env, year string) string {
	for _,pf:=range env.ProgramFiles{
		dir:=filepath.Join(pf,"Autodesk","3ds Max "+year,"plugins")
		for _,name:=range []string{"OverscanModifier.dlm","OverscanModifier-Max"+year+".dlm"}{
			p:=filepath.Join(dir,name)
			if isFile(p){return p}
		}
	}
	return ""
}
func nativePackageExternal(env Env, slug string) bool {
	if pd:=os.Getenv("ProgramData");pd!="" && isDir(filepath.Join(pd,"Autodesk","ApplicationPlugins",slug)){return true}
	dest:=filepath.Join(maxPackagesDir(env),slug)
	return isDir(dest) && !isFile(filepath.Join(dest,pkgMark))
}
func nativePackageUnlocked(dir string) error {
	if !isDir(dir){return nil}
	return filepath.Walk(dir,func(p string,info os.FileInfo,err error)error{
		if err!=nil{return err}
		if !info.IsDir() && fileInUse(p){return fmt.Errorf("%s is in use; close 3ds Max first",filepath.Base(p))}
		return nil
	})
}

// Apply only this plugin's selection, never change a hand-installed package.
// All binaries on the drive remain available to other PCs and for rollback.
func syncOneNativePackage(env Env,a AddonInfo)(Done,error){
	result:=Done{Label:a.Name}
	if env.AppData==""{result.Msg="no AppData";return result,nil}
	target:=filepath.Join(maxPackagesDir(env),a.Slug)
	if pd:=os.Getenv("ProgramData");pd!="" && isDir(filepath.Join(pd,"Autodesk","ApplicationPlugins",a.Slug)){
		result.Msg="already installed for all users (Install.bat) — left as it is";return result,nil
	}
	if nativePackageExternal(env,a.Slug){result.Msg="already in "+target+" (installed by hand) — left as it is";return result,nil}
	plan,err:=nativePackagePlan(a,env)
	if err!=nil{return result,fmt.Errorf("%s: %w",a.Name,err)}
	if plan!=nil && strings.EqualFold(a.Slug,"OverscanModifier"){
		for _,year:=range plan.years{
			if old:=legacyOverscanPath(env,year);old!=""{
				return result,fmt.Errorf("Max %s has a manually installed Overscan Modifier: %s — close Max and move the old .dlm out of plugins, or untick this version",year,old)
			}
		}
	}
	if plan!=nil && len(plan.years)==0{
		if isFile(filepath.Join(target,pkgMark)){
			if err=nativePackageUnlocked(target);err!=nil{return result,err}
			if err=os.RemoveAll(target);err!=nil{return result,err}
		}
		result.Msg="no Max versions selected";return result,nil
	}
	// No marked folder exists yet: mark our ownership before copying, so an
	// interrupted install can safely be finished the next time.
	if !isDir(target){
		if err=os.MkdirAll(target,0755);err!=nil{return result,err}
		if err=os.WriteFile(filepath.Join(target,pkgMark),[]byte("pending\n"),0644);err!=nil{return result,err}
	}
	n,err:=mirrorNativeFiles(a.Dir,target,plan)
	if err!=nil{return result,fmt.Errorf("%s: %v — close 3ds Max and try again",a.Name,err)}
	if err=os.WriteFile(filepath.Join(target,pkgMark),[]byte(a.Version+"\n"),0644);err!=nil{return result,err}
	result.Msg="plugin up to date"
	if plan!=nil{result.Msg="Max "+strings.Join(plan.years,", ")}
	if n>0{result.Msg+=" — restart 3ds Max"}
	return result,nil
}
