package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLegacyFiles(t *testing.T, oldData, oldPrefs string) {
	t.Helper()
	dir := filepath.Join(absBase, dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if oldData != "" {
		if err := os.WriteFile(filepath.Join(absBase, legacyDataFile), []byte(oldData), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if oldPrefs != "" {
		if err := os.WriteFile(filepath.Join(absBase, legacyUiStateFile), []byte(oldPrefs), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestMigrateLegacyStorage 验证旧数据文件和 ui-state.json 自动升级成
// launcher-data.json（版本 2，去掉 settings 与条目 guid）和
// launcher-settings.json（平铺的 settings），并删掉旧文件。
func TestMigrateLegacyStorage(t *testing.T) {
	old := absBase
	absBase = t.TempDir()
	t.Cleanup(func() { absBase = old })

	writeLegacyFiles(t, `{
		"version": 1,
		"apps": {
			"a": {"guid": "a", "name": "Alpha", "path": "C:/a.exe", "runtime_ms": 1234}
		},
		"categories": [{"guid": "c", "name": "Main", "slots": ["a"]}],
		"settings": {
			"absolute_paths": false,
			"auto_time": true,
			"auto_hide": false,
			"always_on_top": true,
			"background_on_close": false
		}
	}`, `{
		"theme": "dark",
		"active_tab": "c",
		"accent": "bang-3",
		"language": "en",
		"icon_size": "large",
		"gpu": false,
		"wheel_pages": false,
		"window_position": "center",
		"custom_window_frame": false,
		"update_channel": "beta",
		"title": "Work"
	}`)

	migrateLegacyStorage()

	for _, path := range []string{legacyDataFile, legacyUiStateFile} {
		if _, err := os.Stat(filepath.Join(absBase, path)); !os.IsNotExist(err) {
			t.Fatalf("the old file %s must be removed, err=%v", path, err)
		}
	}

	data, err := os.ReadFile(filepath.Join(absBase, dataFile))
	if err != nil {
		t.Fatal(err)
	}
	var rawStore map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawStore); err != nil {
		t.Fatal(err)
	}
	if _, ok := rawStore["settings"]; ok {
		t.Fatalf("launcher-data.json must not keep settings: %s", data)
	}
	var version struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &version); err != nil || version.Version != 2 {
		t.Fatalf("launcher-data.json must be version 2, got %+v err=%v", version, err)
	}
	var rawApps map[string]map[string]any
	if err := json.Unmarshal(rawStore["apps"], &rawApps); err != nil {
		t.Fatal(err)
	}
	if _, ok := rawApps["a"]["guid"]; ok {
		t.Fatalf("an item must not repeat its map key as guid, got %v", rawApps["a"])
	}

	settingsData, err := os.ReadFile(filepath.Join(absBase, settingsFile))
	if err != nil {
		t.Fatal(err)
	}
	var rawSettingsFile map[string]json.RawMessage
	if err := json.Unmarshal(settingsData, &rawSettingsFile); err != nil {
		t.Fatal(err)
	}
	if len(rawSettingsFile) != 1 || rawSettingsFile["settings"] == nil {
		t.Fatalf("launcher-settings.json must wrap a flat settings object, got %s", settingsData)
	}
	var flat map[string]any
	if err := json.Unmarshal(rawSettingsFile["settings"], &flat); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"theme", "absolute_paths", "auto_time", "gpu", "custom_window_frame"} {
		if _, ok := flat[key]; !ok {
			t.Fatalf("the merged settings must have flat key %q, got %v", key, flat)
		}
	}

	store := loadStore()
	item := store.Apps["a"]
	if item == nil || item.Name != "Alpha" || item.RuntimeMs != 1234 || item.GUID != "a" {
		t.Fatalf("the migrated item must survive, got %+v", item)
	}
	if len(store.Categories) != 1 || store.Categories[0].GUID != "c" || len(store.Categories[0].Slots) != 1 || *store.Categories[0].Slots[0] != "a" {
		t.Fatalf("the migrated pages must survive, got %+v", store.Categories)
	}
	settings := loadPrefs()
	if settings.AbsolutePaths || !settings.AutoTime || settings.AutoHide || !settings.AlwaysOnTop || settings.BackgroundOnClose {
		t.Fatalf("the old data settings must merge into the settings file, got %+v", settings)
	}
	if settings.Theme != "dark" || settings.ActiveTab != "c" || settings.Accent != "bang-3" || settings.Language != "en" ||
		settings.IconSize != "large" || settings.GPU || settings.WheelPages || settings.WindowPosition != "center" ||
		settings.CustomWindowFrame || settings.UpdateChannel != "beta" || settings.Title != "Work" {
		t.Fatalf("ui-state.json values must merge into the settings file, got %+v", settings)
	}
}

// TestMigrateLegacyStorageKeepsOldDataSettingDefaults 验证没有 ui-state.json、
// 旧数据文件里又缺这些键时，行为设置按旧数据的默认值落地。
func TestMigrateLegacyStorageKeepsOldDataSettingDefaults(t *testing.T) {
	old := absBase
	absBase = t.TempDir()
	t.Cleanup(func() { absBase = old })

	writeLegacyFiles(t, `{"version":1,"apps":{},"categories":[{"guid":"c","name":"T","slots":[]}],"settings":{}}`, "")
	migrateLegacyStorage()

	settings := loadPrefs()
	if settings.AbsolutePaths || settings.AutoTime || !settings.AutoHide || settings.AlwaysOnTop || !settings.BackgroundOnClose {
		t.Fatalf("old data setting defaults must apply, got %+v", settings)
	}
	if settings.Theme != "auto" || !settings.GPU || !settings.CustomWindowFrame || settings.UpdateChannel != "stable" {
		t.Fatalf("fresh UI defaults must apply, got %+v", settings)
	}
}

// TestMigrateLegacyStorageKeepsExistingNewFiles 验证新文件已存在时升级不覆盖
// 它们，只清掉留下的旧文件。
func TestMigrateLegacyStorageKeepsExistingNewFiles(t *testing.T) {
	old := absBase
	absBase = t.TempDir()
	t.Cleanup(func() { absBase = old })

	dir := filepath.Join(absBase, dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	newData := `{"version":2,"apps":{"new":{"name":"New"}},"categories":[{"guid":"n","name":"New","slots":["new"]}]}`
	newSettings := `{"settings":{"theme":"light","title":"New"}}`
	if err := os.WriteFile(filepath.Join(absBase, dataFile), []byte(newData), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(absBase, settingsFile), []byte(newSettings), 0o644); err != nil {
		t.Fatal(err)
	}
	writeLegacyFiles(t, `{"version":1,"apps":{"old":{"name":"Old"}},"categories":[],"settings":{"auto_time":true}}`, `{"title":"Old"}`)

	migrateLegacyStorage()

	if got := loadStore().Apps["new"]; got == nil || got.Name != "New" {
		t.Fatalf("the new data file must stay authoritative, got %+v", loadStore())
	}
	if got := loadPrefs().Title; got != "New" {
		t.Fatalf("the new settings file must stay authoritative, got %q", got)
	}
	for _, path := range []string{legacyDataFile, legacyUiStateFile} {
		if _, err := os.Stat(filepath.Join(absBase, path)); !os.IsNotExist(err) {
			t.Fatalf("the old file %s must be removed, err=%v", path, err)
		}
	}
}

// TestMigrateLegacyStorageQuarantinesDamagedData 验证损坏的旧数据文件被改名
// 留底而不是丢掉字节，旧路径随后不再存在。
func TestMigrateLegacyStorageQuarantinesDamagedData(t *testing.T) {
	old := absBase
	absBase = t.TempDir()
	t.Cleanup(func() { absBase = old })

	writeLegacyFiles(t, `{"version":1,"apps":{`, "")
	migrateLegacyStorage()

	if _, err := os.Stat(filepath.Join(absBase, legacyDataFile)); !os.IsNotExist(err) {
		t.Fatalf("the damaged old data file must leave its path, err=%v", err)
	}
	entries, err := os.ReadDir(filepath.Join(absBase, dataDir))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), filepath.Base(legacyDataFile)+".corrupt-") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the damaged old data file must be quarantined, got %v", entries)
	}
	if len(loadStore().Categories) != 1 {
		t.Fatal("a damaged old data file must start from the default store")
	}
}

// TestSettingsFileIsFlatUnderSettings 验证 launcher-settings.json 的顶层只有
// settings 一个键，里面是平铺的设置项。
func TestSettingsFileIsFlatUnderSettings(t *testing.T) {
	app := newTestApp(t)
	app.settings.Theme = "dark"
	app.settings.Title = "Work"
	app.settings.AutoTime = true
	app.saveSettings()

	data, err := os.ReadFile(filepath.Join(absBase, settingsFile))
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		t.Fatal(err)
	}
	if len(top) != 1 || top["settings"] == nil {
		t.Fatalf("the settings file must hold only settings at the top, got %s", data)
	}
	var flat map[string]any
	if err := json.Unmarshal(top["settings"], &flat); err != nil {
		t.Fatal(err)
	}
	if flat["theme"] != "dark" || flat["title"] != "Work" || flat["auto_time"] != true {
		t.Fatalf("the settings must be flat inside settings, got %v", flat)
	}
	if _, nested := flat["settings"]; nested {
		t.Fatalf("the settings object must not nest another settings key, got %v", flat)
	}
}
