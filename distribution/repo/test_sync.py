import json
import tempfile
import unittest
import zipfile
from pathlib import Path
from sync import entries, validate_zip

class RegistryTest(unittest.TestCase):
    def test_registry(self):
        apps = entries()
        self.assertEqual(len(apps), len({e["key"] for e in apps}))

    def test_manifests_and_release_package(self):
        # Independent fixtures: adding/removing apps or changing access must
        # not require changes to the tests.
        addon = {"key": "addon-drivinglab", "plugin": "max"}
        other = {"key": "addon-other", "plugin": "max"}
        portable = {"pc": True, "exe": "PhotoLiteFast.exe", "zipPrefix": "PhotoLiteFast"}
        wrong = {"pc": True, "exe": "Other.exe", "zipPrefix": "Other"}
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "test.zip"
            with zipfile.ZipFile(p,"w") as z:
                z.writestr("DrivingLab/addon.json", json.dumps({"name":"DrivingLab","version":"2.7.2"}))
            validate_zip(p,addon,"2.7.2")
            with self.assertRaises(ValueError):
                validate_zip(p,other,"2.7.2")
            with zipfile.ZipFile(p,"w") as z:
                z.writestr("PhotoLiteFast/PhotoLiteFast.exe", b"fake")
            validate_zip(p, portable, "1.0.0")
            with self.assertRaises(ValueError):
                validate_zip(p, wrong, "1.0.0")

    def test_invalid_duplicate(self):
        a = {"key":"example","repo":"javibravo-vfx/Example","kind":"release","asset":"Example-{v}.zip","enabled":True,"access":"public"}
        with tempfile.TemporaryDirectory() as d:
            p = Path(d)/"apps.json"
            p.write_text(json.dumps({"schema":1,"apps":[a,a]}))
            with self.assertRaises(ValueError):
                entries(p)
