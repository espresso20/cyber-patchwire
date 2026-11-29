"""Render the desktop app icon: the B logo centred on #0B0B12, 1024 x 1024.

Run from the repo root:  python3 tools/logo/gen_appicon.py
Needs Pillow (PIL). The app build only uses the committed PNG.
"""
from pathlib import Path

from PIL import Image

ROOT = Path(__file__).resolve().parents[2]
SRC = ROOT / "internal" / "ui" / "assets" / "patchwire_b.png"
OUT = ROOT / "cmd" / "patchwire-app" / "build" / "appicon.png"
SIZE = 1024
BG = (0x0B, 0x0B, 0x12, 255)
WIDTH = 880  # leaves a margin the icon shape can crop into


def main():
    logo = Image.open(SRC).convert("RGBA")
    height = round(logo.height * WIDTH / logo.width)
    logo = logo.resize((WIDTH, height), Image.LANCZOS)
    icon = Image.new("RGBA", (SIZE, SIZE), BG)
    icon.alpha_composite(logo, ((SIZE - WIDTH) // 2, (SIZE - height) // 2))
    OUT.parent.mkdir(parents=True, exist_ok=True)
    icon.convert("RGB").save(OUT, optimize=True)
    print(f"wrote {OUT.relative_to(ROOT)} ({SIZE}x{SIZE})")


if __name__ == "__main__":
    main()
