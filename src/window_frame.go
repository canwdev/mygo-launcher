package main

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"go-launcher/locales"
)

// The app's own window frame: with the preference on, both windows hide the
// system title bar and its controls, and draw the title bar, the window
// controls and the outer border themselves. The preference is read when a
// window is created, so turning it on or off restarts the app.
const (
	frameIconSize          float32 = 16
	frameWindowIconSize    float32 = 20
	frameWindowIconBox     float32 = 24
	settingsTitleBarHeight float32 = 42
)

// applyWindowFrame gives a window the app's own frame when custom is on, with
// the controls the view draws instead of the system's. A hidden title bar keeps
// the system's shadow, rounded corners and resizing edges; the view supplies
// the bar and its buttons.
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
// in its top bar: minimize and close, or close alone in the tray-only mode,
// where the window cannot be minimized.
func (v *view) frameControlCount() int {
	if !v.prefs.CustomWindowFrame {
		return 0
	}
	if v.prefs.TrayOnly {
		return 1
	}
	return 2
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

// windowIcon shows the app's icon at the left of a custom title bar, as the
// system title bar does, with the window title in a self-drawn tooltip on
// hover. It is a drag handle for moving the window, with no click action of
// its own.
func (v *view) windowIcon(ctx *ui.Context, p palette, id, title string) ui.Element {
	box := ui.Box().Style(
		s.Width(frameWindowIconBox), s.Height(frameWindowIconBox),
		s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
	).Label(title).DragWindow()
	box.Children(func() {
		if icon := v.aboutIconImage(); icon != nil {
			ui.Image(func() ui.ImageSource { return icon }).Fit(ui.Contain).
				Style(s.Width(frameWindowIconSize), s.Height(frameWindowIconSize))
		}
	})
	v.attachHeaderTip(box, ctx, id, title, p, false)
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

// mainFrameControls adds minimize and close to the main window's top bar. There
// is no maximize button: a double click on the bar still zooms the window. The
// minimize button is left out in the tray-only mode, where the window cannot be
// minimized.
func (v *view) mainFrameControls(m locales.Messages, p palette, ctx *ui.Context) {
	if !v.prefs.TrayOnly {
		v.frameIconButton(iconMinimize, m.MinimizeWindow(), "minimize", ctx, p, func() {
			if w := v.app.win; w != nil {
				w.Minimize()
			}
		})
	}
	v.frameIconButton(iconWindowClose, m.CloseWindow(), "close", ctx, p, func() {
		if w := v.app.win; w != nil {
			w.Close()
		}
	})
}

// settingsTitleBar is the settings window's own title bar when the app draws
// the frame: the window icon and title, draggable, and a close button. The
// settings window cannot be maximized or minimized, so it has no other controls.
func (v *view) settingsTitleBar(m locales.Messages, p palette, ctx *ui.Context) {
	title := m.Settings() + " - " + v.appTitle()
	bar := ui.Row().Style(
		s.Height(settingsTitleBarHeight), s.Padding(0, headerPadX), s.Gap(headerGap),
		s.Align(s.Center), s.Background(p.sidebar),
		s.BorderColor(p.hairline), s.BorderWidth(0, 0, 1, 0),
	).DragWindow()
	bar.ContextMenu(func(*ui.Menu) {
		ctx.Post(func() {
			v.hideHeaderTip("")
			showWindowSystemMenu(v.app.settingsWin)
		})
	})
	bar.Children(func() {
		v.windowIcon(ctx, p, "settings-window-icon", title)
		ui.Text(title).Style(
			s.Grow(1), s.Shrink(1), s.MinWidth(0),
			s.FontSize(13), s.FontWeight(600), s.SingleLine(true),
		)
		v.frameIconButton(iconWindowClose, m.CloseWindow(), "settings-close", ctx, p, v.closeSettings)
	})
}
