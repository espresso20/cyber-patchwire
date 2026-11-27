"""Tests for doctor: .ips parsing, check with injected runner, crash bundle, bisect."""

import os
import json
import plistlib
import shutil
import sys
import tempfile
import time
import unittest
from datetime import datetime, timedelta
from pathlib import Path

TESTS_DIR = Path(__file__).resolve().parent
if str(TESTS_DIR) not in sys.path:
    sys.path.insert(0, str(TESTS_DIR))

from test_cp2077 import FakeGameTest, STOCK, UPDATED  # noqa: E402
from cp2077 import cache, doctor, mods, state as statefile  # noqa: E402
from cp2077.config import build_paths  # noqa: E402

FIXTURE = TESTS_DIR / "fixtures" / "Cyberpunk2077-sample.ips"


class FakeRunner:
    """Replaces xattr, pgrep and log show. Records every call."""

    def __init__(self, xattr=(1, "", ""), pgrep=(0, "", ""), log=(0, "", "")):
        self.table = {"xattr": xattr, "pgrep": pgrep, "log": log}
        self.calls = []

    def __call__(self, argv, timeout=None):
        self.calls.append(list(argv))
        return self.table[argv[0]]


class IpsParserTest(unittest.TestCase):
    def test_parses_fixture(self):
        info = doctor.parse_ips(FIXTURE)
        self.assertEqual(info.exception_type, "EXC_BAD_ACCESS")
        self.assertEqual(info.signal, "SIGSEGV")
        self.assertEqual(info.faulting_thread, 2)
        self.assertEqual(info.termination["code"], 11)
        self.assertEqual(info.app_version, "2.5.0")
        self.assertEqual(len(info.frames), 4)
        self.assertEqual(info.frames[0], doctor.Frame("Cyberpunk2077", 98304, "RedScript::Dispatch"))
        self.assertEqual(info.frames[1].image, "libscc_lib.dylib")
        self.assertEqual(info.frames[1].symbol, "")
        self.assertEqual(info.frames[3].image, "unknown image (index 9)")

    def test_top_15_frames_only(self):
        body = json.loads(FIXTURE.read_text().split("\n", 1)[1])
        body["threads"][2]["frames"] = [
            {"imageOffset": i, "symbol": f"f{i}", "imageIndex": 0} for i in range(18)
        ]
        tmp = Path(tempfile.mkdtemp(prefix="cp2077-ips-"))
        self.addCleanup(shutil.rmtree, tmp, True)
        path = tmp / "Cyberpunk2077-big.ips"
        path.write_text(json.dumps({"app_version": "2.5.0"}) + "\n" + json.dumps(body), encoding="utf-8")
        info = doctor.parse_ips(path)
        self.assertEqual(len(info.frames), 15)
        self.assertEqual(info.frames[14].symbol, "f14")

    def test_header_only_is_an_error(self):
        tmp = Path(tempfile.mkdtemp(prefix="cp2077-ips-"))
        self.addCleanup(shutil.rmtree, tmp, True)
        path = tmp / "bad.ips"
        path.write_text('{"app_version": "2.5.0"}', encoding="utf-8")
        with self.assertRaises(ValueError):
            doctor.parse_ips(path)


class BisectLogicTest(unittest.TestCase):
    def test_split_rounds_up(self):
        self.assertEqual(doctor.bisect_split(["a", "b", "c"]), ["a", "b"])
        self.assertEqual(doctor.bisect_split(["a", "b"]), ["a"])

    def test_narrow(self):
        self.assertEqual(doctor.bisect_narrow(["a", "b", "c"], ["a", "b"], "bad"), ["a", "b"])
        self.assertEqual(doctor.bisect_narrow(["a", "b", "c"], ["a", "b"], "good"), ["c"])
        with self.assertRaises(ValueError):
            doctor.bisect_narrow(["a"], ["a"], "maybe")

    def test_narrows_to_one_culprit(self):
        mods_list = [f"m{i}" for i in range(8)]
        for culprit in mods_list:
            cands, steps = mods_list, 0
            while len(cands) > 1:
                tested = doctor.bisect_split(cands)
                verdict = "bad" if culprit in tested else "good"
                cands = doctor.bisect_narrow(cands, tested, verdict)
                steps += 1
            self.assertEqual(cands, [culprit])
            self.assertLessEqual(steps, 3)


