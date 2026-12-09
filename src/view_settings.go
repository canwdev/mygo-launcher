package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"go-launcher/locales"
)

// relaunchApp restarts the app with the preferences it now has. A setting that
// is read once, as the drawing backend or the window's material, needs the new
// process; tests replace it, as they do the system dialogs.
var relaunchApp = func() { mygo.App.Relaunch() }

// openSettings shows the settings window, opening it the first time. In tests
// there is no window to open: settingsView is driven directly instead.
func (v *view) openSettings() {
	if v.app.win == nil {
		return
	}
	v.refreshOpenAtLogin()
	if w := v.app.settingsWin; w != nil {
		w.Show()
		w.Focus()
		// TODO(mygo 1.0): w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)
		w.Invalidate()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:           v.msgs().Settings() + " - " + v.appTitle(),
		Width:           780,
		Height:          640,
		MinWidth:        640,
		MinHeight:       420,
		StateKey:        "settings-sections",
		DisableMaximize: true,
		DisableMinimize: true,
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#f4f4f6, #1c1c1f)",
		Content:         ui.View(v.settingsView),
	})
	v.app.settingsWin = w
	w.OnClosed(func() {
		v.app.settingsWin = nil
		v.shortcutRecording = false
	})
	v.updateAppIcons() // the settings window carries the gear badge
}

// settingsRow adds a row to a settings card: what it is, what it means, and
// the control that changes it.
type settingsRow func(label, desc string, control func())

// settingsGroup draws a card of rows, under a secondary title when it has
// one.
type settingsGroup func(title string, rows func())

// settingsSection is a page of the settings window: what its sidebar entry
// says and the icon it shows.
type settingsSection struct {
	id, title string
	icon      *ui.SVG
}

// settingsSidebarWidth is the width of the list of the settings' pages.
const settingsSidebarWidth = 180

// settingsView is the content of the settings window: a sidebar of pages and
// the page shown, whose choices the launcher keeps in its store and in
// ui-state.json, grouped in cards as MyGo Music groups its own.
func (v *view) settingsView() {
	c := ui.Current()
	v.lang = c.Locale()
	// The settings window has no material of its own.
	p := applyPalette(v.prefs.Accent)
	v.pal = p
	m := v.msgs()
	// TODO(mygo 1.0): .Background(p.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	c.Root().Style(style.Background(p.bg))
	if w := v.app.settingsWin; w != nil {
		// TODO(mygo 1.0): c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)
		c.OnShortcut(ui.Cmd, ui.KeyW, func() { w.Close() })
	}

	row := settingsRow(func(label, desc string, control func()) {
		ui.Row().Style(style.Padding(8, 14), style.Gap(12), style.Align(style.Center), style.MinHeight(42)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(label).Style(style.FontSize(13), style.FontWeight(500))
				if desc != "" {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(desc).Style(style.FontSize(11.5), style.TextColor(p.muted), style.LineHeight(1.35))
				}
			})
			control()
		})
	})
	group := settingsGroup(func(title string, rows func()) {
		if title != "" {
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted), style.Margin(14, 4, 4, 4))
		}
		// TODO(mygo 1.0): .Background(p.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Radius(10), style.Background(p.bg), style.BorderWidth(1), style.BorderColor(p.hairline)).
			Dividers(style.Rule{Width: 1, Color: p.hairline}).Children(rows)
	})

	sections := []settingsSection{
		{"appearance", m.Appearance(), iconPalette},
		{"behavior", m.Behavior(), iconSliders},
		{"data", m.Data(), iconBox},
		{"about", m.About(), iconProperties},
	}
	current := sections[0]
	for _, sec := range sections {
		if sec.id == v.settingsPage {
			current = sec
		}
	}

	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		// TODO(mygo 1.0): .Background(p.sidebar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Width(settingsSidebarWidth), style.NoShrink(true), style.Padding(12, 12, 14, 12), style.Gap(2), style.Background(p.sidebar)).Children(func() {
			for _, sec := range sections {
				v.settingsNavItem(p, sec, sec.id == current.id)
			}
		})
		// TODO(mygo 1.0): .Background(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(1), style.NoShrink(true), style.Background(p.hairline))
		ui.ScrollView().Key("settings-page-"+current.id).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 28, 28, 28), style.Gap(6)).Children(func() {
			ui.Text(current.title).Style(style.FontSize(20), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(0, 0, 6, 0))
			switch current.id {
			case "appearance":
				v.settingsAppearance(m, group, row)
			case "behavior":
				v.settingsBehavior(m, group, row)
			case "data":
				v.settingsData(m, group, row)
			case "about":
				v.settingsAbout(m, group, row)
			}
		})
	})
	v.titleDialog()
}

