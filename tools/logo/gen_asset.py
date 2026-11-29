#!/usr/bin/env python3
"""Write internal/ui/assets/patchwire_b.png: variant B, 2000 px wide, transparent."""
import os
import sys

from PIL import Image

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import logo  # noqa: E402

WIDTH = 2000
OUT = os.path.join(HERE, '..', '..', 'internal', 'ui', 'assets', 'patchwire_b.png')


def main():
    h = int(WIDTH / logo.aspect('B'))
    h += h % 2
    img, cov = logo.render('B', WIDTH, h, outline=True)
    # render() blends over PANEL; undo that so colour is straight and
    # coverage lives in alpha.
    px, cv = img.load(), cov.load()
    out = Image.new('RGBA', (WIDTH, h), (0, 0, 0, 0))
    po = out.load()
    for y in range(h):
        for x in range(WIDTH):
            a = cv[x, y]
            if a == 0:
                continue
            f = a / 255.0
            r, g, b = (
                min(255, max(0, round((px[x, y][i] - logo.PANEL[i] * (1 - f)) / f)))
                for i in range(3)
            )
            po[x, y] = (r, g, b, a)
    out.save(OUT, 'PNG', optimize=True)
    print(os.path.normpath(OUT), out.size)


main()
