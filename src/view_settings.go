package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"go-launcher/locales"
)

// relaunchApp restarts the app with the preferences it now has. A setting that
// is read once, as the drawing backend or the window's material, needs the new
// process; tests replace it, as they do the system dialogs.
var relaunchApp = func() { mygo.App.Relaunch() }

// closeSettingsWindow closes the settings window; tests replace it to see the
// Escape and Cmd+W shortcuts close it without a real window.
var closeSettingsWindow = func(w *mygo.Window) {
	if w != nil {
		w.Close()
	}
}

// openSettings shows the settings window, opening it the first time. In tests
// there is no window to open: settingsView is driven directly instead.
func (v *view) openSettings() {
	if v.app.win == nil {
		return
	}
	if w := v.app.settingsWin; w != nil {
		w.Show()
		w.Focus()
		// The window keeps the view it built the first time: the preferences it
		// shows may have changed while it was away, so opening it builds again.
		w.Update(func() {
			v.refreshOpenAtLogin()
			v.refreshSettings()
		})
		return
	}
	v.refreshOpenAtLogin()
	wOpts := mygo.WindowOptions{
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
	}
	w := mygo.NewWindow(wOpts)
	v.app.settingsWin = w
	w.OnClosed(func() {
		v.app.settingsWin = nil
		v.settingsCtx = nil
		v.shortcutRecording.Set(false)
	})
	v.updateAppIcons() // the settings window shares the app icon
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
	v.settingsCtx = c
	if v.settingsRev == nil {
		v.settingsRev = ui.NewSignal(0)
	}
	ui.Dynamic(func() { v.settingsBody() })
	// Settings actions queue toasts while no frame of this window runs; they
	// are shown here, in this window's context.
	c.Post(v.flushSettingsToasts)
}

func (v *view) settingsBody() {
	c := ui.Current()
	v.settingsRev.Get()
	v.lang = c.Locale()
	// The settings window has no material of its own, but it is a window of
	// its own: it takes the same appearance and accent as the launcher.
	p := applyPalette(v.prefs.Accent, v.prefs.Theme)
	v.pal = p
	m := v.msgs()
	// The custom accent picker edits a signal of the view and changes the main
	// window's accent while it stays open: closing it rebuilds the settings
	// window, whose well and palette now show the picked color. Opening starts
	// from the color the accent has now.
	ui.Watch(v.customAccentOpen.Get, func(open, was bool) {
		if open && !was {
			v.customAccent.Set(accentColor(v.prefs.Accent, p.dark))
		}
		if !open && was {
			v.flushAccentPreview()
			v.refreshSettings()
		}
	})
	c.Root().Style(style.Background(p.bg))
	ui.Shortcut(ui.Cmd, ui.KeyW, v.closeSettings)
	// Escape closes the settings window; a dialog or popover on top takes it
	// first, so only that child closes while it is open.
	ui.Shortcut(0, ui.KeyEscape, v.closeSettings)

	row := settingsRow(func(label, desc string, control func()) {
		ui.Row().Style(style.Padding(7, 14), style.Gap(12), style.Align(style.Center), style.MinHeight(32)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(label).Style(style.FontSize(13), style.FontWeight(500))
				if desc != "" {
					ui.Text(desc).Style(style.FontSize(11.5), style.TextColor(p.muted), style.LineHeight(1.35))
				}
			})
			control()
		})
	})
	group := settingsGroup(func(title string, rows func()) {
		if title != "" {
			ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.muted), style.Margin(14, 4, 4, 4))
		}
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

	content := func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			ui.Column().Style(style.Width(settingsSidebarWidth), style.NoShrink(true), style.Padding(12, 12, 14, 12), style.Gap(2), style.Background(p.sidebar)).Children(func() {
				for _, sec := range sections {
					v.settingsNavItem(p, sec, sec.id == current.id)
				}
			})
			ui.Box().Style(style.Width(1), style.NoShrink(true), style.Background(p.hairline))
			ui.ScrollView().Key("settings-page-"+current.id).TrackScroll(v.settingsScrollOf(current.id)).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20, 28, 28, 28), style.Gap(6)).Children(func() {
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
	}
	// The settings window keeps the system title bar always: only the main
	// window follows the custom-window-frame preference.
	content()
	c.Root().DrawOver(nil)
	v.titleDialog()
}

// closeSettings closes the settings window.
func (v *view) closeSettings() {
	closeSettingsWindow(v.app.settingsWin)
}