// settingsNavItem is a page in the settings sidebar; clicking it shows that
// page.
func (v *view) settingsNavItem(p palette, sec settingsSection, selected bool) {
	b := ui.ButtonBase().Key("settings-nav-"+sec.id).Style(style.Height(32), style.Padding(0, 9, 0, 9), style.Gap(9), style.Radius(8), style.Align(style.Center), style.Justify(style.Start)).FocusRing(false).Label(sec.title)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	switch {
	case selected:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.press)
	case b.Hovered():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Background(p.hover)
	}
	color := p.muted
	if selected {
		color = p.accent
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(sec.icon).Style(style.Width(15), style.Height(15), style.TextColor(color))
		ui.Text(sec.title).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
	})
	// TODO(mygo 1.0): this handler changes v.settingsPage, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		v.settingsPage = sec.id
		v.app.refresh()
	})
}

// settingsAppearance is the page of the language, the theme and the accent, the
// window's material, opacity and background, and then the launcher's own marks:
// the grid's icon size, its icon and its window title.
func (v *view) settingsAppearance(m locales.Messages, group settingsGroup, row settingsRow) {
	p := v.pal
	// The page's own title already says appearance; only the card below it
	// carries one.
	group("", func() {
		row(m.Language(), "", func() {
			chinese, english := m.SimplifiedChinese(), m.English()
			// The stored choice is what the dropdown shows; with none,
			// it shows the language the system chose.
			choice := english
			if v.prefs.Language == "zh-Hans" || v.prefs.Language == "auto" && v.lang == "zh-Hans" {
				choice = chinese
			}
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep choice in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Select(&choice, []string{chinese, english}).Label(m.Language()).Changed() {
				lang := "en"
				if choice == chinese {
					lang = "zh-Hans"
				}
				v.changeLanguage(lang)
			}
		})
		row(m.Theme(), "", func() {
			modes := []string{"auto", "light", "dark"}
			i := 0
			for k, mode := range modes {
				if mode == v.prefs.Theme {
					i = k
				}
			}
			// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
			if segmented(&i, m.System(), m.Light(), m.Dark()) {
				v.changeTheme(modes[i])
			}
		})
		row(m.AccentColor(), "MyGo!!!!!", func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, a := range accentPresets {
					color := a.light
					if p.dark {
						color = a.dark
					}
					// TODO(mygo 1.0): .Background(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					sw := ui.ButtonBase().Style(style.Width(20), style.Height(20), style.Radius(10), style.Background(color)).
						Label(a.label).Tooltip(a.label).FocusRing(false)
					chosen := v.prefs.Accent == a.id || v.prefs.Accent == "" && a.id == defaultAccent
					if chosen {
						// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
						sw.Border(2, p.text)
					}
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if sw.Hovered() && !chosen {
						// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
						sw.Border(2, p.faint)
					}
					// TODO(mygo 1.0): this handler changes v.prefs.Accent, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					sw.OnClick(func() {
						v.prefs.Accent = a.id
						v.changedSettings()
						v.scheduleAppIconUpdate()
					})
				}
				// The custom accent is the accent in use with an edit icon on
				// it: it opens the color picker, which starts from that color.
				custom := accentColor(v.prefs.Accent, p.dark)
				// TODO(mygo 1.0): .Background(custom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				well := ui.ButtonBase().Style(style.Width(20), style.Height(20), style.Radius(10), style.Background(custom)).
					Label(m.CustomAccent()).Tooltip(m.CustomAccent()).FocusRing(false)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if well.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					well.Background(custom.Mix(style.RGB(255, 255, 255), 0.18))
				}
				// TODO(mygo 1.0): this handler changes v.customAccentOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				well.OnClick(func() {
					v.customAccentOpen = !v.customAccentOpen
				})
				well.Children(func() {
					// TODO(mygo 1.0): .TextColor(accentText(custom)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(iconEdit).Style(style.Width(11), style.Height(11), style.TextColor(accentText(custom)))
				})
				// TODO(mygo 1.0): ui.Popover takes a signal in 1.0, not a pointer: keep v.customAccentOpen in a *ui.Signal and pass it
				ui.Popover(well, &v.customAccentOpen, func() {
					// TODO(mygo 1.0): ui.ColorPicker takes a signal in 1.0, not a pointer: keep custom in a *ui.Signal and pass it
					// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if ui.ColorPicker(&custom).Changed() {
						v.prefs.Accent = hexColor(custom)
						v.changedSettings()
						v.scheduleAppIconUpdate()
					}
				})
			})
		})
		row(m.WindowMaterial(), m.WindowMaterialHint(), func() {
			materials := []string{"", "mica", "acrylic"}
			i := 0
			for k, material := range materials {
				if material == v.prefs.WindowMaterial {
					i = k
				}
			}
			// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
			if segmented(&i, m.MaterialNone(), m.MaterialMica(), m.MaterialAcrylic()) {
				v.prefs.WindowMaterial = materials[i]
				v.savePrefs()
				// The window is created with its material, so the new one
				// needs a fresh window: the app restarts itself.
				relaunchApp()
			}
		})
		// The window's own opacity comes first: it fades everything, the
		// picture below included, and needs no picture to say something.
		row(m.WindowOpacity(), "", func() {
			value := windowTransparency(v.prefs.WindowOpacity)
			// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep value in a *ui.Signal and pass it
			slider := ui.Slider(&value, 0, 1-minWindowOpacity).Key("window-opacity").
				Style(style.Width(150)).Label(m.WindowOpacity())
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if slider.Changed() {
				v.setWindowOpacity(windowOpacityFrom(value))
			}
		})
		row(m.Background(), "", func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Button(m.ChooseBackground()).OnClick(func() {
					v.chooseBackground()
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if v.prefs.Background != "" {
					ui.Button(m.Clear()).OnClick(func() {
						v.clearBackground()
					})
				}
			})
		})
		// The picture's opacity only says something once there is a picture.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if v.prefs.Background != "" {
			row(m.BackgroundOpacity(), "", func() {
				value := v.prefs.BackgroundOpacity
				// TODO(mygo 1.0): ui.Slider takes a signal in 1.0, not a pointer: keep value in a *ui.Signal and pass it
				slider := ui.Slider(&value, 0.05, 0.9).Key("background-opacity").
					Style(style.Width(150)).Label(m.BackgroundOpacity())
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if slider.Changed() {
					v.setBackgroundOpacity(value)
				}
			})
		}
	})
	// The launcher's own marks: the grid's icons, the icon it shows in the
	// system, and the title of its window.
	group(m.Custom(), func() {
		row(m.IconSize(), m.IconSizeHint(), func() {
			sizes := []string{"small", "medium", "large"}
			i := 1
			for k, size := range sizes {
				if size == v.prefs.IconSize {
					i = k
				}
			}
			// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
			if segmented(&i, m.Small(), m.Medium(), m.Large()) {
				v.prefs.IconSize = sizes[i]
				v.changedSettings()
			}
		})
		row(m.ItemNameFit(), "", func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep v.prefs.ItemNameFit in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&v.prefs.ItemNameFit).Label(m.ToggleItemNameFit()).Changed() {
				v.changedSettings()
			}
		})
		row(m.ProgramIcon(), "", func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if icon := v.aboutIconImage(); icon != nil {
					ui.Image(icon).Fit(ui.Contain).Style(style.Width(22), style.Height(22))
				}
				iconButton(iconGrid, 16, p.muted, m.SystemIcon()).
					Tooltip(m.SystemIcon()).OnClick(func() {
					v.chooseAppIconFromShell()
				})
				ui.Button(m.ChooseIcon()).OnClick(func() {
					v.chooseAppIcon()
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if v.prefs.AppIcon != "" {
					ui.Button(m.Clear()).OnClick(func() {
						v.clearAppIcon()
					})
				}
			})
		})
		row(m.WindowTitle(), v.appTitle(), func() {
			ui.Button(m.Edit()).OnClick(func() {
				v.openTitleDialog()
			})
		})
	})
}

