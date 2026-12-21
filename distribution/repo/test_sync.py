import json
import tempfile
import unittest
import zipfile
from pathlib import Path
from sync import entries, validate_zip

class RegistryTest(unittest.TestCase):
    def test_registry(self):
        apps = entries()
        self.assertEqual(len(apps), 12)
        self.assertEqual({e["key"] for e in apps if e["access"] == "private"}, {"addon-max2all", "addon-drivinglab", "addon-studiooutliner"})

    def test_manifests_and_release_package(self):
        apps = {e["key"]: e for e in entries()}
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "test.zip"
            with zipfile.ZipFile(p,"w") as z:
                z.writestr("DrivingLab/addon.json", json.dumps({"name":"DrivingLab","version":"2.7.2"}))
            validate_zip(p,apps["addon-drivinglab"],"2.7.2")
            with self.assertRaises(ValueError):
                validate_zip(p,apps["addon-max2all"],"2.7.2")
            with zipfile.ZipFile(p,"w") as z:
                z.writestr("PhotoLiteFast/PhotoLiteFast.exe", b"fake")
            validate_zip(p, apps["photolitefast"], "1.0.0")
            with self.assertRaises(ValueError):
                validate_zip(p, apps["vfxexplorer"], "1.0.0")

    def test_invalid_duplicate(self):
        apps = entries()
        with tempfile.TemporaryDirectory() as d:
            p = Path(d)/"apps.json"
            p.write_text(json.dumps({"schema":1,"apps":[apps[0],apps[0]]}))
            with self.assertRaises(ValueError):
                entries(p)
