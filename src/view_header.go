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

// withAccelerator names what a control does and the key that does it.
func withAccelerator(label, accelerator string) string {
	return label + " (" + accelerator + ")"
}

// header is the strip along the top of the window: the tabs and the window's
// controls. It is the window's navigation, drawn on the sidebar's background
// as a toolbar.
func (v *view) header() {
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
	bar := ui.Row().Style(s.Height(50), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.Background(v.surface(base)), s.BorderColor(p.hairline), s.BorderWidth(0, 0, 1, 0))
	if shown {
		bar.Draw(v.drawBackground)
	}
	bar.DragWindow().Children(func() {
		// The strip scrolls sideways with its native scroll bar when the
		// pages do not fit.
		if v.navScroll == nil {
			v.navScroll = ui.NewScrollState()
		}
		nav := ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(36), s.Grow(1), s.Shrink(1), s.MinWidth(0)).TrackScroll(v.navScroll)

		nav.Children(func() {
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				for i := range v.app.store.Categories {
					v.tabChip(i)
				}
				iconButton(iconPlus, 13, p.faint, m.AddTab()).Style(s.Width(24), s.Height(24), s.Radius(7)).
					Tooltip(m.AddTab()).OnClick(func() {
					v.later(v.addTab)
				})
			})
		})
		v.navRect = nav.Bounds()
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
