"""
This PC: hooks each Studio Toolbar on the studio drive into the DCCs installed here, and takes
the hooks out again. Only the installer's own files / marked lines are ever written or removed.

  3ds Max   <LocalAppData>\\Autodesk\\3dsMax\\<year> - 64bit\\<lang>\\scripts\\startup\\StudioToolbar-max_Start.ms
  Nuke      ~\\.nuke\\init.py  — a marked block with nuke.pluginAddPath(<root>/nuke)
  Maya      <Documents>\\maya\\modules\\StudioToolbar.mod  +  <Documents>\\maya\\<year>\\prefs\\shelves\\shelf_StudioToolbar.mel
  Houdini   <Documents>\\houdini<ver>\\packages\\StudioToolbar.json
  Blender   a local extensions repository on <root>\\blender (custom directory), set up by running
            blender.exe in the background
"""

import glob
import json
import os
import re
import subprocess
import sys
import tempfile
from dataclasses import dataclass, field
from typing import List

from .network import app_dir
from . import apps as _apps

DEFAULT_ROOT = r"T:\.studio-toolbar"
MARK_BEGIN = "# >>> Studio Toolbar (installer) >>>"
MARK_END = "# <<< Studio Toolbar (installer) <<<"
MS_MARK = "-- Installed by Studio Toolbar Installer"
MAYA_SHELF = "shelf_StudioToolbar.mel"


class LocalError(RuntimeError):
    pass


def _documents():
    """Documents folder as Windows has it (OneDrive redirection included)."""
    if sys.platform == "win32":
        try:
            import ctypes
            from ctypes import wintypes
            import uuid
            fid = uuid.UUID("{FDD39AD0-238F-46AF-ADB4-6C85480369C7}")   # FOLDERID_Documents
            guid = (ctypes.c_byte * 16).from_buffer_copy(fid.bytes_le)
            out = ctypes.c_wchar_p()
            if ctypes.windll.shell32.SHGetKnownFolderPath(ctypes.byref(guid), 0, None, ctypes.byref(out)) == 0:
                path = out.value
                ctypes.windll.ole32.CoTaskMemFree(out)
                return path
        except Exception:  # noqa: BLE001
            pass
    return os.path.join(os.path.expanduser("~"), "Documents")


@dataclass
class Env:
    """Where things are on this PC (overridable for tests)."""
    home: str = field(default_factory=lambda: os.path.expanduser("~"))
    documents: str = field(default_factory=_documents)
    localappdata: str = field(default_factory=lambda: os.environ.get("LOCALAPPDATA", ""))
    appdata: str = field(default_factory=lambda: os.environ.get("APPDATA", ""))
    program_files: List[str] = field(default_factory=lambda: [p for p in {
        os.environ.get("ProgramFiles", r"C:\Program Files"), os.environ.get("ProgramW6432", ""),
        os.environ.get("ProgramFiles(x86)", "")} if p])


@dataclass
class Target:
    """One place a toolbar is hooked: e.g. 3ds Max 2026."""
    dcc: str
    label: str                 # "2026", "22.0", "all versions"
    path: str                  # the file written (or the Blender exe)
    state: str                 # "installed" / "missing" / "other root" / "needs first run"
    note: str = ""


def _norm(p):
    return os.path.normcase(os.path.normpath(p)).rstrip("\\/")


def _fwd(p):
    return p.replace("\\", "/")


def _read(p):
    try:
        with open(p, encoding="utf-8", errors="replace") as fh:
            return fh.read()
    except OSError:
        return None


def _write(p, text):
    os.makedirs(os.path.dirname(p), exist_ok=True)
    with open(p, "w", encoding="utf-8", newline="") as fh:
        fh.write(text)


def _src(root, key, *rel):
    p = os.path.join(app_dir(root, _apps.find(key)), *rel)
    if not os.path.isfile(p):
        raise LocalError("%s isn't on the drive yet (%s) — install it there first"
                         % (_apps.find(key).label, p))
    return p


# ── 3ds Max ──────────────────────────────────────────────────────────────────

def _max_versions(env):
    years = set()
    for pf in env.program_files:
        for d in glob.glob(os.path.join(pf, "Autodesk", "3ds Max 20[0-9][0-9]")):
            if os.path.isfile(os.path.join(d, "3dsmax.exe")):
                years.add(d[-4:])
    base = os.path.join(env.localappdata, "Autodesk", "3dsMax")
    for d in glob.glob(os.path.join(base, "20[0-9][0-9] - 64bit")):
        years.add(os.path.basename(d)[:4])
    return sorted(y for y in years if y >= "2024")


