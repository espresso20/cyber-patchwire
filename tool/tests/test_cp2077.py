"""Tests for cp2077. Every test uses a temp fake game folder and a stub scc.

The real game folder and the real scc are never touched.
"""

import json
import os
import plistlib
import shutil
import stat
import tempfile
import unittest
from pathlib import Path

import sys

TOOL_DIR = Path(__file__).resolve().parent.parent
if str(TOOL_DIR) not in sys.path:
    sys.path.insert(0, str(TOOL_DIR))

from cp2077 import build as buildmod  # noqa: E402
from cp2077 import cache, mods, state as statefile  # noqa: E402
from cp2077.config import build_paths  # noqa: E402

STOCK = b"STOCK-CACHE-BYTES\n" * 500
UPDATED = b"UPDATED-CACHE-BYTES\n" * 500

# Stub scc. Mirrors the observed scc 1.0.2 behaviour: an existing cache that
# this tool did not write is copied to r6/cache/final.redscripts.bk first.
# A .reds file containing BROKEN fails the compile, and the stub leaves a
# partial cache behind, so restore-on-failure is actually exercised.
STUB_SCC = r"""#!/bin/bash
set -u
[ "$1" = "-compile" ] || exit 2
root="$2"
game="$(cd "$(dirname "$root")/.." && pwd)"
cache="$game/r6/cache/final.redscripts"
bk="$game/r6/cache/final.redscripts.bk"
if [ -n "${FAKE_SCC_CALLS:-}" ]; then echo run >> "$FAKE_SCC_CALLS"; fi
ts="[INFO - 2026-11-27T10:00:00]"
echo "$ts compiling $root"
if [ -f "$cache" ] && ! head -c 40 "$cache" | grep -q CP2077-STUB-BUILT; then
  cp "$cache" "$bk"
fi
fail=0; errs=0
while IFS= read -r f; do
  if grep -q BROKEN "$f"; then
    echo "$ts error: $f:1:1: BROKEN token" >&2
    fail=1; errs=$((errs+1))
  fi
done < <(find "$root" -name '*.reds' | sort)
if [ $fail -ne 0 ]; then
  printf 'PARTIAL' > "$cache"
  echo "Completed with 0 warnings and $errs errors"
  exit 1
fi
{ echo "CP2077-STUB-BUILT"; find "$root" -name '*.reds' | sort | xargs cat; } > "$cache"
echo "$ts Compilation successful"
echo "Completed with 0 warnings and 0 errors"
exit 0
"""


class FakeGameTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="cp2077-test-"))
        self.addCleanup(shutil.rmtree, self.tmp, True)
        self.repo = self.tmp / "repo"
        (self.repo / "mods").mkdir(parents=True)
        self.game = self.tmp / "game"
        (self.game / "r6" / "scripts").mkdir(parents=True)
        (self.game / "r6" / "cache").mkdir(parents=True)
        (self.game / "engine" / "tools").mkdir(parents=True)
        (self.game / "Cyberpunk2077.app" / "Contents").mkdir(parents=True)
        with open(self.game / "Cyberpunk2077.app" / "Contents" / "Info.plist", "wb") as fh:
            plistlib.dump({"CFBundleShortVersionString": "2.5.0"}, fh)
        scc = self.game / "engine" / "tools" / "scc"
        scc.write_text(STUB_SCC, encoding="utf-8")
        scc.chmod(scc.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)
        self.cache = self.game / "r6" / "cache" / "final.redscripts"
        self.cache.write_bytes(STOCK)
        self.calls = self.tmp / "scc-calls.txt"
        old = os.environ.get("FAKE_SCC_CALLS")
        os.environ["FAKE_SCC_CALLS"] = str(self.calls)
        self.addCleanup(self._restore_env, old)
        self.paths = build_paths(self.repo, self.game, scc=scc)

    def _restore_env(self, old):
        if old is None:
            os.environ.pop("FAKE_SCC_CALLS", None)
        else:
            os.environ["FAKE_SCC_CALLS"] = old

    def add_mod(self, name, files, enabled=True):
        root = self.repo / "mods" / name
        for rel, text in files.items():
            target = root / rel
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(text, encoding="utf-8")
        meta = {"description": f"test mod {name}", "enabled": enabled}
        (root / "mod.json").write_text(json.dumps(meta), encoding="utf-8")
        return root

    def set_enabled(self, name, enabled):
        mods.set_enabled(self.repo / "mods", name, enabled)

    def run_build(self, force=False):
        lines = []
        result = buildmod.build(self.paths, force=force, notify=lines.append)
        return result, lines

    def scc_run_count(self):
        if not self.calls.exists():
            return 0
        return len(self.calls.read_text().splitlines())

    def owned(self, *parts):
        return self.paths.owned_scripts.joinpath(*parts)


