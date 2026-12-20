package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestScrollViewToggleByIcon 验证左上角图标切换卷轴视图并写回偏好，卷轴里所有
// 页面连成一条显示。
func TestScrollViewToggleByIcon(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	addPage(app, "second", "Second", "c")
	v.refresh()
	tt.Frame()

	if v.prefs.ScrollView {
		t.Fatal("the paged layout must be the default")
	}
	if err := tt.Click("Switch layout"); err != nil {
		t.Fatalf("click the window icon: %v", err)
	}
	if !v.prefs.ScrollView || !loadPrefs().ScrollView {
		t.Fatal("clicking the window icon must switch to and save the scroll view")
	}
	if !tt.HasText("Default") || !tt.HasText("Second") || !tt.HasText("Alpha") {
		t.Fatalf("the scroll view must show every page and its items, texts %q", tt.Texts())
	}
	if _, ok := tt.Find("Add page"); ok {
		t.Fatalf("the scroll view must not keep the paged strip, texts %q", tt.Texts())
	}

	if err := tt.Click("Switch layout"); err != nil {
		t.Fatalf("click the window icon again: %v", err)
	}
	if v.prefs.ScrollView || loadPrefs().ScrollView {
		t.Fatal("clicking it again must go back to the paged layout")
	}
}

// TestScrollViewSetting 验证设置 → 外观 → 自定义里的卷轴视图开关。
func TestScrollViewSetting(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Appearance")
	if err := settings.Click("Toggle scroll view"); err != nil {
		t.Fatalf("toggle scroll view: %v", err)
	}
	if !v.prefs.ScrollView || !loadPrefs().ScrollView {
		t.Fatal("turning the scroll view on must be saved")
	}
	if err := settings.Click("Toggle scroll view"); err != nil {
		t.Fatalf("toggle scroll view again: %v", err)
	}
	if v.prefs.ScrollView || loadPrefs().ScrollView {
		t.Fatal("turning the scroll view off must be saved")
	}
}

// TestScrollViewHeaderJumpsAndScrolls 验证卷轴里的页标题跳到该页，滚轮自然滚动
// 而不切页，键盘能跨节选到下一节。
func TestScrollViewHeaderJumpsAndScrolls(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	first := app.store.Categories[0].GUID
	addFillerItems(t, app, 10)
	addPage(app, "second", "Second", "c")
	for i := range 30 {
		guid := fmt.Sprintf("second-%d", i)
		app.store.Apps[guid] = &AppItem{GUID: guid, Name: guid, Path: "C:/tools/" + guid + ".exe"}
		app.store.Categories[1].Slots = append(app.store.Categories[1].Slots, ptrString(guid))
	}
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	if got := v.scrollState.Y(); got != 0 {
		t.Fatalf("the scroll view starts at the top, Y=%v", got)
	}
	if err := tt.Click("Second"); err != nil {
		t.Fatalf("click the second section header: %v", err)
	}
	if got := v.scrollState.Y(); got <= 0 {
		t.Fatalf("clicking a section header must scroll to it, Y=%v", got)
	}
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("the clicked section is the active page, got %q", v.prefs.ActiveTab)
	}

	// The wheel scrolls the joined pages instead of turning the page.
	before := v.scrollState.Y()
	tt.Wheel(ui.Point{X: 360, Y: 300}, 0, 120, false, 0)
	tt.Frame()
	if v.scrollState.Y() <= before {
		t.Fatalf("the wheel must scroll the view, Y %v to %v", before, v.scrollState.Y())
	}
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("the wheel must stay in the visible section, active %q", v.prefs.ActiveTab)
	}

	// Tab moves to the first section and keeps the selection there.
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if v.prefs.ActiveTab != first {
		t.Fatalf("Home and Down must select in the first section, active %q", v.prefs.ActiveTab)
	}
}

// TestScrollViewHeaderDragReorders 验证拖动组标题把页面排到另一页之后。
func TestScrollViewHeaderDragReorders(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	addPage(app, "second", "Second", "c")
	v.prefs.Title = "Work"
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	// The window title sits in the top bar beside the app icon.
	if !tt.HasText("Work") {
		t.Fatalf("the scroll view must show the window title beside the icon, texts %q", tt.Texts())
	}
	icon, ok := tt.Find("Switch layout")
	if !ok {
		t.Fatal("no layout icon")
	}
	title, ok := tt.Find("Work")
	if !ok || title.X < icon.X+icon.W {
		t.Fatalf("the title must follow the icon, icon %+v title %+v", icon, title)
	}

	first, ok := tt.Find("Default")
	if !ok {
		t.Fatal("no first section header")
	}
	if first.H > scrollHeadHeight+0.5 {
		t.Fatalf("the section header must be %v high, got %v", scrollHeadHeight, first.H)
	}
	second, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no second section header")
	}
	tt.Drag(ui.Point{X: first.X + 40, Y: first.Y + first.H/2}, ui.Point{X: second.X + 40, Y: second.Y + second.H/2 + 4})
	tt.Frame()
	if got := app.store.Categories[0].Name; got != "Second" {
		t.Fatalf("dragging the first header after the second must reorder the pages, got %q first", got)
	}
	if got := app.store.Categories[1].Name; got != "Default" {
		t.Fatalf("the dragged page must come after the second, got %q second", got)
	}
}

// TestScrollViewNativeFrameOmitsTitle 验证使用系统标题栏时，卷轴顶栏不再重复
// 显示窗口标题；自绘边框时才在图标右侧显示。
func TestScrollViewNativeFrameOmitsTitle(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	v.prefs.Title = "Work"
	v.prefs.CustomWindowFrame = false
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()
	if tt.HasText("Work") {
		t.Fatalf("the native title bar already shows the title, texts %q", tt.Texts())
	}
}
