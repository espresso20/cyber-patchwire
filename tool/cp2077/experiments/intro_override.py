"""Build the override-precedence test archive.

Reads one small real .bk2 (the donor) from basegame_1_engine.archive (read-only) and writes ONE
archive whose single record sits at the path of the first intro video, so the player sees the
donor instead. Writes only to build/intro_override/. Never touches the game folder.

Run: PYTHONPATH=tool python3 -m cp2077.experiments.intro_override
"""

import hashlib
import os
import sys
from pathlib import Path

from cp2077 import archive
from cp2077.config import REPO, load_paths

TARGET = "base\\movies\\fullscreen\\logo_splashscreen\\cp_logo_intro_en.bk2"
DONOR = "base\\movies\\misc\\logo\\nettech_globe.bk2"
OUT_NAMES = ("basegame_99_cp2077.archive", "patch_99_cp2077.archive")


def build(game_dir, out_dir):
    src = Path(game_dir) / "archive" / "Mac" / "content" / "basegame_1_engine.archive"
    eng = archive.read_archive(str(src))
    if not eng.crc_ok:
        raise SystemExit("engine archive index CRC mismatch; refusing")
    th, dh = archive.fnv1a64(TARGET), archive.fnv1a64(DONOR)
    target_size = sum(s.size for s in eng.segments_of(th))
    donor = eng.read_raw(dh)
    if donor[:3] != b"KB2":
        raise SystemExit("donor does not look like Bink 2")
    out_dir = Path(out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    first = out_dir / OUT_NAMES[0]
    arc = archive.write_archive(str(first), {th: donor}, timestamp=eng.records[dh].timestamp)
    data = first.read_bytes()
    (out_dir / OUT_NAMES[1]).write_bytes(data)
    return arc, target_size, len(donor), hashlib.sha256(data).hexdigest(), th


def main():
    paths = load_paths()
    out_dir = REPO / "build" / "intro_override"
    arc, tsize, dsize, sha, th = build(paths.game_dir, out_dir)
    print("target:  %s  (original %d bytes)" % (TARGET, tsize))
    print("donor:   %s  (%d bytes)" % (DONOR, dsize))
    print("archive: %s  (%d bytes), records=%d, crc_ok=%s" % (out_dir / OUT_NAMES[0], os.path.getsize(out_dir / OUT_NAMES[0]), len(arc.records), arc.crc_ok))
    print("copy:    %s" % (out_dir / OUT_NAMES[1]))
    print("sha256:  %s" % sha)


if __name__ == "__main__":
    sys.exit(main())
