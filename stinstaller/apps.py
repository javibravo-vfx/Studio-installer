r"""
The apps the installer knows: where they come from (GitHub), where they go on the studio drive
(<root>\<folder>) and how their installed version is read when there is no install stamp.

kind
  release   latest GitHub release, asset <Repo>-<version>.zip
  branch    no releases: the default branch as a zip; its version is the commit (short sha)

keep_edited  files the user may have changed (presets, charts…): replaced only if they are still
             exactly what the installer put there last time; new ones are always added.
Files of the folder that never came from the installer (the user's own scripts in max\tools,
HDRIs in shared\lookdev\hdri…) are never touched.
"""

from dataclasses import dataclass, field
from typing import Optional, Tuple


@dataclass(frozen=True)
class App:
    key: str
    label: str
    repo: str
    folder: str                              # under the root, e.g. "max" or "blender/studio_toolbar"
    kind: str = "release"
    asset: str = ""                          # asset name pattern, {v} = version
    zip_prefix: str = ""                     # folder inside the zip that holds the files ("" = top)
    version_file: str = ""                   # fallback: file with VERSION = "x.y.z"
    keep_edited: Tuple[str, ...] = ()
    dcc: Optional[str] = None                # app hooked on this PC by local.py
    needs: Tuple[str, ...] = field(default=("shared",))


APPS = (
    App("shared", "Shared library", "javibravo-vfx/StudioToolbar-shared", "shared", kind="branch",
        zip_prefix="*", keep_edited=("lookdev/",), needs=()),
    App("max", "3ds Max", "javibravo-vfx/StudioToolbar-max", "max",
        asset="StudioToolbar-max-{v}.zip", zip_prefix="StudioToolbar-max",
        version_file="StudioToolbar-max.py", dcc="max"),
    App("nuke", "Nuke", "javibravo-vfx/StudioToolbar-nuke", "nuke",
        asset="StudioToolbar-nuke-{v}.zip", zip_prefix="StudioToolbar-nuke",
        version_file="python/studiotoolbar_nuke.py", dcc="nuke"),
    App("maya", "Maya", "javibravo-vfx/StudioToolbar-maya", "maya",
        asset="StudioToolbar-maya-{v}.zip", zip_prefix="StudioToolbar-maya",
        version_file="scripts/studiotoolbar_maya.py", dcc="maya"),
    App("houdini", "Houdini", "javibravo-vfx/StudioToolbar-houdini", "houdini",
        asset="StudioToolbar-houdini-{v}.zip", zip_prefix="StudioToolbar-houdini",
        version_file="scripts/python/studiotoolbar_houdini.py", dcc="houdini"),
    App("blender", "Blender", "javibravo-vfx/StudioToolbar-blender", "blender/studio_toolbar",
        asset="StudioToolbar-blender-{v}.zip", zip_prefix="",
        version_file="__init__.py", dcc="blender"),
)

BY_KEY = {a.key: a for a in APPS}
TOOLBARS = tuple(a for a in APPS if a.dcc)


def find(key):
    return BY_KEY[key]