def _max_startups(env, year):
    """startup folders of every language folder Max made (ENU if none yet)."""
    base = os.path.join(env.localappdata, "Autodesk", "3dsMax", "%s - 64bit" % year)
    langs = [d for d in glob.glob(os.path.join(base, "*")) if os.path.isdir(d)
             and re.match(r"^[A-Z]{3}$", os.path.basename(d))]
    return [os.path.join(l, "scripts", "startup") for l in (langs or [os.path.join(base, "ENU")])]


def _max_ms(root):
    text = _read(_src(root, "max", "startup", "StudioToolbar-max_Start.ms"))
    path = os.path.join(app_dir(root, _apps.find("max")), "StudioToolbar-max.py")
    text, n = re.subn(r'(local\s+TOOLBAR_PATH\s*=\s*)@"[^"]*"', lambda m: m.group(1) + '@"%s"' % path, text)
    if not n:
        raise LocalError("StudioToolbar-max_Start.ms: TOOLBAR_PATH not found")
    return MS_MARK + "\r\n" + text


def _max_targets(env, root):
    out = []
    for y in _max_versions(env):
        for st in _max_startups(env, y):
            p = os.path.join(st, "StudioToolbar-max_Start.ms")
            text = _read(p)
            if text is None:
                state = "missing"
            else:
                m = re.search(r'TOOLBAR_PATH\s*=\s*@"([^"]*)"', text)
                state = "installed" if m and _norm(os.path.dirname(m.group(1))) == _norm(
                    app_dir(root, _apps.find("max"))) else "other root"
            lang = os.path.basename(os.path.dirname(os.path.dirname(st)))
            out.append(Target("max", y if lang == "ENU" else "%s %s" % (y, lang), p, state))
    return out


# ── Nuke ─────────────────────────────────────────────────────────────────────

def _nuke_installed(env):
    vers = []
    for pf in env.program_files:
        for d in glob.glob(os.path.join(pf, "Nuke*")):
            m = re.match(r"^Nuke(\d+\.\d+)", os.path.basename(d))
            if m:
                vers.append(m.group(1))
    return sorted(set(vers), key=lambda v: [int(x) for x in v.split(".")])


def _nuke_init(env):
    return os.path.join(env.home, ".nuke", "init.py")


def _nuke_block(root):
    return "%s\nimport nuke\nnuke.pluginAddPath(%r)\n%s\n" % (
        MARK_BEGIN, _fwd(app_dir(root, _apps.find("nuke"))), MARK_END)


def _strip_block(text):
    return re.sub(r"\n?" + re.escape(MARK_BEGIN) + r".*?" + re.escape(MARK_END) + r"\n?", "\n",
                  text, flags=re.S).rstrip("\n") + ("\n" if text.strip() else "")


def _nuke_targets(env, root):
    vers = _nuke_installed(env)
    text = _read(_nuke_init(env)) or ""
    if MARK_BEGIN in text:
        state = "installed" if _fwd(app_dir(root, _apps.find("nuke"))) in text else "other root"
    elif re.search(r"pluginAddPath\([^)]*studio-toolbar[/\\\\]+nuke", text, re.I):
        state = "installed"
        note = "added by hand"
        return [Target("nuke", ", ".join(vers) or "all versions", _nuke_init(env), state, note)]
    else:
        state = "missing"
    if not vers and state == "missing":
        return []
    return [Target("nuke", ", ".join(vers) or "all versions", _nuke_init(env), state)]


# ── Maya ─────────────────────────────────────────────────────────────────────

def _maya_versions(env):
    years = set()
    for pf in env.program_files:
        for d in glob.glob(os.path.join(pf, "Autodesk", "Maya20[0-9][0-9]")):
            if os.path.isfile(os.path.join(d, "bin", "maya.exe")):
                years.add(d[-4:])
    for d in glob.glob(os.path.join(env.documents, "maya", "20[0-9][0-9]")):
        years.add(os.path.basename(d))
    return sorted(y for y in years if y >= "2022")


def _maya_mod(env):
    return os.path.join(env.documents, "maya", "modules", "StudioToolbar.mod")