// settingsScrollOf is where a settings page is scrolled to, kept for the life of
// the view: the page builds again whenever anything it shows changes — a switch,
// the title dialog, the page itself — and a fresh list would put it back at the
// top under the user.
func (v *view) settingsScrollOf(id string) *ui.ScrollState {
	st := v.settingsScroll[id]
	if st == nil {
		st = ui.NewScrollState()
		v.settingsScroll[id] = st
	}
	return st
}

// settingsNavItem is a page in the settings sidebar; clicking it shows that
// page.
func (v *view) settingsNavItem(p palette, sec settingsSection, selected bool) {
	var navStyle = []style.Attr{
		style.Height(32), style.Padding(0, 9, 0, 9), style.Gap(9), style.Radius(8),
		style.Align(style.Center), style.Justify(style.Start),
		style.Hover(style.Background(p.hover)),
	}
	if selected {
		navStyle = append(navStyle, style.Background(p.press))
	}
	b := ui.ButtonBase().Style(navStyle...).Key("settings-nav-" + sec.id).FocusRing(false).Label(sec.title)
	color := p.muted
	if selected {
		color = p.accent
	}
	b.Children(func() {
		ui.Icon(sec.icon).Style(style.Width(15), style.Height(15), style.TextColor(color))
		ui.Text(sec.title).Style(style.FontSize(13), style.FontWeight(500), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
	})
	b.OnClick(func() {
		v.settingsPage = sec.id
		if v.app.settingsWin != nil {
			v.app.settingsWin.Update(v.refreshSettings)
		} else {
			v.refreshSettings()
		}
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
			selected := ui.NewSignal(choice)
			ui.Select(selected, []string{chinese, english}).Label(m.Language()).OnChange(func() {
				lang := "en"
				if selected.Peek() == chinese {
					lang = "zh-Hans"
				}
				v.changeLanguage(lang)
			})
		})
		row(m.Theme(), "", func() {
			modes := []string{"auto", "light", "dark"}
			i := 0
			for k, mode := range modes {
				if mode == v.prefs.Theme {
					i = k
				}
			}
			segmented(i, func(k int) { v.changeTheme(modes[k]) }, m.System(), m.Light(), m.Dark())
		})
		row(m.AccentColor(), "MyGo!!!!!", func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				for _, a := range accentPresets {
					color := a.light
					if p.dark {
						color = a.dark
					}
					sw := ui.ButtonBase().Style(style.Width(20), style.Height(20), style.Radius(10), style.Background(color)).
						Label(a.label).Tooltip(a.label).FocusRing(false)
					chosen := v.prefs.Accent == a.id || v.prefs.Accent == "" && a.id == defaultAccent
					if chosen {
						sw.Style(style.BorderWidth(2), style.BorderColor(p.text))
					} else {
						sw.Style(style.Hover(style.BorderWidth(2), style.BorderColor(p.faint)))
					}
					sw.OnClick(func() {
						v.prefs.Accent = a.id
						// The accent is the theme's now: both windows build
						// again, and each takes it as its theme.
						v.changedSettings()
						v.scheduleAppIconUpdate()
					})
				}
				// The custom accent is the accent in use with an edit icon on
				// it: it opens the color picker, which starts from that color.
				custom := accentColor(v.prefs.Accent, p.dark)
				well := ui.ButtonBase().Style(
					style.Width(20), style.Height(20), style.Radius(10),
					style.Background(custom),
					style.Hover(style.Background(custom.Mix(style.RGB(255, 255, 255), 0.18))),
				).Label(m.CustomAccent()).Tooltip(m.CustomAccent()).FocusRing(false)
				well.OnClick(func() {
					v.customAccentOpen.Set(!v.customAccentOpen.Peek())
				})
				well.Children(func() {
					ui.Icon(iconEdit).Style(style.Width(11), style.Height(11), style.TextColor(accentText(custom)))
				})
				ui.Popover(well, v.customAccentOpen, func(panel ui.Element) {
					ui.ColorPicker(v.customAccent).OnChange(func() {
						v.prefs.Accent = hexColor(v.customAccent.Peek())
						v.accentChanged()
					})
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
			segmented(i, func(k int) {
				v.prefs.WindowMaterial = materials[k]
				v.savePrefs()
				// The window is created with its material, so the new one
				// needs a fresh window: the app restarts itself.
				relaunchApp()
			}, m.MaterialNone(), m.MaterialMica(), m.MaterialAcrylic())
		})
		row(m.CustomWindowFrame(), "", func() {
			switchTo(&v.prefs.CustomWindowFrame, m.ToggleCustomWindowFrame(), func() {
				v.changedSettings()
				// The window is created with its frame, so the new one needs
				// a fresh process: the app restarts itself.
				relaunchApp()
			})
		})
		// The window's own opacity comes first: it fades everything, the
		// picture below included, and needs no picture to say something.
		row(m.WindowOpacity(), "", func() {
			value := windowTransparency(v.prefs.WindowOpacity)
			slider := sliderTo(&value, 0, 1-minWindowOpacity, m.WindowOpacity(), func(f float64) {
				v.setWindowOpacity(windowOpacityFrom(value))
			})
			slider.Key("window-opacity").Style(style.Width(150))
		})
		row(m.Background(), "", func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Button(m.ChooseBackground()).OnClick(func() {
					v.chooseBackground()
				})
				// The clear button shows only with a picture; picking or
				// clearing one refreshes the settings, so Show is enough.
				ui.Show(func() bool { return v.prefs.Background != "" }, func() {
					ui.Button(m.Clear()).OnClick(func() {
						v.clearBackground()
					})
				})
			})
		})
		// The picture's opacity only says something once there is a picture.
		ui.Show(func() bool { return v.prefs.Background != "" }, func() {
			row(m.BackgroundOpacity(), "", func() {
				value := v.prefs.BackgroundOpacity
				slider := sliderTo(&value, 0.05, 0.9, m.BackgroundOpacity(), v.setBackgroundOpacity)
				slider.Key("background-opacity").Style(style.Width(150))
			})
		})
	})
	// The launcher's own marks: the grid's icons, the icon it shows in the
	// system, and the title of its window.
	group(m.Custom(), func() {
		row(m.ScrollView(), "", func() {
			switchTo(&v.prefs.ScrollView, m.ToggleScrollView(), func() {
				v.setScrollView(v.prefs.ScrollView)
			})
		})
		row(m.IconSize(), "", func() {
			sizes := []string{"small", "medium", "large"}
			i := 1
			for k, size := range sizes {
				if size == v.prefs.IconSize {
					i = k
				}
			}
			segmented(i, func(k int) {
				v.prefs.IconSize = sizes[k]
				v.changedSettings()
			}, m.Small(), m.Medium(), m.Large())
		})
		row(m.ItemNameFit(), "", func() {
			switchTo(&v.prefs.ItemNameFit, m.ToggleItemNameFit(), func() {
				v.changedSettings()
			})
		})
		row(m.ShowFab(), "", func() {
			switchTo(&v.prefs.ShowFab, m.ToggleShowFab(), func() {
				v.changedSettings()
			})
		})
		row(m.ProgramIcon(), "", func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				if icon := v.aboutIconImage(); icon != nil {
					ui.Image(func() ui.ImageSource { return icon }).Fit(ui.Contain).Style(style.Width(22), style.Height(22))
				}
				iconButton(iconGrid, 16, p.muted, m.SystemIcon()).
					Tooltip(m.SystemIcon()).OnClick(func() {
					v.chooseAppIconFromShell()
				})
				ui.Button(m.ChooseIcon()).OnClick(func() {
					v.chooseAppIcon()
				})
				// With an icon chosen the row offers to drop it; choosing or
				// clearing refreshes the settings, so Show is enough.
				ui.Show(func() bool { return v.prefs.AppIcon != "" }, func() {
					ui.Button(m.Clear()).OnClick(func() {
						v.clearAppIcon()
					})
				})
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
			// The switch reads the view's signal, which refreshOpenAtLogin
			// fills and a refused change puts back. Its words are its
			// accessible name alone: the row already says them.
			switchOn(v.openAtLoginOn, m.ToggleOpenAtLogin()).OnChange(func() {
				v.changeOpenAtLogin(v.openAtLoginOn.Peek())
			})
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
			segmented(i, func(k int) {
				v.prefs.WindowPosition = places[k]
				v.changedSettings()
			}, m.LastPosition(), m.AtCursor(), m.ScreenCenter())
		})
		row(m.AlwaysOnTop(), "", func() {
			switchTo(&s.AlwaysOnTop, m.ToggleAlwaysOnTop(), func() {
				v.app.setAlwaysOnTop(s.AlwaysOnTop)
			})
		})
	})
	group(m.Actions(), func() {
		row(m.AutoHide(), "", func() {
			switchTo(&s.AutoHide, m.ToggleAutoHide(), func() {
				v.app.saveSettings()
			})
		})
		row(m.WheelPages(), m.WheelPagesHint(), func() {
			switchTo(&v.prefs.WheelPages, m.ToggleWheelPages(), func() {
				v.setWheelPages(v.prefs.WheelPages)
			})
		})
		row(m.AutoTiming(), m.AutoTimingHint(), func() {
			switchTo(&s.AutoTime, m.ToggleAutoTiming(), func() {
				if !s.AutoTime {
					// Everything the timer did stops at once: its dialog,
					// the tracked processes and the redraws that counted.
					v.runtimeOpen.Set(false)
					v.app.stopTiming()
				}
				v.app.saveSettings()
			})
		})
	})
	group(m.BackgroundAndPerformance(), func() {
		row(m.GpuDrawing(), m.GpuDrawingHint(), func() {
			switchTo(&v.prefs.GPU, m.ToggleGpuDrawing(), func() {
				v.changedSettings()
				// The backend is picked before the window opens, so the new
				// one needs a fresh process: the app restarts itself.
				relaunchApp()
			})
		})
		row(m.BackgroundOnClose(), "", func() {
			switchTo(&s.BackgroundOnClose, m.ToggleBackgroundOnClose(), func() {
				v.setBackgroundOnClose(s.BackgroundOnClose)
			})
		})
		row(m.TrayOnly(), "", func() {
			sw := switchTo(&v.prefs.TrayOnly, m.ToggleTrayOnly(), func() {
				v.setTrayOnly(v.prefs.TrayOnly)
			})
			sw.Disabled(!s.BackgroundOnClose)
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
			switchTo(&s.AbsolutePaths, m.ToggleAbsolutePaths(), func() {
				v.app.saveSettings()
			})
		})
		row(m.ConvertAllPaths(), "", func() {
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.Button(m.ToAbsolute()).Disabled(v.dataBusy).OnClick(func() {
					v.convertPaths(true)
				})
				ui.Button(m.ToRelative()).Disabled(v.dataBusy).OnClick(func() {
					v.convertPaths(false)
				})
			})
		})
	})
	group(m.Data(), func() {
		row(m.Refresh(), m.RefreshHint(), func() {
			ui.Button(m.Refresh()).Disabled(v.dataBusy).OnClick(func() {
				v.refreshData()
			})
		})
		row(m.DataDirectory(), filepath.Join(dataBase(), dataDir), func() {
			ui.Button(m.RevealInFolder()).OnClick(func() {
				v.app.openDataDir()
			})
		})
		row(m.Icons(), m.IconsHint(), func() {
			ui.Button(m.UpdateIcons()).Disabled(v.dataBusy).OnClick(func() {
				v.batchUpdateIcons()
			})
		})
		row(m.CheckAvailability(), m.CheckAvailabilityHint(), func() {
			ui.Button(m.CheckAvailability()).Disabled(v.dataBusy).OnClick(func() {
				v.checkAvailability()
			})
		})
		row(m.MigrateCLaunch(), v.migrateHint(m), func() {
			ui.Button(m.ChooseCLaunchIni()).Disabled(v.dataBusy).OnClick(func() {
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
			if icon := v.aboutIconImage(); icon != nil {
				ui.Image(func() ui.ImageSource { return icon }).Fit(ui.Contain).Style(style.Width(28), style.Height(28))
			}
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(appName).Style(style.FontSize(13), style.FontWeight(500))
				ui.Text(m.Version(appVersion)).Style(style.FontSize(11.5), style.TextColor(p.muted), style.LineHeight(1.35))
			})
			ui.Button(m.Github()).OnClick(func() {
				mygo.Shell.OpenExternal("https://github.com/canwdev/mygo-launcher")
			})
		})
		if v.app.updates {
			row(m.UpdateChannel(), "", func() {
				channels := []string{"stable", "beta"}
				i := 0
				if v.prefs.UpdateChannel == "beta" {
					i = 1
				}
				segmented(i, func(k int) {
					v.changeUpdateChannel(channels[k])
				}, m.UpdateStable(), m.UpdateBeta())
			})
			row(m.AutoCheckUpdates(), m.AutoCheckUpdatesHint(), func() {
				switchFunc(updateChecks, m.ToggleAutoCheckUpdates(), setUpdateChecks)
			})
			row(m.AutoDownloadUpdates(), "", func() {
				sw := switchFunc(updateDownloads, m.ToggleAutoDownloadUpdates(), setUpdateDownloads)
				sw.Disabled(!updateChecks())
			})
			row(m.Updates(), updateStatus(m), func() {
				ui.Button(m.CheckForUpdates()).OnClick(func() {
					checkForUpdates()
				})
			})
		}
		ui.Row().Style(style.Padding(8, 14), style.Gap(8), style.Justify(style.End), style.MinHeight(42)).Children(func() {
			ui.Text("mygo v"+mygo.Version).Style(style.Grow(1), style.FontSize(11.5), style.TextColor(p.muted), style.LineHeight(1.35))
			if mygo.IsDev() {
				ui.Button("crash").OnClick(func() {
					simulateCrash()
				})
			}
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
	v.titleDraft.Set(v.prefs.Title)
	v.titleOpen.Set(true)
}

// titleDialog edits the title the windows and the tray icon show. An empty
// title puts the app's name back.
func (v *view) titleDialog() {
	v.modal(v.titleOpen, func() {
		m := v.msgs()
		ui.Column().Style(style.Width(dialogWidth(380)), style.Gap(12)).Children(func() {
			ui.Text(m.WindowTitle()).Style(style.FontSize(17), style.FontWeight(700))
			ui.TextInput(v.titleDraft).Placeholder(appName).OnSubmit(func() {
				v.applyTitle()
			}).AutoFocus().Label(m.WindowTitle())

			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button(m.Cancel()).OnClick(func() { v.titleOpen.Set(false) })
				ui.PrimaryButton(m.Ok()).OnClick(v.applyTitle)
			})
		})
	})
}

// applyTitle saves the typed title and puts it on the main window, the
// settings window and the tray icon.
func (v *view) applyTitle() {
	v.prefs.Title = strings.TrimSpace(v.titleDraft.Peek())
	v.titleOpen.Set(false)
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
	if !v.beginDataAction() {
		return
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
				v.endDataAction()
				v.app.setBusy("")
				v.migrateStatus = ""
				v.app.refresh()
			})
			return
		}
		imp, err := importCLaunchFile(paths[0], absolute, true)
		v.app.dispatch(func() {
			v.endDataAction()
			v.app.setBusy("")
			if err != nil {
				v.migrateStatus = v.msgs().CLaunchImportFailed(err.Error())
				v.app.notifySettings(v.migrateStatus)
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
	v.app.notifySettings(v.migrateStatus)
	if first != "" {
		v.setActive(first)
		v.savePrefs()
	}
	v.app.refresh()
}

// changeTheme makes the appearance the preference asks for. The theme source
// is set outside the frame: SetSource posts to the main thread and must not run
// while one is built. What the windows draw follows in their own build, which
// takes the light or dark theme of the accent (applyPalette).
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

// accentPreviewDelay is how long the accent picker rests before its color is
// written and shown in the main window. A drag changes the color every pointer
// move; rebuilding the main window and writing the file on each would stall
// the drag, so the work waits until the pointer and keys settle.
const accentPreviewDelay = 160 * time.Millisecond

// accentChanged queues the picked accent to be saved and shown once the picker
// settles. It touches neither the settings window (whose picker stays under
// the pointer) nor disk on each move.
func (v *view) accentChanged() {
	v.accentDirty = true
	if v.accentCancel != nil {
		v.accentCancel()
		v.accentCancel = nil
	}
	ctx := v.settingsCtx
	if ctx == nil {
		ctx = v.ctx
	}
	if ctx == nil {
		v.applyAccentPreview()
		return
	}
	v.accentCancel = ctx.After(accentPreviewDelay, func() {
		v.accentCancel = nil
		v.applyAccentPreview()
	})
}

// applyAccentPreview writes the pending accent and rebuilds the main window to
// show it; the settings window is rebuilt separately when the picker closes.
func (v *view) applyAccentPreview() {
	if !v.accentDirty {
		return
	}
	v.accentDirty = false
	v.savePrefs()
	v.app.refreshMain()
	v.scheduleAppIconUpdate()
}

// flushAccentPreview applies a pending picked accent at once, as when the
// picker closes.
func (v *view) flushAccentPreview() {
	if v.accentCancel != nil {
		v.accentCancel()
		v.accentCancel = nil
	}
	v.applyAccentPreview()
}

// setWheelPages keeps the wheel preference and forgets the hover it was
// suppressing.
func (v *view) setWheelPages(on bool) {
	v.prefs.WheelPages = on
	v.hoverIgnoredTab = ""
	v.wheelSum = 0
	v.savePrefs()
}
