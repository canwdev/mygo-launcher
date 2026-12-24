package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Settings holds everything the user chooses: the launcher's own behavior and
// the window's appearance. It all lives in launcher-settings.json, flat under
// "settings", while launcher-data.json holds only pages and items.
type Settings struct {
	// AbsolutePaths stores new item paths as absolute instead of relative to
	// the data folder.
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

	Theme     string `json:"theme"`               // auto, light or dark
	ActiveTab string `json:"active_tab"`          // guid of the tab shown
	Accent    string `json:"accent,omitempty"`    // preset id or #rrggbb; empty is blue
	Language  string `json:"language,omitempty"`  // auto, en or zh-Hans
	IconSize  string `json:"icon_size,omitempty"` // small, medium or large
	// ItemNameFit sets an item's name tighter, and smaller where that is what
	// it takes, so that a long name keeps one line instead of wrapping into
	// two. It is off unless the settings turn it on.
	ItemNameFit bool `json:"item_name_fit,omitempty"`
	// ShowFab shows the round add button at the bottom right corner. It is off
	// by default; the add menu is always available from a right click on blank
	// space.
	ShowFab bool `json:"show_fab,omitempty"`
	// ScrollView stacks every page in one scroll with section headers instead
	// of showing one page at a time.
	ScrollView bool `json:"scroll_view,omitempty"`
	// GPU draws with the graphics card; off draws in memory to keep the
	// footprint low. The renderer is chosen when the window opens. No omitempty:
	// the default is on, and a file that omits the key must keep it on, so
	// turning it off has to be written.
	GPU bool `json:"gpu"`
	// WheelPages switches pages with the wheel instead of scrolling lists and
	// grids; it is on unless the settings turn it off.
	WheelPages bool `json:"wheel_pages"`
	// TrayOnly keeps the window out of the taskbar and unable to minimize, so
	// it opens from the tray or the shortcut alone. It needs running in the
	// background: closing would otherwise leave no way back.
	TrayOnly bool `json:"tray_only,omitempty"`
	// Shortcut shows or hides the launcher from any window, in the form
	// mygo's global shortcuts take, such as "Ctrl+Alt+Space"; empty is none.
	Shortcut string `json:"shortcut,omitempty"`
	// AppIcon is the program icon the user chose, kept in custom-icons;
	// empty draws the icon from the accent color.
	AppIcon string `json:"app_icon,omitempty"`
	// Title is the name the windows and the tray icon show; empty is the
	// app's own name.
	Title string `json:"title,omitempty"`
	// Background is the launcher's own picture, kept in custom-icons, and
	// BackgroundOpacity how much of it shows over the content's color.
	Background        string  `json:"background,omitempty"`
	BackgroundOpacity float64 `json:"background_opacity,omitempty"`
	// WindowOpacity is how opaque the whole window is, texts included: 1 is
	// fully opaque, the default, and lower values let the desktop show
	// through. It needs no restart; the window is layered for it.
	WindowOpacity float64 `json:"window_opacity,omitempty"`
	// WindowMaterial is the translucent material behind the window, empty for
	// none, "mica" or "acrylic" on Windows 11. The window is created with it,
	// so a change applies on the next start.
	WindowMaterial string `json:"window_material,omitempty"`
	// CustomWindowFrame has the app draw the title bar, the window controls and
	// the outer border instead of the system. It is on by default; no omitempty,
	// since a file that omits the key must keep it on and turning it off has to
	// be written. The window is created with it, so a change applies on the next
	// start.
	CustomWindowFrame bool `json:"custom_window_frame"`
	// WindowPosition is where the window shows whenever it is brought up: the
	// pointer (the default), the middle of the display the pointer is on, or
	// where it was left. A second launch of a copy that is already running
	// still brings its window to the pointer of that copy.
	WindowPosition string `json:"window_position,omitempty"`
	// UpdateChannel is the release channel updates come from: "stable" (the
	// default) or "beta", which also takes prereleases. It is saved here and
	// applied to the updater at launch.
	UpdateChannel string `json:"update_channel,omitempty"`
}

// uiPrefs is kept as the old name for code and tests that speak of the view's
// preferences; it is the same combined settings struct.
type uiPrefs = Settings

