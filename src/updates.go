package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"go-launcher/locales"
)

// The updater plugin's functions, which tests swap: the plugin panics before
// useUpdater has run.
var (
	checkForUpdates    = updater.CheckForUpdates
	updateChecks       = updater.AutomaticChecks
	setUpdateChecks    = updater.SetAutomaticChecks
	updateDownloads    = updater.AutomaticDownloads
	setUpdateDownloads = updater.SetAutomaticDownloads
	lastUpdateCheck    = updater.LastCheck
	availableUpdate    = updater.AvailableVersion
	setUpdateChannel   = mygo.Updater.SetPrereleases
)

// useUpdater checks GitHub's releases for a new version soon after launch and
// then once a day, and adds the native update window. It must run before
// App.Run. channel is the saved update channel: only "beta" takes prereleases,
// so an installation that never chose it stays on official releases.
func (a *App) useUpdater(channel string) {
	mygo.Updater.SetSource(newReleaseSource())
	setUpdateChannel(channel == "beta")
	mygo.Use(updater.New(updater.Options{}))
	a.updates = true
	// A check, or an answer in the update window, changes what Settings shows.
	updater.OnChange(func() { a.refresh() })
}

// changeUpdateChannel keeps the chosen channel and applies it to the updater
// right away, so the next check reads the releases of that channel.
func (v *view) changeUpdateChannel(channel string) {
	v.prefs.UpdateChannel = channel
	setUpdateChannel(channel == "beta")
	v.changedSettings()
}

// updateStatus says what the About row shows under Updates: the version found,
// when the last check was, or that none ran.
func updateStatus(m locales.Messages) string {
	if version := availableUpdate(); version != "" {
		return m.UpdateAvailable(version)
	}
	if at := lastUpdateCheck(); !at.IsZero() {
		return m.LastChecked(at.Local().Format("2006-01-02 15:04"))
	}
	return m.NotCheckedYet()
}
