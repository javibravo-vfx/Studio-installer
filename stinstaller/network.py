"""
Install / update / roll back an app on the studio drive: <root>\\<app.folder>.

Each install leaves a stamp (.stinstaller.json) with the version and the sha256 of every file it
wrote, so the next update knows:
  - which files are its own (replaced / removed) and which are the user's (never touched);
  - which of its own files the user edited (kept, for the app's keep_edited paths).
Before writing, every file that will be replaced or removed is copied to
<root>\\.stinstaller\\previous\\<app>\\, so Rollback puts the previous version back.
"""

import datetime
import fnmatch
import getpass
import json
import os
import re
import shutil
import socket
import tempfile
import time
import zipfile

from . import github

STAMP = ".stinstaller.json"
META = ".stinstaller"                  # <root>\.stinstaller: backups, lock, log
LOCK_STALE = 15 * 60


class InstallError(RuntimeError):
    pass


def app_dir(root, app):
    return os.path.join(root, *app.folder.split("/"))


def _meta(root, *parts):
    return os.path.join(root, META, *parts)


def _sha(path):
    return github.sha256(path)


def log(root, line):
    try:
        os.makedirs(_meta(root), exist_ok=True)
        with open(_meta(root, "install.log"), "a", encoding="utf-8") as fh:
            fh.write("%s  %s@%s  %s\n" % (datetime.datetime.now().strftime("%Y-%m-%d %H:%M:%S"),
                                          getpass.getuser(), socket.gethostname(), line))
    except OSError:
        pass


# ── installed version ────────────────────────────────────────────────────────

_VER_RE = re.compile(r'^\s*VERSION\s*=\s*["\']([^"\']+)["\']', re.M)
_BL_RE = re.compile(r'^\s*version\s*=\s*["\']([^"\']+)["\']', re.M)


def read_stamp(root, app):
    try:
        with open(os.path.join(app_dir(root, app), STAMP), encoding="utf-8") as fh:
            return json.load(fh)
    except (OSError, ValueError):
        return None


def installed(root, app):
    """{version, date, by, stamped} of the app on the drive, or None when it isn't there."""
    d = app_dir(root, app)
    if not os.path.isdir(d):
        return None
    st = read_stamp(root, app)
    if st:
        return {"version": st.get("version", "?"), "date": st.get("date", ""),
                "by": st.get("by", ""), "stamped": True}
    ver = None
    for name, rx in ((app.version_file, _VER_RE), ("blender_manifest.toml", _BL_RE)):
        if not name:
            continue
        try:
            with open(os.path.join(d, *name.split("/")), encoding="utf-8", errors="replace") as fh:
                m = rx.search(fh.read())
            if m:
                ver = m.group(1)
                break
        except OSError:
            pass
    if ver is None and not os.listdir(d):
        return None
    return {"version": ver or "?", "date": "", "by": "", "stamped": False}


def _vkey(v):
    """1.2.10 > 1.2.9; a final release > its betas (1.0.0 > 1.0.0b1)."""
    m = re.match(r"^v?(\d+(?:\.\d+)*)(.*)$", str(v).strip().lower())
    if not m:
        return ((), 0, str(v))
    nums = tuple(int(x) for x in m.group(1).split("."))
    rest = m.group(2).lstrip("-._")
    return (nums + (0,) * (6 - len(nums)), 0 if rest else 1, rest)


def is_newer(available, current):
    """True when `available` is newer than `current` (None / '?' current = always)."""
    if not current or current == "?":
        return True
    if not re.match(r"^\d", str(available)) or not re.match(r"^\d", str(current)):
        return str(available) != str(current)          # commits (shared): different = newer
    return _vkey(available) > _vkey(current)


def available(app):
    """What GitHub has: {version, notes, url, download: (url, size, sha256)}."""
    if app.kind == "branch":
        c = github.latest_commit(app.repo)
        return {"version": c["version"], "notes": "%s  ·  %s" % (c["date"], c["notes"].splitlines()[0]),
                "url": c["url"], "download": (c["zip"], None, None)}
    r = github.latest_release(app.repo)
    name = app.asset.format(v=r["version"])
    a = r["assets"].get(name)
    if a is None:
        raise InstallError("%s: release %s has no %s" % (app.label, r["tag"], name))
    return {"version": r["version"], "notes": r["notes"], "url": r["url"],
            "download": (a["url"], a["size"], a["sha256"])}


# ── lock (two people updating the drive at once) ─────────────────────────────