class DoctorCheckTest(FakeGameTest):
    def test_quarantine_fails_and_only_reads_xattr(self):
        runner = FakeRunner(xattr=(0, "com.apple.quarantine", ""), pgrep=(1, "", ""))
        checks = doctor.run_checks(self.paths, runner)
        by_label = {c.label: c for c in checks}
        self.assertEqual(by_label["quarantine"].status, "FAIL")
        self.assertIn("xattr -d com.apple.quarantine", by_label["quarantine"].detail)
        self.assertEqual(by_label["Steam"].status, "WARN")
        xattr_calls = [c for c in runner.calls if c[0] == "xattr"]
        self.assertTrue(xattr_calls)
        self.assertTrue(all(c[1] == "-p" for c in xattr_calls))

    def test_missing_stock_backup_fails_and_exit_code_is_1(self):
        lines = []
        runner = FakeRunner(xattr=(1, "", ""), pgrep=(0, "", ""))
        code = doctor.run_check(self.paths, notify=lines.append, runner=runner)
        self.assertEqual(code, 1)
        self.assertTrue(any(l.startswith("FAIL") and "stock backup" in l for l in lines))

    def test_clean_install_passes_stock_and_cache(self):
        self.paths.backups_dir.mkdir(parents=True, exist_ok=True)
        self.paths.stock_backup.write_bytes(STOCK)
        self.cache.write_bytes(STOCK)
        cache_sha = cache.sha256_file(self.paths.stock_backup)
        self.paths.stock_sha_file.write_text(f"{cache_sha}  x\n", encoding="utf-8")
        st = statefile.empty_state()
        st["stock_sha256"] = cache_sha
        st["stock_game_version"] = "2.5.0"
        statefile.save_state(self.paths, st)
        checks = {c.label: c for c in doctor.run_checks(self.paths, FakeRunner(xattr=(1, "", ""), pgrep=(0, "", "")))}
        self.assertEqual(checks["stock backup"].status, "PASS")
        self.assertEqual(checks["script cache"].status, "PASS")
        self.assertEqual(checks["game version"].status, "PASS")
        self.assertEqual(checks["quarantine"].status, "PASS")

    def test_foreign_script_is_listed(self):
        (self.paths.scripts_root / "othermod").mkdir(parents=True)
        (self.paths.scripts_root / "othermod" / "x.reds").write_text("x", encoding="utf-8")
        checks = {c.label: c for c in doctor.run_checks(self.paths, FakeRunner())}
        self.assertEqual(checks["foreign scripts"].status, "WARN")
        self.assertEqual(checks["foreign scripts"].extra, ["othermod/x.reds"])


STEAM_VDF = TESTS_DIR / "fixtures" / "steam_localconfig.vdf"


class SteamLaunchOptionsTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="cp2077-steam-"))
        self.addCleanup(shutil.rmtree, self.tmp, True)

    def userdata(self, text, account="12345"):
        cfg = self.tmp / account / "config"
        cfg.mkdir(parents=True)
        (cfg / "localconfig.vdf").write_text(text, encoding="utf-8")
        return self.tmp

    def test_parser_reads_only_the_1091500_block(self):
        found, options = doctor.app_launch_options(STEAM_VDF.read_text(encoding="utf-8"))
        self.assertTrue(found)
        self.assertEqual(options, "-skipStartScreen -noIntro")

    def test_block_without_launch_options_is_found_but_empty(self):
        text = '"apps" { "1091500" { "LastPlayed" "1" } }'
        self.assertEqual(doctor.app_launch_options(text), (True, ""))

    def test_no_block_means_not_found(self):
        self.assertEqual(doctor.app_launch_options('"apps" { "730" { "LaunchOptions" "-x" } }'), (False, ""))

    def test_flag_present_passes(self):
        status, detail = doctor.steam_launch_options_check(self.userdata(STEAM_VDF.read_text(encoding="utf-8")))
        self.assertEqual(status, "PASS")
        self.assertIn("-skipStartScreen", detail)

    def test_flag_missing_warns_with_how_to(self):
        text = '"apps" { "1091500" { "LaunchOptions" "-noIntro" } }'
        status, detail = doctor.steam_launch_options_check(self.userdata(text))
        self.assertEqual(status, "WARN")
        self.assertIn("Launch Options", detail)

    def test_no_localconfig_is_info(self):
        status, _ = doctor.steam_launch_options_check(self.tmp / "absent")
        self.assertEqual(status, "INFO")

    def test_file_is_never_written(self):
        root = self.userdata(STEAM_VDF.read_text(encoding="utf-8"))
        target = root / "12345" / "config" / "localconfig.vdf"
        before = target.read_bytes()
        doctor.steam_launch_options_check(root)
        self.assertEqual(target.read_bytes(), before)


