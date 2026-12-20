package main

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo"

	"go-launcher/locales"
)

// syncTray shows the tray icon while the app keeps running in the background,
// and takes it away otherwise. Its menu follows the app's language.
func (v *view) syncTray() {
	if v.app.win == nil {
		return // tests: there is no app to add a tray icon to
	}
	if !v.app.store.Settings.BackgroundOnClose {
		v.destroyTray()
		return
	}
	tip := v.appTitle()
	if v.tray == nil {
		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:      "main",
			Icon:    v.trayIcon(),
			ToolTip: tip,
		})
		if err != nil {
			v.app.notifyErr(err)
			return
		}
		v.tray = tray
		// A click brings the window back where the settings say; a right
		// click builds the menu for that popup only, so it never goes stale
		// and costs nothing until it is opened.
		tray.OnClick(v.showMainAtPreference)
		if runtime.GOOS == "linux" {
			// AppIndicator only shows menus and tells nothing of clicks.
			tray.SetMenu(v.trayMenu())
		} else {
			tray.OnRightClick(v.popupTrayMenu)
		}
		return
	}
	v.tray.SetToolTip(tip)
	if runtime.GOOS == "linux" {
		v.tray.SetMenu(v.trayMenu())
	}
}

// popupTrayMenu builds the tray menu from the current store and shows it for
// the right click that asked for it. MyGo's menus have no lazy submenus, so
// the menu is still built whole when opened, but it is not kept or rebuilt
// between opens.
func (v *view) popupTrayMenu() {
	if v.tray == nil {
		return
	}
	v.tray.SetMenu(v.trayMenu())
	defer v.tray.SetMenu(nil)
	v.tray.PopUpMenu()
}

// destroyTray removes the icon, if there is one.
func (v *view) destroyTray() {
	if v.tray != nil {
		v.tray.Destroy()
		v.tray = nil
	}
}

// trayMenu is the menu of the tray icon: the main window, the settings window,
// one "Launch" submenu holding every page with its items, and quitting.
func (v *view) trayMenu() *mygo.Menu {
	return v.trayMenuFor(locales.In(mygo.App.Locale()))
}

// trayMenuFor builds the tray menu in the given language.
func (v *view) trayMenuFor(m locales.Messages) *mygo.Menu {
	items := []*mygo.MenuItem{
		{Label: m.OpenMain(), Accelerator: v.prefs.Shortcut, Click: func(*mygo.MenuItem, *mygo.Window) { v.showMainAtPreference() }},
		{Label: m.Settings(), Click: func(*mygo.MenuItem, *mygo.Window) { v.openSettings() }},
	}
	if launch := v.trayLaunchItemsMenu(m); launch != nil {
		items = append(items, mygo.Separator(), launch)
	}
	items = append(items, mygo.Separator(), &mygo.MenuItem{
		Label: m.Exit(), Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() },
	})
	return mygo.NewMenu(items)
}

// trayLaunchItemsMenu is the one submenu that holds the pages: each page is a
// submenu of its items, and choosing an item launches just that item. Empty
// pages and the parent submenu when nothing is launchable are left out.
func (v *view) trayLaunchItemsMenu(m locales.Messages) *mygo.MenuItem {
	var tabs []*mygo.MenuItem
	for i := range v.app.store.Categories {
		tab := &v.app.store.Categories[i]
		var entries []*mygo.MenuItem
		for _, slot := range tab.Slots {
			if slot == nil {
				continue
			}
			item := v.app.item(*slot)
			if item == nil {
				continue
			}
			label := strings.TrimSpace(item.Name)
			if label == "" && item.Path != "" && !isShellTarget(item.Path) {
				label = defaultTitle(item.Path)
			}
			if label == "" {
				continue
			}
			guid := item.GUID
			entries = append(entries, &mygo.MenuItem{
				Label: label,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					v.later(func() { v.runItem(guid) })
				},
			})
		}
		if len(entries) == 0 {
			continue
		}
		name := strings.TrimSpace(tab.Name)
		if name == "" {
			name = m.UntitledTabName()
		}
		tabs = append(tabs, &mygo.MenuItem{Label: name, Submenu: entries})
	}
	if len(tabs) == 0 {
		return nil
	}
	label := m.TrayLaunchItems()
	if title := strings.TrimSpace(v.prefs.Title); title != "" {
		label = title
	}
	return &mygo.MenuItem{Label: label, Submenu: tabs}
}

// showMain shows the main window where it was left, for when the background
// setting turns off and the hidden window needs an entrance. A minimized window
// is restored first: Show alone would leave it minimized.
func (v *view) showMain() {
	if v.app.win == nil {
		return
	}
	v.app.win.Restore()
	v.app.win.Show()
}

// handleClose hides the main window in the tray while the app is set to keep
// running in the background. Otherwise closing it quits: the settings window
// and any tray icon left over from an earlier setting go with it, so nothing
// keeps the app alive.
func (v *view) handleClose(e *mygo.CloseEvent) {
	if !v.app.keepInBackground() {
		v.destroyTray()
		if v.app.settingsWin != nil {
			v.app.settingsWin.Close()
		}
		return
	}
	e.PreventDefault()
	v.app.hideWindow()
}

// keepInBackground reports whether closing the main window should hide it in
// the tray rather than quit the app.
func (a *App) keepInBackground() bool {
	return a.store.Settings.BackgroundOnClose && !a.quitting
}

// hideWindow hides the main window, if there is one.
func (a *App) hideWindow() {
	if a.win != nil {
		a.win.Hide()
		// As on minimize: the sweep runs beside the window rather than
		// holding up the frame that hides it.
		go releaseMemory()
	}
}

// setBackgroundOnClose applies the setting: the tray icon follows it, and
// turning it off brings a hidden window back, since nothing would bring it
// back once the tray is gone. The tray-only mode goes first: without the
// background setting there is no tray to open its window from.
func (v *view) setBackgroundOnClose(on bool) {
	v.app.store.Settings.BackgroundOnClose = on
	v.app.saveSettings()
	if !on && v.prefs.TrayOnly {
		v.setTrayOnly(false)
	}
	v.syncTray()
	if !on && v.app.win != nil && !v.app.win.IsVisible() {
		v.showMainAtPreference()
	}
}

// setTrayOnly applies the tray-only mode: the window leaves the taskbar and
// cannot be minimized, so the tray icon or the shortcut alone opens it again.
// It needs running in the background, since closing would otherwise leave no
// way back to it.
func (v *view) setTrayOnly(on bool) {
	if on && !v.app.store.Settings.BackgroundOnClose {
		return
	}
	v.prefs.TrayOnly = on
	v.savePrefs()
	if w := v.app.win; w != nil {
		w.SetSkipTaskbar(on)
		w.SetMinimizable(!on)
	}
}
