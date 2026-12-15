"""The installer updating itself (only the built .exe): download the new exe next to the running
one, swap them (a running exe can be renamed on Windows) and start the new one."""

import os
import shutil
import subprocess
import sys

from . import VERSION, REPO, github
from .network import is_newer

ASSET = "StudioToolbarInstaller.exe"


def frozen():
    return bool(getattr(sys, "frozen", False))


def check():
    """{version, notes, url, download} if GitHub has a newer installer, else None."""
    r = github.latest_release(REPO)
    if not is_newer(r["version"], VERSION):
        return None
    a = r["assets"].get(ASSET)
    if not a:
        return None
    return {"version": r["version"], "notes": r["notes"], "url": r["url"],
            "download": (a["url"], a["size"], a["sha256"])}


def apply(info, progress=None):
    """Swaps the running exe for the new one and starts it. The caller quits right after."""
    if not frozen():
        raise RuntimeError("Only the .exe updates itself — run from source with git pull")
    exe = sys.executable
    url, size, digest = info["download"]
    tmp = github.download(url, size, digest, progress=progress)
    old = exe + ".old"
    try:
        if os.path.exists(old):
            os.remove(old)
    except OSError:
        pass
    os.replace(exe, old)                       # same folder: a rename, allowed while it runs
    try:
        shutil.copyfile(tmp, exe)              # temp may be on another drive than the exe
    except OSError:
        os.replace(old, exe)
        raise
    finally:
        os.remove(tmp)
    subprocess.Popen([exe, "--after-update", old], close_fds=True)


def cleanup(old):
    try:
        os.remove(old)
    except OSError:
        pass
