package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// softPress is the animation of the icon buttons' hover and press.
var softPress = ui.Animate(&ui.Transition{
	Colors:    true,
	Pose:      true,
	Animation: ui.Animation{Duration: 120 * time.Millisecond},
})

// iconButton is a borderless button showing an icon, which a soft circle marks
// under the pointer and which gives a little as it is pressed, as MyGo Music
// draws its controls.
func iconButton(icon *ui.SVG, size float32, color s.Color, label string) ui.Element {
	b := roundButton(size, color, label)
	b.Children(func() { ui.Icon(icon).Style(s.Width(size), s.Height(size)) })
	return b
}

// roundButton is the button of iconButton, without its icon.
func roundButton(size float32, color s.Color, label string) ui.Element {
	return ui.ButtonBase().Style(
		s.Width(size+16), s.Height(size+16),
		s.Align(s.Center), s.Justify(s.Center),
		s.Radius(999), s.TextColor(color),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.RGBA(128, 128, 128, 0.14))),
		s.Pressed(s.Scale(0.88)),
		softPress,
	).Label(label)
}

// segmented is a segmented control as AppKit draws one: segments of one width
// in a small gray track, divided by hairlines, the one chosen raised on a
// capsule that slides to the next as it changes: current is the segment chosen,
// and choosing another calls onChoose with its index.
func segmented(current int, onChoose func(int), labels ...string) {
	c := ui.Current()
	dark := c.Theme().Dark
	const height, inset, radius = 24, 2, 6
	width := float32(0)
	for _, l := range labels {
		if w := ui.ShapeText(l, s.FontSize(13), 0).Width; w+26 > width {
			width = w + 26
		}
	}
	track, capsule, divider := s.RGBA(0, 0, 0, 0.06), s.RGB(255, 255, 255), s.RGBA(0, 0, 0, 0.13)
	if dark {
		track, capsule, divider = s.RGBA(255, 255, 255, 0.08), s.RGBA(255, 255, 255, 0.24), s.RGBA(255, 255, 255, 0.13)
	}
	n := len(labels)
	ui.Box().Style(
		s.Height(height), s.Padding(inset), s.Radius(radius), s.Background(track),
		s.Direction(s.Horizontal),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		// Hairlines between segments; the capsule is drawn above them.
		for i := 1; i < n; i++ {
			x := r.X + inset + float32(i)*width
			p.Fill(ui.Rect{X: x - 0.5, Y: r.Y + 6, W: 1, H: r.H - 12}, divider, 0)
		}
	}).Children(func() {
		pill := ui.Box().Style(
			s.Position(s.Absolute), s.Top(inset), s.Left(inset+float32(current)*width),
			s.Width(width), s.Height(height-2*inset), s.Radius(radius-1),
			s.Background(capsule),
			ui.Animate(&ui.Transition{
				Position:  true,
				Colors:    true,
				Shadow:    !dark,
				Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}},
			}),
		)
		if !dark {
			pill.Style(s.Shadow(s.BoxShadow{X: 0, Y: 0.5, Blur: 1, Color: s.RGBA(0, 0, 0, 0.2)}))
		}
		ui.Row().Children(func() {
			for i, l := range labels {
				seg := ui.ButtonBase().Style(
					s.Width(width), s.Height(height-2*inset), s.Radius(radius-1),
					s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Transparent),
					s.Pressed(s.Background(divider)),
				)
				index := i
				seg.OnClick(func() {
					if index != current {
						onChoose(index)
					}
				})
				seg.Children(func() {
					segColor := s.Palette.Text
					if i != current {
						segColor = s.Palette.TextMuted
					}
					ui.Text(l).Style(s.FontSize(13), s.TextColor(segColor), s.SingleLine(true))
				})
			}
		})
	})
}
