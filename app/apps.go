package main

// App is one thing the installer puts on the studio drive (<root>\<Folder>).
//
//	Kind "release": latest GitHub release, asset <Asset with {v}>
//	Kind "branch":  no releases, the default branch as a zip; its version is the short commit
//	ZipPrefix:      folder inside the zip with the files ("*" = the zip's single top folder)
//	VersionFile:    fallback when there is no install stamp: a file with VERSION = "x.y.z"
//	KeepEdited:     paths where a file the user edited is kept on update
//	DCC:            the program this toolbar is hooked into on a PC (local.go)
type App struct {
	Key, Label, Repo, Folder string
	Kind, Asset, ZipPrefix   string
	VersionFile              string
	KeepEdited               []string
	DCC                      string
}

var Apps = []App{
	{Key: "shared", Label: "Shared library", Repo: "javibravo-vfx/StudioToolbar-shared", Folder: "shared",
		Kind: "branch", ZipPrefix: "*", KeepEdited: []string{"lookdev/"}},
	{Key: "max", Label: "3ds Max", Repo: "javibravo-vfx/StudioToolbar-max", Folder: "max", Kind: "release",
		Asset: "StudioToolbar-max-{v}.zip", ZipPrefix: "StudioToolbar-max", VersionFile: "StudioToolbar-max.py", DCC: "max"},
	{Key: "nuke", Label: "Nuke", Repo: "javibravo-vfx/StudioToolbar-nuke", Folder: "nuke", Kind: "release",
		Asset: "StudioToolbar-nuke-{v}.zip", ZipPrefix: "StudioToolbar-nuke", VersionFile: "python/studiotoolbar_nuke.py", DCC: "nuke"},
	{Key: "maya", Label: "Maya", Repo: "javibravo-vfx/StudioToolbar-maya", Folder: "maya", Kind: "release",
		Asset: "StudioToolbar-maya-{v}.zip", ZipPrefix: "StudioToolbar-maya", VersionFile: "scripts/studiotoolbar_maya.py", DCC: "maya"},
	{Key: "houdini", Label: "Houdini", Repo: "javibravo-vfx/StudioToolbar-houdini", Folder: "houdini", Kind: "release",
		Asset: "StudioToolbar-houdini-{v}.zip", ZipPrefix: "StudioToolbar-houdini", VersionFile: "scripts/python/studiotoolbar_houdini.py", DCC: "houdini"},
	{Key: "blender", Label: "Blender", Repo: "javibravo-vfx/StudioToolbar-blender", Folder: "blender/studio_toolbar", Kind: "release",
		Asset: "StudioToolbar-blender-{v}.zip", ZipPrefix: "", VersionFile: "__init__.py", DCC: "blender"},
}

func findApp(key string) *App {
	for i := range Apps {
		if Apps[i].Key == key {
			return &Apps[i]
		}
	}
	return nil
}