// settingsBehavior is the page of starting and summoning the launcher, the
// window it shows, using its items, and how it keeps running.
func (v *view) settingsBehavior(m locales.Messages, group settingsGroup, row settingsRow) {
	s := &v.app.store.Settings
	group(m.StartupAndWindow(), func() {
		row(m.OpenAtLogin(), m.OpenAtLoginHint(), func() {
			on := v.openAtLogin
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&on).Label(m.ToggleOpenAtLogin()).Changed() {
				v.changeOpenAtLogin(on)
			}
		})
		row(m.GlobalShortcut(), "", func() {
			v.shortcutControl()
		})
		row(m.WindowPosition(), m.WindowPositionHint(), func() {
			places := []string{"last", "cursor", "center"}
			i := 0
			for k, place := range places {
				if place == v.prefs.WindowPosition {
					i = k
				}
			}
			// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
			if segmented(&i, m.LastPosition(), m.AtCursor(), m.ScreenCenter()) {
				v.prefs.WindowPosition = places[i]
				v.changedSettings()
			}
		})
		row(m.AlwaysOnTop(), "", func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep s.AlwaysOnTop in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&s.AlwaysOnTop).Label(m.ToggleAlwaysOnTop()).Changed() {
				v.app.setAlwaysOnTop(s.AlwaysOnTop)
			}
		})
	})
	group(m.Actions(), func() {
		row(m.AutoHide(), "", func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep s.AutoHide in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&s.AutoHide).Label(m.ToggleAutoHide()).Changed() {
				v.app.save()
			}
		})
		row(m.WheelPages(), m.WheelPagesHint(), func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep v.prefs.WheelPages in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&v.prefs.WheelPages).Label(m.ToggleWheelPages()).Changed() {
				v.setWheelPages(v.prefs.WheelPages)
			}
		})
		row(m.AutoTiming(), m.AutoTimingHint(), func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep s.AutoTime in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&s.AutoTime).Label(m.ToggleAutoTiming()).Changed() {
				if !s.AutoTime {
					// Everything the timer did stops at once: its dialog,
					// the tracked processes and the redraws that counted.
					v.runtimeOpen = false
					v.app.stopTiming()
				}
				v.app.save()
			}
		})
	})
	group(m.BackgroundAndPerformance(), func() {
		row(m.GpuDrawing(), m.GpuDrawingHint(), func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep v.prefs.GPU in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&v.prefs.GPU).Label(m.ToggleGpuDrawing()).Changed() {
				v.changedSettings()
				// The backend is picked before the window opens, so the new
				// one needs a fresh process: the app restarts itself.
				relaunchApp()
			}
		})
		row(m.BackgroundOnClose(), "", func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep s.BackgroundOnClose in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&s.BackgroundOnClose).Label(m.ToggleBackgroundOnClose()).Changed() {
				v.setBackgroundOnClose(s.BackgroundOnClose)
			}
		})
		row(m.TrayOnly(), "", func() {
			on := v.prefs.TrayOnly
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			sw := ui.Switch(&on).Label(m.ToggleTrayOnly()).Disabled(!s.BackgroundOnClose)
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			if sw.Changed() {
				v.setTrayOnly(on)
			}
		})
	})
}

