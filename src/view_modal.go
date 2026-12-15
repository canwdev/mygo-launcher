package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// modal shows fn in a dialog whose panel keeps the palette's own background.
	// With a material behind the window the theme's background is see-through,
	// and a dialog you can read the window through is not one.
)

func (v *view) modal(open *ui.Signal[bool], fn func()) {
	t := ui.Current().Theme()
	v.modalWith(open, t.Space(5), t.Space(3), t.Space(2.5), fn)
}

// modalTight is modal with less padding and smaller gaps, for the item editor,
// which holds many fields and needs the room.
func (v *view) modalTight(open *ui.Signal[bool], fn func()) {
	t := ui.Current().Theme()
	v.modalWith(open, t.Space(3), t.Space(2), t.Space(2.5), fn)
}

func (v *view) modalWith(open *ui.Signal[bool], padding, gap, radius float32, fn func()) {
	c := ui.Current()
	t := c.Theme()
	p := v.pal
	size := c.Size().Get()
	maxWidth, maxHeight := size.Width-t.Space(10), size.Height-t.Space(10)
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			s.Padding(padding), s.Gap(gap), s.Radius(radius),
			s.Background(p.bg),
			s.MaxWidth(maxWidth), s.MaxHeight(maxHeight),
			s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 30, Color: s.RGBA(0, 0, 0, 0.3)}),
		)
		fn()
	})
}
