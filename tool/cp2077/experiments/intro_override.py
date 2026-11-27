"""Build the diagnostic override archive for the startup screens.

Every group of startup videos gets its OWN donor clip (a small real .bk2 from the user's own
archives), so one launch shows which group feeds which on-screen layer. Writes only to
build/intro_override/. Reads the game folder, never writes it. Never touches an .archive in place.

Install by hand as <game>/archive/Mac/patch/patch_99_cp2077.archive (content/ is ignored by the engine).

Run: PYTHONPATH=tool python3 -m cp2077.experiments.intro_override
"""

import hashlib
import os
import sys
from pathlib import Path

from cp2077 import archive
from cp2077.config import REPO, load_paths

OUT_NAME = "patch_99_cp2077.archive"
ARCHIVES = ("basegame_1_engine.archive", "basegame_5_video.archive")

_FS = "base\\movies\\fullscreen\\"
_LANGS = ("ar", "cz", "de", "en", "es", "fr", "hu", "it", "jp", "kr", "mx", "pl", "pr", "ru", "th", "tr",
          "tw", "ua", "zh_cn")

# Unnamed Bink 2 files in basegame_1_engine.archive (no known path; found by scanning for the KB2 magic
# in stored segments and subtracting every hash-matched name). Keyed by name hash.
UNNAMED_ENGINE = (
    0x96E4AED5D6F42CD0, 0x83B84A87C0DFBBF5, 0x15988773D6467DF1, 0x4554A9CA1D03870F, 0x01332FB8DE5C2D3A,
    0xAD25FB1764B30F60, 0xDE1B482485140C98, 0xE6F106761217E210, 0x291BE70154256B04, 0x87031758F62D7E4C,
    0x510F8FA69FAC6EE3, 0x41450BA55827CA60, 0x3429856150985BA5, 0x9B77417F5E5DA0DD,
)

# group id -> (what it probably is, donor path, targets)
GROUPS = {
    "A": ("logo_splashscreen: big CP2077 logo and its background (cp_bg_alpha_faded)",
          "base\\movies\\misc\\logo\\nettech_globe.bk2",
          [_FS + "logo_splashscreen\\cp_bg_alpha_faded.bk2"]
          + [_FS + "logo_splashscreen\\cp_logo_intro_%s.bk2" % c for c in ("en", "kr", "zhs", "zht")]),
    "B": ("cyberpunk2077_game_intro.bk2 (default; CDPR and partner logos?)",
          "base\\movies\\misc\\generic_noise_red.bk2",
          [_FS + "common\\cyberpunk2077_game_intro.bk2"]),
    "H": ("cyberpunk2077_game_intro_{rtx,wb,namco,stadia}.bk2 (partner-specific variants)",
          "base\\movies\\ads\\all_world_insurance\\ad_all_world_insurance_01.bk2",
          [_FS + "common\\cyberpunk2077_game_intro_%s.bk2" % x for x in ("rtx", "wb", "namco", "stadia")]),
    "C": ("cyberpunk2077_game_intro_message_<lang>.bk2 (warning / disclaimer text?)",
          "base\\movies\\ads\\caliente\\ad_caliente_01.bk2",
          [_FS + "common\\cyberpunk2077_game_intro_message_%s.bk2" % c for c in _LANGS]),
    "D": ("intro_after_splash_screens.bk2 (146 MB; 'Good evening, Night City' news intro?)",
          "base\\movies\\misc\\paperdoll\\woman\\woman_hand.bk2",
          [_FS + "common\\intro_after_splash_screens.bk2"]),
    "E": ("misc\\main_menu_splash_screen-{solid,alpha}.bk2 (Night City 'press space' loop?)",
          "base\\movies\\ads\\chromanticore\\ad_chromanticore_01.bk2",
          ["base\\movies\\misc\\main_menu_splash_screen-solid.bk2",
           "base\\movies\\misc\\main_menu_splash_screen-alpha.bk2"]),
    "F": ("e3_2020_loading splash_clean, splash_logo, transition_glitch (loading / breach backdrop?)",
          "base\\movies\\fullscreen\\common\\minigame_outro.bk2",
          [_FS + "e3_2020_loading\\splash_clean.bk2", _FS + "e3_2020_loading\\splash_logo.bk2",
           _FS + "e3_2020_loading\\transition_glitch.bk2"]),
    "G": ("14 unnamed Bink 2 files in the engine archive (possible hidden backgrounds)",
          "base\\movies\\fullscreen\\common\\minigame_intro.bk2",
          list(UNNAMED_ENGINE)),
}


def _hash(t):
    return archive.fnv1a64(t) if isinstance(t, str) else t


def build(game_dir, out_dir):
    content = Path(game_dir) / "archive" / "Mac" / "content"
    archs = [archive.read_archive(str(content / n)) for n in ARCHIVES]
    for a in archs:
        if not a.crc_ok:
            raise SystemExit("index CRC mismatch in %s; refusing" % a.path)

    def owner(h):
        hit = [a for a in archs if h in a.records]
        if len(hit) != 1:
            raise SystemExit("hash %#x found in %d archives" % (h, len(hit)))
        return hit[0]

    files, report, seen = {}, [], {}
    for gid, (desc, donor_path, targets) in GROUPS.items():
        dh = _hash(donor_path)
        da = owner(dh)
        donor = da.read_raw(dh)
        if donor[:3] != b"KB2":
            raise SystemExit("donor %s does not look like Bink 2" % donor_path)
        for t in targets:
            th = _hash(t)
            if th in seen:
                raise SystemExit("target %r is in groups %s and %s" % (t, seen[th], gid))
            seen[th] = gid
            ta = owner(th)
            if th in {_hash(d[1]) for d in GROUPS.values()}:
                raise SystemExit("target %r is also a donor" % t)
            files[th] = donor
            report.append((gid, t, sum(s.size for s in ta.segments_of(th)), donor_path, len(donor)))
    out_dir = Path(out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    out = out_dir / OUT_NAME
    arc = archive.write_archive(str(out), files, timestamp=archs[0].records[_hash(GROUPS["A"][1])].timestamp)
    return arc, report, hashlib.sha256(out.read_bytes()).hexdigest(), out


def main():
    paths = load_paths()
    arc, report, sha, out = build(paths.game_dir, REPO / "build" / "intro_override")
    for gid, (desc, donor, targets) in GROUPS.items():
        print("%s: %s\n   donor %s, %d target(s)" % (gid, desc, donor, len(targets)))
    for gid, t, n, d, dn in report:
        print("  [%s] %s (original %d bytes) <- donor %d bytes" % (gid, t if isinstance(t, str) else "%#018x" % t, n, dn))
    print("archive: %s (%d bytes), records=%d, crc_ok=%s" % (out, os.path.getsize(out), len(arc.records), arc.crc_ok))
    print("sha256:  %s" % sha)


if __name__ == "__main__":
    sys.exit(main())
