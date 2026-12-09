package main

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// runtimeField shows an item's accumulated time, with what a running process is
// adding. Clicking it edits the runtime. It returns the field, which the grid
// places in a cell's corner.
func (v *view) runtimeField(item *AppItem, st ItemState) ui.Element {
	p := v.pal
	guid := item.GUID
	color := p.muted
	// A running process locks the runtime only while its clock is moving.
	timed := st.Running && v.app.store.Settings.AutoTime

	m := v.msgs()
	hint := m.AutoTiming()
	if timed {
		hint = m.RuntimeRunningHint()
	}
	// An item with no time yet shows the clock alone: the placeholder would
	// only add dashes to a cell that has nothing to say.
	text := ""
	if v.baseline(guid) > 0 || v.liveMs(guid) > 0 {
		text = v.runtimeText(guid)
	}
	field := ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Padding(2, 5), s.Radius(5))
	field.Tooltip(hint)
	if !timed {
		// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
		field.Cursor(s.CursorPointer)
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if field.Hovered() && !timed && !v.keyboardNav {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		field.Background(p.hover)
	}
	field.OnClick(func() {
		if !timed {
			v.openRuntime(guid)
		}
	})
	field.Children(func() {
		// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconClock).Style(s.Width(11), s.Height(11), s.TextColor(color))
		if text != "" {
			// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(text).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(color))
		}
	})
	return field
}

// titleTight is the most of its width a name may lose to letter spacing, of the
// size of its type: the letters of a long name sit closer, as a label of a
// launchpad's tile does, but never so close that they touch.
const titleTight float32 = 0.04

// titleMinSize is the smallest size an item's name shrinks to: what one line
// cannot hold at that size is set in two, and the ellipsis cuts what is left.
const titleMinSize float32 = 10

// titleRoom is the room a name keeps under its icon: two lines of the grid's
// font, whether the name wraps to them or not. A line is measured at four times
// the font, as the text system measures type smaller than its own with the
// default line, which is taller than the type's.
func titleRoom(font float32) float32 {
	c := ui.Current()
	probe := 4 * font
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	_, h := c.MeasureText(0, ui.Span{Text: "M", Style: s.Of(s.FontSize(probe), s.FontWeight(500))})
	return 2 * h / probe * font
}

// titleTop is where an item's icon sits in its cell: as high as the height that
// centers a one-line name puts it, and no higher than the two lines of room
// under it allow, so that a name wrapping to a second line grows down under its
// icon instead of lifting it.
func titleTop(m iconMetrics) float32 {
	centered := (m.cellHeight - m.gridIcon - cellGap - m.titleBox/2) / 2
	return min(centered, m.cellHeight-m.gridIcon-cellGap-m.titleBox)
}

// titleKey names a measured name: the name, the font it is drawn at, and the
// width it must keep to.
type titleKey struct {
	name  string
	font  float32
	width float32
}

// title is how an item's name is drawn: the size of its type, and how tightly
// its letters sit.
type title struct {
	size    float32
	spacing float32
}

// titleFit is how an item's name is drawn so that it keeps one line: a name
// wider than its cell first loses letter spacing, no more than titleTight of its
// size, and then shrinks as little as it takes, down to titleMinSize. A name too
// long for one line even there is drawn smallest and tightest, and takes two
// lines as before. A name measured once is kept, as every frame builds the page
// anew.
func (v *view) titleFit(name string, m iconMetrics) title {
	base, width := m.gridFont, m.titleWidth()
	fitted := title{size: base}
	if width <= 0 || name == "" {
		return fitted
	}
	key := titleKey{name: name, font: base, width: width}
	if kept, ok := v.titles[key]; ok {
		return kept
	}
	if w := titleWidthAt(name, base, 0); w > width {
		// A letter of the name takes the spacing after it, so the width a name
		// loses is its letters times the spacing taken away, and its advances
		// grow with its size.
		letters := float32(utf8.RuneCountInString(name))
		smallest := max(titleMinSize, base*0.7)
		fitted = title{size: smallest, spacing: -titleTight * smallest}
		for size := base; ; size -= 0.5 {
			if size < smallest {
				size = smallest
			}
			tightest := -titleTight * size
			need := (width - w*size/base) / letters
			if need >= tightest {
				// Rounding of the type can leave the name a little over the
				// cell, so the spacing is tightened until it holds.
				for spacing := roundSpacing(min(need, 0)); spacing >= tightest; spacing = roundSpacing(spacing - 0.05) {
					if titleWidthAt(name, size, spacing) <= width {
						return v.keepTitle(key, title{size: size, spacing: spacing})
					}
				}
			}
			if size == smallest {
				break
			}
		}
	}
	return v.keepTitle(key, fitted)
}

