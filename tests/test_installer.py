"""
Offline tests: network install / update / rollback with synthetic release ZIPs, the hooks on a
fake PC (temp folders for Documents, LocalAppData, Program Files…), the CLI and the window.

    QT_QPA_PLATFORM=offscreen python tests/test_installer.py [screenshot folder]
"""

import hashlib
import io
import json
import os
import shutil
import stat
import sys
import tempfile
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.dirname(HERE))
SHOTS = sys.argv[1] if len(sys.argv) > 1 else None

from stinstaller import apps, local, network  # noqa: E402

fails = []
for _s in (sys.stdout, sys.stderr):
    try:
        _s.reconfigure(encoding="utf-8", errors="replace")      # Windows consoles are cp1252
    except (AttributeError, ValueError):
        pass


def check(name, cond, info=""):
    print(("PASS " if cond else "FAIL ") + name + (f"  [{info}]" if info and not cond else ""))
    if not cond:
        fails.append(name)


TMP = tempfile.mkdtemp(prefix="stinst_test_")
os.environ["HOME"] = os.environ["USERPROFILE"] = os.path.join(TMP, "home")
from stinstaller import settings  # noqa: E402
settings.PATH = os.path.join(TMP, "home", ".studio-toolbar", "installer.json")


def mkzip(name, files, prefix):
    p = os.path.join(TMP, "zips", name)
    os.makedirs(os.path.dirname(p), exist_ok=True)
    with zipfile.ZipFile(p, "w") as z:
        for rel, data in files.items():
            z.writestr((prefix + "/" if prefix else "") + rel, data)
    return p


MS = ('-- StudioToolbar-max_Start.ms\r\n(\r\n    local TOOLBAR_PATH = @"T:\\.studio-toolbar\\max\\StudioToolbar-max.py"\r\n'
      '    if doesFileExist TOOLBAR_PATH then python.ExecuteFile TOOLBAR_PATH\r\n)\r\n')


def max_files(v, extra=None, drop=()):
    f = {"StudioToolbar-max.py": 'VERSION = "%s"\nprint("max")\n' % v,
         "startup/StudioToolbar-max_Start.ms": MS,
         "pipeline/stm_pipeline.py": "# pipeline %s\n" % v,
         "tools/STM_SuperAttach.ms": "-- superattach\n",
         "maintools/old_tool.py": "# old\n"}
    f.update(extra or {})
    for d in drop:
        f.pop(d, None)
    return f


def tree(d):
    out = {}
    for base, _dirs, names in os.walk(d):
        for n in names:
            p = os.path.join(base, n)
            out[os.path.relpath(p, d).replace("\\", "/")] = hashlib.sha256(open(p, "rb").read()).hexdigest()
    return out


ROOT = os.path.join(TMP, "T", ".studio-toolbar")
os.makedirs(ROOT)
A_MAX, A_SHARED = apps.find("max"), apps.find("shared")

# ── 1. network: install, update, user files, rollback ───────────────────────
z1 = mkzip("StudioToolbar-max-2.21.0.zip", max_files("2.21.0"), "StudioToolbar-max")
r = network.install_zip(ROOT, A_MAX, z1, "2.21.0")
dmax = network.app_dir(ROOT, A_MAX)
check("install: files in <root>\\max", os.path.isfile(os.path.join(dmax, "StudioToolbar-max.py"))
      and len(r["written"]) == 5 and r["previous"] is None)
check("install: stamp + version", network.installed(ROOT, A_MAX)["version"] == "2.21.0"
      and network.installed(ROOT, A_MAX)["stamped"])
open(os.path.join(dmax, "tools", "my_own_script.ms"), "w").write("-- mine\n")
open(os.path.join(dmax, "pipeline", "stm_pipeline.py"), "a").write("# hand edit\n")
v1_tree = tree(dmax)
z2 = mkzip("StudioToolbar-max-2.22.0.zip",
           max_files("2.22.0", extra={"maintools/new_tool.py": "# new\n"}, drop=("maintools/old_tool.py",)),
           "StudioToolbar-max")
