package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// modal shows fn in a dialog whose panel keeps the palette's own background.
	// With a material behind the window the theme's background is see-through,
	// and a dialog you can read the window through is not one.
)

func (v *view) modal(open *ui.Signal[bool], fn func()) {
	c := ui.Current()
	t := c.Theme()
	p := v.pal
	size := c.Size().Get()
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(
			s.Padding(t.Space(5)), s.Gap(t.Space(3)), s.Radius(t.Space(2.5)),
			s.Background(p.bg),
			s.MaxWidth(size.Width-t.Space(10)), s.MaxHeight(size.Height-t.Space(10)),
			s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 30, Color: s.RGBA(0, 0, 0, 0.3)}),
		)
		fn()
	})
}
