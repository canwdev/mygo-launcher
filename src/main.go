package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"go-launcher/locales"
)

// Window geometry of the first launch, before any state was kept: wide enough
// for the item dialog's fields to fit without scrolling.
const (
	// appName is the app's name: the default title of its windows and its
	// name in menus.
	appName = "MyGo Launcher"

	defaultWindowWidth  = 720
	defaultWindowHeight = 520
)

func main() {
	opts := parseLaunchArgs(os.Args[1:])
	// The system passes its login flag on the command line; MyGo strips it from
	// os.Args before main runs and reports it here.
	atLogin := mygo.App.WasOpenedAtLogin()
	silent := opts.silent || atLogin

	// Where the store, the icon cache and the window's preferences live: in
	// the user's folder for an installed copy, beside the executable for a
	// portable one. Everything below reads the data.
	prepareDataBase()
	migrateLegacyStorage()
	prefs := loadPrefs()

	// The renderer is chosen when the window opens: draw with the graphics card
	// unless the GPU drawing preference, on by default, asks for memory to keep
	// the footprint low. MYGO_GPU still overrides the preference for
	// development.
	if os.Getenv("MYGO_GPU") == "" {
		if prefs.GPU {
			_ = os.Setenv("MYGO_GPU", "1")
		} else {
			_ = os.Setenv("MYGO_GPU", "0")
		}
	}

	// Single-instance guard, scoped per install directory: a second copy from
	// the same directory is refused (and focuses the existing window), while
	// copies in different install directories may run simultaneously.
	key := installKey()
	if ok, err := acquireSingleton(key); err != nil {
		log.Fatalf("single-instance check failed: %v", err)
	} else if !ok {
		// A silent launch, and one at login, leaves the running copy alone;
		// any other second launch brings its window to the place --position
		// names, the pointer otherwise.
		if !silent {
			activateExistingInstance(existingInstanceOpts(opts))
		}
		return
	}
	defer releaseSingleton()

	app := NewApp()
	app.useUpdater(prefs.UpdateChannel)

	mygo.App.SetName(appName)
	mygo.App.SetVersion(appVersion)
	// The window's geometry is kept beside the store, in mygo-launcher-data,
	// rather than in MyGo's own file in the user's config folder.
	mygo.App.SetWindowStateStore(windowStateStore{})

	var stopHangWatch func()
	mygo.App.WhenReady(func() {
		_ = installCrashLog()
		stopHangWatch = startHangWatch()
		v := newView(app)
		v.applyTheme()
		v.applyLanguage()
		mygo.App.OnLocaleChanged(func(locale string) {
			if app.settingsWin != nil {
				app.settingsWin.SetTitle(locales.In(locale).Settings() + " - " + v.appTitle())
			}
			v.syncTray() // the tray's menu says its items in the new language
			app.refresh()
		})
		// A quit, from the tray or the system, closes the window instead of
		// hiding it in the tray; the tray goes with the app.
		// The system's appearance picks the lighter or darker accent color,
		// so the icons follow it while the theme follows the system.
		mygo.Theme.OnUpdated(func() {
			if v.prefs.Theme == "auto" && !v.app.quitting {
				v.app.dispatch(v.updateAppIcons)
			}
		})
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { app.quitting = true })
		mygo.App.OnQuit(func() {
			v.destroyTray()
			discardEmptyCrashLog()
		})
		// Where this launch opens: --position, or the place the preference names.
		place := v.startupPlace(opts)
		// A silent launch, at login or by --silent, stays in the background.
		startup := startupWindowFor(silent, place)
		winOpts := mygo.WindowOptions{
			Title:     v.appTitle(),
			Width:     defaultWindowWidth,
			Height:    defaultWindowHeight,
			MinWidth:  420,
			MinHeight: 300,
			// What the window paints until its first frame: without it the
			// system's white shows for as long as the view takes to build,
			// which reads as a white screen at startup. A window with a
			// material behind it paints the material instead.
			BackgroundColor: windowBackgroundColor(*v.prefs),
			// A remembered size, position and maximized state are applied on
			// top of these, from window-state.json.
			StateKey: windowStateKey,
			// The store's always-on-top setting applies from the first frame.
			AlwaysOnTop: app.settings.AlwaysOnTop,
			// A silent start keeps it hidden; a window opening anywhere but
			// its saved position opens once it has its place, without a flash
			// at the old one.
			Hidden: startup.hidden,
			// A material draws behind the window, which is transparent for
			// it; the view lets it through its panes. Without one the window
			// stays opaque.
			Transparent: v.prefs.WindowMaterial != "",
			Vibrancy:    windowMaterial(v.prefs.WindowMaterial),
			Content:     ui.View(v.view),
			// The tray-only mode: no taskbar button and no minimize, so the
			// window is reached from the tray or the shortcut alone.
			SkipTaskbar:     v.prefs.TrayOnly,
			DisableMinimize: v.prefs.TrayOnly,
		}
		applyWindowFrame(&winOpts, v.prefs.CustomWindowFrame, headerHeight)
		win := mygo.NewWindow(winOpts)
		// With a material behind a self-drawn title bar, Windows would paint its
		// own caption buttons through the transparent header; hide them while
		// keeping the material over the whole window.
		hideNativeCaptionButtons(win, winOpts.HideWindowButtons, v.prefs.WindowMaterial)

		// The view builds after NewWindow returned, on the main loop's next
		// turn, so both hold the window by then.
		app.win, v.win = win, win
		v.updateAppIcons()
		// The window paints at this opacity from its first frame.
		v.applyWindowOpacity()

		win.OnClose(func(e *mygo.CloseEvent) { v.handleClose(e) })
		win.OnFileDrop(func(e *mygo.FileDropEvent) {
			app.addPaths(e.Paths, v.prefs.ActiveTab)
		})
		// MyGo fires OnReadyToShow even for a window created Hidden, so a
		// silent launch must not register it: showing there would pop the
		// window it keeps in the background.
		if startup.showAt != "" {
			win.OnReadyToShow(func() { v.showMainAt(startup.showAt) })
		}
		v.syncTray()
		v.registerSavedShortcut()

		app.startClock()
		app.startSpecialPoll()
		app.startStoreWatcher()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if stopHangWatch != nil {
		stopHangWatch()
	}

	app.stopStoreWatcher()
}