r = network.install_zip(ROOT, A_MAX, z2, "2.22.0")
check("update: new version", network.installed(ROOT, A_MAX)["version"] == "2.22.0" and r["previous"] == "2.21.0")
check("update: changed / new written, same skipped",
      set(r["written"]) == {"StudioToolbar-max.py", "pipeline/stm_pipeline.py", "pipeline/stm_pipeline.py",
                            "maintools/new_tool.py"} and "tools/STM_SuperAttach.ms" in r["unchanged"], r)
check("update: file gone from the release removed", not os.path.exists(os.path.join(dmax, "maintools", "old_tool.py"))
      and r["removed"] == ["maintools/old_tool.py"])
check("update: the user's own script in tools untouched", open(os.path.join(dmax, "tools", "my_own_script.ms")).read() == "-- mine\n")
check("update: edited code is replaced (backup has it)",
      "hand edit" not in open(os.path.join(dmax, "pipeline", "stm_pipeline.py")).read()
      and "hand edit" in open(os.path.join(ROOT, ".stinstaller", "previous", "max", "files", "pipeline",
                                           "stm_pipeline.py")).read())
check("backup info", network.backup_info(ROOT, A_MAX)["from"] == "2.21.0"
      and network.backup_info(ROOT, A_MAX)["to"] == "2.22.0")
v = network.rollback(ROOT, A_MAX)
check("rollback: previous version back, byte for byte", v == "2.21.0" and tree(dmax) == v1_tree,
      set(tree(dmax).items()) ^ set(v1_tree.items()))
check("rollback: only one level", network.backup_info(ROOT, A_MAX) is None)
r = network.install_zip(ROOT, A_MAX, z2, "2.22.0")
r2 = network.install_zip(ROOT, A_MAX, z2, "2.22.0")
check("reinstall same version: nothing written", not r2["written"] and not r2["removed"])
check("log written", "max 2.21.0 -> 2.22.0" in open(os.path.join(ROOT, ".stinstaller", "install.log")).read())

# ── 2. shared: edited presets kept, HDRIs untouched, top folder of a branch zip ──
sh1 = {"python/studio_lookdev/core.py": "# core 1\n", "lookdev/presets/turntable_default.json": '{"a": 1}\n',
       "lookdev/presets/turntable_cw.json": '{"cw": 1}\n', "README.md": "shared\n"}
zs1 = mkzip("StudioToolbar-shared-main.zip", sh1, "StudioToolbar-shared-0123abc")
network.install_zip(ROOT, A_SHARED, zs1, "0123abc")
dsh = network.app_dir(ROOT, A_SHARED)
check("shared: top folder of a branch zip found", os.path.isfile(os.path.join(dsh, "python", "studio_lookdev", "core.py")))
os.makedirs(os.path.join(dsh, "lookdev", "hdri"))
open(os.path.join(dsh, "lookdev", "hdri", "studio.exr"), "wb").write(b"EXR")
open(os.path.join(dsh, "lookdev", "presets", "turntable_default.json"), "w").write('{"mine": 1}\n')
sh2 = dict(sh1, **{"python/studio_lookdev/core.py": "# core 2\n",
                   "lookdev/presets/turntable_default.json": '{"a": 2}\n',
                   "lookdev/presets/turntable_cw.json": '{"cw": 2}\n'})
zs2 = mkzip("StudioToolbar-shared-main (1).zip", sh2, "StudioToolbar-shared-4567def")
r = network.install_zip(ROOT, A_SHARED, zs2, "4567def")
check("shared: edited preset kept", open(os.path.join(dsh, "lookdev", "presets", "turntable_default.json")).read()
      == '{"mine": 1}\n' and "lookdev/presets/turntable_default.json" in r["kept"], r["kept"])
