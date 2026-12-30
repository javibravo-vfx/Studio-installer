package main

// App is one thing the installer puts on the studio drive (<root>\<Folder>).
//
//	Kind "release": latest GitHub release, asset <Asset with {v}>
//	Kind "branch":  no releases, the default branch as a zip; its version is the short commit
//	ZipPrefix:      folder inside the zip with the files ("*" = the zip's single top folder)
//	VersionFile:    fallback when there is no install stamp: a file with VERSION = "x.y.z"
//	KeepEdited:     paths where a file the user edited is kept on update
//	DCC:            the program this toolbar is hooked into on a PC (local.go)
//	PC:             a standalone app installed on each PC (<apps folder>\<Folder>), not on the drive:
//	                it keeps its data next to its exe, which can't be shared between users
//	Exe:            its exe (version read from it, Start menu shortcut, "open")
//	Plugin:         a plugin / script package of a program ("max" or "nuke"), with an addon.json: shown in that
//	                program's section and installed in <program>\tools\<name>, where its toolbar loads it from
//	Paid:           sold apart: installs / updates via the private distribution service with an access key, else from its ZIP
type App struct {
	Key, Label, Repo, Folder string
	Kind, Asset, ZipPrefix   string
	VersionFile              string
	KeepEdited               []string
	DCC                      string
	PC                       bool
	Exe                      string
	Plugin                   string
	MaxVersions              []string // available native Max builds, from the catalogue
	Paid                     bool
	Disabled                 bool // retired in the remote catalogue; keep its installation
	About                    string
}

var defaultApps = []App{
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
	// 3ds Max · plugins (Key "addon-<folder>": the same key an add-on ZIP installs as)
	{Key: "addon-max2all", Label: "Max2ALL", Repo: "javibravo-vfx/Max2ALL", Folder: "max/tools/Max2ALL", Kind: "zip",
		Asset: "Max2ALL-v{v}.zip", Plugin: "max", Paid: true, About: "Copy / paste cameras, lights and objects to After Effects, Nuke, Fusion, Blender, Houdini"},
	{Key: "addon-drivinglab", Label: "DrivingLab", Repo: "javibravo-vfx/StudioDriving-lab", Folder: "max/tools/DrivingLab", Kind: "zip",
		Asset: "DrivingLab-v{v}.zip", Plugin: "max", Paid: true, About: "Car rig: wheels, body shake and road surfaces"},
	{Key: "addon-studiooutliner", Label: "Studio Outliner", Repo: "javibravo-vfx/StudioOutliner-max", Folder: "max/tools/StudioOutliner", Kind: "zip",
		Asset: "StudioOutliner-v{v}.zip", Plugin: "max", MaxVersions: []string{"2025","2026","2027"}, Paid: true, About: "Maya-style outliner for 3ds Max 2025–2027 (a plugin: copied to this PC's ApplicationPlugins)"},
	{Key: "addon-overscanmodifier", Label: "Overscan Modifier", Repo: "javibravo-vfx/OverscanModifier-max", Folder: "max/tools/OverscanModifier", Kind: "zip",
		Asset: "OverscanModifier-v{v}.zip", Plugin: "max", MaxVersions: []string{"2025","2026","2027"}, About: "Camera overscan, render scale and Nuke export."},
	// Nuke · tools, loaded by the Nuke toolbar (0.8.0+) from nuke\tools
	{Key: "addon-flarelitefast", Label: "Flare Lite Fast", Repo: "javibravo-vfx/FlareLiteFast-nuke", Folder: "nuke/tools/FlareLiteFast", Kind: "zip",
		Asset: "FlareLiteFast-v{v}.zip", Plugin: "nuke", About: "Headlight flares and volumetric beams from the 3D camera and one Axis per light. Creating the node needs NukeX or Nuke Studio."},
	{Key: "vfxexplorer", Label: "VFX Explorer", Repo: "javibravo-vfx/VFX-Explorer", Folder: "VFXExplorer", Kind: "release",
		Asset: "VFXExplorer_{v}_Windows_x64_Portable.zip", ZipPrefix: "VFXExplorer", PC: true, Exe: "VFXExplorer.exe"},
	{Key: "photolitefast", Label: "Photo Lite Fast", Repo: "javibravo-vfx/PhotoLiteFast", Folder: "PhotoLiteFast", Kind: "release",
		Asset: "PhotoLiteFast_{v}_Windows_x64_Portable.zip", ZipPrefix: "PhotoLiteFast", PC: true, Exe: "PhotoLiteFast.exe"},
	{Key: "3dlitefast", Label: "3D Lite Fast", Repo: "javibravo-vfx/3DLiteFast", Folder: "3DLiteFast", Kind: "release",
		Asset: "3DLiteFast-v{v}-win64.zip", ZipPrefix: "3DLiteFast", PC: true, Exe: "3DLiteFast.exe"},
}

var Apps = append([]App(nil), defaultApps...)

func findApp(key string) *App {
	for i := range Apps {
		if Apps[i].Key == key {
			return &Apps[i]
		}
	}
	return nil
}
