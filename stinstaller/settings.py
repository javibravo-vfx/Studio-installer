"""Per-user settings: ~/.studio-toolbar/installer.json (next to the toolbars' own settings)."""

import json
import os

PATH = os.path.join(os.path.expanduser("~"), ".studio-toolbar", "installer.json")


def load():
    try:
        with open(PATH, encoding="utf-8") as fh:
            data = json.load(fh)
        return data if isinstance(data, dict) else {}
    except (OSError, ValueError):
        return {}


def save(**values):
    data = load()
    data.update(values)
    try:
        os.makedirs(os.path.dirname(PATH), exist_ok=True)
        with open(PATH, "w", encoding="utf-8") as fh:
            json.dump(data, fh, indent=1)
    except OSError:
        pass
    return data
