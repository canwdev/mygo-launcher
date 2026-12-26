package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"go-launcher/locales"
)

// The data and settings files are watched so edits made by hand apply to the
// running app: a change to launcher-data.json or launcher-settings.json is read
// back, compared with the fingerprint of the last write (content hash) to tell
// it from the app's own saves, and applied. Content that is not valid JSON
// keeps what the app has, and says so, so a half-finished edit is not taken as
// an empty file.
const (
	// storeWatchRetry is how long to wait before watching again, after the
	// folder went away.
	storeWatchRetry = 2 * time.Second
)

// storeFileState is the last known state of a watched file: mtime and size for
// the cheap "did not change" test, and the content hash that tells the app's
// own writes from someone else's.
type storeFileState struct {
	modTime time.Time
	size    int64
	hash    string
}

func (s storeFileState) matches(info os.FileInfo) bool {
	return !s.modTime.IsZero() && s.size == info.Size() && s.modTime.Equal(info.ModTime())
}

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type storeReloadResult int

const (
	storeReloadNone    storeReloadResult = iota // unchanged, our own write, or unreadable for now
	storeReloadApplied                          // an edit from outside was applied
	storeReloadInvalid                          // the file is not valid JSON; it was ignored
)

// syncStoreFileState records the data file as it is on disk, as the app starts.
func (a *App) syncStoreFileState() {
	data, err := os.ReadFile(filepath.Join(dataBase(), dataFile))
	if err != nil {
		return
	}
	a.fileMu.Lock()
	a.rememberStoreFile(data)
	a.fileMu.Unlock()
}

// syncSettingsFileState records the settings file as it is on disk at startup.
func (a *App) syncSettingsFileState() {
	data, err := os.ReadFile(filepath.Join(dataBase(), settingsFile))
	if err != nil {
		return
	}
	a.fileMu.Lock()
	a.rememberSettingsFile(data)
	a.fileMu.Unlock()
}

// rememberStoreFile records the fingerprint of the data bytes just written or
// read. The caller holds fileMu.
func (a *App) rememberStoreFile(data []byte) {
	a.storeFile = a.fileState(filepath.Join(dataBase(), dataFile), data)
}

// rememberSettingsFile records the fingerprint of the settings bytes just
// written or read. The caller holds fileMu.
func (a *App) rememberSettingsFile(data []byte) {
	a.prefsFile = a.fileState(filepath.Join(dataBase(), settingsFile), data)
}

func (a *App) fileState(path string, data []byte) storeFileState {
	state := storeFileState{hash: contentHash(data)}
	if info, err := os.Stat(path); err == nil {
		state.modTime = info.ModTime()
		state.size = info.Size()
	}
	return state
}

// reloadStoreIfChanged applies an edit made by hand, if the data file changed
// since the last write. It runs on the main thread, and does not redraw.
func (a *App) reloadStoreIfChanged() storeReloadResult {
	path := filepath.Join(dataBase(), dataFile)
	info, err := os.Stat(path)
	if err != nil {
		return storeReloadNone // being replaced, or gone: the next event tells
	}
	a.fileMu.Lock()
	known := a.storeFile
	a.fileMu.Unlock()
	if known.matches(info) {
		return storeReloadNone
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return storeReloadNone
	}
	hash := contentHash(data)
	info, err = os.Stat(path)
	if err != nil {
		return storeReloadNone
	}
	next := storeFileState{modTime: info.ModTime(), size: info.Size(), hash: hash}

	a.fileMu.Lock()
	defer a.fileMu.Unlock()
	if hash == a.storeFile.hash {
		// Only the timestamp or size moved: this is a write of the app's own.
		a.storeFile = next
		return storeReloadNone
	}
	store, ok := parseStore(data)
	a.storeFile = next
	if !ok {
		return storeReloadInvalid
	}
	a.applyStoreLocked(store)
	if a.win != nil {
		a.win.SetAlwaysOnTop(a.settings.AlwaysOnTop)
	}
	return storeReloadApplied
}

// reloadSettingsIfChanged applies an edit made by hand to launcher-settings.json.
func (a *App) reloadSettingsIfChanged() storeReloadResult {
	path := filepath.Join(dataBase(), settingsFile)
	info, err := os.Stat(path)
	if err != nil {
		return storeReloadNone
	}
	a.fileMu.Lock()
	known := a.prefsFile
	a.fileMu.Unlock()
	if known.matches(info) {
		return storeReloadNone
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return storeReloadNone
	}
	hash := contentHash(data)
	info, err = os.Stat(path)
	if err != nil {
		return storeReloadNone
	}
	next := storeFileState{modTime: info.ModTime(), size: info.Size(), hash: hash}

	a.fileMu.Lock()
	if hash == a.prefsFile.hash {
		a.prefsFile = next
		a.fileMu.Unlock()
		return storeReloadNone
	}
	settings, ok := parseSettings(data)
	a.prefsFile = next
	a.fileMu.Unlock()
	if !ok {
		return storeReloadInvalid
	}
	a.applySettings(settings)
	return storeReloadApplied
}

