"""PATCHWIRE vector master, rasteriser and colouring. Pure PIL, no curves."""
import math
from PIL import Image, ImageDraw, ImageChops

PANEL = (0x0B, 0x0B, 0x12)
YEL = (0xFC, 0xEE, 0x0A)
AMB = (0xFF, 0x9F, 0x1C)
EDGE = (0x7A, 0x3B, 0x00)
CYAN = (0x00, 0xF0, 0xFF)
MAG = (0xFF, 0x2A, 0x6D)
RED = (0xFF, 0x00, 0x3C)
WHITE = (0xFF, 0xFF, 0xFF)
H = 200.0
SLANT = math.tan(math.radians(12))
GAP = 26


def _mirror(poly, w):
    return [(w - x, y) for x, y in poly][::-1]


def glyph_P():
    t = 40
    return 112, [
        [(0, 0), (84, 0), (112, 26), (112, 96), (88, 122), (t, 122), (t, 200), (0, 200)]
    ], [[(t, 40), (68, 40), (72, 44), (72, 78), (68, 82), (t, 82)]]


def glyph_A():
    w, t = 124, 30
    ax0, ax1 = 36, 88
    def lx(y): return ax0 * (1 - y / H)
    def rx(y): return ax1 + (w - ax1) * y / H
    outer = [(ax0, 0), (ax1, 0), (w, 200), (w - t - 4, 200), (rx(172) - t - 2, 172),
             (lx(172) + t + 2, 172), (t + 4, 200), (0, 200)]
    ytop, ybot = 56, 134
    hole = [(lx(ytop) + t, ytop), (rx(ytop) - t, ytop), (rx(ybot) - t, ybot), (lx(ybot) + t, ybot)]
    return w, [outer], [hole]


def glyph_T():
    w = 112
    return w, [[(0, 0), (w, 0), (w, 36), (w / 2 + 20, 36), (w / 2 + 20, 200),
                (w / 2 - 20, 200), (w / 2 - 20, 36), (0, 36)]], []


def glyph_C():
    w = 112
    return w, [[(0, 30), (30, 0), (w, 0), (w, 38), (46, 38), (40, 44), (40, 156), (46, 162),
                (w, 162), (w, 200), (30, 200), (0, 170)]], []


def glyph_H():
    w = 112
    return w, [[(0, 0), (40, 0), (40, 80), (72, 80), (72, 0), (w, 0), (w, 200), (72, 200),
                (72, 120), (40, 120), (40, 200), (0, 200)]], []


def glyph_W():
    w = 160
    s1 = [(0, 0), (42, 0), (72, 200), (32, 200)]
    s2 = [(32, 200), (72, 200), (100, 40), (60, 40)]
    s3 = _mirror(s2, w)
    s4 = _mirror(s1, w)
    return w, [s1, s2, s3, s4], []


def glyph_I():
    return 40, [[(0, 0), (40, 0), (40, 200), (0, 200)]], []


def glyph_R():
    w = 126
    bowl = [(0, 0), (84, 0), (112, 26), (112, 94), (92, 118), (54, 118), (40, 118), (40, 200), (0, 200)]
    hole = [(40, 40), (68, 40), (72, 44), (72, 74), (68, 78), (40, 78)]
    leg = [(46, 114), (92, 114), (w, 200), (82, 200)]
    return w, [bowl, leg], [hole]


def glyph_E():
    w = 112
    return w, [[(0, 0), (w, 0), (w, 20), (96, 38), (40, 38), (40, 80), (92, 80), (92, 118),
                (40, 118), (40, 162), (96, 162), (w, 180), (w, 200), (0, 200)]], []


def glyph_bolt_big():
    return 106, [[(54, 0), (96, 0), (66, 72), (104, 72), (22, 200), (46, 126), (4, 126)]], []


def glyph_bolt_I():
    return 58, [[(18, 0), (54, 0), (34, 82), (58, 82), (8, 200), (22, 116), (0, 116)]], []


GLYPHS = {'P': glyph_P, 'A': glyph_A, 'T': glyph_T, 'C': glyph_C, 'H': glyph_H,
          'W': glyph_W, 'I': glyph_I, 'R': glyph_R, 'E': glyph_E}


def shear(poly):
    return [(x + (H - y) * SLANT, y) for x, y in poly]


