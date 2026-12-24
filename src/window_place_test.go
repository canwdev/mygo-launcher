package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
)

// TestStartupPlace 验证窗口开在哪里：偏好决定上次位置、指针处与屏幕中央，
// --position 总是压过偏好；未知的值退回指针处。
func TestStartupPlace(t *testing.T) {
	tests := []struct {
		pref string
		opts launchOptions
		want windowPlace
	}{
		{"last", launchOptions{}, placeLast},
		{"cursor", launchOptions{}, placeCursor},
		{"center", launchOptions{}, placeCenter},
		{"last", launchOptions{place: placeCenter}, placeCenter},
		{"center", launchOptions{place: placeLast}, placeLast},
		{"center", launchOptions{place: placeCursor}, placeCursor},
		{"", launchOptions{}, placeCursor},
		{"elsewhere", launchOptions{}, placeCursor},
	}
	for _, test := range tests {
		_, v, _ := newTestView(t, 720, 460)
		v.prefs.WindowPosition = test.pref
		if got := v.startupPlace(test.opts); got != test.want {
			t.Fatalf("startupPlace(%q, %+v) = %q, want %q", test.pref, test.opts, got, test.want)
		}
	}
}

// TestStartupWindow 验证登录静默时窗口保持隐藏且不注册就绪显示；普通启动在
// 非上次位置时显示一次。
func TestStartupWindow(t *testing.T) {
	tests := []struct {
		silent bool
		place  windowPlace
		hidden bool
		showAt windowPlace
	}{
		{false, placeLast, false, ""},
		{false, placeCursor, true, placeCursor},
		{false, placeCenter, true, placeCenter},
		{true, placeLast, true, ""},
		{true, placeCursor, true, ""},
		{true, placeCenter, true, ""},
	}
	for _, test := range tests {
		got := startupWindowFor(test.silent, test.place)
		if got.hidden != test.hidden || got.showAt != test.showAt {
			t.Fatalf("startupWindowFor(%v, %q) = %+v, want hidden %v, showAt %q",
				test.silent, test.place, got, test.hidden, test.showAt)
		}
	}
}

// TestPlaceWindowAtCursor 验证窗口居中于光标，并在工作区边缘收住。
func TestPlaceWindowAtCursor(t *testing.T) {
	work := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}
	tests := []struct {
		name   string
		cursor mygo.Point
		wantX  int
		wantY  int
	}{
		{"middle", mygo.Point{X: 960, Y: 520}, 600, 260},
		{"top left", mygo.Point{X: 100, Y: 100}, 0, 0},
		{"bottom right", mygo.Point{X: 1900, Y: 1030}, 1200, 520},
	}
	for _, test := range tests {
		x, y := placeWindowAtCursor(720, 520, test.cursor, work)
		if x != test.wantX || y != test.wantY {
			t.Fatalf("%s: placeWindowAtCursor = (%d, %d), want (%d, %d)", test.name, x, y, test.wantX, test.wantY)
		}
	}

	x, y := placeWindowAtCursor(2000, 2000, mygo.Point{X: 900, Y: 500}, work)
	if x != work.X || y != work.Y {
		t.Fatalf("a window larger than the work area starts at its edge, got (%d, %d)", x, y)
	}

	x, y = placeWindowAtCursor(720, 520, mygo.Point{X: 500, Y: 400}, mygo.Rectangle{})
	if x != 140 || y != 140 {
		t.Fatalf("without a work area the window centers on the pointer, got (%d, %d)", x, y)
	}
}