def _maya_shelf_text():
    return ("global proc shelf_StudioToolbar () {\n"
            "    global string $gBuffStr;\n    global string $gBuffStr0;\n    global string $gBuffStr1;\n\n"
            "    shelfButton -enableCommandRepeat 1 -enable 1 -width 35 -height 35 -manage 1 -visible 1\n"
            "        -preventOverride 0 -annotation \"Studio Toolbar — pipeline\" -enableBackground 0\n"
            "        -align \"center\" -label \"Studio Toolbar\" -labelOffset 0 -font \"plainLabelFont\"\n"
            "        -imageOverlayLabel \"STM\" -overlayLabelColor 0.8 0.8 0.8 -overlayLabelBackColor 0 0 0 0.5\n"
            "        -image \"pythonFamily.png\" -image1 \"pythonFamily.png\" -style \"iconOnly\"\n"
            "        -marginWidth 1 -marginHeight 1\n"
            "        -command \"import studiotoolbar_maya; studiotoolbar_maya.show()\"\n"
            "        -sourceType \"python\" -commandRepeatable 1 -flat 1\n    ;\n}\n")


def _maya_targets(env, root):
    out = []
    vers = _maya_versions(env)
    if not vers and not os.path.isfile(_maya_mod(env)):
        return out
    text = _read(_maya_mod(env))
    if text is None:
        state = "missing"
    else:
        m = re.search(r"^\+\s+StudioToolbar\s+\S+\s+(.+?)\s*$", text, re.M)
        state = "installed" if m and _norm(m.group(1)) == _norm(app_dir(root, _apps.find("maya"))) else "other root"
    out.append(Target("maya", "module (all versions)", _maya_mod(env), state))
    for y in vers:
        prefs = os.path.join(env.documents, "maya", y, "prefs")
        p = os.path.join(prefs, "shelves", MAYA_SHELF)
        if os.path.isfile(p):
            out.append(Target("maya", "%s shelf" % y, p, "installed"))
        elif os.path.isdir(prefs):
            out.append(Target("maya", "%s shelf" % y, p, "missing"))
        else:
            out.append(Target("maya", "%s shelf" % y, p, "needs first run",
                              "open Maya %s once, then Install again for the shelf" % y))
    return out


# ── Houdini ──────────────────────────────────────────────────────────────────

def _houdini_versions(env):
    vers = set()
    for pf in env.program_files:
        for d in glob.glob(os.path.join(pf, "Side Effects Software", "Houdini *")):
            m = re.match(r"^Houdini (\d+\.\d+)", os.path.basename(d))
            if m:
                vers.add(m.group(1))
    for d in glob.glob(os.path.join(env.documents, "houdini[0-9]*.[0-9]*")):
        m = re.match(r"^houdini(\d+\.\d+)$", os.path.basename(d))
        if m:
            vers.add(m.group(1))
    return sorted((v for v in vers if int(v.split(".")[0]) >= 20), key=lambda v: [int(x) for x in v.split(".")])


def _houdini_json(env, ver):
    return os.path.join(env.documents, "houdini%s" % ver, "packages", "StudioToolbar.json")


def _houdini_targets(env, root):
    out = []
    want = _norm(app_dir(root, _apps.find("houdini")))
    for v in _houdini_versions(env):
        p = _houdini_json(env, v)
        try:
            data = json.loads(_read(p) or "")
            got = next((e.get("STUDIOTOOLBAR_HOUDINI") for e in data.get("env", [])
                        if isinstance(e, dict) and "STUDIOTOOLBAR_HOUDINI" in e), None)
            state = "installed" if got and _norm(got) == want else "other root"
        except ValueError:
            state = "missing"
        out.append(Target("houdini", v, p, state))
    return out


# ── Blender ──────────────────────────────────────────────────────────────────

