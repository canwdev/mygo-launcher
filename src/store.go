package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"go-launcher/locales"
)

// The launcher keeps its data in a folder of its own: the store, the icon cache
// and the window's settings. The names are part of the on-disk format, and the
// folder is what "Open data directory…" shows. It sits in dataBase: beside the
// executable's working directory for a portable copy, in the user's local
// application data for an installed one.
const (
	dataDir        = "mygo-launcher-data"
	saveFile       = dataDir + "/go-launcher-data.json"
	iconsDir       = dataDir + "/cached-icons"
	customIconsDir = dataDir + "/custom-icons"
	uiStateFile    = dataDir + "/ui-state.json"
)

// storeVersion is the format version of saveFile, kept in its "version" field.
// It is written on every save; a file without it comes from before the field
// existed. Raise it when a field changes meaning or goes away, and migrate the
// older versions in parseStore.
const storeVersion = 1

// absBase is the directory stored paths are relative to, and dataBase the
// folder holding mygo-launcher-data.
var absBase, _ = filepath.Abs(".")

// AppItem is one entry of the launcher: a program, a file or a folder.
type AppItem struct {
	GUID       string `json:"guid"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Icon       string `json:"icon,omitempty"`
	RuntimeMs  int64  `json:"runtime_ms,omitempty"`
	Args       string `json:"args,omitempty"`
	WorkingDir string `json:"working_dir,omitempty"`
	// RunAsAdmin comes from the "Run as administrator" check box of the item
	// dialog: true launches it elevated every time (ShellExecuteEx's "runas"
	// verb on Windows, so the system asks for UAC), false only falls back to
	// "runas" when the program itself needs elevation.
	RunAsAdmin bool `json:"run_as_admin,omitempty"`
	// Link is the shortcut the item was added from, kept to draw the
	// shortcut's icon; empty for an item added from its target directly.
	Link string `json:"link,omitempty"`
}

// CategoryNode is a tab: a row of slots, nil being an empty cell.
type CategoryNode struct {
	GUID  string    `json:"guid"`
	Name  string    `json:"name"`
	Slots []*string `json:"slots"`
}

type Settings struct {
	AbsolutePaths bool `json:"absolute_paths"`
	// AutoTime shows and accumulates an item's runtime while its process runs.
	// With it off the runtime is hidden and the clock never moves: the item
	// still starts and stops.
	AutoTime bool `json:"auto_time"`
	// AutoHide minimizes the launcher when an item is launched. It is the
	// master switch of the window hiding: with it off nothing is minimized at
	// all, and nothing brings the window back either way.
	AutoHide bool `json:"auto_hide"`
	// AlwaysOnTop keeps the window above the others (the app menu's "Always on
	// top"), restored at startup and applied as it is toggled.
	AlwaysOnTop bool `json:"always_on_top"`
	// BackgroundOnClose hides the window in the tray instead of quitting when
	// it is closed, and keeps the tray icon shown.
	BackgroundOnClose bool `json:"background_on_close"`
}

type AppStore struct {
	// Version is the format the file is written in, storeVersion for a file
	// the app writes itself; 0 for one from before the field existed.
	Version    int                 `json:"version"`
	Apps       map[string]*AppItem `json:"apps"` // global app pool
	Categories []CategoryNode      `json:"categories"`
	Settings   Settings            `json:"settings"`
}

// envRoots are the folders a stored path may name with a variable instead of a
// chain of "..", the most useful first. The longest root that matches wins, so
// %APPDATA% wins over the %USERPROFILE% that holds it.
var envRoots = []string{
	"APPDATA", "LOCALAPPDATA", "USERPROFILE", "ProgramData",
	"ProgramFiles", "ProgramFiles(x86)", "SystemRoot", "PUBLIC",
}

// envStoredPath writes path as %VAR%\… when it lies in one of envRoots, and ""
// when it lies in none of them.
func envStoredPath(path string) string {
	bestName, bestLen := "", 0
	for _, name := range envRoots {
		root, ok := os.LookupEnv(name)
		if !ok || root == "" {
			continue
		}
		root = filepath.Clean(root)
		if len(root) > bestLen && hasPathPrefix(path, root) {
			bestName, bestLen = name, len(root)
		}
	}
	if bestName == "" {
		return ""
	}
	root, _ := os.LookupEnv(bestName)
	root = filepath.Clean(root)
	return "%" + bestName + "%" + path[len(root):]
}

// hasPathPrefix reports whether path is root or lies inside it, ignoring the
// case of the root as Windows does: C:\apps must not match C:\apps-old.
func hasPathPrefix(path, root string) bool {
	if len(path) < len(root) || !strings.EqualFold(path[:len(root)], root) {
		return false
	}
	if len(path) == len(root) {
		return true
	}
	return path[len(root)] == '\\' || path[len(root)] == '/'
}

// toStoredPath keeps abs as the item fields store it when paths are not
// absolute: relative to the data folder inside it, in the %VAR% form when it
// lies in a well-known folder, and relative to the data folder otherwise.
func toStoredPath(abs string) string {
	if abs == "" || isShellTarget(abs) {
		return abs
	}
	abs = filepath.Clean(abs)
	if rel, err := filepath.Rel(absBase, abs); err == nil &&
		rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return rel
	}
	if p := envStoredPath(abs); p != "" {
		return p
	}
	rel, err := filepath.Rel(absBase, abs)
	if err != nil {
		return abs
	}
	return rel
}

func absPath(p string) string {
	if p == "" || isShellTarget(p) {
		return p
	}
	p = expandPath(p)
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(absBase, p)
}

// resolveLaunchPath resolves a bare command name (no separator, no drive
// letter) through PATH, so "notepad" and "cmd" launch their real executable;
// other inputs go through absPath. Empty stays empty.
func resolveLaunchPath(p string) string {
	if p == "" {
		return ""
	}
	if !strings.ContainsAny(p, "\\/") && !(len(p) >= 2 && p[1] == ':') {
		if full, err := exec.LookPath(p); err == nil {
			return full
		}
	}
	return absPath(p)
}

func defaultStore() AppStore {
	return AppStore{
		Version: storeVersion,
		Apps:    map[string]*AppItem{},
		Categories: []CategoryNode{
			{GUID: uuid.NewString(), Name: locales.DefaultTabName(), Slots: []*string{}},
		},
		Settings: Settings{AbsolutePaths: true, AutoHide: true, AlwaysOnTop: false, BackgroundOnClose: true},
	}
}

// storeJSON is the store as the file holds it. The settings are pointers so
// that a key an older file lacks is told from one the user set to false: a
// file written before the setting existed takes its default, while a setting
// turned off stays off. Adding a setting means adding it here as well; a nil
// pointer is the default.
type storeJSON struct {
	Version    int                 `json:"version"`
	Apps       map[string]*AppItem `json:"apps"`
	Categories []CategoryNode      `json:"categories"`
	Settings   storedSettings      `json:"settings"`
}

// storedSettings is Settings with every key optional, as the file may hold it.
type storedSettings struct {
	AbsolutePaths     *bool `json:"absolute_paths"`
	AutoTime          *bool `json:"auto_time"`
	AutoHide          *bool `json:"auto_hide"`
	AlwaysOnTop       *bool `json:"always_on_top"`
	BackgroundOnClose *bool `json:"background_on_close"`
}

// settings builds what the app runs with: a key the file lacks keeps the
// default the oldest files implied.
func (s storedSettings) settings() Settings {
	keep := func(dst bool, src *bool) bool {
		if src != nil {
			return *src
		}
		return dst
	}
	return Settings{
		AbsolutePaths:     keep(false, s.AbsolutePaths),
		AutoTime:          keep(false, s.AutoTime),
		AutoHide:          keep(true, s.AutoHide),
		AlwaysOnTop:       keep(false, s.AlwaysOnTop),
		BackgroundOnClose: keep(true, s.BackgroundOnClose),
	}
}

// parseStore reads the store JSON and fills in defaults (the auto_hide key of
// older files, missing guids and names, path normalization). AutoTime and
// AbsolutePaths stay off when an older file lacks them.
// ok=false means the content is not valid JSON: a file caught mid-edit must not
// be taken as an empty store.
func parseStore(data []byte) (AppStore, bool) {
	data = withoutBOM(data)
	var raw storeJSON
	if err := json.Unmarshal(data, &raw); err != nil {
		return AppStore{}, false
	}
	store := AppStore{
		Version:    raw.Version,
		Apps:       raw.Apps,
		Categories: raw.Categories,
		Settings:   raw.Settings.settings(),
	}
	if store.Apps == nil {
		store.Apps = map[string]*AppItem{}
	}
	if len(store.Apps) == 0 && len(store.Categories) == 0 {
		return defaultStore(), true
	}
	for guid, app := range store.Apps {
		if app == nil {
			continue
		}
		app.Path = normalizePath(app.Path)
		if app.GUID == "" {
			app.GUID = guid
		}
		if app.Name == "" {
			app.Name = defaultTitle(absPath(app.Path))
		}
	}
	if len(store.Categories) == 0 {
		store.Categories = []CategoryNode{{GUID: uuid.NewString(), Name: locales.DefaultTabName(), Slots: []*string{}}}
	}
	for i := range store.Categories {
		cat := &store.Categories[i]
		if cat.GUID == "" {
			cat.GUID = uuid.NewString()
		}
		if cat.Name == "" {
			cat.Name = locales.UntitledTabName()
		}
		if cat.Slots == nil {
			cat.Slots = []*string{}
		}
	}
	return store, true
}

func loadStore() AppStore {
	path := filepath.Join(dataBase(), saveFile)
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			// The file is there but unreadable: locked by another program, a
			// permission, a folder in its place. Keep its bytes too, so the
			// next save writes a new file instead of over them.
			quarantineStore(path)
		}
		return defaultStore()
	}
	store, ok := parseStore(data)
	if !ok {
		// Not a store: a half-finished edit, or a disk that damaged it. Keep
		// the bytes under another name and start fresh, so the next save
		// writes a new file instead of over the user's.
		quarantineStore(path)
		return defaultStore()
	}
	return store
}

// quarantineStore moves a store file that could not be read out of the way, to
// go-launcher-data.json.corrupt-<timestamp> beside it, so nothing is lost and
// the app can still save. A file that cannot be moved is copied instead; one
// that cannot be read either is left where it is.
func quarantineStore(path string) {
	stamp := time.Now().Format("20060102-150405")
	target := path + ".corrupt-" + stamp
	if _, err := os.Stat(target); err == nil {
		// Two quarantines in the same second: keep the finer stamp.
		target = path + ".corrupt-" + time.Now().Format("20060102-150405.000000000")
	}
	if err := os.Rename(path, target); err == nil {
		return
	}
	// Another program may hold the file open; the copy still keeps the bytes.
	if data, err := os.ReadFile(path); err == nil {
		_ = os.WriteFile(target, data, 0o644)
	}
}

// writeStoreAtomic writes the store and returns the bytes written, so the
// caller can record the file fingerprint that tells its own writes from edits
// made by hand.
func writeStoreAtomic(store AppStore) ([]byte, error) {
	store.Version = storeVersion
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(dataBase(), dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dataBase(), saveFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	return data, nil
}

// convertItemPaths rewrites an item's paths as absolute or relative to absBase.
// Icons are left as they are: an icon path is kept relative to the data folder
// and does not follow the item's target.
func convertItemPaths(item *AppItem, absolute bool) {
	if item == nil {
		return
	}
	if absolute {
		if item.Path != "" {
			item.Path = absPath(item.Path)
		}
		if item.WorkingDir != "" {
			item.WorkingDir = absPath(item.WorkingDir)
		}
		if item.Link != "" {
			item.Link = absPath(item.Link)
		}
		return
	}
	if item.Path != "" {
		item.Path = toStoredPath(absPath(item.Path))
	}
	if item.WorkingDir != "" {
		item.WorkingDir = toStoredPath(absPath(item.WorkingDir))
	}
	if item.Link != "" {
		item.Link = toStoredPath(absPath(item.Link))
	}
}