check("shared: untouched preset and code updated",
      open(os.path.join(dsh, "lookdev", "presets", "turntable_cw.json")).read() == '{"cw": 2}\n'
      and open(os.path.join(dsh, "python", "studio_lookdev", "core.py")).read() == "# core 2\n")
check("shared: HDRIs never touched", open(os.path.join(dsh, "lookdev", "hdri", "studio.exr"), "rb").read() == b"EXR")
sh3 = dict(sh2, **{"lookdev/presets/turntable_default.json": '{"a": 3}\n'})
r = network.install_zip(ROOT, A_SHARED, mkzip("s3.zip", sh3, "x"), "89abcde")
check("shared: still kept on the next update", "lookdev/presets/turntable_default.json" in r["kept"])

# ── 3. zip names, versions, safety, lock ─────────────────────────────────────
check("identify zip names", network.identify_zip(r"C:\dl\StudioToolbar-max-2.22.0.zip") == ("max", "2.22.0")
      and network.identify_zip("StudioToolbar-shared-main (1).zip") == ("shared", "main")
      and network.identify_zip("StudioToolbar-blender-0.4.0.zip") == ("blender", "0.4.0")
      and network.identify_zip("photos.zip") is None)
check("versions", network.is_newer("2.22.0", "2.21.9") and not network.is_newer("2.9.0", "2.10.0")
      and network.is_newer("0.10.0", "0.9.0") and network.is_newer("4567def", "0123abc")
      and not network.is_newer("abc1234", "abc1234") and network.is_newer("1.0.0", None)
      and network.is_newer("1.0.0", "1.0.0b1"))
bad = mkzip("StudioToolbar-max-6.6.6.zip", {"../evil.py": "x"}, "")
try:
    network.install_zip(ROOT, A_MAX, bad, "6.6.6")
    check("unsafe path refused", False)
except network.InstallError:
    check("unsafe path refused", True)
lockp = os.path.join(ROOT, ".stinstaller", "lock")
open(lockp, "w").write("ana@PC-07")
try:
    network.install_zip(ROOT, A_MAX, z2, "2.22.0")
    check("lock: busy drive refused, says who", False)
except network.InstallError as exc:
    check("lock: busy drive refused, says who", "ana@PC-07" in str(exc))
os.utime(lockp, (0, 0))
network.install_zip(ROOT, A_MAX, z2, "2.22.0")
check("lock: stale lock ignored", not os.path.exists(lockp))
check("installed: no stamp → reads VERSION", (lambda d: (os.makedirs(d, exist_ok=True),
      open(os.path.join(d, "studiotoolbar_nuke.py"), "w").write('VERSION = "0.7.2"\n'))[1] and
      network.installed(ROOT, apps.find("nuke"))["version"] == "0.7.2")(os.path.join(ROOT, "nuke", "python")))
shutil.rmtree(os.path.join(ROOT, "nuke"))

# ── 4. this PC ───────────────────────────────────────────────────────────────
PC = os.path.join(TMP, "pc")
env = local.Env(home=os.path.join(PC, "home"), documents=os.path.join(PC, "Documents"),
                localappdata=os.path.join(PC, "LocalAppData"), appdata=os.path.join(PC, "AppData"),
                program_files=[os.path.join(PC, "Program Files")])
PF = env.program_files[0]


def touch(*parts, data=""):
    p = os.path.join(*parts)
    os.makedirs(os.path.dirname(p), exist_ok=True)
    open(p, "w").write(data)
    return p


for y in ("2025", "2026"):
    touch(PF, "Autodesk", "3ds Max %s" % y, "3dsmax.exe")