class Lock:
    def __init__(self, root):
        self.path = _meta(root, "lock")

    def __enter__(self):
        os.makedirs(os.path.dirname(self.path), exist_ok=True)
        try:
            if time.time() - os.path.getmtime(self.path) > LOCK_STALE:
                os.remove(self.path)
        except OSError:
            pass
        try:
            fd = os.open(self.path, os.O_CREAT | os.O_EXCL | os.O_WRONLY)
        except FileExistsError:
            try:
                who = open(self.path, encoding="utf-8").read().strip()
            except OSError:
                who = "someone"
            raise InstallError("The drive is being updated by %s — try again in a minute." % who)
        except OSError as exc:
            raise InstallError("Can't write to %s (%s)" % (os.path.dirname(self.path), exc.strerror or exc))
        os.write(fd, ("%s@%s" % (getpass.getuser(), socket.gethostname())).encode("utf-8"))
        os.close(fd)
        return self

    def __exit__(self, *a):
        try:
            os.remove(self.path)
        except OSError:
            pass
        return False


# ── zip ──────────────────────────────────────────────────────────────────────

def _zip_files(zf, prefix):
    """{relative path: ZipInfo} of the files under prefix ("*" = the single top folder)."""
    names = [i for i in zf.infolist() if not i.is_dir()]
    if prefix == "*":
        tops = {i.filename.split("/", 1)[0] for i in names if "/" in i.filename}
        prefix = tops.pop() if len(tops) == 1 else ""
    pre = prefix.strip("/") + "/" if prefix else ""
    out = {}
    for i in names:
        n = i.filename.replace("\\", "/")
        if pre and not n.startswith(pre):
            continue
        rel = n[len(pre):]
        if not rel or rel.startswith("/") or ".." in rel.split("/") or ":" in rel:
            raise InstallError("Unsafe path in the zip: %s" % n)
        if rel == STAMP:
            continue
        out[rel] = i
    if not out:
        raise InstallError("The zip has no files under %s" % (prefix or "its top"))
    return out


def identify_zip(path):
    """(app key, version) from a zip name downloaded by hand, e.g. StudioToolbar-max-2.22.0.zip,
    StudioToolbar-shared-main.zip. None if it isn't one of ours."""
    m = re.match(r"^StudioToolbar-([a-z]+)-(.+?)(?: ?\(\d+\))?\.zip$", os.path.basename(path.replace("\\", "/")), re.I)
    if not m:
        return None
    return m.group(1).lower(), m.group(2)


# ── install / update ─────────────────────────────────────────────────────────

def _keep_edited(app, rel):
    return any(rel.startswith(p) or fnmatch.fnmatch(rel, p) for p in app.keep_edited)


