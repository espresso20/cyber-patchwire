"""Settings support in the Python tool: codegen of zz_settings.reds and mod.json key preservation."""

import json
import sys
import tempfile
import unittest
from pathlib import Path

TOOL_DIR = Path(__file__).resolve().parent.parent
if str(TOOL_DIR) not in sys.path:
    sys.path.insert(0, str(TOOL_DIR))

from cp2077 import mods  # noqa: E402

from test_cp2077 import FakeGameTest  # noqa: E402

GIG_SETTINGS = {
    "multiplier": {"type": "float", "default": 2.0, "min": 1.0, "max": 10.0},
    "count": {"type": "int", "default": 3, "min": 1, "max": 9},
    "on": {"type": "bool", "default": True},
}


class SettingsCodegenTest(unittest.TestCase):
    def test_generated_text_for_each_type(self):
        text = mods.settings_reds("weightless_junk", {"junk_weight": {"type": "float", "default": 0.0, "min": 0.0, "max": 1.0}})
        self.assertEqual(
            text,
            "module CP2077.WeightlessJunk\n\npublic func SettingJunkWeight() -> Float {\n  return 0.0;\n}\n",
        )
        text = mods.settings_reds("gig_money", GIG_SETTINGS)
        self.assertEqual(
            text,
            "module CP2077.GigMoney\n"
            "\npublic func SettingCount() -> Int32 {\n  return 3;\n}\n"
            "\npublic func SettingMultiplier() -> Float {\n  return 2.0;\n}\n"
            "\npublic func SettingOn() -> Bool {\n  return true;\n}\n",
        )

    def test_float_literals_keep_a_decimal_point(self):
        text = mods.settings_reds("cheap_crafting", {"cost_multiplier": {"type": "float", "default": 1, "min": 0.05, "max": 1.0}})
        self.assertIn("return 1.0;", text)

    def test_read_settings_and_mod_json_keys_survive_toggle(self):
        with tempfile.TemporaryDirectory() as tmp:
            mod = Path(tmp) / "gig_money"
            mod.mkdir()
            (mod / "mod.json").write_text(
                json.dumps({"description": "d", "enabled": True, "settings": GIG_SETTINGS}), encoding="utf-8"
            )
            self.assertEqual(mods.read_settings(mod), GIG_SETTINGS)
            mods.set_enabled(Path(tmp), "gig_money", False)
            data = json.loads((mod / "mod.json").read_text(encoding="utf-8"))
            self.assertEqual(data["settings"], GIG_SETTINGS)
            self.assertFalse(data["enabled"])
            self.assertEqual(mods.read_settings(Path(tmp) / "missing"), {})


class SettingsDeployTest(FakeGameTest):
    def test_build_writes_generated_file_with_defaults_and_not_into_mods(self):
        root = self.add_mod("gig_money", {"gig_money.reds": "public class G {}\n"})
        data = json.loads((root / "mod.json").read_text(encoding="utf-8"))
        data["settings"] = {"multiplier": {"type": "float", "default": 2.0, "min": 1.0, "max": 10.0}}
        (root / "mod.json").write_text(json.dumps(data), encoding="utf-8")
        self.add_mod("hello", {"hello.reds": "public class H {}\n"})

        result, _ = self.run_build()
        self.assertEqual(result.status, "ok")
        generated = self.owned("gig_money", "zz_settings.reds")
        self.assertEqual(
            generated.read_text(encoding="utf-8"),
            "module CP2077.GigMoney\n\npublic func SettingMultiplier() -> Float {\n  return 2.0;\n}\n",
        )
        self.assertFalse(self.owned("hello", "zz_settings.reds").exists())
        self.assertFalse((root / "zz_settings.reds").exists())


if __name__ == "__main__":
    unittest.main()
