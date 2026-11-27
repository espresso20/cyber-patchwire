"""Test the intro override builder against a synthetic game folder."""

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
    def test_every_target_points_at_donor(self):
        with tempfile.TemporaryDirectory() as tmp:
            content = Path(tmp) / "game" / "archive" / "Mac" / "content"
            content.mkdir(parents=True)
            donor = b"KB2j" + b"\x07" * 300
            eng = {io.DONOR: donor}
            vid = {}
            for i, t in enumerate(io.TARGETS):
                (vid if "_kr" in t or "_zht" in t else eng)[t] = b"KB2jorig%d" % i
            archive.write_archive(str(content / io.ARCHIVES[0]), eng)
            archive.write_archive(str(content / io.ARCHIVES[1]), vid or {"base\\unused.bk2": b"x"})
            out_dir = Path(tmp) / "out"
            arc, sizes, dsize, sha, out = io.build(Path(tmp) / "game", out_dir)
            self.assertEqual(len(arc.records), len(io.TARGETS))
            self.assertEqual(dsize, len(donor))
            for t in io.TARGETS:
                self.assertEqual(arc.read_raw(archive.fnv1a64(t)), donor)
            self.assertTrue(archive.read_archive(str(out)).crc_ok)
            self.assertEqual(out.name, "basegame_99_cp2077.archive")

    def test_target_list_has_no_duplicates(self):
        self.assertEqual(len(io.TARGETS), len(set(io.TARGETS)))
        self.assertEqual(len(io.TARGETS), 29)


if __name__ == "__main__":
    unittest.main()
