package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// The accelerators the window itself takes, shown beside the buttons' names.
	// They are key names, not words to translate.
)

const (
	searchAccelerator   = "Ctrl+F"
	settingsAccelerator = "Ctrl+,"
)

// The top bar's own measurements. The strip's geometry is computed from them
// (navStrip) rather than read back from the elements: the elements are made with
// the body and have no bounds yet when the strip needs to know where they are.
// headerRule is the hairline along the bar's bottom, which is inside its box, so
// the row it holds is a DIP shorter than the bar.
const (
	headerHeight float32 = 50
	headerRule   float32 = 1
	headerPadX   float32 = 12
	headerGap    float32 = 8
	// The strip, and the two round buttons after it: a round button is its
	// icon's size plus 16.
	navHeight      float32 = 36
	searchButton   float32 = 16 + 16
	settingsButton float32 = 18 + 16
	// A page's chip: its height, the room its name keeps either side, the room
	// between two chips, and the size of its name.
	chipHeight float32 = 32
	chipPadX   float32 = 12
	chipGap    float32 = 4
	chipFont   float32 = 13
)

// withAccelerator names what a control does and the key that does it.
func withAccelerator(label, accelerator string) string {
	return label + " (" + accelerator + ")"
}

// header is the strip along the top of the window: the tabs and the window's
// controls. It is the window's navigation, drawn on the sidebar's background
// as a toolbar.
func (v *view) header() {
	c := ui.Current()
	p := v.pal
	m := v.msgs()
	// With a background picture the bar shares the content's base color, so
	// the picture's top runs into the grid without a seam.
	base := p.sidebar
	shown := v.backgroundShown()
	if shown {
		base = p.bg
	}
	// TODO(mygo 1.0): .Background(v.surface(base)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	bar := ui.Row().Style(s.Height(headerHeight), s.Padding(0, headerPadX), s.Gap(headerGap), s.Align(s.Center), s.Background(v.surface(base)), s.BorderColor(p.hairline), s.BorderWidth(0, 0, 1, 0))
	if shown {
		bar.Draw(v.drawBackground)
	}
	bar.DragWindow().Children(func() {
		// The strip scrolls sideways with its native scroll bar when the
		// pages do not fit.
		if v.navScroll == nil {
			v.navScroll = ui.NewScrollState()
		}
		v.navStrip(c.Size().Get().Width)
		nav := ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(navHeight), s.Grow(1), s.Shrink(1), s.MinWidth(0)).TrackScroll(v.navScroll)

		nav.Children(func() {
			ui.Row().Style(s.Gap(chipGap), s.Align(s.Center)).Children(func() {
				// Each chip is a row of its own, keyed by its page: a page
				// that moves, or that a build leaves alone, keeps its chip.
				ui.For(func() []CategoryNode { return v.app.store.Categories },
					func(tab CategoryNode) string { return tab.GUID },
					func(tab CategoryNode) { v.tabChip(&tab) })
				iconButton(iconPlus, 13, p.faint, m.AddTab()).Style(s.Width(24), s.Height(24), s.Radius(7)).
					Tooltip(m.AddTab()).OnClick(func() {
					v.later(v.addTab)
				})
			})
		})
		iconButton(iconSearch, 16, p.muted, m.Search()).
			Tooltip(withAccelerator(m.Search(), searchAccelerator)).OnClick(func() {
			v.openSearch()
		})
		iconButton(iconGear, 18, p.muted, m.Settings()).
			Tooltip(withAccelerator(m.Settings(), settingsAccelerator)).OnClick(func() {
			v.openSettings()
		})
	})
}

// navStrip computes where the strip and each page's chip are in the window, from
// the bar's measurements, the widths of the names and how far the strip
// scrolled. A chip's place can then be asked for at any time — by a hold, a
// drop, the wheel, or the strip centering the page shown — without reading it
// back from an element this frame made.
func (v *view) navStrip(width float32) {
	row := headerHeight - headerRule
	v.navRect = ui.Rect{
		X: headerPadX, Y: (row - navHeight) / 2,
		W: max(0, width-headerPadX*2-searchButton-settingsButton-headerGap*2),
		H: navHeight,
	}
	// The chips sit one after another in the strip, which scrolls under them.
	x, y := headerPadX-v.navScroll.X(), (row-chipHeight)/2
	for i := range v.app.store.Categories {
		tab := &v.app.store.Categories[i]
		w := v.chipWidth(tab.Name)
		v.tabRects[tab.GUID] = ui.Rect{X: x, Y: y, W: w, H: chipHeight}
		x += w + chipGap
	}
}

// chipWidth is how wide a page's chip is: its name on one line, and the room it
// keeps either side. It is measured once per name, as the bar is built whenever
// the window's structure changes, and a page's name changes far less often.
func (v *view) chipWidth(name string) float32 {
	if w, ok := v.chipWidths[name]; ok {
		return w
	}
	if v.chipWidths == nil {
		v.chipWidths = map[string]float32{}
	} else if len(v.chipWidths) >= 512 {
		clear(v.chipWidths) // names renamed away must not pile up
	}
	// The name's width is all a chip is: the chosen one is drawn bolder, which
	// the shaper measures the same.
	w := ui.ShapeText(name, s.Of(s.FontSize(chipFont), s.FontWeight(500), s.SingleLine(true)), 0).Width + chipPadX*2
	v.chipWidths[name] = w
	return w
}
