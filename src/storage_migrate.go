package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// legacyDataFileJSON is the shape of go-launcher-data.json before data and
// settings were split: its settings and item guids move elsewhere.
type legacyDataFileJSON struct {
	Settings storedSettings `json:"settings"`
}

// migrateLegacyStorage upgrades go-launcher-data.json and ui-state.json to
// launcher-data.json (version 2) and launcher-settings.json, then removes the
// old files. New files that already exist are left alone; an old file is only
// removed once every replacement it feeds has been written.
func migrateLegacyStorage() {
	dataPath := filepath.Join(dataBase(), dataFile)
	settingsPath := filepath.Join(dataBase(), settingsFile)
	oldDataPath := filepath.Join(dataBase(), legacyDataFile)
	oldPrefsPath := filepath.Join(dataBase(), legacyUiStateFile)

	newDataExists := fileExists(dataPath)
	newSettingsExists := fileExists(settingsPath)

	oldData, oldDataErr := os.ReadFile(oldDataPath)
	hadOldData := oldDataErr == nil
	oldPrefs, oldPrefsErr := os.ReadFile(oldPrefsPath)
	hadOldPrefs := oldPrefsErr == nil
	if !hadOldData && !hadOldPrefs {
		return
	}

	var legacyStore AppStore
	dataOK := false
	var legacyDataSettings storedSettings
	if hadOldData {
		if store, ok := parseStore(oldData); ok {
			legacyStore = store
			dataOK = true
			var file legacyDataFileJSON
			if json.Unmarshal(withoutBOM(oldData), &file) == nil {
				legacyDataSettings = file.Settings
			}
		} else {
			// Keep an unreadable old file under a quarantine name instead of
			// losing its bytes, as loading a damaged data file always does.
			quarantineStore(oldDataPath)
			hadOldData = false
		}
	}

	legacySettings := defaultSettings()
	if hadOldPrefs {
		if prefs, ok := parseLegacyPrefs(oldPrefs); ok {
			legacySettings = prefs
		} else {
			quarantineStore(oldPrefsPath)
			hadOldPrefs = false
		}
	}
	if dataOK {
		legacyDataSettings.apply(&legacySettings)
	}

	dataReady := newDataExists
	if !newDataExists && hadOldData && dataOK {
		if _, err := writeStoreAtomic(legacyStore); err == nil {
			dataReady = true
		}
	}

	settingsReady := newSettingsExists
	if !newSettingsExists {
		if _, err := writeSettingsAtomic(legacySettings); err == nil {
			settingsReady = true
		}
	}

	if hadOldData && dataReady && settingsReady {
		_ = os.Remove(oldDataPath)
	}
	if hadOldPrefs && settingsReady {
		_ = os.Remove(oldPrefsPath)
	}
}
