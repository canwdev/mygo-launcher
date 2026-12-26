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
	layoutAccelerator   = "Ctrl+L"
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
	bar := ui.Row().Style(s.Height(headerHeight), s.Padding(0, headerPadX), s.Gap(headerGap), s.Align(s.Center), s.Background(v.surface(base)), s.BorderColor(p.hairline), s.BorderWidth(0, 0, 1, 0))
	if shown {
		bar.Draw(v.drawBackground)
	}
	if v.prefs.CustomWindowFrame {
		bar.ContextMenu(func(*ui.Menu) {
			c.Post(func() {
				v.hideHeaderTip("")
				showWindowSystemMenu(v.app.win)
			})
		})
	}
	bar.DragWindow().Children(func() {
		if v.prefs.CustomWindowFrame {
			v.windowIcon(c, p, "window-icon", v.appTitle(), v.toggleScrollView)
		}
		if v.prefs.ScrollView {
			// The scroll layout's pages are its section headers, so the bar
			// shows the window title beside the app icon (when the custom
			// frame supplies that icon) instead of the strip. A native title
			// bar already says the title, so it is not repeated below it.
			if v.prefs.CustomWindowFrame {
				ui.Text(v.appTitle()).Style(
					s.FontSize(13), s.FontWeight(600), s.SingleLine(true),
					s.TextColor(p.text), s.Shrink(1), s.MinWidth(0),
				)
			}
			ui.Spacer()
		} else {
			// The strip scrolls sideways with its native scroll bar when the
			// pages do not fit.
			if v.navScroll == nil {
				v.navScroll = ui.NewScrollState()
			}
			v.navStrip(c.Size().Peek().Width)
			nav := ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Height(navHeight), s.Grow(1), s.Shrink(1), s.MinWidth(0)).TrackScroll(v.navScroll)
			// The empty end of the strip takes a dragged page too: it lands
			// after the last chip.
			nav.OnDragMove(func(_ dragTab, _ ui.Point) {
				if cats := v.app.store.Categories; len(cats) > 0 {
					v.dragMark.Set(dropMark{cell: cellRef{tab: cats[len(cats)-1].GUID, slot: -1}, after: true})
				}
			})
			nav.OnDragOver(func(_ dragTab, over bool) {
				if over {
					return
				}
				cats := v.app.store.Categories
				if len(cats) == 0 {
					return
				}
				m := v.dragMark.Peek()
				if m.cell == (cellRef{tab: cats[len(cats)-1].GUID, slot: -1}) && m.after {
					v.dragMark.Set(dropMark{})
				}
			})
			nav.OnDrop(func(dragged dragTab, _ ui.Point) {
				from := v.tabIndexByGUID(dragged.guid)
				n := len(v.app.store.Categories)
				if from < 0 || n == 0 {
					return
				}
				if landed := dropTo(from, n, false); landed != from {
					v.later(func() { v.moveTab(from, landed) })
				}
			})

			nav.Children(func() {
				ui.Row().Style(s.Gap(chipGap), s.Align(s.Center)).Children(func() {
					// Each chip is a row of its own, keyed by its page: a page
					// that moves, or that a build leaves alone, keeps its chip.
					ui.For(func() []CategoryNode { return v.app.store.Categories },
						func(tab CategoryNode) string { return tab.GUID },
						func(tab CategoryNode) { v.tabChip(&tab) })
					iconButton(iconPlus, 13, p.faint, m.AddTab()).Style(s.Width(24), s.Height(24), s.Radius(7)).
						Tooltip(m.AddTab()).OnClick(func() {
						v.later(v.openAddTab)
					})
				})
			})
		}
		search := iconButton(iconSearch, 16, p.muted, m.Search()).OnClick(func() {
			v.openSearch()
		})
		v.attachHeaderTip(search, c, "search", withAccelerator(m.Search(), searchAccelerator), p, true)
		settings := iconButton(iconGear, 18, p.muted, m.Settings()).OnClick(func() {
			v.openSettings()
		})
		v.attachHeaderTip(settings, c, "settings", withAccelerator(m.Settings(), settingsAccelerator), p, true)
		if v.prefs.CustomWindowFrame {
			v.mainFrameControls(m, p, c)
		}
	})
}

// navStrip computes where the strip and each page's chip are in the window, from
// the bar's measurements, the widths of the names and how far the strip
// scrolled. A chip's place can then be asked for at any time — by a hold, a
// drop, the wheel, or the strip centering the page shown — without reading it
// back from an element this frame made.
func (v *view) navStrip(width float32) {
	row := headerHeight - headerRule
	left := float32(headerPadX)
	if v.prefs.CustomWindowFrame {
		left += frameWindowIconBox + headerGap
	}
	controls := v.frameControlsWidth()
	// The nav strip, search, settings and every custom control has a gap
	// between it and the next.
	gaps := float32(2+v.frameControlCount()) * headerGap
	v.navRect = ui.Rect{
		X: left, Y: (row - navHeight) / 2,
		W: max(0, width-left-headerPadX-searchButton-settingsButton-controls-gaps),
		H: navHeight,
	}
	// The chips sit one after another in the strip, which scrolls under them.
	x, y := left-v.navScroll.X(), (row-chipHeight)/2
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
