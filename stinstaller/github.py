"""
GitHub: latest release / branch commit, and downloads.

Python's own HTTPS first; if that can't connect (a firewall that only lets some programs out,
a proxy Python doesn't see…) the same request goes through Windows' curl.exe. Every download is
checked against the size and the sha256 GitHub publishes for the asset.
"""

import hashlib
import json
import os
import shutil
import subprocess
import sys
import tempfile
import urllib.error
import urllib.request

API = "https://api.github.com"
UA = "StudioToolbar-installer"
TIMEOUT = 30


class NetError(RuntimeError):
    pass


def _curl():
    exe = shutil.which("curl.exe") or shutil.which("curl")
    if not exe and sys.platform == "win32":
        p = os.path.join(os.environ.get("SystemRoot", r"C:\Windows"), "System32", "curl.exe")
        exe = p if os.path.isfile(p) else None
    return exe


def _flags():
    return {"creationflags": 0x08000000} if sys.platform == "win32" else {}   # no console window


def _get_urllib(url, dest=None, progress=None):
    req = urllib.request.Request(url, headers={"User-Agent": UA, "Accept": "application/vnd.github+json"
                                               if url.startswith(API) else "*/*"})
    with urllib.request.urlopen(req, timeout=TIMEOUT) as r:
        if dest is None:
            return r.read()
        total = int(r.headers.get("Content-Length") or 0)
        done = 0
        with open(dest, "wb") as fh:
            while True:
                chunk = r.read(1 << 16)
                if not chunk:
                    break
                fh.write(chunk)
                done += len(chunk)
                if progress:
                    progress(done, total)
    return None


def _get_curl(url, dest=None):
    exe = _curl()
    if not exe:
        raise NetError("curl.exe not found")
    cmd = [exe, "-fsSL", "--retry", "2", "--connect-timeout", str(TIMEOUT), "-A", UA, url]
    if dest is not None:
        cmd[1:1] = ["-o", dest]
    try:
        out = subprocess.run(cmd, capture_output=True, timeout=600, **_flags())
    except (OSError, subprocess.TimeoutExpired) as exc:
        raise NetError("curl: %s" % exc)
    if out.returncode != 0:
        raise NetError("curl: %s" % (out.stderr.decode("utf-8", "replace").strip() or out.returncode))
    return None if dest is not None else out.stdout


VIA = {"last": "python"}        # which way the last request went (shown in the window)


def get(url, dest=None, progress=None):
    """Bytes of url (or saved to dest). Python first, curl.exe if Python can't connect."""
    try:
        data = _get_urllib(url, dest, progress)
        VIA["last"] = "python"
        return data
    except urllib.error.HTTPError as exc:          # the server answered: curl won't do better
        raise NetError("%s — HTTP %s" % (url, exc.code))
    except Exception as first:  # noqa: BLE001
        try:
            data = _get_curl(url, dest)
            VIA["last"] = "curl"
            return data
        except NetError as second:
            raise NetError("No connection to GitHub (%s; %s)" % (first, second))


def get_json(url):
    return json.loads(get(url).decode("utf-8"))


def latest_release(repo):
    """{version, tag, notes, assets: {name: {url, size, sha256}}, url} of the latest release."""
    r = get_json("%s/repos/%s/releases/latest" % (API, repo))
    assets = {}
    for a in r.get("assets", []):
        dg = a.get("digest") or ""
        assets[a["name"]] = {"url": a["browser_download_url"], "size": a.get("size"),
                             "sha256": dg.split(":", 1)[1] if dg.startswith("sha256:") else None}
    tag = r.get("tag_name", "")
    return {"version": tag[1:] if tag.startswith("v") else tag, "tag": tag,
            "notes": r.get("body") or "", "assets": assets, "url": r.get("html_url", "")}


def latest_commit(repo, branch=None):
    """{version (short sha), sha, date, message, zip} of the default branch."""
    if branch is None:
        branch = get_json("%s/repos/%s" % (API, repo)).get("default_branch", "main")
    c = get_json("%s/repos/%s/commits/%s" % (API, repo, branch))
    sha = c["sha"]
    return {"version": sha[:7], "sha": sha, "date": c["commit"]["committer"]["date"][:10],
            "notes": c["commit"]["message"], "url": c.get("html_url", ""),
            "zip": "https://codeload.github.com/%s/zip/%s" % (repo, sha)}


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def download(url, size=None, digest=None, progress=None):
    """Downloads to a temp file and checks it. Returns the path (the caller deletes it)."""
    fd, path = tempfile.mkstemp(suffix=".zip", prefix="stinstaller_")
    os.close(fd)
    try:
        get(url, dest=path, progress=progress)
        if size and os.path.getsize(path) != size:
            raise NetError("Download incomplete (%d of %d bytes)" % (os.path.getsize(path), size))
        if digest and sha256(path) != digest:
            raise NetError("Download corrupted (sha256 does not match GitHub's)")
    except Exception:
        os.remove(path)
        raise
    return path
