package ui

// Mode is the splash tier for a terminal.
type Mode int

// Splash tiers, richest first apart from Plain and Off.
const (
	ModeASCII Mode = iota
	ModePlain
	ModeOff
	ModeImage
	ModePixels
	ModePixels256
)

// SplashMode picks the splash tier. PATCHWIRE_SPLASH (image, pixels,
// pixels256, ascii, off) overrides detection but not the size limits. Plain
// mode and NO_COLOR give the one-line splash, whatever the override says,
// except off.
func SplashMode(env func(string) string, cols, rows int, plain bool) Mode {
	override := env("PATCHWIRE_SPLASH")
	if override == "off" {
		return ModeOff
	}
	if plain || env("NO_COLOR") != "" {
		return ModePlain
	}
	imageOK := cols >= 70 && rows >= 20
	pixelsOK := cols >= 80 && rows >= 24
	switch override {
	case "image":
		if imageOK {
			return ModeImage
		}
		return ModeASCII
	case "pixels":
		if pixelsOK {
			return ModePixels
		}
		return ModeASCII
	case "pixels256":
		if pixelsOK {
			return ModePixels256
		}
		return ModeASCII
	case "ascii":
		return ModeASCII
	}
	inlineTerm := env("LC_TERMINAL") == "iTerm2" || env("TERM_PROGRAM") == "iTerm.app" || env("TERM_PROGRAM") == "WezTerm"
	if inlineTerm && env("TMUX") == "" && env("STY") == "" && imageOK {
		return ModeImage
	}
	if !pixelsOK || env("TERM") == "dumb" {
		return ModeASCII
	}
	if c := env("COLORTERM"); c == "truecolor" || c == "24bit" || inlineTerm {
		return ModePixels
	}
	return ModePixels256
}
