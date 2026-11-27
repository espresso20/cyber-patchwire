"""Tests for cp2077.ui. Plain mode is forced so the output can be compared exactly."""

import io
import os
import shutil
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

TOOL_DIR = Path(__file__).resolve().parent.parent
if str(TOOL_DIR) not in sys.path:
    sys.path.insert(0, str(TOOL_DIR))

from cp2077 import ui  # noqa: E402


class PlainTest(unittest.TestCase):
    def setUp(self):
        ui.set_plain(True)
        self.addCleanup(ui.set_plain, None)


class BadgeTest(PlainTest):
    def test_plain_badges(self):
        self.assertEqual(ui.badge("ok"), "[ OK ]")
        self.assertEqual(ui.badge("warn"), "[WARN]")
        self.assertEqual(ui.badge("fail"), "[FAIL]")
        self.assertEqual(ui.badge("info"), "[INFO]")

    def test_unknown_level_is_an_error(self):
        with self.assertRaises(ValueError):
            ui.badge("maybe")

    def test_colour_badge_has_escape_codes(self):
        ui.set_plain(False)
        self.assertEqual(ui.badge("ok"), "\x1b[38;5;48m[ OK ]\x1b[0m")
        self.assertEqual(ui.badge("fail"), "\x1b[38;5;197m[FAIL]\x1b[0m")


class TableTest(PlainTest):
    def test_plain_table_aligns_columns(self):
        out = ui.table(["NAME", "STATE"], [["gig_money", "[x]"], ["hello", "[ ]"]], width=80)
        self.assertEqual(
            out.split("\n"),
            ["NAME       STATE", "---------  -----", "gig_money  [x]", "hello      [ ]"],
        )

    def test_long_cells_truncate_with_ascii_ellipsis(self):
        out = ui.table(["NAME", "DESCRIPTION"], [["gig_money", "Doubles money paid by fixer gig rewards"]], width=30)
        self.assertEqual(
            out.split("\n"),
            ["NAME       DESCRIPTION", "---------  -------------------", "gig_money  Doubles money pa..."],
        )
        for line in out.split("\n"):
            self.assertLessEqual(len(line), 30)

    def test_table_fits_width_exactly(self):
        out = ui.table(["A", "B"], [["x" * 50, "y" * 50]], width=40)
        self.assertTrue(all(len(line) <= 40 for line in out.split("\n")))


class PanelTest(PlainTest):
    def test_plain_panel_with_title(self):
        self.assertEqual(
            ui.panel("Build", ["a", "b"], "ok"),
            "\n".join([
                "+- Build --------------+",
                "| a                    |",
                "| b                    |",
                "+----------------------+",
            ]),
        )

    def test_plain_panel_without_title_wraps_long_lines(self):
        text = "one two three four five six seven eight nine ten eleven twelve"
        out = ui.panel("", [text], "dim").split("\n")
        self.assertTrue(out[0].startswith("+-"))
        self.assertEqual(len({len(line) for line in out}), 1)
        self.assertTrue(all(line.startswith("|") or line.startswith("+") for line in out))

    def test_colour_panel_uses_box_drawing(self):
        ui.set_plain(False)
        out = ui.panel("Reset", ["x"], "fail")
        self.assertIn("╭", out)
        self.assertIn("╰", out)
        self.assertIn("\x1b[38;5;197m", out)


class StatusBarTest(PlainTest):
    def test_plain_status_bar(self):
        info = {
            "game_version": "2.5.0",
            "redscript_version": "1.0.2",
            "mods_enabled": 6,
            "mods_total": 6,
            "build_result": "ok",
            "build_time": "2026-11-27T11:12:00+00:00",
            "cache_kind": "last build",
        }
        self.assertEqual(
            ui.status_bar(info).split("\n")[1],
            "| GAME 2.5.0 | REDSCRIPT 1.0.2 | MODS 6/6 | BUILD OK 11:12 | CACHE built |",
        )

    def test_missing_values_say_unknown_or_none(self):
        text = ui.status_bar({"mods_enabled": 0, "mods_total": 2, "cache_kind": "unknown"})
        self.assertIn("GAME unknown", text)
        self.assertIn("REDSCRIPT unknown", text)
        self.assertIn("BUILD none", text)
        self.assertIn("CACHE unknown", text)