// settingsData is the page of how item paths are stored, and of the
// launcher's data: reloading it, its folder, the icons, the availability check
// and the CLaunch migration.
func (v *view) settingsData(m locales.Messages, group settingsGroup, row settingsRow) {
	s := &v.app.store.Settings
	group(m.Paths(), func() {
		row(m.AbsolutePaths(), m.AbsolutePathsHint(), func() {
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep s.AbsolutePaths in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ui.Switch(&s.AbsolutePaths).Label(m.ToggleAbsolutePaths()).Changed() {
				v.app.save()
			}
		})
		row(m.ConvertAllPaths(), "", func() {
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.Button(m.ToAbsolute()).OnClick(func() {
					v.convertPaths(true)
				})
				ui.Button(m.ToRelative()).OnClick(func() {
					v.convertPaths(false)
				})
			})
		})
	})
	group(m.Data(), func() {
		row(m.Refresh(), m.RefreshHint(), func() {
			ui.Button(m.Refresh()).OnClick(func() {
				v.refreshData()
			})
		})
		row(m.DataDirectory(), filepath.Join(dataBase(), dataDir), func() {
			ui.Button(m.RevealInFolder()).OnClick(func() {
				v.app.openDataDir()
			})
		})
		row(m.Icons(), m.IconsHint(), func() {
			ui.Button(m.UpdateIcons()).OnClick(func() {
				v.batchUpdateIcons()
			})
		})
		row(m.CheckAvailability(), m.CheckAvailabilityHint(), func() {
			ui.Button(m.CheckAvailability()).OnClick(func() {
				v.checkAvailability()
			})
		})
		row(m.MigrateCLaunch(), v.migrateHint(m), func() {
			ui.Button(m.ChooseCLaunchIni()).OnClick(func() {
				v.migrateCLaunch()
			})
		})
	})
}