touch(PF, "Autodesk", "3ds Max 2022", "3dsmax.exe")                       # too old: ignored
os.makedirs(os.path.join(env.localappdata, "Autodesk", "3dsMax", "2026 - 64bit", "ENU", "scripts"))
touch(PF, "Nuke17.0v2", "Nuke17.0.exe")
touch(PF, "Autodesk", "Maya2025", "bin", "maya.exe")
touch(PF, "Autodesk", "Maya2026", "bin", "maya.exe")
os.makedirs(os.path.join(env.documents, "maya", "2025", "prefs", "shelves"))
touch(PF, "Side Effects Software", "Houdini 21.0.440", "bin", "houdini.exe")
os.makedirs(os.path.join(env.documents, "houdini21.0"))

# the toolbars on the drive
for key, files, pre in (
        ("nuke", {"menu.py": "#", "python/studiotoolbar_nuke.py": 'VERSION = "0.7.2"\n'}, "StudioToolbar-nuke"),
        ("maya", {"modules/StudioToolbar.mod": "+ StudioToolbar 0.1.0 T:/.studio-toolbar/maya\n",
                  "scripts/studiotoolbar_maya.py": 'VERSION = "0.2.0"\n'}, "StudioToolbar-maya"),
        ("houdini", {"packages/StudioToolbar.json": json.dumps(
            {"env": [{"STUDIOTOOLBAR_HOUDINI": "T:/.studio-toolbar/houdini"}], "path": "$STUDIOTOOLBAR_HOUDINI"}),
            "scripts/python/studiotoolbar_houdini.py": 'VERSION = "0.5.0"\n'}, "StudioToolbar-houdini"),
        ("blender", {"blender_manifest.toml": 'id = "studio_toolbar"\nversion = "0.4.0"\n',
                     "__init__.py": 'VERSION = "0.4.0"\n'}, "")):
    network.install_zip(ROOT, apps.find(key), mkzip("StudioToolbar-%s-x.zip" % key, files, pre), "x")
check("blender on the drive: <root>\\blender\\studio_toolbar",
      os.path.isfile(os.path.join(ROOT, "blender", "studio_toolbar", "blender_manifest.toml")))

tg = local.targets(ROOT, env)
mx = [t for t in tg if t.dcc == "max"]
check("max: 2025 (never opened → ENU) and 2026 found, 2022 ignored",
      [t.label for t in mx] == ["2025", "2026"] and all(t.state == "missing" for t in mx), [(t.label, t.state) for t in mx])
done = local.install(ROOT, "max", env)
ms = open(mx[1].path, encoding="utf-8").read()
check("max: startup script points to the drive", len(done) == 2 and
      '@"%s"' % os.path.join(ROOT, "max", "StudioToolbar-max.py") in ms and ms.startswith(local.MS_MARK))
check("max: targets installed", all(t.state == "installed" for t in local.targets(ROOT, env, ["max"])))
other = os.path.join(TMP, "other_root")
check("max: another root shows as other root", all(t.state == "other root" for t in local.targets(other, env, ["max"])))

init = touch(env.home, ".nuke", "init.py", data="import os\nnuke.pluginAddPath('C:/mine')\n")
local.install(ROOT, "nuke", env)
local.install(ROOT, "nuke", env)
txt = open(init).read()
check("nuke: block added once, user lines kept", txt.count(local.MARK_BEGIN) == 1 and "C:/mine" in txt
      and network.app_dir(ROOT, apps.find("nuke")).replace("\\", "/") in txt)
check("nuke: target installed, version listed", [(t.label, t.state) for t in local.targets(ROOT, env, ["nuke"])]
      == [("17.0", "installed")])
local.uninstall(ROOT, "nuke", env)
check("nuke: uninstall leaves the user's init.py as it was", open(init).read() == "import os\nnuke.pluginAddPath('C:/mine')\n",
      repr(open(init).read()))
open(init, "w").write("nuke.pluginAddPath('T:/.studio-toolbar/nuke')\n")
d = local.install(ROOT, "nuke", env)
check("nuke: a line added by hand is respected", "by hand" in d[0][1] and local.MARK_BEGIN not in open(init).read())
os.remove(init)

