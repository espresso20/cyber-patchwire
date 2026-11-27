"""Tests for the RDAR reader and writer."""

import os
import struct
import sys
import tempfile
import unittest
from pathlib import Path

TOOL_DIR = Path(__file__).resolve().parent.parent
if str(TOOL_DIR) not in sys.path:
    sys.path.insert(0, str(TOOL_DIR))

from cp2077 import archive  # noqa: E402


class HashTest(unittest.TestCase):
    def test_known_path_matches_mac_index(self):
        # Found in basegame_5_video.archive on game 2.5.0.
        self.assertEqual(archive.fnv1a64("base\\movies\\fluff\\q001_boxinggame.bk2"), 0x769B3B05FBD857F7)

    def test_case_and_slashes_normalised(self):
        self.assertEqual(archive.fnv1a64("Base/Movies/Fluff/Q001_BoxingGame.BK2"),
                         archive.fnv1a64("base\\movies\\fluff\\q001_boxinggame.bk2"))

    def test_crc64_check_value(self):
        # CRC-64/XZ check value.
        self.assertEqual(archive.crc64(b"123456789"), 0x995DC9BBDF1939FA)


class RoundTripTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.path = os.path.join(self.tmp.name, "t.archive")

    def test_round_trip(self):
        files = {"base\\a\\one.bk2": b"KB2j" + b"\x01" * 5000, "base\\a\\two.bk2": b"xyz"}
        arc = archive.write_archive(self.path, files, timestamp=123)
        self.assertTrue(arc.crc_ok)
        self.assertEqual(len(arc.records), 2)
        for p, data in files.items():
            h = archive.fnv1a64(p)
            self.assertEqual(arc.read_raw(h), data)
            seg = arc.segments_of(h)
            self.assertEqual(len(seg), 1)
            self.assertEqual(seg[0].zsize, seg[0].size)
            self.assertEqual(arc.records[h].timestamp, 123)

    def test_layout_fields(self):
        arc = archive.write_archive(self.path, {"base\\x.bk2": b"a" * 10})
        size = os.path.getsize(self.path)
        self.assertEqual(size % 4096, 0)
        self.assertEqual(arc.file_size, size)
        self.assertEqual(arc.index_pos % 4096, 0)
        self.assertEqual(arc.version, 12)
        with open(self.path, "rb") as f:
            raw = f.read()
        self.assertEqual(raw[:4], b"RDAR")
        self.assertEqual(raw[40:172], b"\0" * 132)
        self.assertEqual(struct.unpack_from("<II", raw, arc.index_pos), (8, arc.index_size - 8))
        self.assertEqual(arc.segments[0].offset, 172)

    def test_crc_detects_corruption(self):
        arc = archive.write_archive(self.path, {"base\\x.bk2": b"a" * 10})
        with open(self.path, "r+b") as f:
            f.seek(arc.index_pos + 40)
            f.write(b"\xff")
        self.assertFalse(archive.read_archive(self.path).crc_ok)

    def test_not_an_archive(self):
        with open(self.path, "wb") as f:
            f.write(b"NOPE" * 20)
        with self.assertRaises(archive.ArchiveError):
            archive.read_archive(self.path)

    def test_records_sorted_by_hash(self):
        arc = archive.write_archive(self.path, {"base\\%d.bk2" % i: b"d%d" % i for i in range(8)})
        hs = list(arc.records)
        self.assertEqual(hs, sorted(hs))


if __name__ == "__main__":
    unittest.main()
