"""Test the diagnostic intro override builder against a synthetic game folder."""

import sys
import tempfile
import unittest
from pathlib import Path

TOOL_DIR = Path(__file__).resolve().parent.parent
if str(TOOL_DIR) not in sys.path:
    sys.path.insert(0, str(TOOL_DIR))

from cp2077 import archive  # noqa: E402
from cp2077.experiments import intro_override as io  # noqa: E402


class BuildTest(unittest.TestCase):
    def test_each_group_gets_its_own_donor(self):
        with tempfile.TemporaryDirectory() as tmp:
            game = Path(tmp) / "game"
            content = game / "archive" / "Mac" / "content"
            content.mkdir(parents=True)
            eng = {}
            donors = {}
            for gid, (_d, dpath, _t) in io.GROUPS.items():
                donors[gid] = b"KB2j" + gid.encode() * 50
                eng[dpath] = donors[gid]
            for gid, (_d, _p, targets) in io.GROUPS.items():
                for i, t in enumerate(targets):
                    eng[t] = b"KB2jorig%s%d" % (gid.encode(), i)
            archive.write_archive(str(content / io.ARCHIVES[0]), eng)
            archive.write_archive(str(content / io.ARCHIVES[1]), {"base\\unused.bk2": b"x"})
            arc, report, sha, out = io.build(game, Path(tmp) / "out")
            total = sum(len(t) for _d, _p, t in io.GROUPS.values())
            self.assertEqual(len(arc.records), total)
            for gid, (_d, _p, targets) in io.GROUPS.items():
                for t in targets:
                    self.assertEqual(arc.read_raw(io._hash(t)), donors[gid])
            self.assertEqual(len({donors[g] for g in io.GROUPS}), len(io.GROUPS))
            self.assertTrue(archive.read_archive(str(out)).crc_ok)
            self.assertEqual(out.name, "patch_99_cp2077.archive")

    def test_no_target_listed_twice(self):
        hs = [io._hash(t) for _d, _p, ts in io.GROUPS.values() for t in ts]
        self.assertEqual(len(hs), len(set(hs)))
        donors = [io.GROUPS[g][1] for g in io.GROUPS]
        self.assertEqual(len(donors), len(set(donors)))


if __name__ == "__main__":
    unittest.main()