done = dict(local.install(ROOT, "maya", env))
mod = open(os.path.join(env.documents, "maya", "modules", "StudioToolbar.mod")).read()
check("maya: module points to the drive", mod.strip().endswith(network.app_dir(ROOT, apps.find("maya")).replace("\\", "/")), mod)
check("maya: shelf for 2025, 2026 asks for a first run",
      os.path.isfile(os.path.join(env.documents, "maya", "2025", "prefs", "shelves", local.MAYA_SHELF))
      and not os.path.exists(os.path.join(env.documents, "maya", "2026")) and "open Maya 2026 once" in done["2026 shelf"], done)
check("maya: shelf runs the toolbar", "studiotoolbar_maya.show()" in open(os.path.join(
    env.documents, "maya", "2025", "prefs", "shelves", local.MAYA_SHELF)).read())

local.install(ROOT, "houdini", env)
pk = json.load(open(os.path.join(env.documents, "houdini21.0", "packages", "StudioToolbar.json")))
check("houdini: package with the drive path", pk["env"][0]["STUDIOTOOLBAR_HOUDINI"] ==
      network.app_dir(ROOT, apps.find("houdini")).replace("\\", "/") and pk["path"] == "$STUDIOTOOLBAR_HOUDINI")

# Blender: a fake blender.exe answering like the real background script
bexe = touch(PF, "Blender Foundation", "Blender 4.5", "blender.exe",
             data="#!%s\nimport sys, json\nmode = sys.argv[sys.argv.index('--') + 1]\n"
                  "open(%r, 'a').write(mode + ' ' + sys.argv[-1] + '\\n')\n"
                  "print('Blender 4.5 (fake)')\nprint('STINSTALLER ' + json.dumps({'ok': True, 'enabled': mode != 'remove'}))\n"
                  % (sys.executable, os.path.join(TMP, "blender_calls.txt")))
os.chmod(bexe, os.stat(bexe).st_mode | stat.S_IEXEC)
touch(PF, "Blender Foundation", "Blender 4.1", "blender.exe")              # too old
check("blender: 4.2+ found", [(t.label, t.state) for t in local.targets(ROOT, env, ["blender"])] == [("4.5", "unknown")])
if os.name != "nt":
    d = local.install(ROOT, "blender", env)
    calls = open(os.path.join(TMP, "blender_calls.txt")).read()
    check("blender: background run adds <root>\\blender as a repository", d == [("4.5", "extension enabled")]
          and calls.strip() == "install " + os.path.join(ROOT, "blender"), calls)
    check("blender: check reads it back", local.targets(ROOT, env, ["blender"], check_blender=True)[0].state == "installed")

for dcc in ("max", "maya", "houdini"):
    local.uninstall(ROOT, dcc, env)
check("uninstall: max / maya / houdini files gone",
      not any(t.state == "installed" for t in local.targets(ROOT, env, ["max", "maya", "houdini"])))
check("uninstall: maya 2025 prefs kept (only the shelf file removed)",
      os.path.isdir(os.path.join(env.documents, "maya", "2025", "prefs", "shelves")))
try:
    local.install(os.path.join(TMP, "empty_root"), "max", env)
    check("this PC: toolbar not on the drive → clear error", False)
except local.LocalError as exc:
    check("this PC: toolbar not on the drive → clear error", "install it there first" in str(exc))

# ── 5. CLI ───────────────────────────────────────────────────────────────────
from stinstaller import __main__ as cli  # noqa: E402
_avail = network.available
network.available = lambda a: {"version": "2.23.0" if a.key == "max" else network.installed(ROOT, a)["version"],
                               "notes": "", "url": "",
                               "download": (z2, None, None)}