// settingsAbout is the page of the app's name and version, its updates, and
// restarting or quitting it.
func (v *view) settingsAbout(m locales.Messages, group settingsGroup, row settingsRow) {
	p := v.pal
	group("", func() {
		ui.Row().Style(style.Padding(8, 14), style.Gap(12), style.Align(style.Center), style.MinHeight(42)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if icon := v.aboutIconImage(); icon != nil {
				ui.Image(icon).Fit(ui.Contain).Style(style.Width(28), style.Height(28))
			}
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(appName).Style(style.FontSize(13), style.FontWeight(500))
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(m.Version(appVersion)).Style(style.FontSize(11.5), style.TextColor(p.muted), style.LineHeight(1.35))
			})
			ui.Button(m.Github()).OnClick(func() {
				mygo.Shell.OpenExternal("https://github.com/canwdev/mygo-launcher")
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if v.app.updates {
			row(m.AutoCheckUpdates(), m.AutoCheckUpdatesHint(), func() {
				on := updateChecks()
				// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
				// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if ui.Switch(&on).Label(m.ToggleAutoCheckUpdates()).Changed() {
					setUpdateChecks(on)
				}
			})
			row(m.AutoDownloadUpdates(), m.AutoDownloadUpdatesHint(), func() {
				on := updateDownloads()
				// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
				// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
				sw := ui.Switch(&on).Label(m.ToggleAutoDownloadUpdates()).Disabled(!updateChecks())
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if sw.Changed() {
					setUpdateDownloads(on)
				}
			})
			row(m.Updates(), updateStatus(m), func() {
				ui.Button(m.CheckForUpdates()).OnClick(func() {
					checkForUpdates()
				})
			})
		}
		ui.Row().Style(style.Padding(8, 14), style.Gap(8), style.Justify(style.End), style.MinHeight(42)).Children(func() {
			ui.Button(m.Restart()).OnClick(func() {
				mygo.App.Relaunch()
			})
			ui.Button(m.Exit()).OnClick(func() {
				mygo.App.Quit()
			})
		})
	})
}

// openTitleDialog shows the window title dialog, starting from the title in
// use: none keeps the app's name.
func (v *view) openTitleDialog() {
	v.titleDraft = v.prefs.Title
	v.titleOpen = true
	v.app.refresh()
}

// titleDialog edits the title the windows and the tray icon show. An empty
// title puts the app's name back.
func (v *view) titleDialog() {
	if !v.titleOpen {
		return
	}
	m := v.msgs()
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep v.titleOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	ui.Modal(&v.titleOpen, func() {
		ui.Column().Style(style.Width(dialogWidth(380)), style.Gap(12)).Children(func() {
			ui.Text(m.WindowTitle()).Style(style.FontSize(17), style.FontWeight(700))
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.titleDraft in a *ui.Signal and pass it
			ui.TextInput(&v.titleDraft).Placeholder(appName).OnSubmit(func() {
				v.applyTitle()
			}).AutoFocus()

			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(m.Cancel()).OnClick(func() { v.titleOpen = false; v.app.refresh() })
				ui.PrimaryButton(m.Ok()).OnClick(v.applyTitle)
			})
		})
	})
}

// applyTitle saves the typed title and puts it on the main window, the
// settings window and the tray icon.
func (v *view) applyTitle() {
	v.prefs.Title = strings.TrimSpace(v.titleDraft)
	v.titleOpen = false
	savePrefs(v.prefs)
	title := v.appTitle()
	if v.app.win != nil {
		v.app.win.SetTitle(title)
	}
	if w := v.app.settingsWin; w != nil {
		w.SetTitle(locales.In(mygo.App.Locale()).Settings() + " - " + title)
	}
	v.syncTray()
	v.app.refresh()
}

// migrateHint is the migration row's description: what the row does, or what the
// last import said.
func (v *view) migrateHint(m locales.Messages) string {
	if v.migrateStatus != "" {
		return v.migrateStatus
	}
	return m.MigrateCLaunchHint()
}

