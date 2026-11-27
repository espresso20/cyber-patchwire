"""Build the override-precedence test archive.

Reads one small real .bk2 (the donor) from basegame_1_engine.archive (read-only) and writes ONE
archive whose records sit at every startup logo / warning video path, so the player sees the
donor instead. Writes only to build/intro_override/. Never touches the game folder.

Run: PYTHONPATH=tool python3 -m cp2077.experiments.intro_override
"""

import hashlib
import os
import sys
from pathlib import Path

from cp2077 import archive
from cp2077.config import REPO, load_paths

DONOR = "base\\movies\\misc\\logo\\nettech_globe.bk2"
OUT_NAME = "basegame_99_cp2077.archive"
_MOV = "base\\movies\\fullscreen\\"
_LANGS = ("ar", "cz", "de", "en", "es", "fr", "hu", "it", "jp", "kr", "mx", "pl", "pr", "ru", "th", "tr",
          "tw", "ua", "zh_cn")
# CDPR logo and partner logos (game_intro*), warning and disclaimer (probably game_intro_message_<lang>),
# plus the big logo files. Kept out: intro_after_splash_screens (skippable news clip), e3_2020_loading.
TARGETS = (
    [_MOV + "logo_splashscreen\\cp_bg_alpha_faded.bk2"]
    + [_MOV + "logo_splashscreen\\cp_logo_intro_%s.bk2" % c for c in ("en", "kr", "zhs", "zht")]
    + [_MOV + "common\\cyberpunk2077_game_intro%s.bk2" % x for x in ("", "_rtx", "_wb", "_namco", "_stadia")]
    + [_MOV + "common\\cyberpunk2077_game_intro_message_%s.bk2" % c for c in _LANGS]
)
ARCHIVES = ("basegame_1_engine.archive", "basegame_5_video.archive")


def build(game_dir, out_dir):
    content = Path(game_dir) / "archive" / "Mac" / "content"
    archs = [archive.read_archive(str(content / n)) for n in ARCHIVES]
    for a in archs:
        if not a.crc_ok:
            raise SystemExit("index CRC mismatch in %s; refusing" % a.path)
    dh = archive.fnv1a64(DONOR)
    owner = [a for a in archs if dh in a.records]
    if not owner:
        raise SystemExit("donor not found")
    donor = owner[0].read_raw(dh)
    if donor[:3] != b"KB2":
        raise SystemExit("donor does not look like Bink 2")
    sizes = {}
    for t in TARGETS:
        th = archive.fnv1a64(t)
        hit = [a for a in archs if th in a.records]
        if len(hit) != 1:
            raise SystemExit("target %s found in %d archives" % (t, len(hit)))
        sizes[t] = sum(s.size for s in hit[0].segments_of(th))
    out_dir = Path(out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    out = out_dir / OUT_NAME
    # Real archives never share segments between records, so the donor is stored once per target.
    arc = archive.write_archive(str(out), {t: donor for t in TARGETS},
                                timestamp=owner[0].records[dh].timestamp)
    return arc, sizes, len(donor), hashlib.sha256(out.read_bytes()).hexdigest(), out


def main():
    paths = load_paths()
    arc, sizes, dsize, sha, out = build(paths.game_dir, REPO / "build" / "intro_override")
    print("donor:   %s (%d bytes)" % (DONOR, dsize))
    for t, n in sizes.items():
        print("target:  %s (original %d bytes)" % (t, n))
    print("archive: %s (%d bytes), records=%d, crc_ok=%s" % (out, os.path.getsize(out), len(arc.records), arc.crc_ok))
    print("sha256:  %s" % sha)


if __name__ == "__main__":
    sys.exit(main())