// TestPrefsWindowPosition 验证窗口位置的默认值与未知值：默认指针处，读到的
// 未知值改回默认。
func TestPrefsWindowPosition(t *testing.T) {
	newTestApp(t)
	path := filepath.Join(dataBase(), settingsFile)
	if got := loadPrefs().WindowPosition; got != "cursor" {
		t.Fatalf("without a value the position defaults to the cursor, got %q", got)
	}
	if err := os.WriteFile(path, []byte(`{"settings":{"window_position":"center"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs().WindowPosition; got != "center" {
		t.Fatalf("the saved position must load, got %q", got)
	}
	if err := os.WriteFile(path, []byte(`{"settings":{"window_position":"nowhere"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs().WindowPosition; got != "cursor" {
		t.Fatalf("an unknown position must fall back to the cursor, got %q", got)
	}
}

// TestPrefsWindowOpacity 验证窗口透明度的默认值：没有记录时完全不透明，
// 超出范围的记录收进可用的区间。
func TestPrefsWindowOpacity(t *testing.T) {
	newTestApp(t)
	path := filepath.Join(dataBase(), settingsFile)
	if got := loadPrefs().WindowOpacity; got != 1 {
		t.Fatalf("without a value the window is opaque, got %v", got)
	}
	if err := os.WriteFile(path, []byte(`{"settings":{"window_opacity":0.6}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs().WindowOpacity; got != 0.6 {
		t.Fatalf("the saved opacity must load, got %v", got)
	}
	if err := os.WriteFile(path, []byte(`{"settings":{"window_opacity":0.01}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs().WindowOpacity; got != minWindowOpacity {
		t.Fatalf("an unreadable opacity must keep its floor, got %v", got)
	}
}

// TestPrefsWindowMaterial 验证背景材质的默认值与未知值：默认没有材质，
// 读到的未知材质改回没有。
func TestPrefsWindowMaterial(t *testing.T) {
	newTestApp(t)
	path := filepath.Join(dataBase(), settingsFile)
	if got := loadPrefs().WindowMaterial; got != "" {
		t.Fatalf("without a value there is no material, got %q", got)
	}
	if err := os.WriteFile(path, []byte(`{"settings":{"window_material":"mica"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs().WindowMaterial; got != "mica" {
		t.Fatalf("the saved material must load, got %q", got)
	}
	if err := os.WriteFile(path, []byte(`{"settings":{"window_material":"wood"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs().WindowMaterial; got != "" {
		t.Fatalf("an unknown material must fall back to none, got %q", got)
	}
}

// TestWindowMaterial 验证材质 id 到 MyGo 材质的映射。
func TestWindowMaterial(t *testing.T) {
	for id, want := range map[string]string{"": "", "mica": "mica", "acrylic": "acrylic", "wood": ""} {
		if got := string(windowMaterial(id)); got != want {
			t.Fatalf("windowMaterial(%q) = %q, want %q", id, got, want)
		}
	}
}

// TestWindowTransparency 验证透明度与不透明度的换算：越高越透明，两端都不会
// 越过可用的范围。
func TestWindowTransparency(t *testing.T) {
	tests := []struct {
		opacity float64
		want    float64
	}{
		{1, 0},
		{0.8, 0.2},
		{0.6, 0.4},
		{minWindowOpacity, 1 - minWindowOpacity},
		{0.1, 1 - minWindowOpacity}, // below the floor the window keeps it
	}
	for _, test := range tests {
		if got := windowTransparency(test.opacity); math.Abs(got-test.want) > 1e-9 {
			t.Fatalf("windowTransparency(%v) = %v, want %v", test.opacity, got, test.want)
		}
		want := max(minWindowOpacity, test.opacity)
		if got := windowOpacityFrom(test.want); math.Abs(got-want) > 1e-9 {
			t.Fatalf("windowOpacityFrom(%v) = %v, want %v", test.want, got, want)
		}
	}
}

// TestSurfaceFollowsMaterial 验证有材质时面板不再画底色（半透明的那层由窗口
// 自己的底色负责，画两遍就叠厚了），没有材质时原样画。
func TestSurfaceFollowsMaterial(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	white := s.RGBA(255, 255, 255, 1)
	if got := v.surface(white); got != white {
		t.Fatalf("without a material the pane paints the color, got %+v", got)
	}
	v.material = true
	if got := v.surface(white); got.A != 0 {
		t.Fatalf("with a material the pane leaves the tint to the window, got %+v", got)
	}
	// The window is what paints the tint: the palette's color, part see-through,
	// so texts keep a known tone and the material still shows.
	fill := v.windowFill(white)
	if fill.A == 0 || fill.A == 255 {
		t.Fatalf("the window must tint itself over the material, got %+v", fill)
	}
	if fill.R != white.R || fill.G != white.G || fill.B != white.B {
		t.Fatalf("the tint keeps the palette's color, got %+v", fill)
	}
	v.material = false
	if got := v.windowFill(white); got != white {
		t.Fatalf("without a material the window paints the color, got %+v", got)
	}
}

// TestPlaceWindowInCenter 验证居中按工作区算，窗口比工作区大时从它的边缘开始。
func TestPlaceWindowInCenter(t *testing.T) {
	work := mygo.Rectangle{X: 1920, Y: 0, Width: 1920, Height: 1080}
	if x, y := placeWindowInCenter(720, 520, work); x != 1920+(1920-720)/2 || y != (1080-520)/2 {
		t.Fatalf("placeWindowInCenter = %d,%d", x, y)
	}
	if x, y := placeWindowInCenter(2400, 1400, work); x != work.X || y != work.Y {
		t.Fatalf("a window larger than the work area starts at its edge, got %d,%d", x, y)
	}
}

// TestSettingsShowsWindowPosition 验证行为页的窗口位置三选一。
func TestSettingsShowsWindowPosition(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Behavior")
	for _, label := range []string{"Window position", "Last position", "At cursor", "Screen center"} {
		if !settings.HasText(label) {
			t.Fatalf("the behavior page must show %q, texts %q", label, settings.Texts())
		}
	}
	if err := settings.Click("Screen center"); err != nil {
		t.Fatalf("choose the screen center: %v", err)
	}
	settings.Frame()
	if v.prefs.WindowPosition != "center" {
		t.Fatalf("the chosen position must be kept, got %q", v.prefs.WindowPosition)
	}
}

// TestShowMainKeepsMaximized 验证唤出窗口时最大化状态不被取消，也不在最大化时重新
// 摆到指针或屏幕中央。
func TestShowMainKeepsMaximized(t *testing.T) {
	if showMainNeedsPlace(placeCursor, true) || showMainNeedsPlace(placeCenter, true) {
		t.Fatal("a maximized window must stay maximized where it is")
	}
	if showMainNeedsPlace(placeCursor, false) != true || showMainNeedsPlace(placeCenter, false) != true {
		t.Fatal("a normal window is placed at the pointer or screen center")
	}
	if showMainNeedsPlace(placeLast, false) {
		t.Fatal("placeLast leaves a normal window where it was")
	}
}

// TestPlaceSettingsNearMain 验证设置窗口优先放在主窗口旁边，尽量不遮住主窗口，
// 并留在工作区内；四周都放不下时选重叠最少的一边。
func TestPlaceSettingsNearMain(t *testing.T) {
	work := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}
	const w, h = 780, 640

	// Room on the right.
	main := mygo.Rectangle{X: 100, Y: 200, Width: 720, Height: 520}
	if x, y := placeSettingsNearMain(w, h, main, work); x != 832 || y != 140 {
		t.Fatalf("right placement = (%d, %d), want (832, 140)", x, y)
	}
	// No room on the right; room on the left.
	main = mygo.Rectangle{X: 1000, Y: 200, Width: 720, Height: 520}
	if x, y := placeSettingsNearMain(w, h, main, work); x != 208 || y != 140 {
		t.Fatalf("left placement = (%d, %d), want (208, 140)", x, y)
	}
	// A wide window leaves no side room; below fits.
	wideWork := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1600}
	main = mygo.Rectangle{X: 460, Y: 100, Width: 1000, Height: 400}
	if x, y := placeSettingsNearMain(w, h, main, wideWork); x != 570 || y != 512 {
		t.Fatalf("below placement = (%d, %d), want (570, 512)", x, y)
	}
	// Below does not fit; above does.
	main = mygo.Rectangle{X: 460, Y: 700, Width: 1000, Height: 300}
	if x, y := placeSettingsNearMain(w, h, main, work); x != 570 || y != 48 {
		t.Fatalf("above placement = (%d, %d), want (570, 48)", x, y)
	}
	// When every side overlaps, the result still stays inside the work area.
	tiny := mygo.Rectangle{X: 0, Y: 0, Width: 1000, Height: 700}
	main = mygo.Rectangle{X: 100, Y: 100, Width: 800, Height: 500}
	x, y := placeSettingsNearMain(w, h, main, tiny)
	if x < tiny.X || y < tiny.Y || x+w > tiny.X+tiny.Width || y+h > tiny.Y+tiny.Height {
		t.Fatalf("a cramped placement must stay inside the work area, got (%d, %d)", x, y)
	}
}

// TestFallbackSettingsPosition 验证没有可见主窗口时设置窗口遵循 window_position：
// 指针处、屏幕中央，上次位置用主窗口记下的矩形，没有记录则退回指针处。
func TestFallbackSettingsPosition(t *testing.T) {
	const w, h = 780, 640
	cursor := mygo.Point{X: 300, Y: 200}
	work := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}
	if x, y := fallbackSettingsPosition(w, h, placeCursor, cursor, work, nil, mygo.Rectangle{}); x != 0 || y != 0 {
		t.Fatalf("cursor fallback = (%d, %d), want (0, 0)", x, y)
	}
	if x, y := fallbackSettingsPosition(w, h, placeCenter, cursor, work, nil, mygo.Rectangle{}); x != (1920-w)/2 || y != (1080-h)/2 {
		t.Fatalf("center fallback = (%d, %d)", x, y)
	}
	last := &mygo.Rectangle{X: 100, Y: 200, Width: 720, Height: 520}
	wantX, wantY := placeSettingsNearMain(w, h, *last, work)
	if x, y := fallbackSettingsPosition(w, h, placeLast, cursor, work, last, work); x != wantX || y != wantY {
		t.Fatalf("last fallback = (%d, %d), want (%d, %d)", x, y, wantX, wantY)
	}
	if x, y := fallbackSettingsPosition(w, h, placeLast, cursor, work, nil, mygo.Rectangle{}); x != 0 || y != 0 {
		t.Fatalf("last without a saved window falls back to the cursor, got (%d, %d)", x, y)
	}
}
