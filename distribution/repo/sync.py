"""Mirror released ZIPs only into the PRIVATE distribution repo."""
import hashlib
import json
import os
import re
import subprocess
import tempfile
import zipfile
from pathlib import Path

DIST = os.environ.get("DIST_REPO")
SOURCE_TOKEN = os.environ.get("SOURCE_READ_TOKEN")
DIST_TOKEN = os.environ.get("DIST_TOKEN")
KEY = re.compile(r"[a-z0-9][a-z0-9_-]{0,63}")
REPO = re.compile(r"javibravo-vfx/[A-Za-z0-9_.-]+", re.I)
ASSET = re.compile(r"[A-Za-z0-9_. -]+\{v\}[A-Za-z0-9_. -]*\.zip", re.I)


def entries(path=Path("apps.json")):
    doc = json.loads(path.read_text(encoding="utf-8"))
    if doc.get("schema") != 1 or not isinstance(doc.get("apps"), list) or len(doc["apps"]) > 100:
        raise ValueError("invalid registry")
    seen = set()
    for e in doc["apps"]:
        key = e.get("key", "")
        if not KEY.fullmatch(key) or key in seen or type(e.get("enabled")) is not bool or e.get("access") not in ("public", "private") or not REPO.fullmatch(e.get("repo", "")) or e["repo"].lower() in ("javibravo-vfx/studio-updates", "javibravo-vfx/studio-installer"):
            raise ValueError("invalid or duplicated registry identity")
        seen.add(key)
        if e.get("kind") not in ("release", "branch", "zip"):
            raise ValueError(f"{key}: unsupported package")
        if e["kind"] == "branch":
            if key != "shared" or e["access"] != "public":
                raise ValueError("the shared branch cannot be mirrored as a release")
        elif not ASSET.fullmatch(e.get("asset", "")):
            raise ValueError(f"{key}: invalid versioned ZIP pattern")
    return doc["apps"]


def gh(token, *args):
    return subprocess.run(["gh", *args], env={**os.environ, "GH_TOKEN": token}, check=True,
                          capture_output=True, text=True).stdout


def api(token, endpoint):
    return json.loads(gh(token, "api", endpoint))


def validate_zip(path, e, version):
    with zipfile.ZipFile(path) as z:
        names = [n.replace("\\", "/") for n in z.namelist() if not n.endswith("/")]
        if not names or any(n.startswith("/") or ":" in n or ".." in n.split("/") for n in names):
            raise ValueError("invalid archive path")
        if e.get("plugin") == "max":
            infos = [i for i in z.infolist() if i.filename.replace("\\", "/").split("/")[-1] == "addon.json" and i.filename.replace("\\", "/").count("/") <= 1]
            if len(infos) != 1 or infos[0].file_size > 65536:
                raise ValueError("expected one addon manifest")
            manifest = json.loads(z.read(infos[0]))
            slug = re.sub(r"[^A-Za-z0-9_-]+", "", manifest["name"]).strip("-_").lower()
            if "addon-" + slug != e["key"] or manifest["version"] != version:
                raise ValueError("package identity/version mismatch")
        else:
            prefix = e.get("zipPrefix", "")
            if prefix == "*":
                tops = {n.split("/")[0] for n in names if "/" in n}
                prefix = next(iter(tops)) if len(tops) == 1 and all("/" in n for n in names) else ""
            required = e.get("exe") if e.get("pc") else e.get("versionFile")
            if not required or "/".join(x for x in (prefix, required) if x).lower() not in {n.lower() for n in names}:
                raise ValueError("expected executable or toolbar version file is missing")


def mirror(e, catalog):
    app, source = e["key"], e["repo"]
    releases = api(SOURCE_TOKEN, f"repos/{source}/releases?per_page=100")
    stable = [r for r in releases if not r["draft"] and not r["prerelease"] and re.fullmatch(r"v?\d+(?:\.\d+){1,3}", r["tag_name"])]
    if not stable:
        print(app, "no stable release")
        return
    r = max(stable, key=lambda r: tuple(map(int, r["tag_name"].lstrip("v").split("."))))
    version = r["tag_name"].lstrip("v")
    filename = e["asset"].replace("{v}", version)
    source_asset = next((a for a in r["assets"] if a["name"] == filename), None)
    if source_asset is None:
        raise RuntimeError("stable release is missing its configured ZIP")
    tag = f"{app}-v{version}"
    target = catalog / f"{app}.json"
    old = json.loads(target.read_text()) if target.exists() else {}
    source_digest = source_asset.get("digest")
    if (old.get("version") == version and old.get("source") == source and old.get("filename") == filename
            and old.get("size") == source_asset["size"] and (not source_digest or source_digest == "sha256:" + old.get("sha256", ""))):
        print(app, "already mirrored", version)
        return
    with tempfile.TemporaryDirectory() as tmp:
        gh(SOURCE_TOKEN, "release", "download", r["tag_name"], "-R", source, "-p", filename, "-D", tmp)
        path = Path(tmp) / filename
        validate_zip(path, e, version)
        with path.open("rb") as f:
            digest = hashlib.file_digest(f, "sha256").hexdigest()
        if source_digest and source_digest != "sha256:" + digest:
            raise ValueError("source asset digest mismatch")
        if path.stat().st_size != source_asset["size"]:
            raise ValueError("source asset size mismatch")
        # Reuse an existing identical private mirror (including upgrades from the old registry).
        try:
            mirrored = api(DIST_TOKEN, f"repos/{DIST}/releases/tags/{tag}")
        except subprocess.CalledProcessError:
            gh(DIST_TOKEN, "release", "create", tag, "-R", DIST, "--title", tag, "--notes", "Private update package")
            mirrored = {"assets": []}
        a = next((a for a in mirrored["assets"] if a["name"] == filename and a.get("digest") == "sha256:" + digest and a["size"] == path.stat().st_size), None)
        if a is None:
            gh(DIST_TOKEN, "release", "upload", tag, str(path), "-R", DIST, "--clobber")
            mirrored = api(DIST_TOKEN, f"repos/{DIST}/releases/tags/{tag}")
            a = next(a for a in mirrored["assets"] if a["name"] == filename)
        if a["size"] != path.stat().st_size or a.get("digest") != "sha256:" + digest:
            raise RuntimeError("incorrect mirrored artifact")
        target.write_text(json.dumps({"app":app,"version":version,"asset_id":a["id"],
            "source":source,"filename":filename,"size":a["size"],"sha256":digest,
            "notes":r.get("body") or ""}, indent=2)+"\n")
        print(app, "mirrored", version)


def main():
    if not api(DIST_TOKEN, f"repos/{DIST}")["private"]:
        raise RuntimeError("Refusing to upload commercial packages to a public repository")
    apps = entries()
    catalog = Path("catalog")
    catalog.mkdir(exist_ok=True)
    (catalog / ".gitkeep").touch()
    failed = []
    for e in apps:
        if not e["enabled"] or e["access"] != "private":
            continue
        try:
            mirror(e, catalog)
        except (ValueError, RuntimeError, OSError, KeyError, StopIteration, subprocess.CalledProcessError, zipfile.BadZipFile) as err:
            # Never print command arguments or environment credentials.
            print(f"::error::{e['key']}: mirror failed ({type(err).__name__}); check release and source-token permissions")
            failed.append(e["key"])
    if failed:
        raise SystemExit("Mirroring failed for: " + ", ".join(failed))


if __name__ == "__main__":
    main()