// keepTitle remembers how a name is drawn, and returns it.
func (v *view) keepTitle(key titleKey, fitted title) title {
	if v.titles == nil {
		v.titles = map[titleKey]title{}
	} else if len(v.titles) >= 4096 {
		clear(v.titles) // names renamed away must not pile up
	}
	v.titles[key] = fitted
	return fitted
}

// titleWidthAt is the width a name takes on one line at size, with spacing after
// each of its letters.
func titleWidthAt(name string, size, spacing float32) float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
	w, _ := c.MeasureText(0, ui.Span{Text: name, Style: s.Of(s.FontSize(size), s.FontWeight(500), s.LetterSpacing(spacing))})
	return w
}

// roundSpacing rounds a letter spacing down to a hundredth of a DIP, tighter
// than it was, so that the name it is measured for keeps inside its cell.
func roundSpacing(spacing float32) float32 {
	return float32(math.Floor(float64(spacing)*100)) / 100
}

// itemTitle draws an item's name under its icon: the room of two lines whether
// the name takes them or not, at the size and spacing the settings ask for.
func (v *view) itemTitle(name string, m iconMetrics, color s.Color) {
	t := title{size: m.gridFont}
	if v.prefs.ItemNameFit {
		t = v.titleFit(name, m)
	}
	// TODO(mygo 1.0): .Height(m.titleBox) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Height(m.titleBox), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): .FontSize(t.size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .LetterSpacing(t.spacing) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LetterSpacing(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .MaxWidth(m.titleWidth()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxWidth(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(name).Style(s.FontSize(t.size), s.FontWeight(500), s.MaxLines(2), s.LetterSpacing(t.spacing), s.TextAlign(s.Center), s.MaxWidth(m.titleWidth()), s.TextColor(color))
	})
}

// itemIcon shows an item's cached icon, or its initial when it has none. With
// badge, the administrator shield sits in its bottom-left corner; with gray,
// the icon is drawn without its colors. It returns the icon's box, which the
// grid places in its cell.
func (v *view) itemIcon(item *AppItem, size float32, badge, gray bool) ui.Element {
	p := v.pal
	box := ui.Box().Style(s.Width(size), s.Height(size))
	box.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if src := v.app.iconImage(item); src != nil {
			img := ui.Image(src).Fit(ui.Contain).Style(s.Width(size), s.Height(size))
			if gray {
				img.Grayscale()
			}
		} else {
			// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			fallback := ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/4), s.Background(p.hover), s.Align(s.Center), s.Justify(s.Center))
			fallback.Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(initial(item.Name)).Style(s.FontSize(size*0.42), s.FontWeight(600), s.TextColor(p.muted))
			})
		}
		if badge {
			v.adminBadge(size)
		}
	})
	return box
}

// adminBadge marks an elevated item over the bottom-left corner of its icon,
// as Windows marks its shortcuts.
func (v *view) adminBadge(iconSize float32) {
	d := max(13, iconSize*0.3)
	// TODO(mygo 1.0): .Background(v.pal.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	badge := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Bottom(0), s.Width(d), s.Height(d), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.Background(v.pal.bg)).Role(ui.RoleImage).
		Label(v.msgs().RunAsAdministrator())
	badge.Children(func() {
		ui.Icon(iconShield).Style(s.Width(d*0.72), s.Height(d*0.72), s.TextColor(s.Palette.Warning))
	})
}

func initial(name string) string {
	for _, r := range name {
		return strings.ToUpper(string(r))
	}
	return "?"
}

// isLocated reports whether a search result brought this item into view a
// moment ago.
func (v *view) isLocated(guid string) bool {
	return guid != "" && guid == v.locate && time.Now().Before(v.locateTill)
}