class RedscriptVersionTest(unittest.TestCase):
    SAMPLE = (
        "[INFO - 2026-11-27T07:17:56Z] Running REDscript 1.0.1\n"
        "[INFO - 2026-11-27T17:12:54Z] Running REDscript 1.0.2\n"
        "[INFO - 2026-11-27T17:13:00Z] Compilation successful\n"
    )

    def test_parses_the_last_version_line(self):
        self.assertEqual(ui.parse_redscript_version(self.SAMPLE), "1.0.2")

    def test_no_line_gives_none(self):
        self.assertIsNone(ui.parse_redscript_version("nothing here\n"))

    def test_reads_newest_build_log(self):
        tmp = Path(tempfile.mkdtemp(prefix="cp2077-ui-"))
        self.addCleanup(shutil.rmtree, tmp, True)
        (tmp / "build-20261126-100000.log").write_text("Running REDscript 0.9.9\n")
        (tmp / "build-20261127-111254.log").write_text(self.SAMPLE)
        self.assertEqual(ui.redscript_version(tmp), "1.0.2")
        self.assertIsNone(ui.redscript_version(tmp / "missing"))


class NoColorTest(unittest.TestCase):
    def tearDown(self):
        ui.set_plain(None)

    def test_no_color_env_turns_colour_off(self):
        ui.set_plain(None)
        with mock.patch.dict(os.environ, {"NO_COLOR": ""}):
            with mock.patch.object(sys.stdout, "isatty", return_value=True, create=True):
                self.assertTrue(ui.is_plain())
                self.assertEqual(ui.PALETTE.primary, "")
                self.assertEqual(ui.badge("ok"), "[ OK ]")

    def test_non_tty_stdout_is_plain(self):
        ui.set_plain(None)
        with mock.patch.dict(os.environ, {}, clear=False):
            os.environ.pop("NO_COLOR", None)
            with mock.patch.object(sys.stdout, "isatty", return_value=False, create=True):
                self.assertTrue(ui.is_plain())

    def test_tty_without_no_color_is_coloured(self):
        ui.set_plain(None)
        with mock.patch.dict(os.environ, {}, clear=False):
            os.environ.pop("NO_COLOR", None)
            with mock.patch.object(sys.stdout, "isatty", return_value=True, create=True):
                self.assertFalse(ui.is_plain())
                self.assertEqual(ui.PALETTE.reset, "\x1b[0m")


class SpinnerTest(PlainTest):
    def test_spinner_prints_nothing_in_plain_mode(self):
        buf = io.StringIO()
        with ui.spinner("Compiling scripts", stream=buf):
            pass
        self.assertEqual(buf.getvalue(), "")


class SelectFallbackTest(PlainTest):
    ITEMS = [("1", "Status"), ("2", "Mods"), ("q", "Quit")]

    def run_select(self, answers, hotkeys=()):
        stdin = io.StringIO("")  # not a TTY
        out = io.StringIO()
        prompts = []

        def fake_input(prompt):
            prompts.append(prompt)
            return answers.pop(0)

        result = ui.select("Main", self.ITEMS, hotkeys, input_fn=fake_input, stdin=stdin, out=out)
        return result, out.getvalue(), prompts

    def test_numbered_choice_is_returned(self):
        result, text, _ = self.run_select(["2"])
        self.assertEqual(result, "2")
        self.assertIn("1  Status", text)

    def test_q_and_b_return_none(self):
        self.assertIsNone(self.run_select(["q"])[0])
        self.assertIsNone(self.run_select(["b"])[0])

    def test_unknown_choice_asks_again(self):
        result, text, prompts = self.run_select(["9", "1"])
        self.assertEqual(result, "1")
        self.assertIn("Unknown choice.", text)
        self.assertEqual(len(prompts), 2)

    def test_hotkeys_are_accepted_in_fallback(self):
        result, _, _ = self.run_select(["s"], hotkeys=("s",))
        self.assertEqual(result, "s")


if __name__ == "__main__":
    unittest.main()