def build(variant='C'):
    """Return layers: list of dict(pos=[polys], neg=[polys], kind=str)."""
    layers = []
    x = 0.0
    word = []
    if variant == 'C':
        bw, bp, _ = glyph_bolt_big()
        layers.append(dict(kind='bolt', pos=[shear([(px + x, py) for px, py in p]) for p in bp], neg=[]))
        x += bw + 30
    word_x0 = x
    for ch in 'PATCHWIRE':
        if ch == 'I' and variant == 'B':
            w, pos, neg = glyph_bolt_I()
            kind = 'bolt'
        else:
            w, pos, neg = GLYPHS[ch]()
            kind = 'word'
        layers.append(dict(kind=kind,
                           pos=[shear([(px + x, py) for px, py in p]) for p in pos],
                           neg=[shear([(px + x, py) for px, py in p]) for p in neg]))
        x += w + GAP + (16 if ch in 'WI' else 0)
    word_x1 = x - GAP
    if variant == 'C':
        y0, y1 = 236, 250
        L, R = word_x0 - 4, word_x1 + 4 + 2 * SLANT * 0
        n0 = word_x0 + (word_x1 - word_x0) * 0.70
        n1 = n0 + 26
        a = shear_u([(L, y0), (n0, y0), (n0 - 6, y1), (L - 6, y1)])
        b = shear_u([(n1, y0), (R, y0), (R - 6, y1), (n1 - 6, y1)])
        layers.append(dict(kind='under', pos=[a, b], neg=[]))
    return layers


def shear_u(poly):
    return [(x + (H - y) * SLANT * 0.0 + 12, y) for x, y in poly]


def bbox(layers):
    xs = [p[0] for l in layers for poly in l['pos'] for p in poly]
    ys = [p[1] for l in layers for poly in l['pos'] for p in poly]
    return min(xs), min(ys), max(xs), max(ys)


def aspect(variant='C'):
    x0, y0, x1, y1 = bbox(build(variant))
    return (x1 - x0) / (y1 - y0)


def fit(variant, maxw, maxh):
    a = aspect(variant)
    w = maxw
    h = w / a
    if h > maxh:
        h = maxh
        w = h * a
    h = int(h)
    h -= h % 2
    w = int(w)
    return w, h


def _mask(layer, bb, W, Hh, ss=4):
    x0, y0, x1, y1 = bb
    sx, sy = W * ss / (x1 - x0), Hh * ss / (y1 - y0)
    m = Image.new('L', (W * ss, Hh * ss), 0)
    d = ImageDraw.Draw(m)
    tr = lambda poly: [((x - x0) * sx, (y - y0) * sy) for x, y in poly]
    for p in layer['pos']:
        d.polygon(tr(p), fill=255)
    for p in layer['neg']:
        d.polygon(tr(p), fill=0)
    return m.resize((W, Hh), Image.BOX)  # 4x4 supersample -> 0..255 coverage


def _gradient(W, Hh, bb, y_top, y_bot, c0, c1):
    g = Image.new('RGB', (W, Hh))
    d = ImageDraw.Draw(g)
    y0, y1 = bb[1], bb[3]
    for j in range(Hh):
        ym = y0 + (j + 0.5) * (y1 - y0) / Hh
        t = min(1, max(0, (ym - y_top) / (y_bot - y_top)))
        c = tuple(round(c0[i] + (c1[i] - c0[i]) * t) for i in range(3))
        d.line([(0, j), (W, j)], fill=c)
    return g


def render(variant, W, Hh, outline=None):
    """Return (rgb Image blended over PANEL, coverage Image 'L')."""
    layers = build(variant)
    bb = bbox(layers)
    img = Image.new('RGB', (W, Hh), PANEL)
    cov = Image.new('L', (W, Hh), 0)
    masks = [(l, _mask(l, bb, W, Hh)) for l in layers]
    if outline is None:
        outline = W >= 150
    off = max(1, round(W / 190)) if outline else 0
    if off:
        sh = Image.new('L', (W, Hh), 0)
        for l, m in masks:
            if l['kind'] != 'under':
                sh = ImageChops.lighter(sh, m)
        sh = ImageChops.offset(sh, off, off)
        # shift wrap-around guard
        d = ImageDraw.Draw(sh)
        d.rectangle([0, 0, off - 1, Hh], fill=0)
        d.rectangle([0, 0, W, off - 1], fill=0)
        img.paste(Image.new('RGB', (W, Hh), EDGE), (0, 0), sh)
        cov = ImageChops.lighter(cov, sh)
    for l, m in masks:
        k = l['kind']
        if k == 'word':
            col = _gradient(W, Hh, bb, 0, 200, YEL, AMB)
        elif k == 'bolt':
            col = _gradient(W, Hh, bb, 0, 200, WHITE, CYAN)
        else:
            col = Image.new('RGB', (W, Hh), RED)
        img.paste(col, (0, 0), m)
        cov = ImageChops.lighter(cov, m)
    return img, cov


def pixels(variant, W, Hh):
    img, cov = render(variant, W, Hh)
    return list(img.getdata()), list(cov.getdata())
