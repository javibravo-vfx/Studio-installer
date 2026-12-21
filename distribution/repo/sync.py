"""Mirror released packages into the PRIVATE distribution repo, not into public installer artifacts."""
import hashlib
import json
import os
import re
import subprocess
import tempfile
import zipfile
from pathlib import Path

APPS = {
    "addon-max2all": ("javibravo-vfx/Max2ALL", "Max2ALL-v{version}.zip"),
    "addon-drivinglab": ("javibravo-vfx/StudioDriving-lab", "DrivingLab-v{version}.zip"),
    "addon-studiooutliner": ("javibravo-vfx/StudioOutliner-max", "StudioOutliner-v{version}.zip"),
}
DIST = os.environ["DIST_REPO"]
SOURCE_TOKEN = os.environ["SOURCE_READ_TOKEN"]
DIST_TOKEN = os.environ["DIST_TOKEN"]


def gh(token, *args):
    return subprocess.run(["gh", *args], env={**os.environ, "GH_TOKEN": token}, check=True,
                          capture_output=True, text=True).stdout


def api(token, endpoint):
    return json.loads(gh(token, "api", endpoint))


def validate_zip(path, app, version):
    with zipfile.ZipFile(path) as z:
        infos = [n for n in z.namelist() if n.rstrip("/").split("/")[-1] == "addon.json" and n.count("/") <= 1]
        if len(infos) != 1:
            raise ValueError("expected one addon manifest")
        manifest = json.loads(z.read(infos[0]))
        slug = re.sub(r"[^A-Za-z0-9_-]+", "", manifest["name"]).strip("-_").lower()
        if "addon-" + slug != app or manifest["version"] != version:
            raise ValueError("package identity/version mismatch")


def main():
    if not api(DIST_TOKEN, f"repos/{DIST}")["private"]:
        raise RuntimeError("Refusing to upload commercial packages to a public repository")
    catalog = Path("catalog")
    catalog.mkdir(exist_ok=True)
    (catalog / ".gitkeep").touch()
    for app, (source, pattern) in APPS.items():
        # No published release yet (e.g. Max2ALL): skip without breaking other products.
        releases = api(SOURCE_TOKEN, f"repos/{source}/releases?per_page=100")
        stable = [r for r in releases if not r["draft"] and not r["prerelease"] and re.fullmatch(r"v?\d+(?:\.\d+){1,3}", r["tag_name"])]
        if not stable:
            print(app, "no stable release")
            continue
        r = max(stable, key=lambda r: tuple(map(int, r["tag_name"].lstrip("v").split("."))))
        version = r["tag_name"].lstrip("v")
        filename = pattern.format(version=version)
        if not any(a["name"] == filename for a in r["assets"]):
            raise RuntimeError(f"{app}: stable release is missing its add-on ZIP")
        tag = f"{app}-v{version}"
        target = catalog / f"{app}.json"
        if target.exists() and json.loads(target.read_text())["version"] == version:
            print(app, "already mirrored", version)
            continue
        with tempfile.TemporaryDirectory() as tmp:
            gh(SOURCE_TOKEN, "release", "download", r["tag_name"], "-R", source, "-p", filename, "-D", tmp)
            path = Path(tmp) / filename
            validate_zip(path, app, version)
            with path.open("rb") as f:
                digest = hashlib.file_digest(f, "sha256").hexdigest()
            # Use a final versioned release; retry safely if interrupted after upload.
            try:
                gh(DIST_TOKEN, "release", "view", tag, "-R", DIST, "--json", "tagName")
            except subprocess.CalledProcessError:
                gh(DIST_TOKEN, "release", "create", tag, "-R", DIST, "--title", tag, "--notes", "Private update package")
            gh(DIST_TOKEN, "release", "upload", tag, str(path), "-R", DIST, "--clobber")
            mirrored = api(DIST_TOKEN, f"repos/{DIST}/releases/tags/{tag}")
            a = next(a for a in mirrored["assets"] if a["name"] == filename)
            if a["size"] != path.stat().st_size:
                raise RuntimeError("incorrect uploaded size")
            target.write_text(json.dumps({"app":app,"version":version,"asset_id":a["id"],
                "size":a["size"],"sha256":digest,"notes":r.get("body") or ""}, indent=2)+"\n")
            print(app, "mirrored", version)


if __name__ == "__main__":
    main()