func defaultSettings() Settings {
	return Settings{
		Theme:             "auto",
		GPU:               true,
		CustomWindowFrame: true,
		Language:          "auto",
		IconSize:          "medium",
		WheelPages:        true,
		BackgroundOpacity: 0.4,
		WindowOpacity:     1,
		WindowPosition:    "cursor",
		UpdateChannel:     "stable",
		AbsolutePaths:     true,
		AutoHide:          true,
		BackgroundOnClose: true,
	}
}

// The file wraps the flat settings object under "settings".
type settingsFileJSON struct {
	Settings Settings `json:"settings"`
}

func loadPrefs() Settings {
	p, _ := readPrefs()
	return p
}

// readPrefs reads the settings and reports whether the file was there and
// valid. Callers that delete files the settings may name must know: an
// unreadable file is not a file with no choices.
func readPrefs() (Settings, bool) {
	p := defaultSettings()
	data, err := os.ReadFile(filepath.Join(dataBase(), settingsFile))
	if err != nil {
		// No file is no choices, which pruning may take as it is; a file
		// that cannot be read or parsed is not.
		return p, os.IsNotExist(err)
	}
	parsed, ok := parseSettings(data)
	if !ok {
		return defaultSettings(), false
	}
	return parsed, true
}

// parseSettings reads launcher-settings.json: missing keys keep the defaults,
// values are checked the same way for hand edits and for the app's own writes.
func parseSettings(data []byte) (Settings, bool) {
	file := settingsFileJSON{Settings: defaultSettings()}
	if err := json.Unmarshal(withoutBOM(data), &file); err != nil {
		return defaultSettings(), false
	}
	return normalizeSettings(file.Settings), true
}

// parseLegacyPrefs reads the old ui-state.json, whose fields were flat at the
// top level, during the one-time upgrade to launcher-settings.json.
func parseLegacyPrefs(data []byte) (Settings, bool) {
	p := defaultSettings()
	if err := json.Unmarshal(withoutBOM(data), &p); err != nil {
		return defaultSettings(), false
	}
	return normalizeSettings(p), true
}

func normalizeSettings(p Settings) Settings {
	switch p.Theme {
	case "auto", "light", "dark":
	default:
		p.Theme = "auto"
	}
	if !validAccent(p.Accent) {
		p.Accent = ""
	}
	switch p.Language {
	case "en", "zh-Hans":
	default:
		p.Language = "auto"
	}
	switch p.IconSize {
	case "small", "medium", "large":
	default:
		p.IconSize = "medium"
	}
	p.Shortcut = strings.TrimSpace(p.Shortcut)
	p.Title = strings.TrimSpace(p.Title)
	if !allowedIcon(p.AppIcon) {
		p.AppIcon = ""
	}
	if !allowedIcon(p.Background) {
		p.Background = ""
	}
	p.BackgroundOpacity = min(1, max(0, p.BackgroundOpacity))
	// Zero is no window at all, the zero value of a file that never held one:
	// it reads as fully opaque.
	if p.WindowOpacity <= 0 || p.WindowOpacity > 1 {
		p.WindowOpacity = 1
	}
	if p.WindowOpacity < minWindowOpacity {
		p.WindowOpacity = minWindowOpacity
	}
	switch p.WindowMaterial {
	case "mica", "acrylic":
	default:
		p.WindowMaterial = ""
	}
	switch p.WindowPosition {
	case "last", "cursor", "center":
	default:
		p.WindowPosition = "cursor"
	}
	switch p.UpdateChannel {
	case "stable", "beta":
	default:
		p.UpdateChannel = "stable"
	}
	return p
}

// appTitle is the title the main window, the settings window and the tray
// icon show: the user's choice, or the app's name when none was made.
func (v *view) appTitle() string {
	if t := strings.TrimSpace(v.prefs.Title); t != "" {
		return t
	}
	return appName
}

// writeSettingsAtomic writes launcher-settings.json and returns the bytes
// written, so the watcher can tell the app's own writes from hand edits.
func writeSettingsAtomic(p Settings) ([]byte, error) {
	data, err := json.MarshalIndent(settingsFileJSON{Settings: p}, "", "  ")
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(dataBase(), dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dataBase(), settingsFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, err
	}
	return data, nil
}

// savePrefs writes the settings file without touching the app's fingerprint;
// the app's own saves go through App.writeSettings instead.
func savePrefs(p Settings) {
	_, _ = writeSettingsAtomic(p)
}