class StockTrackingTest(FakeGameTest):
    def test_first_build_takes_stock_backup(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        result, lines = self.run_build()
        self.assertEqual(result.status, "ok")
        self.assertEqual(self.paths.stock_backup.read_bytes(), STOCK)
        st = statefile.load_state(self.paths)
        self.assertEqual(st["stock_sha256"], cache.sha256_file(self.paths.stock_backup))
        self.assertEqual(st["stock_game_version"], "2.5.0")
        self.assertTrue(any("Stock cache backed up" in line for line in lines))

    def set_game_version(self, version):
        with open(self.game / "Cyberpunk2077.app" / "Contents" / "Info.plist", "wb") as fh:
            plistlib.dump({"CFBundleShortVersionString": version}, fh)

    def test_stock_sha256_file_is_written_in_shasum_format(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()
        digest = cache.sha256_file(self.paths.stock_backup)
        self.assertEqual(
            self.paths.stock_sha_file.read_text(encoding="utf-8"),
            f"{digest}  {self.paths.stock_backup}\n",
        )

    def test_update_detection_on_version_change_moves_old_backup_aside(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()
        # Game update: new version, and the game wrote its own new cache.
        self.set_game_version("2.5.1")
        self.cache.write_bytes(UPDATED)
        result, lines = self.run_build()
        self.assertEqual(result.status, "ok")
        old = self.paths.backups_dir / "final.redscripts.stock.2.5.0"
        self.assertTrue(old.is_file())
        self.assertEqual(old.read_bytes(), STOCK)
        self.assertTrue((self.paths.backups_dir / "final.redscripts.stock.2.5.0.sha256").is_file())
        self.assertEqual(self.paths.stock_backup.read_bytes(), UPDATED)
        st = statefile.load_state(self.paths)
        self.assertEqual(st["stock_game_version"], "2.5.1")
        self.assertEqual(st["stock_sha256"], cache.sha256_file(self.paths.stock_backup))
        self.assertTrue(any("Game update detected" in line for line in lines))

    def test_cache_change_without_version_change_is_not_an_update(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()
        self.cache.write_bytes(UPDATED)
        result, lines = self.run_build()
        self.assertEqual(result.status, "ok")
        self.assertEqual(self.paths.stock_backup.read_bytes(), STOCK)
        self.assertFalse((self.paths.backups_dir / "final.redscripts.stock.2.5.0").exists())
        self.assertTrue(any("foreign or manual build" in line for line in lines))

    def test_version_change_refused_when_live_cache_is_our_build(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()  # live cache is now the build this tool made
        self.set_game_version("2.5.1")
        with self.assertRaises(cache.StockError) as ctx:
            self.run_build()
        self.assertIn("Verify game files in Steam", str(ctx.exception))
        self.assertEqual(self.paths.stock_backup.read_bytes(), STOCK)
        self.assertFalse((self.paths.backups_dir / "final.redscripts.stock.2.5.0").exists())

    def test_version_change_refused_when_bk_is_newer_than_cache(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()
        self.set_game_version("2.5.1")
        self.cache.write_bytes(UPDATED)
        bk = self.paths.script_cache_bk
        bk.write_bytes(b"scc copy")
        future = self.cache.stat().st_mtime + 60
        os.utime(bk, (future, future))
        with self.assertRaises(cache.StockError) as ctx:
            self.run_build()
        self.assertIn("Verify game files in Steam", str(ctx.exception))
        self.assertEqual(self.paths.stock_backup.read_bytes(), STOCK)

    def test_rule1_existing_backup_recorded_without_update(self):
        # Real-install case: backup and .sha256 exist, no state.json, live cache is a redscript build.
        self.paths.backups_dir.mkdir(parents=True, exist_ok=True)
        self.paths.stock_backup.write_bytes(STOCK)
        digest = cache.sha256_file(self.paths.stock_backup)
        write_sha = f"{digest}  {self.paths.stock_backup}\n"
        self.paths.stock_sha_file.write_text(write_sha, encoding="utf-8")
        self.cache.write_bytes(b"CP2077-STUB-BUILT\n" + UPDATED)
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        result, lines = self.run_build()
        self.assertEqual(result.status, "ok")
        st = statefile.load_state(self.paths)
        self.assertEqual(st["stock_sha256"], digest)
        self.assertEqual(st["stock_game_version"], "2.5.0")
        self.assertEqual(self.paths.stock_backup.read_bytes(), STOCK)
        self.assertFalse((self.paths.backups_dir / "final.redscripts.stock.2.5.0").exists())
        self.assertTrue(any("Recorded existing stock backup" in line for line in lines))
        self.assertFalse(any("Game update" in line for line in lines))
        # The live cache here is not the game's file, so the rule 3 notice is expected too.
        self.assertTrue(any("foreign or manual build" in line for line in lines))

    def test_rule1_sha_file_mismatch_fails(self):
        self.paths.backups_dir.mkdir(parents=True, exist_ok=True)
        self.paths.stock_backup.write_bytes(STOCK)
        self.paths.stock_sha_file.write_text("0" * 64 + f"  {self.paths.stock_backup}\n", encoding="utf-8")
        self.cache.write_bytes(b"CP2077-STUB-BUILT\n")
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        with self.assertRaises(cache.StockError) as ctx:
            self.run_build()
        self.assertIn("does not match", str(ctx.exception))
        st = statefile.load_state(self.paths)
        self.assertIsNone(st.get("stock_sha256"))

    def test_rule3_foreign_build_same_version_keeps_backup(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()
        self.cache.write_bytes(UPDATED)
        result, lines = self.run_build()
        self.assertEqual(result.status, "ok")
        self.assertEqual(self.paths.stock_backup.read_bytes(), STOCK)
        st = statefile.load_state(self.paths)
        self.assertEqual(st["stock_sha256"], cache.sha256_file(self.paths.stock_backup))
        self.assertTrue(any("foreign or manual build" in line for line in lines))

    def test_adopt_stock_declined_changes_nothing(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()
        self.cache.write_bytes(UPDATED)
        prompts = []
        result = buildmod.build(self.paths, notify=lambda m: None, adopt_stock=True,
                                input_fn=lambda p: prompts.append(p) or "n")
        self.assertEqual(result.status, "cancelled")
        self.assertIn("[y/N]", prompts[0])
        self.assertEqual(self.paths.stock_backup.read_bytes(), STOCK)
        self.assertFalse((self.paths.backups_dir / "final.redscripts.stock.2.5.0").exists())

    def test_adopt_stock_confirmed_replaces_stock(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()
        self.cache.write_bytes(UPDATED)
        result = buildmod.build(self.paths, notify=lambda m: None, adopt_stock=True,
                                input_fn=lambda p: "y")
        self.assertEqual(result.status, "ok")
        self.assertEqual(self.paths.backups_dir.joinpath("final.redscripts.stock.2.5.0").read_bytes(), STOCK)
        st = statefile.load_state(self.paths)
        self.assertEqual(st["stock_sha256"], cache.sha256_file(self.paths.stock_backup))
        self.assertEqual(self.paths.stock_backup.read_bytes(), UPDATED)

    def test_status_reports_stock_recorded_from_backup(self):
        from cp2077 import game
        self.paths.backups_dir.mkdir(parents=True, exist_ok=True)
        self.paths.stock_backup.write_bytes(STOCK)
        self.paths.stock_sha_file.write_text(f"{cache.sha256_file(self.paths.stock_backup)}  x\n", encoding="utf-8")
        lines = game.status_lines(self.paths)
        version_line = [l for l in lines if l.startswith("Game version")][0]
        self.assertIn("(stock recorded: 2.5.0)", version_line)
        self.assertFalse(self.paths.state_file.exists())

    def test_restore_refuses_backup_that_does_not_match_recorded_hash(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()
        self.paths.stock_backup.write_bytes(b"tampered")
        st = statefile.load_state(self.paths)
        with self.assertRaises(cache.StockError):
            cache.restore_stock(self.paths, st)


class DeployTest(FakeGameTest):
    def test_deploy_adds_removes_and_deletes_stale_files(self):
        self.add_mod("a", {"sub/x.reds": "public class X {}\n", "y.reds": "public class Y {}\n"})
        self.add_mod("b", {"b.reds": "public class B {}\n"})
        result, _ = self.run_build()
        self.assertEqual(result.status, "ok")
        self.assertTrue(self.owned("a", "sub", "x.reds").is_file())
        self.assertTrue(self.owned("b", "b.reds").is_file())

        # Stale file inside an enabled mod, and an unknown top-level entry.
        self.owned("a", "stale.reds").write_text("stale", encoding="utf-8")
        self.owned("zzz").mkdir()
        self.owned("zzz", "junk.reds").write_text("junk", encoding="utf-8")
        # Disable b, add c.
        self.set_enabled("b", False)
        self.add_mod("c", {"c.reds": "public class C {}\n"})
        result, _ = self.run_build()
        self.assertEqual(result.status, "ok")

        self.assertFalse(self.owned("a", "stale.reds").exists())
        self.assertFalse(self.owned("b").exists())
        self.assertFalse(self.owned("zzz").exists())
        self.assertTrue(self.owned("a", "sub", "x.reds").is_file())
        self.assertTrue(self.owned("c", "c.reds").is_file())
        self.assertEqual(sorted(p.name for p in self.paths.owned_scripts.iterdir()), ["a", "c"])

    def test_mod_json_is_not_deployed(self):
        self.add_mod("a", {"a.reds": "public class A {}\n"})
        self.run_build()
        self.assertFalse(self.owned("a", "mod.json").exists())


class BuildTest(FakeGameTest):
    def test_failure_restores_stock_cache(self):
        self.add_mod("bad", {"bad.reds": "BROKEN\n"})
        result, _ = self.run_build()
        self.assertEqual(result.status, "failed")
        self.assertEqual(result.scc_exit, 1)
        self.assertEqual(self.cache.read_bytes(), STOCK)
        st = statefile.load_state(self.paths)
        self.assertEqual(st["last_build"]["result"], "failed")
        self.assertEqual(st["last_build"]["scc_exit_code"], 1)
        self.assertTrue(Path(st["last_build"]["log_path"]).is_file())

    def test_failure_does_not_restore_from_bk_file(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()  # stub copies the stock cache to .bk on the first run
        self.assertEqual(self.paths.script_cache_bk.read_bytes(), STOCK)
        self.paths.script_cache_bk.write_bytes(b"not the stock file")
        self.add_mod("bad", {"bad.reds": "BROKEN\n"})
        result, _ = self.run_build()
        self.assertEqual(result.status, "failed")
        self.assertEqual(self.cache.read_bytes(), STOCK)

    def test_error_attributed_to_the_failing_mod_only(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.add_mod("bad", {"bad.reds": "BROKEN\n"})
        result, lines = self.run_build()
        self.assertEqual(result.status, "failed")
        self.assertEqual(sorted(result.attributed), ["bad"])
        self.assertTrue(all("cp2077/bad/" in line for line in result.attributed["bad"]))
        self.assertTrue(any("Errors in mod 'bad'" in line for line in lines))
        self.assertFalse(any("'good'" in line for line in lines))

    def test_skip_when_unchanged(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        first, _ = self.run_build()
        self.assertEqual(first.status, "ok")
        self.assertEqual(self.scc_run_count(), 1)

        second, lines = self.run_build()
        self.assertEqual(second.status, "skipped")
        self.assertEqual(self.scc_run_count(), 1)
        self.assertTrue(any("Skipped" in line for line in lines))

        (self.repo / "mods" / "good" / "good.reds").write_text("public class Good2 {}\n", encoding="utf-8")
        third, _ = self.run_build()
        self.assertEqual(third.status, "ok")
        self.assertEqual(self.scc_run_count(), 2)

        forced, _ = self.run_build(force=True)
        self.assertEqual(forced.status, "ok")
        self.assertEqual(self.scc_run_count(), 3)

    def test_zero_enabled_mods_restores_stock_without_scc(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        self.run_build()
        self.set_enabled("good", False)
        result, _ = self.run_build()
        self.assertEqual(result.status, "ok")
        self.assertEqual(self.scc_run_count(), 1)
        self.assertEqual(self.cache.read_bytes(), STOCK)
        self.assertEqual(list(self.paths.owned_scripts.iterdir()), [])

    def test_missing_scc_is_a_preflight_error(self):
        os.chmod(self.paths.scc, 0o644)
        self.addCleanup(os.chmod, self.paths.scc, 0o755)
        with self.assertRaises(buildmod.PreflightError) as ctx:
            self.run_build()
        self.assertIn("not executable", ctx.exception.problems[0])


class ModsTest(FakeGameTest):
    def test_invalid_folders_are_listed_and_skipped(self):
        self.add_mod("good", {"good.reds": "public class Good {}\n"})
        (self.repo / "mods" / "Bad Name").mkdir()
        (self.repo / "mods" / "Bad Name" / "x.reds").write_text("", encoding="utf-8")
        (self.repo / "mods" / "empty").mkdir()
        valid, invalid = mods.discover(self.repo / "mods")
        self.assertEqual([m.name for m in valid], ["good"])
        reasons = {i.name: i.reason for i in invalid}
        self.assertIn("Bad Name", reasons)
        self.assertEqual(reasons["empty"], "no .reds files")

    def test_new_mod_template(self):
        path = mods.new_mod(self.repo / "mods", "hello-world", "Says hi")
        self.assertEqual(json.loads((path / "mod.json").read_text()), {"description": "Says hi", "enabled": True})
        text = (path / "hello-world.reds").read_text()
        self.assertIn("module CP2077.HelloWorld", text)
        self.assertIn("@wrapMethod", text)
        with self.assertRaises(FileExistsError):
            mods.new_mod(self.repo / "mods", "hello-world", "again")

    def test_new_mod_name_starting_with_digit_gets_m_prefix(self):
        path = mods.new_mod(self.repo / "mods", "2fast-mod", "Digits first")
        self.assertIn("module CP2077.M2fastMod", (path / "2fast-mod.reds").read_text())

    def test_invalid_mod_name_rejected(self):
        with self.assertRaises(ValueError):
            mods.validate_name("Hello World")


if __name__ == "__main__":
    unittest.main()
