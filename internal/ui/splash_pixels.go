package ui

import (
	"bytes"
	_ "embed" // patchwire_b.png
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"math/rand/v2"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"
)

//go:embed assets/patchwire_b.png
var logoPNG []byte

// splashTagline sits under the pixel and image art.
func splashTagline() string { return "MOD SYSTEM FOR CYBERPUNK 2077 // " + platformTag() }

// transparentBelow is the alpha under which a pixel counts as empty.
const transparentBelow = 0.08

// splashPanel is the colour partial alpha blends toward.
var splashPanel = px{r: 0x0B, g: 0x0B, b: 0x12, on: true}

// px is one downsampled pixel. on is false when it is transparent.
type px struct {
	r, g, b uint8
	on      bool
}

// cell is one text cell: two stacked pixels.
type cell struct{ top, bot px }

var (
	logoOnce sync.Once
	logoImg  *image.RGBA
	logoErr  error
)

// logoImage decodes the embedded logo once.
func logoImage() (*image.RGBA, error) {
	logoOnce.Do(func() {
		src, err := png.Decode(bytes.NewReader(logoPNG))
		if err != nil {
			logoErr = err
			return
		}
		logoImg = toRGBA(src)
	})
	return logoImg, logoErr
}

func toRGBA(img image.Image) *image.RGBA {
	if p, ok := img.(*image.RGBA); ok {
		return p
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out
}

// gridFor sizes and downsamples img into text cells. The width is at most
// cols and the height at most maxRows text rows.
func gridFor(img image.Image, cols, maxRows int) [][]cell {
	src := toRGBA(img)
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	if cols < 1 || maxRows < 1 || sw == 0 || sh == 0 {
		return nil
	}
	w := cols
	h := evenRound(float64(w) * float64(sh) / float64(sw))
	if h > maxRows*2 {
		h = maxRows * 2
		w = max(1, int(float64(h)*float64(sw)/float64(sh)))
	}
	pixels := downsample(src, w, h)
	rows := make([][]cell, h/2)
	for r := range rows {
		rows[r] = make([]cell, w)
		for x := range w {
			rows[r][x] = cell{top: pixels[2*r][x], bot: pixels[2*r+1][x]}
		}
	}
	return rows
}

func evenRound(v float64) int {
	return max(2, int(math.Round(v/2))*2)
}

// downsample box-averages premultiplied RGBA into w by h pixels.
func downsample(src *image.RGBA, w, h int) [][]px {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	out := make([][]px, h)
	for y := range h {
		out[y] = make([]px, w)
		y0, y1 := y*sh/h, max(y*sh/h+1, (y+1)*sh/h)
		for x := range w {
			x0, x1 := x*sw/w, max(x*sw/w+1, (x+1)*sw/w)
			var r, g, b, a, n uint64
			for yy := y0; yy < y1; yy++ {
				off := yy*src.Stride + x0*4
				for range x1 - x0 {
					r += uint64(src.Pix[off])
					g += uint64(src.Pix[off+1])
					b += uint64(src.Pix[off+2])
					a += uint64(src.Pix[off+3])
					off += 4
				}
				n += uint64(x1 - x0)
			}
			alpha := float64(a) / float64(n) / 255
			if alpha < transparentBelow {
				continue
			}
			mix := func(c uint64, bg uint8) uint8 {
				v := float64(c)/float64(n) + float64(bg)*(1-alpha)
				return uint8(math.Min(255, math.Round(v)))
			}
			out[y][x] = px{r: mix(r, splashPanel.r), g: mix(g, splashPanel.g), b: mix(b, splashPanel.b), on: true}
		}
	}
	return out
}

// pixelArt renders img as half-block text lines no wider than cols and no
// taller than maxRows. Every line has the same printable width. colors256
// quantises to the xterm 256 palette instead of 24-bit colour.
func pixelArt(img image.Image, cols, maxRows int, colors256 bool) []string {
	return renderGrid(gridFor(img, cols, maxRows), colors256)
}

func renderGrid(g [][]cell, colors256 bool) []string {
	lines := make([]string, len(g))
	for i, row := range g {
		var sb strings.Builder
		bgOn := false
		for _, c := range row {
			switch {
			case !c.top.on && !c.bot.on:
				if bgOn {
					sb.WriteString("\x1b[0m")
					bgOn = false
				}
				sb.WriteByte(' ')
			case !c.top.on || !c.bot.on:
				if bgOn {
					sb.WriteString("\x1b[49m")
					bgOn = false
				}
				if c.top.on {
					sb.WriteString(colorSeq(38, c.top, colors256) + "▀")
				} else {
					sb.WriteString(colorSeq(38, c.bot, colors256) + "▄")
				}
			default:
				sb.WriteString(colorSeq(38, c.top, colors256) + colorSeq(48, c.bot, colors256) + "▀")
				bgOn = true
			}
		}
		sb.WriteString("\x1b[0m")
		lines[i] = sb.String()
	}
	return lines
}

func colorSeq(kind int, p px, colors256 bool) string {
	if colors256 {
		return fmt.Sprintf("\x1b[%d;5;%dm", kind, nearest256(p))
	}
	return fmt.Sprintf("\x1b[%d;2;%d;%d;%dm", kind, p.r, p.g, p.b)
}

// cubeLevels are the xterm colour cube steps.
var cubeLevels = [6]int{0, 95, 135, 175, 215, 255}

// nearest256 maps a colour to the closest xterm palette entry 16 to 255.
func nearest256(p px) int {
	best, bestD := 16, math.MaxInt
	for i := 16; i < 256; i++ {
		var r, g, b int
		if i < 232 {
			n := i - 16
			r, g, b = cubeLevels[n/36], cubeLevels[(n/6)%6], cubeLevels[n%6]
		} else {
			v := 8 + 10*(i-232)
			r, g, b = v, v, v
		}
		dr, dg, db := r-int(p.r), g-int(p.g), b-int(p.b)
		if d := dr*dr + dg*dg + db*db; d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// glitchGrid returns g with 2 or 3 bands of 1 to 3 text rows shifted 2 to 6
// cells and tinted toward cyan or magenta. The frame seeds the choice, so a
// frame always glitches the same way.
func glitchGrid(g [][]cell, frame int) [][]cell {
	out := make([][]cell, len(g))
	for i, row := range g {
		out[i] = append([]cell(nil), row...)
	}
	if len(g) == 0 {
		return out
	}
	rng := rand.New(rand.NewPCG(uint64(frame)+1, 0x5eed))
	tints := [2]px{{r: 0x00, g: 0xF0, b: 0xFF, on: true}, {r: 0xFF, g: 0x2A, b: 0x6D, on: true}}
	for range 2 + rng.IntN(2) {
		count := min(1+rng.IntN(3), len(g))
		y0 := rng.IntN(len(g) - count + 1)
		dx := 2 + rng.IntN(5)
		if rng.IntN(2) == 0 {
			dx = -dx
		}
		tint := tints[rng.IntN(2)]
		for y := y0; y < y0+count; y++ {
			row := make([]cell, len(out[y]))
			for x, c := range out[y] {
				if nx := x + dx; nx >= 0 && nx < len(row) {
					row[nx] = cell{top: tintPx(c.top, tint), bot: tintPx(c.bot, tint)}
				}
			}
			out[y] = row
		}
	}
	return out
}

func tintPx(p, tint px) px {
	if !p.on {
		return p
	}
	return px{r: p.r/2 + tint.r/2, g: p.g/2 + tint.g/2, b: p.b/2 + tint.b/2, on: true}
}

// pixelSplash is the pixel tier: the art centred in width, a blank line, and
// the dim tagline. Frames 0 to 2 glitch; later frames are clean. The art is
// at most 12 rows and 45% of the window height, so the menu keeps its room.
func (t Theme) pixelSplash(width, height, frame int, colors256 bool) string {
	img, err := logoImage()
	if err != nil {
		return t.oneLine()
	}
	g := gridFor(img, width-4, max(1, min(height*45/100, 12)))
	if frame >= 0 && frame < SplashFinalFrame-1 {
		g = glitchGrid(g, frame)
	}
	lines := renderGrid(g, colors256)
	artW := 0
	if len(g) > 0 {
		artW = len(g[0])
	}
	pad := strings.Repeat(" ", max(0, (width-artW)/2))
	for i := range lines {
		lines[i] = pad + lines[i]
	}
	tagPad := strings.Repeat(" ", max(0, (width-ansi.StringWidth(splashTagline()))/2))
	lines = append(lines, "", tagPad+t.Paint(Dim, splashTagline()))
	return strings.Join(lines, "\n")
}
