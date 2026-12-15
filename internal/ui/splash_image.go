package ui

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// imageHeightShare is the share of the window the inline image may fill.
const imageHeightShare = 0.45

// cellAspect is the height of a terminal cell over its width.
const cellAspect = 2.1

// iterm2Image returns the iTerm2 inline-image escape for png, widthCells wide.
func iterm2Image(png []byte, widthCells int) string {
	return fmt.Sprintf("\x1b]1337;File=inline=1;size=%d;width=%d;preserveAspectRatio=1:%s\a",
		len(png), widthCells, base64.StdEncoding.EncodeToString(png))
}

// ImageSplashScreen returns the whole-screen sequence for the inline-image
// splash on a cols by rows terminal: clear, the image centred, and the dim
// tagline under it. The cursor is hidden; the caller owns the alternate
// screen. It is empty when the logo cannot be decoded.
func ImageSplashScreen(cols, rows int) string {
	img, err := logoImage()
	if err != nil {
		return ""
	}
	iw, ih := img.Bounds().Dx(), img.Bounds().Dy()
	ratio := float64(ih) / float64(iw)
	width := min(cols-8, 140)
	// rows = width * cellW * ratio / cellH
	imgRows := max(1, int(float64(width)*ratio/cellAspect+0.5))
	if limit := int(float64(rows) * imageHeightShare); imgRows > limit && limit > 0 {
		imgRows = limit
		width = max(1, int(float64(imgRows)*cellAspect/ratio))
	}
	top := max(1, (rows-(imgRows+2))/2+1)
	left := max(1, (cols-width)/2+1)
	tagLeft := max(1, (cols-len(splashTagline()))/2+1)

	var sb strings.Builder
	sb.WriteString("\x1b[?25l\x1b[2J")
	fmt.Fprintf(&sb, "\x1b[%d;%dH", top, left)
	sb.WriteString(iterm2Image(logoPNG, width))
	fmt.Fprintf(&sb, "\x1b[%d;%dH\x1b[2m%s\x1b[0m", top+imgRows+1, tagLeft, splashTagline())
	return sb.String()
}