def install_zip(root, app, zip_path, version, progress=None):
    """
    Puts the zip's files in <root>\\<app.folder>. Returns a report:
    {version, previous, written, removed, kept: [edited files left as they were], unchanged}.
    """
    dest = app_dir(root, app)
    try:
        zf = zipfile.ZipFile(zip_path)
    except (OSError, zipfile.BadZipFile) as exc:
        raise InstallError("Not a valid zip: %s" % exc)
    with zf, Lock(root):
        files = _zip_files(zf, app.zip_prefix)
        old = (read_stamp(root, app) or {}).get("files", {})
        prev = installed(root, app)
        staging = tempfile.mkdtemp(prefix="stinstaller_")
        backup = _meta(root, "previous", app.key)
        try:
            # 1. what changes
            new_hash, plan_write, kept, unchanged = {}, [], [], []
            for n, (rel, info) in enumerate(sorted(files.items())):
                src = os.path.join(staging, *rel.split("/"))
                os.makedirs(os.path.dirname(src), exist_ok=True)
                with zf.open(info) as a, open(src, "wb") as b:
                    shutil.copyfileobj(a, b)
                h = _sha(src)
                target = os.path.join(dest, *rel.split("/"))
                cur = _sha(target) if os.path.isfile(target) else None
                if cur == h:
                    unchanged.append(rel)
                    new_hash[rel] = h
                elif cur is not None and _keep_edited(app, rel) and cur != old.get(rel):
                    kept.append(rel)                       # edited by the user: theirs
                    if rel in old:
                        new_hash[rel] = old[rel]
                else:
                    plan_write.append((rel, src, target, cur is not None))
                    new_hash[rel] = h
                if progress:
                    progress(n + 1, len(files) * 2, "Reading %s" % rel)
            plan_remove = []
            for rel, h in old.items():
                if rel in files:
                    continue
                target = os.path.join(dest, *rel.split("/"))
                if os.path.isfile(target):
                    if _sha(target) == h:
                        plan_remove.append((rel, target))
                    else:
                        kept.append(rel)

            # 2. backup of what is replaced / removed (one level: the last version)
            shutil.rmtree(backup, ignore_errors=True)
            os.makedirs(backup, exist_ok=True)
            saved = []
            for rel, _src, target, exists in plan_write:
                if exists:
                    _copy(target, os.path.join(backup, "files", *rel.split("/")))
                    saved.append(rel)
            for rel, target in plan_remove:
                _copy(target, os.path.join(backup, "files", *rel.split("/")))
                saved.append(rel)
            stamp_path = os.path.join(dest, STAMP)
            if os.path.isfile(stamp_path):
                _copy(stamp_path, os.path.join(backup, STAMP))
            added = [rel for rel, _s, _t, exists in plan_write if not exists]
            with open(os.path.join(backup, "backup.json"), "w", encoding="utf-8") as fh:
                json.dump({"app": app.key, "from": prev["version"] if prev else None, "to": version,
                           "date": _now(), "restore": saved, "added": added}, fh, indent=1)

            # 3. write
            for n, (rel, src, target, _e) in enumerate(plan_write):
                _copy(src, target)
                if progress:
                    progress(len(files) + n + 1, len(files) + len(plan_write), "Writing %s" % rel)
            for rel, target in plan_remove:
                os.remove(target)
                _prune(os.path.dirname(target), dest)
            os.makedirs(dest, exist_ok=True)
            with open(stamp_path, "w", encoding="utf-8") as fh:
                json.dump({"app": app.key, "version": version, "date": _now(),
                           "by": "%s@%s" % (getpass.getuser(), socket.gethostname()),
                           "files": new_hash}, fh, indent=1)
        except PermissionError as exc:
            raise InstallError("No permission to write %s" % (exc.filename or dest))
        finally:
            shutil.rmtree(staging, ignore_errors=True)
    log(root, "%s %s -> %s  (%d written, %d removed, %d kept)" % (
        app.key, prev["version"] if prev else "-", version, len(plan_write), len(plan_remove), len(kept)))
    return {"version": version, "previous": prev["version"] if prev else None,
            "written": [r for r, *_ in plan_write], "removed": [r for r, _ in plan_remove],
            "kept": kept, "unchanged": unchanged}


def update(root, app, progress=None, info=None):
    """Downloads the latest version from GitHub and installs it."""
    info = info or available(app)
    url, size, digest = info["download"]
    path = github.download(url, size, digest,
                           progress=(lambda d, t: progress(d, t, "Downloading %s" % app.label)) if progress else None)
    try:
        return install_zip(root, app, path, info["version"], progress=progress)
    finally:
        try:
            os.remove(path)
        except OSError:
            pass


def backup_info(root, app):
    try:
        with open(_meta(root, "previous", app.key, "backup.json"), encoding="utf-8") as fh:
            return json.load(fh)
    except (OSError, ValueError):
        return None


def rollback(root, app):
    """Puts the previous version back (the one before the last install). Returns its version."""
    b = backup_info(root, app)
    if not b:
        raise InstallError("%s: no previous version saved" % app.label)
    dest = app_dir(root, app)
    base = _meta(root, "previous", app.key)
    with Lock(root):
        for rel in b.get("added", []):
            p = os.path.join(dest, *rel.split("/"))
            if os.path.isfile(p):
                os.remove(p)
                _prune(os.path.dirname(p), dest)
        for rel in b.get("restore", []):
            _copy(os.path.join(base, "files", *rel.split("/")), os.path.join(dest, *rel.split("/")))
        st = os.path.join(base, STAMP)
        if os.path.isfile(st):
            _copy(st, os.path.join(dest, STAMP))
        elif os.path.isfile(os.path.join(dest, STAMP)):
            os.remove(os.path.join(dest, STAMP))
        shutil.rmtree(base, ignore_errors=True)
    log(root, "%s rollback %s -> %s" % (app.key, b.get("to"), b.get("from")))
    return b.get("from")


def _copy(src, dst):
    os.makedirs(os.path.dirname(dst), exist_ok=True)
    tmp = dst + ".stinstaller-new"
    shutil.copyfile(src, tmp)
    os.replace(tmp, dst)


def _prune(folder, stop):
    stop = os.path.normcase(os.path.abspath(stop))
    while os.path.normcase(os.path.abspath(folder)).startswith(stop) and \
            os.path.normcase(os.path.abspath(folder)) != stop:
        try:
            os.rmdir(folder)
        except OSError:
            return
        folder = os.path.dirname(folder)


def _now():
    return datetime.datetime.now().strftime("%Y-%m-%d %H:%M")
