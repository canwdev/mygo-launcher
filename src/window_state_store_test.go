package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

// TestWindowStateStoreRoundTrip 验证窗口几何写进数据文件夹并能读回。
func TestWindowStateStoreRoundTrip(t *testing.T) {
	old := absBase
	absBase = t.TempDir()
	t.Cleanup(func() { absBase = old })

	states, err := (windowStateStore{}).LoadWindowStates()
	if err != nil || states != nil {
		t.Fatalf("a missing file must load as no state, got %v, %v", states, err)
	}

	want := map[string]mygo.WindowState{
		windowStateKey: {X: 120, Y: 80, Width: 720, Height: 520, Maximized: true},
	}
	if err := (windowStateStore{}).SaveWindowStates(want); err != nil {
		t.Fatal(err)
	}
	got, err := (windowStateStore{}).LoadWindowStates()
	if err != nil {
		t.Fatal(err)
	}
	if state := got[windowStateKey]; state != want[windowStateKey] {
		t.Fatalf("state = %+v, want %+v", state, want[windowStateKey])
	}
}

// TestWindowStateStoreDropsSettingsWindowStates 验证设置窗口不持久化后，
// 旧版本留下的 settings / settings-sections 几何被清掉，只留主窗口。
func TestWindowStateStoreDropsSettingsWindowStates(t *testing.T) {
	old := absBase
	absBase = t.TempDir()
	t.Cleanup(func() { absBase = old })

	dir := filepath.Join(absBase, dataDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"windows":{
		"main":{"x":10,"y":20,"width":700,"height":500},
		"settings":{"x":30,"y":40,"width":500,"height":400},
		"settings-sections":{"x":50,"y":60,"width":780,"height":640}
	}}`
	path := filepath.Join(absBase, windowStateFile)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := (windowStateStore{}).LoadWindowStates()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("only the main window state must remain, got %+v", got)
	}
	if st := got[windowStateKey]; st.X != 10 || st.Y != 20 || st.Width != 700 || st.Height != 500 {
		t.Fatalf("the main state must survive, got %+v", st)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "settings") {
		t.Fatalf("the cleaned file must not keep settings window states, got %s", data)
	}
}
