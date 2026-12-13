package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// writePNG writes a picture filled with c, for the appearance tests.
func writePNG(t *testing.T, path string, w, h int, c color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// TestCustomBackgroundStoresAndPrunes 验证背景图被收进 custom-icons，并且不会被
// 图标清理删掉；无人引用的文件仍然会被删。
func TestCustomBackgroundStoresAndPrunes(t *testing.T) {
	app := newTestApp(t)
	src := filepath.Join(absBase, "wall.png")
	writePNG(t, src, 16, 8, color.NRGBA{R: 200, G: 40, B: 20, A: 255})

	stored, err := app.customBackground(src)
	if err != nil {
		t.Fatal(err)
	}
	if !isCustomIcon(stored) {
		t.Fatalf("the background must live in custom-icons, got %q", stored)
	}
	if _, err := os.Stat(dataPath(stored)); err != nil {
		t.Fatalf("the stored background must exist: %v", err)
	}
	prefs := loadPrefs()
	prefs.Background = stored
	savePrefs(prefs)

	unused := filepath.Join(dataBase(), customIconsDir, "unused.png")
	writePNG(t, unused, 2, 2, color.NRGBA{A: 255})
	app.pruneIcons()
	if _, err := os.Stat(dataPath(stored)); err != nil {
		t.Fatalf("pruning must keep the chosen background: %v", err)
	}
	if _, err := os.Stat(unused); !os.IsNotExist(err) {
		t.Fatalf("pruning must remove the unused icon, err=%v", err)
	}
}

// TestCustomBackgroundShrinks 验证大图按显示尺寸缩小、无透明时存成 JPEG，
// 并在加载时再受同一上限保护。
func TestCustomBackgroundShrinks(t *testing.T) {
	app := newTestApp(t)
	src := filepath.Join(absBase, "huge.png")
	writePNG(t, src, 2400, 1200, color.NRGBA{R: 30, G: 120, B: 200, A: 255})

	stored, err := app.customBackground(src)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(stored) != ".jpg" {
		t.Fatalf("an opaque picture must be kept as JPEG, got %q", stored)
	}
	f, err := os.Open(dataPath(stored))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	side := app.backgroundTargetSide()
	if got := max(cfg.Width, cfg.Height); got != side {
		t.Fatalf("the longest side must shrink to %d, got %d (%dx%d)", side, got, cfg.Width, cfg.Height)
	}
	if cfg.Width != side || cfg.Height != side/2 {
		t.Fatalf("the picture must keep its aspect, got %dx%d", cfg.Width, cfg.Height)
	}

	// A large picture put in the folder by hand is bounded again as it loads.
	manual := filepath.Join(dataBase(), customIconsDir, "manual.png")
	writePNG(t, manual, 3000, 1000, color.NRGBA{R: 200, G: 80, B: 30, A: 255})
	v := newView(app)
	v.prefs.Background = "./" + customIconsDir + "/manual.png"
	bmp := v.backgroundBitmap()
	if bmp == nil {
		t.Fatal("the hand-placed background must load")
	}
	if w, h := bmp.Size(); max(w, h) != side {
		t.Fatalf("loading must bound the picture to %d, got %dx%d", side, w, h)
	}
}

// TestCustomBackgroundKeepsAlpha 验证带透明的图片仍存成 PNG。
func TestCustomBackgroundKeepsAlpha(t *testing.T) {
	app := newTestApp(t)
	src := filepath.Join(absBase, "soft.png")
	writePNG(t, src, 64, 32, color.NRGBA{R: 255, G: 0, B: 0, A: 128})
	stored, err := app.customBackground(src)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(stored) != ".png" {
		t.Fatalf("a picture with transparency must stay PNG, got %q", stored)
	}
}

// TestPruneKeepsCustomIconsWhenPrefsUnreadable 验证偏好文件临时写坏时不会把
// custom-icons 里的自定义程序图标或背景当成孤儿删掉。
func TestPruneKeepsCustomIconsWhenPrefsUnreadable(t *testing.T) {
	app := newTestApp(t)
	dir := filepath.Join(dataBase(), customIconsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "keep.png")
	writePNG(t, keep, 4, 4, color.NRGBA{A: 255})
	if err := os.WriteFile(filepath.Join(dataBase(), uiStateFile), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	app.pruneIcons()
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("an unreadable preferences file must not delete custom icons: %v", err)
	}
}

// TestCustomAppIconSquaresAndGears 验证自定义程序图标补成正方形，设置窗口的
// 齿轮角标确实画了上去。
func TestCustomAppIconSquaresAndGears(t *testing.T) {
	app := newTestApp(t)
	v := newView(app)
	src := filepath.Join(absBase, "logo.png")
	writePNG(t, src, 16, 8, color.NRGBA{R: 20, G: 80, B: 220, A: 255})
	stored, err := app.customIcon(src, 0)
	if err != nil {
		t.Fatal(err)
	}
	prefs := loadPrefs()
	prefs.AppIcon = stored
	savePrefs(prefs)
	v.prefs = prefs

	custom := v.customAppIcon()
	if custom == nil {
		t.Fatal("the chosen icon must load")
	}
	if b := custom.Bounds(); b.Dx() != b.Dy() || b.Dx() != 16 {
		t.Fatalf("the icon must be square and keep its size, got %v", b)
	}
	plain := v.appIconForDark(false, false)
	geared := v.appIconForDark(true, false)
	if bytes.Equal(plain.Pix, geared.Pix) {
		t.Fatal("the settings window icon must carry the gear")
	}
}

// TestViewDrawsCustomBackground 验证主界面内容区按透明度画出背景图。
func TestViewDrawsCustomBackground(t *testing.T) {
	app := newTestApp(t)
	seedItems(t, app)
	src := filepath.Join(absBase, "wall.png")
	writePNG(t, src, 40, 20, color.NRGBA{R: 255, A: 255})
	stored, err := app.customBackground(src)
	if err != nil {
		t.Fatal(err)
	}
	prefs := loadPrefs()
	prefs.Background = stored
	prefs.BackgroundOpacity = 0.4
	savePrefs(prefs)

	v := newView(app)
	tt := ui.NewTester(v.view, 720, 460)
	tt.SetFocused(true)
	img := tt.Image()
	r, g, b, _ := img.At(400, 200).RGBA()
	if r <= g || r <= b {
		t.Fatalf("the content must show the red background over white, got r=%d g=%d b=%d", r, g, b)
	}
	// The top bar shows the same picture's top, not its own crop.
	hr, hg, hb, _ := img.At(400, 25).RGBA()
	if hr <= hg || hr <= hb {
		t.Fatalf("the top bar must show the background too, got r=%d g=%d b=%d", hr, hg, hb)
	}
}

// TestThemeAccentStates 验证强调色的常态、悬浮、按下与失焦态都取自调色板：
// 不然按钮悬停时会闪回 MyGo 默认的蓝色。
func TestThemeAccentStates(t *testing.T) {
	newTestApp(t)
	var theme ui.Theme
	tt := ui.NewTester(func() {
		c := ui.Current()
		applyPalette("#ff0000")
		theme = *c.Theme()
	}, 200, 120)
	tt.Frame()
	for name, col := range map[string]s.Color{
		"accent":   theme.Accent,
		"hover":    theme.AccentHover,
		"pressed":  theme.AccentPressed,
		"inactive": theme.InactiveAccent,
	} {
		if col.R <= col.G || col.R <= col.B {
			t.Fatalf("the %s color must follow the accent, got %+v", name, col)
		}
	}
}

// TestTooltipsFollowTheTheme 验证 tooltip 与 toast 用调色板的浮层色，而不是
// MyGo 默认的反色：浅色主题下是浅色胶囊配深色字，深色主题下相反；文字始终不透明。
func TestTooltipsFollowTheTheme(t *testing.T) {
	newTestApp(t)
	for _, dark := range []bool{false, true} {
		var theme ui.Theme
		tt := ui.NewTester(func() {
			c := ui.Current()
			th := *c.Theme()
			th.Dark = dark
			c.SetTheme(&th)
			applyPalette("")
			theme = *c.Theme()
		}, 200, 120)
		tt.Frame()
		if theme.InverseText.A != 255 {
			t.Fatalf("dark=%v: the tooltip text must stay opaque, got %+v", dark, theme.InverseText)
		}
		if theme.Inverse.A != 255 {
			t.Fatalf("dark=%v: the tooltip must have a fill of its own, got %+v", dark, theme.Inverse)
		}
		// The pill sits on the window's side of the scale: light over a light
		// appearance, dark over a dark one, so it reads as part of the app.
		lum := func(c s.Color) int { return int(c.R) + int(c.G) + int(c.B) }
		if dark && lum(theme.Inverse) > lum(theme.InverseText) {
			t.Fatalf("the dark appearance needs an inverse text lighter than its pill, got %+v on %+v", theme.InverseText, theme.Inverse)
		}
		if !dark && lum(theme.Inverse) < lum(theme.InverseText) {
			t.Fatalf("the light appearance needs an inverse text darker than its pill, got %+v on %+v", theme.InverseText, theme.Inverse)
		}
	}
}

// TestPrefsAppearanceDefaults 验证背景透明度的默认与清理，以及非应用目录的
// 图标路径不会被采用。
func TestPrefsAppearanceDefaults(t *testing.T) {
	newTestApp(t)
	path := filepath.Join(dataBase(), uiStateFile)
	if err := os.WriteFile(path, []byte(`{"background_opacity":0.7}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs().BackgroundOpacity; got != 0.7 {
		t.Fatalf("the saved opacity must load, got %v", got)
	}
	if err := os.WriteFile(path, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs().BackgroundOpacity; got != 0.4 {
		t.Fatalf("without a value the opacity defaults to 0.4, got %v", got)
	}
	if err := os.WriteFile(path, []byte(`{"app_icon":"C:/elsewhere.png","background":"../wall.png"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	prefs := loadPrefs()
	if prefs.AppIcon != "" || prefs.Background != "" {
		t.Fatalf("icons outside the data folder must be dropped, got %+v", prefs)
	}
}

// indexOfText is where texts first say text, or -1 when they never do.
func indexOfText(texts []string, text string) int {
	for i, t := range texts {
		if t == text {
			return i
		}
	}
	return -1
}

// TestSettingsShowsAppearanceRows 验证外观底部有窗口透明度、程序图标与背景三行，
// 背景透明度只在选了背景图片之后出现。
func TestSettingsShowsAppearanceRows(t *testing.T) {
	app, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)
	for _, label := range []string{"Background material", "Window opacity", "Program icon", "Background"} {
		if !settings.HasText(label) {
			t.Fatalf("the appearance group must show %q, texts %q", label, settings.Texts())
		}
	}
	if settings.HasText("Background opacity") {
		t.Fatalf("the picture's opacity must wait for a picture, texts %q", settings.Texts())
	}
	if !settings.HasText("Choose icon…") || !settings.HasText("Choose image…") {
		t.Fatalf("the rows must offer their pickers, texts %q", settings.Texts())
	}
	// The window's opacity sits above the picture it fades.
	if at, bg := indexOfText(settings.Texts(), "Window opacity"), indexOfText(settings.Texts(), "Background"); at > bg {
		t.Fatalf("the window opacity belongs above the background, texts %q", settings.Texts())
	}
	// The launcher's own marks are a card of their own, titled Custom, under
	// the appearance card.
	title := indexOfText(settings.Texts(), "Custom")
	if title < 0 {
		t.Fatalf("the icon rows need a title of their own, texts %q", settings.Texts())
	}
	if bg := indexOfText(settings.Texts(), "Background"); title < bg {
		t.Fatalf("the icon card belongs under the appearance rows, texts %q", settings.Texts())
	}
	for _, label := range []string{"Icon size", "Program icon", "Window title"} {
		if at := indexOfText(settings.Texts(), label); at < title {
			t.Fatalf("%q belongs in the icon card, texts %q", label, settings.Texts())
		}
	}

	// Choosing a picture brings its opacity along.
	src := filepath.Join(absBase, "row-wall.png")
	writePNG(t, src, 40, 20, color.NRGBA{R: 255, A: 255})
	stored, err := app.customBackground(src)
	if err != nil {
		t.Fatal(err)
	}
	v.prefs.Background = stored
	v.refresh()
	settings.Frame()
	if !settings.HasText("Background opacity") {
		t.Fatalf("a chosen picture must show its opacity, texts %q", settings.Texts())
	}
}

// TestPrefsTolerateBOM 验证带 BOM 的 ui-state.json 照常读出来，而不是静默回落到
// 默认设置：记事本保存会加这个 BOM，回落等于把用户的设置清空一次。
func TestPrefsTolerateBOM(t *testing.T) {
	old := absBase
	absBase = t.TempDir()
	t.Cleanup(func() { absBase = old })
	if err := os.MkdirAll(filepath.Join(absBase, dataDir), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"theme":"dark","accent":"bang-4","window_material":"mica","icon_size":"large"}`
	path := filepath.Join(dataBase(), uiStateFile)
	if err := os.WriteFile(path, append([]byte{0xEF, 0xBB, 0xBF}, body...), 0o644); err != nil {
		t.Fatal(err)
	}
	prefs, ok := readPrefs()
	if !ok {
		t.Fatal("a leading BOM must not make the preferences unreadable")
	}
	if prefs.Theme != "dark" || prefs.Accent != "bang-4" || prefs.WindowMaterial != "mica" {
		t.Fatalf("the preferences must read through the BOM, got %+v", prefs)
	}
}
