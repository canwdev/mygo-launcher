package main

import (
	"math"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// palette holds the colors the window draws with, for the light and the dark
// appearance. It follows MyGo Music's palette, so the two apps look alike.
type palette struct {
	dark     bool
	bg       style.Color // the content's background
	sidebar  style.Color
	text     style.Color
	muted    style.Color
	faint    style.Color
	hairline style.Color
	hover    style.Color
	press    style.Color
	accent   style.Color
	onAccent style.Color
	shade    style.Color // under cards and lifted artwork
}

// The colors of MyGO!!!!!'s members: Tomori, Anon, Rāna, Soyo and Taki.
//
// accentPresets are the accent colors the settings offer, from the website's
// --bang-1 to --bang-5, each with its light and dark appearance. The id is what
// launcher-settings.json keeps; the custom option keeps a #rrggbb instead.
var accentPresets = []struct {
	id, label   string
	light, dark style.Color
}{
	{"bang-1", "Tomori", style.Oklch(0.66, 0.084, 231), style.Oklch(0.76, 0.084, 231)},
	{"bang-2", "Anon", style.Oklch(0.69, 0.145, 12), style.Oklch(0.76, 0.145, 12)},
	{"bang-3", "Rāna", style.Oklch(0.65, 0.169, 144), style.Oklch(0.81, 0.169, 144)},
	{"bang-4", "Soyo", style.Oklch(0.67, 0.111, 88), style.Oklch(0.91, 0.111, 88)},
	{"bang-5", "Taki", style.Oklch(0.59, 0.078, 284), style.Oklch(0.59, 0.078, 284)},
}

// defaultAccent is the preset used when none is chosen: --bang-1.
const defaultAccent = "bang-1"

// windowBackgroundColor is what a window paints before its first frame, so that
// opening it is not a white flash: the palette's background for the appearance
// the preference asks for ("auto" follows the system, what MyGo's light-dark()
// resolves to), and nothing — the material's own — when a material is behind
// the window.
func windowBackgroundColor(p uiPrefs) string {
	if p.WindowMaterial != "" {
		return ""
	}
	const light, dark = "#ffffff", "#141416"
	switch p.Theme {
	case "light":
		return light
	case "dark":
		return dark
	}
	return "light-dark(" + light + ", " + dark + ")"
}

func paletteFor(t *ui.Theme, accent string) palette {
	p := palette{dark: t.Dark}
	if t.Dark {
		p.bg = style.Hex("#141416")
		p.sidebar = style.Hex("#1c1c1f")
		p.text = style.Hex("#f5f5f7")
		p.muted = style.RGBA(235, 235, 245, 0.56)
		p.faint = style.RGBA(235, 235, 245, 0.3)
		p.hairline = style.RGBA(255, 255, 255, 0.07)
		p.hover = style.RGBA(255, 255, 255, 0.06)
		p.press = style.RGBA(255, 255, 255, 0.1)
		p.shade = style.RGBA(0, 0, 0, 0.45)
	} else {
		p.bg = style.Hex("#ffffff")
		p.sidebar = style.Hex("#f4f4f6")
		p.text = style.Hex("#1d1d1f")
		p.muted = style.RGBA(60, 60, 67, 0.62)
		p.faint = style.RGBA(60, 60, 67, 0.32)
		p.hairline = style.RGBA(0, 0, 0, 0.07)
		p.hover = style.RGBA(0, 0, 0, 0.04)
		p.press = style.RGBA(0, 0, 0, 0.08)
		p.shade = style.RGBA(0, 0, 0, 0.16)
	}
	p.accent = accentColor(accent, t.Dark)
	p.onAccent = accentText(p.accent)
	return p
}

// selection is the fill the keys' chosen cell wears: the accent tinted by the
// appearance, strong enough to read apart from a neutral hover.
func (p palette) selection() style.Color {
	if p.dark {
		return p.accent.Alpha(0.28)
	}
	return p.accent.Alpha(0.20)
}

// accentColor is the accent the preference asks for: a preset's color for that
// appearance, a custom #rrggbb, or the default --bang-1.
func accentColor(pref string, dark bool) style.Color {
	if pref == "" {
		pref = defaultAccent
	}
	if c, ok := presetColor(pref, dark); ok {
		return c
	}
	if c, ok := parseAccentHex(pref); ok {
		return c
	}
	c, _ := presetColor(defaultAccent, dark)
	return c
}

// presetColor returns a preset's color for the light or dark appearance.
func presetColor(id string, dark bool) (style.Color, bool) {
	for _, a := range accentPresets {
		if a.id == id {
			if dark {
				return a.dark, true
			}
			return a.light, true
		}
	}
	return style.Color{}, false
}

// validAccent reports whether pref names a preset or a #rrggbb color, or is
// empty for the default.
func validAccent(pref string) bool {
	if pref == "" {
		return true
	}
	for _, a := range accentPresets {
		if a.id == pref {
			return true
		}
	}
	_, ok := parseAccentHex(pref)
	return ok
}

func parseAccentHex(s string) (style.Color, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 7 || s[0] != '#' {
		return style.Color{}, false
	}
	for _, r := range s[1:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return style.Color{}, false
		}
	}
	return style.Hex(s), true
}