BLENDER_SCRIPT = r'''
import bpy, os, sys, json
args = sys.argv[sys.argv.index("--") + 1:]
mode, root = args[0], args[1]
norm = lambda p: os.path.normcase(os.path.normpath(bpy.path.abspath(p))).rstrip("\\/")
prefs = bpy.context.preferences
repos = prefs.extensions.repos
mine = [r for r in repos if r.use_custom_directory and norm(r.custom_directory) == norm(root)]
out = {"ok": True, "had": bool(mine)}
if mode == "check":
    out["enabled"] = bool(mine) and ("bl_ext.%s.studio_toolbar" % mine[0].module) in prefs.addons
elif mode == "install":
    r = mine[0] if mine else repos.new(name="Studio Toolbar", module="studio_toolbar_studio",
                                       custom_directory=root)
    r.use_custom_directory = True
    r.custom_directory = root
    r.enabled = True
    try:
        bpy.ops.extensions.repo_refresh_all()
    except Exception as exc:
        out["refresh"] = str(exc)
    bpy.ops.preferences.addon_enable(module="bl_ext.%s.studio_toolbar" % r.module)
    bpy.ops.wm.save_userpref()
    out["enabled"] = ("bl_ext.%s.studio_toolbar" % r.module) in prefs.addons
elif mode == "remove":
    for r in mine:
        try:
            bpy.ops.preferences.addon_disable(module="bl_ext.%s.studio_toolbar" % r.module)
        except Exception:
            pass
        repos.remove(r)
    bpy.ops.wm.save_userpref()
print("STINSTALLER " + json.dumps(out))
'''


def _blenders(env):
    found = {}
    for pf in env.program_files:
        for d in glob.glob(os.path.join(pf, "Blender Foundation", "Blender*")):
            exe = os.path.join(d, "blender.exe")
            m = re.match(r"^Blender (\d+\.\d+)", os.path.basename(d))
            if os.path.isfile(exe) and m and [int(x) for x in m.group(1).split(".")] >= [4, 2]:
                found[m.group(1)] = exe
    return sorted(found.items(), key=lambda kv: [int(x) for x in kv[0].split(".")])


def run_blender(exe, mode, repo_dir, timeout=180):
    fd, script = tempfile.mkstemp(suffix=".py", prefix="stinstaller_bl_")
    with os.fdopen(fd, "w", encoding="utf-8") as fh:
        fh.write(BLENDER_SCRIPT)
    try:
        r = subprocess.run([exe, "--background", "--python", script, "--", mode, repo_dir],
                           capture_output=True, timeout=timeout,
                           **({"creationflags": 0x08000000} if sys.platform == "win32" else {}))
    except (OSError, subprocess.TimeoutExpired) as exc:
        raise LocalError("Blender: %s" % exc)
    finally:
        os.remove(script)
    out = r.stdout.decode("utf-8", "replace")
    m = re.search(r"^STINSTALLER (.*)$", out, re.M)
    if not m:
        tail = (r.stderr.decode("utf-8", "replace") or out).strip().splitlines()[-3:]
        raise LocalError("Blender didn't answer: %s" % " / ".join(tail))
    return json.loads(m.group(1))


def _blender_repo(root):
    return os.path.dirname(app_dir(root, _apps.find("blender")))       # <root>\blender


def _blender_targets(env, root, check=False):
    out = []
    for ver, exe in _blenders(env):
        state, note = "unknown", "Install sets it up (runs Blender in the background)"
        if check:
            try:
                r = run_blender(exe, "check", _blender_repo(root), timeout=120)
                state = "installed" if r.get("enabled") else "missing"
                note = ""
            except LocalError as exc:
                note = str(exc)
        out.append(Target("blender", ver, exe, state, note))
    return out


# ── public ───────────────────────────────────────────────────────────────────

def targets(root, env=None, dccs=None, check_blender=False):
    env = env or Env()
    fns = {"max": _max_targets, "nuke": _nuke_targets, "maya": _maya_targets,
           "houdini": _houdini_targets}
    out = []
    for d in (dccs or ("max", "nuke", "maya", "houdini", "blender")):
        if d == "blender":
            out += _blender_targets(env, root, check_blender)
        else:
            out += fns[d](env, root)
    return out


