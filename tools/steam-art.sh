#!/bin/bash
# Steam library art for the Linux add-to-steam command, written to
# internal/steam/art: capsule (600x900), wide capsule (920x430), hero
# (1920x620), logo and icon. Needs ImageMagick 7.
R=$(cd "$(dirname "$0")/.." && pwd)
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT; cd "$T"
# Chakra Petch and IBM Plex Mono from the app, as TTF for ImageMagick (needs fonttools, brotli).
python3 -c "
from fontTools.ttLib import TTFont
for n in [\"chakra-petch-latin-700-normal\", \"ibm-plex-mono-latin-500-normal\"]:
    f = TTFont(\"$R/cmd/patchwire-app/frontend/dist/fonts/\" + n + \".woff2\"); f.flavor = None; f.save(n + \".ttf\")
"
OUT=$R/internal/steam/art
mkdir -p "$OUT"
WM=$R/internal/ui/assets/patchwire_b.png
D=chakra-petch-latin-700-normal.ttf
M=ibm-plex-mono-latin-500-normal.ttf
bg() { # w h -> bg.png: dark panel with scanlines and a cut cyan frame
  w=$1 h=$2 c=$(( $1 / 30 ))
  magick -size ${w}x${h} gradient:'#11121F'-'#08080E' \
    \( -size ${w}x4 xc:none -fill 'rgba(255,255,255,0.025)' -draw "rectangle 0,0 $w,1" -write mpr:line +delete -size ${w}x${h} tile:mpr:line \) -composite \
    -fill none -stroke '#00F0FF' -strokewidth 3 \
    -draw "polyline $((c+14)),14 $((w-14)),14 $((w-14)),$((h-c-14)) $((w-c-14)),$((h-14)) 14,$((h-14)) 14,$((c+14)) $((c+14)),14" bg.png
}
# Portrait capsule
bg 600 900
magick bg.png \( "$WM" -resize 500x \) -gravity center -geometry +0-40 -composite \
  -font "$D" -pointsize 34 -fill '#FCEE0A' -kerning 3 -annotate +0+70 'MOD MANAGER' \
  -font "$M" -pointsize 20 -fill '#8A8FB0' -kerning 1 -annotate +0+115 'CYBERPUNK 2077 // LINUX' "$OUT/capsule.png"
# Wide capsule
bg 920 430
magick bg.png \( "$WM" -resize 660x \) -gravity center -geometry +0-30 -composite \
  -font "$D" -pointsize 32 -fill '#FCEE0A' -kerning 3 -annotate +0+75 'MOD MANAGER' \
  -font "$M" -pointsize 18 -fill '#8A8FB0' -annotate +0+115 'CYBERPUNK 2077 // LINUX' "$OUT/wide.png"
# Hero (Steam draws the logo over it)
bg 1920 620
cp bg.png "$OUT/hero.png"
# Logo
magick "$WM" -resize 1000x "$OUT/logo.png"
cp "$R/cmd/patchwire-app/linux/patchwire.png" "$OUT/icon.png"
ls -la "$OUT"