// hexColor spells a color as #rrggbb, which the preference keeps.
func hexColor(c style.Color) string {
	const digits = "0123456789abcdef"
	out := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, v := range []uint8{c.R, c.G, c.B} {
		out[1+2*i] = digits[v>>4]
		out[2+2*i] = digits[v&0xf]
	}
	return string(out)
}

// accentText is the text color on an accent fill: dark on colors light enough
// that white would be hard to read, white on the rest.
func accentText(c style.Color) style.Color {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	lum := 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
	if lum > 0.35 {
		return style.Hex("#1d1d1f")
	}
	return style.Hex("#ffffff")
}

// themeFor is one of the two themes the app draws MyGo's own controls with —
// buttons, fields, the panels of its menus and dialogs — for an appearance,
// coloured by the palette: MyGo's default accent would otherwise show up on a
// pressed or hovered button, and a window not drawn as active would turn its
// controls gray.
//
// pref are the desktop's settings, which the theme follows as MyGo's own do:
// the text size and, for a contrast theme, the stronger borders and opaque
// focus ring. The accent stays the app's.
func themeFor(accent string, dark bool, pref ui.Preferences) *ui.Theme {
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	t := *base.WithPreferences(pref)
	p := paletteFor(&t, accent)
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.InactiveAccent = p.accent
	toward := style.RGBA(0, 0, 0, 1)
	if p.dark {
		toward = style.RGBA(255, 255, 255, 1)
	}
	t.AccentHover = p.accent.Mix(toward, 0.16)
	t.AccentPressed = p.accent.Mix(toward, 0.32)
	t.Selection = p.accent.Alpha(0.3)
	t.Focus = p.accent.Alpha(0.55)
	// The theme's background is what MyGo's own panels paint: text fields,
	// popovers and dialogs. They take the palette's content color.
	t.Background = p.bg
	// Tooltips and toasts are the theme turned over by default, which leaves
	// them a dark pill in the light appearance. They follow the palette
	// instead: light over light, dark over dark, with the text its own color.
	t.Inverse = p.sidebar
	t.InverseText = p.text
	return &t
}

// accentThemes keeps the pair of themes an accent colours, made once per
// accent and set of desktop settings: every build hands its window the same
// pointers, so setting them again changes nothing and the body is not built a
// second time.
var accentThemes struct {
	accent      string
	pref        ui.Preferences
	light, dark *ui.Theme
	ok          bool
}

func themesFor(accent string, pref ui.Preferences) (light, dark *ui.Theme) {
	if !accentThemes.ok || accentThemes.accent != accent || accentThemes.pref != pref {
		accentThemes.accent, accentThemes.pref, accentThemes.ok = accent, pref, true
		accentThemes.light = themeFor(accent, false, pref)
		accentThemes.dark = themeFor(accent, true, pref)
	}
	return accentThemes.light, accentThemes.dark
}

// applyPalette gives the window the appearance the preference asks for, in the
// accent, and returns the palette the frame draws with. A window keeps its own
// theme, so this runs in the build of each of them: "light" and "dark" are that
// appearance whatever the system shows, and anything else follows the system,
// which MyGo tells as the desktop's preference changes.
//
// With a material behind the window the panes leave their background to the
// window, which paints it part see-through (see view.windowFill).
func applyPalette(accent, mode string) palette {
	c := ui.Current()
	light, dark := themesFor(accent, c.Preferences())
	switch mode {
	case "light":
		c.SetTheme(light)
	case "dark":
		c.SetTheme(dark)
	default:
		// Both, so that the window takes the one its appearance shows: a
		// theme set with SetTheme would stop it following the system for good.
		c.SetThemes(light, dark)
	}
	// The palette is the theme's, read as it is now: the read follows it, so
	// that a window turning light or dark builds its body again.
	t := *c.Theme()
	return paletteFor(&t, accent)
}