// applyStoreLocked replaces the store with one edited by hand. The file is
// authoritative for the runtime, and items it dropped are no longer tracked
// (their processes keep running, untimed and unstoppable).
func (a *App) applyStoreLocked(store AppStore) {
	stats := make(map[string]int64, len(store.Apps))
	for guid, item := range store.Apps {
		if item != nil {
			stats[guid] = item.RuntimeMs
		}
	}
	a.runtimeStats = stats
	if a.settings.AutoTime {
		for guid := range a.running {
			if store.Apps[guid] == nil {
				delete(a.running, guid)
			}
		}
	} else {
		// The file turned the timer off: stop timing at once, as the switch
		// does, without ending the processes.
		for _, p := range a.running {
			p.timed = false
		}
		a.running = map[string]*runningProc{}
		a.tick.Store(false)
	}
	a.store = store
	// The hand-edited store may have changed paths; what was missing before
	// says nothing about the new items.
	a.missing = nil
}

// applySettings replaces the settings with one edited by hand and brings the
// running app's state in step with what can change without a restart.
func (a *App) applySettings(settings Settings) {
	old := a.settings
	a.settings = settings
	if a.win != nil {
		a.win.SetAlwaysOnTop(settings.AlwaysOnTop)
		if settings.TrayOnly != old.TrayOnly {
			a.win.SetSkipTaskbar(settings.TrayOnly)
			a.win.SetMinimizable(!settings.TrayOnly)
		}
	}
	v := a.view
	if v == nil {
		return
	}
	if settings.ActiveTab != old.ActiveTab {
		if a.hasTab(settings.ActiveTab) {
			v.active.Set(settings.ActiveTab)
			if settings.ScrollView {
				v.scrollPending = settings.ActiveTab
			}
			v.centerNav = true
		} else if len(a.store.Categories) > 0 {
			a.settings.ActiveTab = a.store.Categories[0].GUID
			v.active.Set(a.settings.ActiveTab)
		}
	}
	if settings.WindowOpacity != old.WindowOpacity {
		v.applyWindowOpacity()
	}
	if settings.Theme != old.Theme && a.win != nil {
		v.applyTheme()
	}
	if settings.Language != old.Language && a.win != nil {
		mygo.App.SetLocale(localeTag(settings.Language))
	}
	if settings.Shortcut != old.Shortcut && a.win != nil {
		_ = v.applyShortcut(settings.Shortcut)
	}
	if settings.BackgroundOnClose != old.BackgroundOnClose || settings.Title != old.Title {
		v.syncTray()
	}
}

// storeFileEventMessages applies edits made to the data and settings files by
// hand and returns what to tell the user, or nothing when there was none.
func (a *App) storeFileEventMessages() []string {
	var msgs []string
	switch a.reloadSettingsIfChanged() {
	case storeReloadApplied:
		msgs = append(msgs, locales.ReloadedSettings())
	case storeReloadInvalid:
		msgs = append(msgs, locales.SettingsInvalid())
	}
	switch a.reloadStoreIfChanged() {
	case storeReloadApplied:
		msgs = append(msgs, locales.ReloadedStore())
	case storeReloadInvalid:
		msgs = append(msgs, locales.StoreInvalid())
	}
	return msgs
}

// handleStoreFileEvent applies edits from outside and tells the user. The
// watcher also sees the app's own writes; when neither file changed, there is
// nothing to redraw and the view is left alone.
func (a *App) handleStoreFileEvent() {
	msgs := a.storeFileEventMessages()
	if len(msgs) == 0 {
		return
	}
	for _, msg := range msgs {
		a.notify(msg)
	}
	a.refresh()
}

// startStoreWatcher watches the data folder for edits to the two JSON files
// made by hand. Watching the folder rather than each file catches files that
// are replaced atomically or created after the app started.
func (a *App) startStoreWatcher() {
	ctx, cancel := context.WithCancel(context.Background())
	a.watchCancel = cancel
	dir := filepath.Join(dataBase(), dataDir)
	dataName, settingsName := filepath.Base(dataFile), filepath.Base(settingsFile)
	go func() {
		for ctx.Err() == nil {
			w, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{
				Ignore: func(path string, isDir bool) bool {
					if isDir {
						return true
					}
					name := filepath.Base(filepath.FromSlash(path))
					return name != dataName && name != settingsName
				},
			})
			if err != nil {
				// The folder may not exist yet: retry until it does.
				if !sleepCtx(ctx, storeWatchRetry) {
					return
				}
				continue
			}
			for {
				if _, err := w.Next(ctx); err != nil {
					break // the folder went away or the watch was stopped
				}
				a.dispatch(func() { a.handleStoreFileEvent() })
			}
			_ = w.Close()
			if !sleepCtx(ctx, storeWatchRetry) {
				return
			}
		}
	}()
}

func (a *App) stopStoreWatcher() {
	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}
}

// sleepCtx waits for d, and reports false when ctx was canceled meanwhile.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
