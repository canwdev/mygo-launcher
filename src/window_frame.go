package main

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"go-launcher/locales"
)

// The app's own window frame: with the preference on the main window hides the
// system title bar and its controls, and draws the title bar, the minimize /
// close buttons and the outer border itself. The preference is read when a
// window is created, so turning it on or off restarts the app.
const (
	frameIconSize       float32 = 16
	frameWindowIconSize float32 = 20
	frameWindowIconBox  float32 = 24
)

// applyWindowFrame gives the main window the app's own frame when custom is on,
// with the controls the view draws instead of the system's. A hidden title bar
// keeps the system's shadow, rounded corners and resizing edges; the view
// supplies the bar and its buttons.
func applyWindowFrame(opts *mygo.WindowOptions, custom bool, barHeight float32) {
	if !custom {
		return
	}
	opts.TitleBarStyle = mygo.TitleBarHidden
	opts.HideWindowButtons = true
	opts.TitleBarHeight = int(barHeight)
}

// showWindowSystemMenu opens a window's native system menu at the pointer.
// Tests replace it to see the click without showing a real Windows popup.
var showWindowSystemMenu = showSystemMenu

// frameControlCount is how many controls the main window's custom frame puts
// in its top bar: minimize, maximize and close, with minimize left out in the
// tray-only mode, where the window cannot be minimized.
func (v *view) frameControlCount() int {
	if !v.prefs.CustomWindowFrame {
		return 0
	}
	if v.prefs.TrayOnly {
		return 2
	}
	return 3
}

// frameControlsWidth is the room those controls take in the top bar, which the
// page strip leaves free (navStrip). Each is the round icon button of the
// left-hand controls: the icon plus its 16 DIP hit area.
func (v *view) frameControlsWidth() float32 {
	return float32(v.frameControlCount()) * (frameIconSize + 16)
}

// drawFrameBorder paints the hairline around the whole window inside its edge.
// It runs as the root's DrawOver, so dialogs and pages are drawn first and the
// border stays on the outermost pixel.
func drawFrameBorder(p palette) func(*ui.Painter, ui.Rect) {
	return func(pt *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, p.hairline, 0)
		pt.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, p.hairline, 0)
		pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: 1, H: r.H}, p.hairline, 0)
		pt.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, p.hairline, 0)
	}
}

// windowIcon shows the app's icon at the left of a custom title bar. With
// onClick it is a button that switches the layout, named and described by the
// self-drawn tooltip; without one it is a drag handle with the title as its
// tooltip, as the settings window's title bar uses it.
func (v *view) windowIcon(ctx *ui.Context, p palette, id, title string, onClick func()) ui.Element {
	label, tip, hideOnPress := title, title, false
	if onClick != nil {
		m := v.msgs()
		label = m.SwitchLayout()
		tip = withAccelerator(label, layoutAccelerator)
		hideOnPress = true
	}
	box := ui.ButtonBase().Style(
		s.Width(frameWindowIconBox), s.Height(frameWindowIconBox),
		s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		s.Radius(6), s.Background(s.Transparent), s.Hover(s.Background(p.hover)),
		s.Pressed(s.Scale(0.92)), softPress,
	).Label(label).FocusRing(false)
	if onClick != nil {
		box.OnClick(func() {
			v.hideHeaderTip(id)
			onClick()
		})
	} else {
		box.DragWindow()
	}
	box.Children(func() {
		if icon := v.aboutIconImage(); icon != nil {
			ui.Image(func() ui.ImageSource { return icon }).Fit(ui.Contain).
				Style(s.Width(frameWindowIconSize), s.Height(frameWindowIconSize))
		}
	})
	v.attachHeaderTip(box, ctx, id, tip, p, hideOnPress)
	return box
}

// frameIconButton is a self-drawn window control drawn and behaving like the
// top bar's icon buttons: a soft round hover, a little give when pressed, and
// the same muted color. Its label shows in the view's own tooltip.
func (v *view) frameIconButton(icon *ui.SVG, label, id string, ctx *ui.Context, p palette, onClick func()) ui.Element {
	b := iconButton(icon, frameIconSize, p.muted, label).OnClick(func() {
		v.hideHeaderTip(id)
		onClick()
	})
	v.attachHeaderTip(b, ctx, id, label, p, true)
	return b
}

// mainFrameControls adds minimize, maximize and close to the main window's top
// bar. The minimize button is left out in the tray-only mode, where the window
// cannot be minimized.
func (v *view) mainFrameControls(m locales.Messages, p palette, ctx *ui.Context) {
	if !v.prefs.TrayOnly {
		v.frameIconButton(iconMinimize, m.MinimizeWindow(), "minimize", ctx, p, func() {
			if w := v.app.win; w != nil {
				w.Minimize()
			}
		})
	}
	maximum := v.frameIconButton(iconMaximize, m.MaximizeWindow(), "maximize", ctx, p, func() {
		if w := v.app.win; w != nil {
			w.ToggleMaximize()
		}
	})
	maximum.MaximizeButton()
	v.frameIconButton(iconWindowClose, m.CloseWindow(), "close", ctx, p, func() {
		if w := v.app.win; w != nil {
			w.Close()
		}
	})
}
