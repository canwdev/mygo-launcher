package main

import (
	"github.com/egoist/mygo"
	"go-launcher/locales"
)

// The MyGo calls starting at login lives on, replaced in tests: the real ones
// read and write the user's Run entry.
var (
	setOpenAtLogin = func(on bool) error { return mygo.App.SetOpenAtLogin(on) }
	openAtLogin    = func() bool { return mygo.App.OpenAtLogin() }
)

// refreshOpenAtLogin reads whether the system will start the launcher at login.
// Task Manager can turn the entry off without the launcher knowing.
func (v *view) refreshOpenAtLogin() {
	v.openAtLogin = openAtLogin()
	v.openAtLoginOn.Set(v.openAtLogin)
}

// changeOpenAtLogin adds or removes the launcher's Run entry. A failed change
// leaves the switch as it was: the entry is unchanged, so the switch goes back
// to it rather than keeping what the user asked for.
func (v *view) changeOpenAtLogin(on bool) {
	if err := setOpenAtLogin(on); err != nil {
		v.openAtLoginOn.Set(v.openAtLogin)
		v.app.notifySettings(locales.OpenAtLoginFailed())
		return
	}
	v.openAtLogin = on
	v.openAtLoginOn.Set(on)
	v.app.refresh()
}
