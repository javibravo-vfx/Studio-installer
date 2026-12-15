"""Windows resources of the exe (icon, manifest, version), as in Photo Lite Fast:
assembles resources/resource.asm with clang into app/resource_windows_amd64.syso,
which `go build` links in. Needs clang (on the CI runner: preinstalled)."""
import re
import shutil
import struct
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SIZES = (16, 24, 32, 48, 64, 128, 256)


def read_version():
    v = (ROOT / "app" / "VERSION").read_text(encoding="ascii").strip()
    m = re.fullmatch(r"(\d+)\.(\d+)\.(\d+)(?:-[0-9A-Za-z.-]+)?", v)
    if not m:
        raise ValueError("app/VERSION must be major.minor.patch")
    return v, tuple(map(int, m.groups())) + (0,)


def utf16(s):
    return (s + "\0").encode("utf-16le")


def aligned(b):
    return b + b"\0" * (-len(b) % 4)


def block(key, value=b"", kind=0, children=()):
    length = len(value) // 2 if kind == 1 else len(value)
    data = aligned(struct.pack("<HHH", 0, length, kind) + utf16(key)) + value
    for c in children:
        data = aligned(data) + c
    return struct.pack("<H", len(data)) + data[2:]


def version_info(version, parts):
    a, b, c, d = parts
    ms, ls = (a << 16) | b, (c << 16) | d
    fixed = struct.pack("<13I", 0xFEEF04BD, 0x10000, ms, ls, ms, ls, 0x3F, 0, 0x40004, 1, 0, 0, 0)
    fields = {"CompanyName": "Javi Bravo", "FileDescription": "Studio Toolbar Installer",
              "FileVersion": ".".join(map(str, parts)), "InternalName": "StudioToolbarInstaller",
              "OriginalFilename": "StudioToolbarInstaller.exe", "ProductName": "Studio Toolbar Installer",
              "ProductVersion": version}
    strings = block("StringFileInfo", kind=1, children=[block("040904B0", kind=1, children=[
        block(k, utf16(v), kind=1) for k, v in fields.items()])])
    tr = block("VarFileInfo", kind=1, children=[block("Translation", struct.pack("<HH", 0x0409, 1200))])
    return block("VS_VERSION_INFO", fixed, children=[strings, tr])


def icon_group():
    """GRPICONDIR for the 7 PNG icons (ids 1..7), with their real byte sizes."""
    out = struct.pack("<HHH", 0, 1, len(SIZES))
    for i, s in enumerate(SIZES, 1):
        size = (ROOT / "assets" / f"icon{s}.png").stat().st_size
        out += struct.pack("<BBBBHHIH", s % 256, s % 256, 0, 0, 1, 32, size, i)
    return out


def main():
    version, parts = read_version()
    with tempfile.TemporaryDirectory() as tmp:
        t = Path(tmp)
        shutil.copyfile(ROOT / "resources" / "resource.asm", t / "resource.asm")
        for s in SIZES:
            shutil.copyfile(ROOT / "assets" / f"icon{s}.png", t / f"icon{s}.png")
        (t / "group.bin").write_bytes(icon_group())
        man = (ROOT / "resources" / "app.manifest.in").read_text(encoding="utf-8")
        (t / "app.manifest").write_text(man.replace("@VERSION@", ".".join(map(str, parts))), encoding="utf-8")
        (t / "version_info.bin").write_bytes(version_info(version, parts))
        subprocess.run(["clang", "--target=x86_64-w64-windows-gnu", "-c", "resource.asm", "-o", "resource.syso"],
                       cwd=t, check=True)
        shutil.copyfile(t / "resource.syso", ROOT / "app" / "resource_windows_amd64.syso")
    print("Windows resources for %s" % version)


if __name__ == "__main__":
    main()