class DoctorLogsTest(FakeGameTest):
    def test_logs_prints_last_80_lines(self):
        log = self.paths.logs_dir / "build-20261127-010000.log"
        log.parent.mkdir(parents=True, exist_ok=True)
        log.write_text("".join(f"line {i}\n" for i in range(100)), encoding="utf-8")
        lines = []
        self.assertEqual(doctor.run_logs(self.paths, notify=lines.append), 0)
        self.assertEqual(lines[1], "line 20")
        self.assertEqual(lines[-1], "line 99")
        self.assertEqual(len(lines), 81)


class DoctorCrashTest(FakeGameTest):
    def setUp(self):
        super().setUp()
        self.crash_dir = self.tmp / "DiagnosticReports"
        self.crash_dir.mkdir()
        self.user_dir = self.tmp / "user_data"
        self.paths = build_paths(self.repo, self.game, scc=self.paths.scc,
                                 user_data=self.user_dir, crash_reports=self.crash_dir)
        self.now = datetime.now().astimezone()

    def _crash_file(self, name, mtime=None):
        dest = self.crash_dir / name
        shutil.copy2(FIXTURE, dest)
        if mtime is not None:
            os.utime(dest, (mtime, mtime))
        return dest

    def test_bundle_contains_recent_crash_and_summary(self):
        self._crash_file("Cyberpunk2077-2026-11-27-010203.ips")
        old = time.time() - 3 * 86400
        self._crash_file("Cyberpunk2077-old.ips", mtime=old)
        (self.crash_dir / "Safari-2026.ips").write_text("not ours", encoding="utf-8")
        runner = FakeRunner(log=(0, "boot\nCyberpunk2077 crashed here\n", ""))
        lines = []
        code = doctor.run_crash(self.paths, notify=lines.append, runner=runner, now=self.now)
        self.assertEqual(code, 0)
        bundles = list(self.paths.reports_dir.iterdir())
        self.assertEqual(len(bundles), 1)
        bundle = bundles[0]
        self.assertEqual([p.name for p in (bundle / "crash-reports").iterdir()],
                         ["Cyberpunk2077-2026-11-27-010203.ips"])
        summary = (bundle / "summary.md").read_text(encoding="utf-8")
        self.assertIn("EXC_BAD_ACCESS (SIGSEGV)", summary)
        self.assertIn("Cyberpunk2077 +0x18000 RedScript::Dispatch", summary)
        self.assertNotIn("old.ips", summary)
        self.assertIn("Crashed: yes. 1 crash report(s)", summary)
        self.assertIn("crashed here", (bundle / "unified.log").read_text(encoding="utf-8"))
        log_call = [c for c in runner.calls if c[0] == "log"][0]
        self.assertIn("--start", log_call)
        self.assertIn('process == "Cyberpunk2077"', log_call)
        self.assertTrue(any("Crash report bundle" in l for l in lines))

    def test_log_show_failure_is_skipped_with_note(self):
        runner = FakeRunner(log=(1, "", "permission denied"))
        doctor.run_crash(self.paths, notify=lambda m: None, runner=runner, now=self.now)
        bundle = next(self.paths.reports_dir.iterdir())
        self.assertFalse((bundle / "unified.log").exists())
        summary = (bundle / "summary.md").read_text(encoding="utf-8")
        self.assertIn("skipped: log show exited 1", summary)
        self.assertIn("Crashed: no.", summary)

    def test_launch_record_sets_the_window(self):
        self._crash_file("Cyberpunk2077-a.ips", mtime=time.time() - 3600)
        st = statefile.empty_state()
        launched = (self.now - timedelta(minutes=10)).isoformat(timespec="seconds")
        st["last_launch"] = {"time": launched, "build_sha256": None}
        statefile.save_state(self.paths, st)
        doctor.run_crash(self.paths, notify=lambda m: None, runner=FakeRunner(), now=self.now)
        bundle = next(self.paths.reports_dir.iterdir())
        self.assertIn("Crashed: no.", (bundle / "summary.md").read_text(encoding="utf-8"))