_dl = network.github.download
network.github.download = lambda url, size=None, digest=None, progress=None: shutil.copy(url, url + ".dl")
buf = io.StringIO()
_stdout, sys.stdout = sys.stdout, buf
code = cli.main(["--update", "--root", ROOT, "--apps", "max"])
sys.stdout = _stdout
check("cli --update: installs the newer one", code == 0 and "2.22.0 -> 2.23.0" in buf.getvalue()
      and network.installed(ROOT, A_MAX)["version"] == "2.23.0", buf.getvalue())
buf = io.StringIO()
sys.stdout = buf
cli.main(["--update", "--root", ROOT, "--apps", "nuke"])
sys.stdout = _stdout
check("cli --update: older on GitHub = up to date", "up to date" in buf.getvalue(), buf.getvalue())

# ── 6. window ────────────────────────────────────────────────────────────────
try:
    from PySide6 import QtCore, QtWidgets  # noqa: E402
except ImportError:
    QtWidgets = None
    print("SKIP window checks (no PySide6)")
if QtWidgets is not None:
    os.environ.setdefault("QT_QPA_PLATFORM", "offscreen")
    app = QtWidgets.QApplication.instance() or QtWidgets.QApplication([])
    from stinstaller import ui  # noqa: E402
    settings.save(root=ROOT)
    w = ui.InstallerWindow(env=env, offline=True)
    w.resize(1100, 620)
    w.show()
    app.processEvents()
    check("window: drive versions", w.items["max"].text(ui.COL_DRIVE) == "2.23.0"
          and w.items["blender"].text(ui.COL_DRIVE) == "x")
    remote = {a.key: {"version": v, "notes": "## %s\n- Something new" % v, "url": "",
                      "download": (z2, None, None)}
              for a, v in zip(apps.APPS, ("4567def", "2.24.0", "x", "x", "0.6.0", "x"))}
    w._github_done((remote, {"maya": "No connection to GitHub"}, None))
    check("window: newer ones ticked", sorted(w.checked()) == ["houdini", "max", "shared"], w.checked())
    check("window: GitHub column", w.items["max"].text(ui.COL_GH) == "↑ 2.24.0"
          and w.items["nuke"].text(ui.COL_GH) == "up to date" and w.items["maya"].text(ui.COL_GH) == "can't reach")
    check("window: update button counts", w.b_update.text() == "Update drive  ·  3" and w.b_update.isEnabled())
    for k, it in w.items.items():
        it.setCheckState(0, QtCore.Qt.Checked if k in ("max", "houdini") else QtCore.Qt.Unchecked)
    _q = QtWidgets.QMessageBox.question
    QtWidgets.QMessageBox.question = staticmethod(lambda *a, **k: QtWidgets.QMessageBox.Yes)
    w.on_install_local()
    w.pool.waitForDone(20000)
    for _ in range(20):
        app.processEvents()
    check("window: install on this PC", "Installed on this PC" in w.lbl_status.text()
          and w.items["max"].text(ui.COL_PC).startswith("✓"), w.lbl_status.text())
    w.tree.setCurrentItem(w.items["max"])
    if SHOTS:
        os.makedirs(SHOTS, exist_ok=True)
        w.items["max"].setCheckState(0, QtCore.Qt.Checked)
        w.items["shared"].setCheckState(0, QtCore.Qt.Checked)
        w.status("2 updates on GitHub — ticked, click Update drive", ui.C_NEW)
        app.processEvents()
        w.grab().save(os.path.join(SHOTS, "installer.png"))
    w.tree.setCurrentItem(w.items["max"])
    w.on_rollback()
    w.pool.waitForDone(20000)
    for _ in range(20):
        app.processEvents()
    check("window: rollback", network.installed(ROOT, A_MAX)["version"] == "2.22.0", w.lbl_status.text())
    QtWidgets.QMessageBox.question = _q
    w.close()

network.available, network.github.download = _avail, _dl
shutil.rmtree(TMP, ignore_errors=True)
print("\n%d failures" % len(fails), fails)
sys.exit(1 if fails else 0)