// migrateCLaunch asks for a CLaunch.ini and adds its pages as new tabs. The
// system dialog blocks and the icons are read from the disk, so both run on a
// goroutine; the store is changed on the main thread, where it lives.
func (v *view) migrateCLaunch() {
	if v.app.win == nil {
		return // headless: there is no window to open the dialog on
	}
	absolute := v.app.store.Settings.AbsolutePaths
	v.migrateStatus = v.msgs().MigratingCLaunch()
	v.app.setBusy(v.migrateStatus)
	// The settings window is where the button was clicked: put the dialog over
	// it, not over the launcher behind it.
	parent := v.app.settingsWin
	if parent == nil {
		parent = v.app.win
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  parent,
			Title:   locales.SelectCLaunchIniTitle(),
			Filters: []mygo.FileFilter{{Name: locales.CLaunchIniFilter(), Extensions: []string{"ini"}}},
		})
		if err != nil || len(paths) == 0 {
			v.app.dispatch(func() {
				v.app.setBusy("")
				v.migrateStatus = ""
				v.app.refresh()
			})
			return
		}
		imp, err := importCLaunchFile(paths[0], absolute, true)
		v.app.dispatch(func() {
			v.app.setBusy("")
			if err != nil {
				v.migrateStatus = v.msgs().CLaunchImportFailed(err.Error())
				v.app.notify(v.migrateStatus)
				v.app.refresh()
				return
			}
			v.applyCLaunchImport(imp)
		})
	}()
}

// applyCLaunchImport adds the tabs an import produced, shows the first of them
// and says what came of the import. It runs on the main thread.
func (v *view) applyCLaunchImport(imp cLaunchImport) {
	first, tabs, items := v.app.addCLaunchImport(imp)
	m := v.msgs()
	switch {
	case tabs == 0:
		v.migrateStatus = m.CLaunchImportEmpty()
	case imp.Skipped > 0:
		v.migrateStatus = m.CLaunchImported(strconv.Itoa(tabs), strconv.Itoa(items)) + " · " + m.CLaunchImportSkipped(imp.Skipped)
	default:
		v.migrateStatus = m.CLaunchImported(strconv.Itoa(tabs), strconv.Itoa(items))
	}
	v.app.notify(v.migrateStatus)
	if first != "" {
		v.prefs.ActiveTab = first
		v.savePrefs()
	}
	v.app.refresh()
}

// changeTheme makes the appearance the preference asks for. The theme source
// is set outside the frame: SetSource posts to the main thread and must not run
// while one is built.
func (v *view) changeTheme(mode string) {
	v.prefs.Theme = mode
	savePrefs(v.prefs)
	if v.app.win == nil {
		return // headless: there is no theme source to change
	}
	v.app.dispatch(func() {
		v.applyTheme()
		v.updateAppIcons()
		v.app.refresh()
	})
}

// changeLanguage makes the app show the language the preference asks for. The
// language is set outside the frame, as the theme is.
func (v *view) changeLanguage(lang string) {
	v.prefs.Language = lang
	savePrefs(v.prefs)
	if v.app.win == nil {
		return // headless: there is no app locale to change
	}
	v.app.dispatch(func() {
		mygo.App.SetLocale(localeTag(lang))
		if w := v.app.settingsWin; w != nil {
			w.SetTitle(locales.In(mygo.App.Locale()).Settings() + " - " + v.appTitle())
		}
		v.app.refresh()
	})
}

// applyLanguage makes the app show the language the preference asks for at
// startup: "auto" is "" to follow the user's languages. MYGO_LOCALE (mygo dev
// -lang) keeps its choice for the run.
func (v *view) applyLanguage() {
	if os.Getenv("MYGO_LOCALE") != "" {
		return
	}
	mygo.App.SetLocale(localeTag(v.prefs.Language))
}

// localeTag is the tag of a language preference: "auto" follows the user's
// languages, which SetLocale says with "".
func localeTag(pref string) string {
	switch pref {
	case "en", "zh-Hans":
		return pref
	}
	return ""
}

// changedSettings keeps the view's own settings and redraws both windows.
func (v *view) changedSettings() {
	savePrefs(v.prefs)
	v.app.refresh()
}

// setWheelPages keeps the wheel preference and forgets the hover it was
// suppressing.
func (v *view) setWheelPages(on bool) {
	v.prefs.WheelPages = on
	v.hoverIgnoredTab = ""
	v.wheelSum = 0
	v.savePrefs()
}