class DoctorSafeTest(FakeGameTest):
    def test_safe_builds_zero_mods_and_keeps_mod_json(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()
        self.assertEqual(self.scc_run_count(), 1)
        meta = self.repo / "mods" / "good" / "mod.json"
        before = meta.read_bytes()
        lines = []
        self.assertEqual(doctor.run_safe(self.paths, notify=lines.append), 0)
        self.assertEqual(meta.read_bytes(), before)
        self.assertEqual(self.scc_run_count(), 1)
        self.assertEqual(self.cache.read_bytes(), STOCK)
        self.assertEqual(list(self.paths.owned_scripts.iterdir()), [])
        result, _ = self.run_build()
        self.assertEqual(result.status, "ok")
        self.assertEqual(self.scc_run_count(), 2)


class DoctorBisectTest(FakeGameTest):
    def _mods(self, names):
        for name in names:
            self.add_mod(name, {f"{name}.reds": f"public class {name.upper()} {{}}\n"})

    def _answers(self, answers, seen=None):
        it = iter(answers)

        def fake_input(prompt):
            if seen is not None:
                seen.append(sorted(p.name for p in self.paths.owned_scripts.iterdir()))
            return next(it)
        return fake_input

    def test_bisect_finds_culprit_and_restores_set(self):
        self._mods(["a", "b", "c", "d"])
        seen = []
        lines = []
        code = doctor.run_bisect(self.paths, notify=lines.append,
                                 input_fn=self._answers(["g", "b"], seen))
        self.assertEqual(code, 0)
        self.assertEqual(seen, [["a", "b"], ["c"]])
        self.assertTrue(any(l == "Culprit: c" for l in lines))
        valid, _ = mods.discover(self.repo / "mods")
        self.assertTrue(all(m.enabled for m in valid))
        self.assertIsNone(statefile.load_state(self.paths).get("bisect"))

    def test_pause_then_abort_restores_original_set(self):
        self._mods(["a", "b", "c"])
        doctor.run_bisect(self.paths, notify=lambda m: None, input_fn=self._answers(["q"]))
        st = statefile.load_state(self.paths)
        self.assertEqual(st["bisect"]["original"], ["a", "b", "c"])
        valid, _ = mods.discover(self.repo / "mods")
        self.assertEqual({m.name: m.enabled for m in valid}["c"], False)
        lines = []
        doctor.run_bisect(self.paths, notify=lines.append, abort=True)
        valid, _ = mods.discover(self.repo / "mods")
        self.assertTrue(all(m.enabled for m in valid))
        self.assertIsNone(statefile.load_state(self.paths).get("bisect"))

    def test_bisect_needs_two_enabled_mods(self):
        self._mods(["a"])
        lines = []
        self.assertEqual(doctor.run_bisect(self.paths, notify=lines.append, input_fn=self._answers([])), 1)
        self.assertTrue(any("at least 2" in l for l in lines))

    def test_safe_refused_during_bisect(self):
        self._mods(["a", "b"])
        doctor.run_bisect(self.paths, notify=lambda m: None, input_fn=self._answers(["q"]))
        lines = []
        self.assertEqual(doctor.run_safe(self.paths, notify=lines.append), 1)
        self.assertTrue(any("bisect" in l for l in lines))


if __name__ == "__main__":
    unittest.main()