def install(root, dcc, env=None):
    """Hooks one toolbar into every version of its DCC on this PC. Returns [(label, message)]."""
    env = env or Env()
    done = []
    if dcc == "max":
        text = _max_ms(root)
        for t in _max_targets(env, root):
            _write(t.path, text)
            done.append((t.label, "startup script"))
    elif dcc == "nuke":
        p = _nuke_init(env)
        old = _read(p) or ""
        if MARK_BEGIN not in old and re.search(r"pluginAddPath\([^)]*studio-toolbar[/\\\\]+nuke", old, re.I):
            done.append(("all versions", "already in init.py (added by hand) — left as it is"))
        else:
            base = _strip_block(old)
            _write(p, (base + ("\n" if base and not base.endswith("\n") else "")) + _nuke_block(root))
            done.append(("all versions", "init.py"))
    elif dcc == "maya":
        text = _read(_src(root, "maya", "modules", "StudioToolbar.mod"))
        text = re.sub(r"^(\+\s+StudioToolbar\s+\S+\s+).*$",
                      lambda m: m.group(1) + _fwd(app_dir(root, _apps.find("maya"))), text, count=1, flags=re.M)
        _write(_maya_mod(env), text)
        done.append(("module", "StudioToolbar.mod"))
        for t in _maya_targets(env, root):
            if t.label.endswith("shelf") and t.state != "needs first run":
                if not os.path.isfile(t.path):
                    _write(t.path, _maya_shelf_text())
                done.append((t.label, "shelf"))
            elif t.state == "needs first run":
                done.append((t.label, t.note))
    elif dcc == "houdini":
        data = json.loads(_read(_src(root, "houdini", "packages", "StudioToolbar.json")))
        for e in data.get("env", []):
            if isinstance(e, dict) and "STUDIOTOOLBAR_HOUDINI" in e:
                e["STUDIOTOOLBAR_HOUDINI"] = _fwd(app_dir(root, _apps.find("houdini")))
        for t in _houdini_targets(env, root):
            _write(t.path, json.dumps(data, indent=4) + "\n")
            done.append((t.label, "package"))
    elif dcc == "blender":
        _src(root, "blender", "blender_manifest.toml")
        for ver, exe in _blenders(env):
            r = run_blender(exe, "install", _blender_repo(root))
            done.append((ver, "extension enabled" if r.get("enabled") else
                         "repository added — enable Studio Toolbar in Preferences ▸ Add-ons"))
    else:
        raise LocalError("Unknown app %s" % dcc)
    if not done:
        raise LocalError("%s isn't installed on this PC" % _apps.find(dcc).label)
    return done


def uninstall(root, dcc, env=None):
    """Takes the hooks out (only the installer's files / marked lines). Returns [(label, message)]."""
    env = env or Env()
    done = []
    if dcc == "max":
        for t in _max_targets(env, root):
            if os.path.isfile(t.path):
                os.remove(t.path)
                done.append((t.label, "startup script removed"))
    elif dcc == "nuke":
        p = _nuke_init(env)
        old = _read(p)
        if old and MARK_BEGIN in old:
            _write(p, _strip_block(old))
            done.append(("all versions", "removed from init.py"))
    elif dcc == "maya":
        for p in [_maya_mod(env)] + [t.path for t in _maya_targets(env, root) if t.label.endswith("shelf")]:
            if os.path.isfile(p):
                os.remove(p)
                done.append((os.path.basename(p), "removed"))
    elif dcc == "houdini":
        for t in _houdini_targets(env, root):
            if os.path.isfile(t.path):
                os.remove(t.path)
                done.append((t.label, "package removed"))
    elif dcc == "blender":
        for ver, exe in _blenders(env):
            run_blender(exe, "remove", _blender_repo(root))
            done.append((ver, "repository removed"))
    return done


# ── root (when it isn't T:\.studio-toolbar) ──────────────────────────────────

def set_root_env(root):
    """STUDIO_TOOLBAR_ROOT for this user (the Lookdev Rig and friends read it). Removed when the
    root is the default. Windows only; returns True if it changed."""
    if sys.platform != "win32":
        return False
    import winreg
    import ctypes
    key = winreg.OpenKey(winreg.HKEY_CURRENT_USER, "Environment", 0, winreg.KEY_ALL_ACCESS)
    try:
        try:
            cur = winreg.QueryValueEx(key, "STUDIO_TOOLBAR_ROOT")[0]
        except OSError:
            cur = None
        if _norm(root) == _norm(DEFAULT_ROOT):
            if cur is None:
                return False
            winreg.DeleteValue(key, "STUDIO_TOOLBAR_ROOT")
        else:
            if cur and _norm(cur) == _norm(root):
                return False
            winreg.SetValueEx(key, "STUDIO_TOOLBAR_ROOT", 0, winreg.REG_SZ, root)
    finally:
        winreg.CloseKey(key)
    ctypes.windll.user32.SendMessageTimeoutW(0xFFFF, 0x1A, 0, "Environment", 2, 2000, None)
    return True
