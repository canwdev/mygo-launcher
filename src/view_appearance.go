package main

// chooseAppIcon asks for a program icon, takes it into the custom folder and
// shows it everywhere the app's icon appears. The system dialog blocks, so it
// runs on a goroutine; the result comes back on the main thread.
func (v *view) chooseAppIcon() {
	go func() {
		path := v.app.pickAppIcon("")
		if path == "" {
			return
		}
		icon, err := v.app.customIcon(path, 0)
		v.app.dispatch(func() {
			if err != nil {
				v.app.notifySettings(err.Error())
				return
			}
			v.setAppIcon(icon)
		})
	}()
}

// chooseAppIconFromShell takes an icon from the shell's own picker, which
// returns the file and the index together, and shows it everywhere.
func (v *view) chooseAppIconFromShell() {
	take := func() {
		path, index, ok := showIconPicker(v.app.settingsWin, "", 0)
		if !ok {
			return
		}
		icon, err := v.app.customIcon(path, index)
		v.app.dispatch(func() {
			if err != nil {
				v.app.notifySettings(err.Error())
				return
			}
			v.setAppIcon(icon)
		})
	}
	if v.app.win == nil {
		take() // a test: no window to block, and no dialog either
		return
	}
	go take()
}

func (v *view) setAppIcon(icon string) {
	v.prefs.AppIcon = icon
	v.updateAppIcons()
	v.saveAppearancePrefs()
}

// clearAppIcon goes back to the icon drawn from the accent color, and drops
// the file no longer used.
func (v *view) clearAppIcon() {
	if v.prefs.AppIcon == "" {
		return
	}
	v.prefs.AppIcon = ""
	v.updateAppIcons()
	v.saveAppearancePrefs()
}

// chooseBackground asks for a picture, keeps a normalized copy in the custom
// folder, and shows it behind the main window.
func (v *view) chooseBackground() {
	go func() {
		path := v.app.pickBackground("")
		if path == "" {
			return
		}
		stored, err := v.app.customBackground(path)
		v.app.dispatch(func() {
			if err != nil {
				v.app.notifySettings(err.Error())
				return
			}
			v.setBackground(stored)
		})
	}()
}

func (v *view) setBackground(stored string) {
	v.prefs.Background = stored
	v.bgImageKey, v.bgImage = "", nil
	v.saveAppearancePrefs()
}

func (v *view) clearBackground() {
	if v.prefs.Background == "" {
		return
	}
	v.prefs.Background = ""
	v.bgImageKey, v.bgImage = "", nil
	v.saveAppearancePrefs()
}

// saveAppearancePrefs writes the preferences and asks for one rebuild of both
// windows through App.refresh. Writing structRev directly from the settings
// window's handler would rebuild the main window inside that handler's
// reactive flush, and pruning the old picture before the rebuild could delete
// a file the frame still holds. Pruning follows on a later main-thread turn.
func (v *view) saveAppearancePrefs() {
	savePrefs(v.prefs)
	v.app.refresh()
	v.app.dispatch(v.app.pruneIcons)
}
