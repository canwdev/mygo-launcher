package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// newTestView builds the view of a test app and its window's tester, focused as
// a window the user just clicked is: the first click on an unfocused window
// only focuses it, and would otherwise be lost.
func newTestView(t *testing.T, width, height int) (*App, *view, *ui.Tester) {
	t.Helper()
	app := newTestApp(t)
	seedItems(t, app)
	v := newView(app)
	tt := ui.NewTester(v.view, float32(width), float32(height))
	tt.SetFocused(true)
	return app, v, tt
}

// showAddButton turns on the optional floating add button and rebuilds the
// main window, as the settings switch does.
func showAddButton(v *view, tt *ui.Tester) {
	v.prefs.ShowFab = true
	v.refresh()
	tt.Frame()
}

// seedItems puts two items in the store's first tab.
func seedItems(t *testing.T, app *App) {
	t.Helper()
	app.store.Apps["a"] = &AppItem{GUID: "a", Name: "Alpha", Path: "C:/tools/alpha.exe", RuntimeMs: 3_600_000}
	app.store.Apps["b"] = &AppItem{GUID: "b", Name: "Beta", Path: "C:/tools/beta.exe"}
	app.store.Categories[0].Name = "Default" // the store names it in the system's language
	app.store.Categories[0].Slots = []*string{ptrString("a"), ptrString("b")}
	app.runtimeStats["a"] = 3_600_000
	app.runtimeStats["b"] = 0
}

// clickMenu opens a popover menu by clicking its button and chooses the entry
// labeled item: MyGo draws the menu in the window, so its entries are elements
// the tester clicks.
func clickMenu(tt *ui.Tester, button, item string) error {
	if err := tt.Click(button); err != nil {
		return err
	}
	return tt.Click(item)
}

// menuHas reports whether the system menu showing has an item labeled label:
// right-click menus are the platform's own now, which the tester records
// instead of drawing them in the window.
func menuHas(tt *ui.Tester, label string) bool {
	for _, l := range tt.Menu() {
		if l == label {
			return true
		}
	}
	return false
}

// chooseMenu chooses the item labeled label of the system menu showing.
func chooseMenu(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatalf("choose %s: %v", label, err)
	}
}

// newTestSettings drives the settings window's content headlessly: openSettings
// needs a real window, so the content is tested on its own.
func newTestSettings(t *testing.T, v *view) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(v.settingsView, 780, 640)
	tt.SetFocused(true)
	return tt
}

// openSettingsPage opens a page from the settings' sidebar.
func openSettingsPage(t *testing.T, settings *ui.Tester, page string) {
	t.Helper()
	if err := settings.Click(page); err != nil {
		t.Fatalf("open the %s page: %v", page, err)
	}
	settings.Frame()
}

// TestViewShowsItems 验证网格把 tab 里的条目画出来。
func TestViewShowsItems(t *testing.T) {
	_, _, tt := newTestView(t, 720, 460)

	if !tt.HasText("Alpha") || !tt.HasText("Beta") {
		t.Fatalf("the list must show every item, texts %q", tt.Texts())
	}
	if !tt.HasText("Default") {
		t.Fatalf("the tab strip must show the tab's name, texts %q", tt.Texts())
	}
}

// TestViewOpensItemEditor 走一遍条目的右键菜单：「Edit」打开编辑对话框，改名
// 保存后写回 store。
func TestViewOpensItemEditor(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)

	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("right click on the row: %v", err)
	}
	chooseMenu(t, tt, "Edit")
	if !tt.HasText("Edit item") {
		t.Fatalf("the item dialog must open, texts %q", tt.Texts())
	}
	if !tt.HasText("Run as administrator") || !tt.HasText("Working directory") || !tt.HasText("Path or command") {
		t.Fatalf("the dialog must show every field, texts %q", tt.Texts())
	}

	if err := tt.Click("Name"); err != nil {
		t.Fatalf("focus the name field: %v", err)
	}
	tt.Type("Renamed") // the field holds the item's name, so this appends
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("save: %v", err)
	}
	if len(tt.Texts()) == 0 {
		t.Fatal("the window must still draw after the dialog closed")
	}
	if got := app.store.Apps["a"].Name; got != "AlphaRenamed" {
		t.Fatalf("the dialog must write the item, name %q", got)
	}
	if tt.HasText("Edit item") {
		t.Fatalf("the dialog must close after saving, texts %q", tt.Texts())
	}
}

// TestViewMarksElevatedItems 验证以管理员身份运行的条目在图标左下角显示盾牌，
// 不再放在名称前面。
func TestViewMarksElevatedItems(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)
	app.store.Apps["a"].RunAsAdmin = true
	app.view.refresh()
	tt.Frame()

	name, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	badge, ok := tt.AccessNamed("Run as administrator")
	if !ok {
		t.Fatalf("an elevated item must show the shield, texts %q", tt.Texts())
	}
	if badge.Bounds.Y+badge.Bounds.H > name.Y {
		t.Fatalf("the shield must sit above the name, badge %+v name %+v", badge.Bounds, name)
	}
	if badge.Bounds.X+badge.Bounds.W/2 >= name.X+name.W/2 {
		t.Fatalf("the shield must sit at the icon's left, badge %+v name %+v", badge.Bounds, name)
	}
}

// TestViewSearch 验证搜索浮层：打开、输入过滤、点击结果定位。
func TestViewSearch(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)

	if err := tt.Click("Search"); err != nil {
		t.Fatalf("open the search: %v", err)
	}
	if tt.HasText("Type to search") || tt.HasText("navigate") {
		t.Fatalf("the search must not show hints, texts %q", tt.Texts())
	}
	// The placeholder is what an empty field shows, which assistive
	// technology reads as the field's placeholder rather than its text.
	field, ok := tt.AccessByRole(ui.RoleTextField, "")
	if !ok {
		t.Fatalf("the search must show its field, texts %q", tt.Texts())
	}
	if field.Placeholder != "Search programs…" {
		t.Fatalf("the field must show its placeholder, got %q", field.Placeholder)
	}
	tt.Type("bet")
	if !tt.HasText("Beta") {
		t.Fatalf("the search must filter the items, texts %q", tt.Texts())
	}
	if hits := v.searchHits(); len(hits) != 1 || hits[0].guid != "b" {
		t.Fatalf("search hits = %+v", hits)
	}
	if app.store.Apps["b"] == nil {
		t.Fatal("the store must not change while searching")
	}
	if err := tt.Click("Clear"); err != nil {
		t.Fatalf("clear the search: %v", err)
	}
	if v.searchQuery.Peek() != "" {
		t.Fatalf("clearing must empty the query, got %q", v.searchQuery.Peek())
	}
}

// TestViewSearchListsEveryHit 验证命中不止一条时每条都画出来：结果行的「定位」
// 十字只在悬停或选中时出现，它的样式是常量（ui.LiveOpacity 放进 s.Hover 会
// panic，曾经在真窗口里输入内容就闪退）。
func TestViewSearchListsEveryHit(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	v.openSearch()
	tt.Frame()
	tt.Type("a")

	hits := v.searchHits()
	if len(hits) < 2 {
		t.Fatalf("the query must find both items, hits %+v", hits)
	}
	for _, hit := range hits {
		if !tt.HasText(hit.name) {
			t.Fatalf("every hit must show, %q is missing, texts %q", hit.name, tt.Texts())
		}
	}
	// Choosing another row is a property of the rows, not a rebuild.
	rev := v.structRev.Peek()
	tt.Key(0, ui.KeyDown)
	if v.searchChosen.Peek() != 1 {
		t.Fatalf("Down must choose the second hit, chosen %d", v.searchChosen.Peek())
	}
	if got := v.structRev.Peek(); got != rev {
		t.Fatalf("an arrow key must move the choice without building, rev %d to %d", rev, got)
	}
	if !tt.HasText("Beta") {
		t.Fatalf("the rows must stay after choosing, texts %q", tt.Texts())
	}
}

// TestViewSearchKeysWalkTheWholeList 验证方向键走到结果列表的末尾时列表自己
// 滚动：命中比一屏多时，后面的行不再够不着。
func TestViewSearchKeysWalkTheWholeList(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	addFillerItems(t, app, 14)
	tt.Frame()
	v.openSearch()
	tt.Frame()
	tt.Type("hit")
	tt.Frame()

	hits := v.searchHits()
	if len(hits) <= searchListRows {
		t.Fatalf("the query must find more than a screenful, got %d", len(hits))
	}
	if len(v.searchRows) != len(hits) {
		t.Fatalf("every hit must be a row, rows %d of %d", len(v.searchRows), len(hits))
	}
	// The list's viewport, as it shows the rows: where the first one is, and
	// as tall as it was given.
	top := v.searchRows[0].Bounds().Y
	height := v.searchListH
	if h := v.searchRows[0].Bounds().H; h <= 0 || height <= 0 {
		t.Fatalf("the rows must be laid out, row %+v list %v", v.searchRows[0].Bounds(), height)
	}

	for range len(hits) - 1 {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
	}
	if got := v.searchChosen.Peek(); got != len(hits)-1 {
		t.Fatalf("the keys must reach the last hit, chosen %d of %d", got, len(hits))
	}
	last := v.searchRows[len(v.searchRows)-1].Bounds()
	if last.Y+last.H > top+height+0.5 {
		t.Fatalf("the list must scroll the last row into view, row %+v in [%v, %v]", last, top, top+height)
	}
	if first := v.searchRows[0].Bounds(); first.Y+first.H > top {
		t.Fatalf("the first row must scroll out of the list, row %+v under %v", first, top)
	}
	if top+height > 460 {
		t.Fatalf("the list must stay inside the window, its foot at %v", top+height)
	}
}

// TestViewSearchHoverChoosesOneRow 验证指针停在结果行上就选中它：旧版只有选中
// 的一行带底色，悬停再画一层会和键盘选中的行同时亮，看着像选了两行。
func TestViewSearchHoverChoosesOneRow(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	v.openSearch()
	tt.Frame()
	tt.Type("a")
	tt.Frame()

	hits := v.searchHits()
	if len(hits) < 2 {
		t.Fatalf("the query must find both items, hits %+v", hits)
	}
	row := v.searchRows[1].Bounds()
	tt.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	tt.Frame()
	if got := v.searchChosen.Peek(); got != 1 {
		t.Fatalf("the pointer must choose the row it rests on, chosen %d", got)
	}
	// The keys move the choice off the row under the pointer, and the row it
	// left paints nothing: one accent fill, not two.
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if got := v.searchChosen.Peek(); got != 0 {
		t.Fatalf("Up must move the choice off the hovered row, chosen %d", got)
	}
	img := tt.Image()
	accent := v.pal.accent
	filled := 0
	for _, r := range v.searchRows {
		b := r.Bounds()
		if b.W == 0 {
			continue
		}
		// The row's own fill, low at its left edge: the icon and the name sit
		// in the middle of it.
		pr, pg, pb, _ := img.At(int(b.X)+12, int(b.Y)+int(b.H)-5).RGBA()
		if uint8(pr>>8) == accent.R && uint8(pg>>8) == accent.G && uint8(pb>>8) == accent.B {
			filled++
		}
	}
	if filled != 1 {
		t.Fatalf("one row must wear the accent, got %d", filled)
	}
}

// TestViewSearchLocateSelectsAndScrolls 验证分页视图里从搜索结果定位会切到目标页面、
// 把目标格滚进视野，并把它设为键盘选择和焦点，后续回车与方向键从它出发。
func TestViewSearchLocateSelectsAndScrolls(t *testing.T) {
	app, v, tt := newTestView(t, 720, 300)
	addPage(app, "second", "Second", "target")
	app.store.Apps["target"].Name = "Locate Target"
	second := &app.store.Categories[1]
	second.Slots = nil
	for i := range 25 {
		guid := fmt.Sprintf("fill-%02d", i)
		app.store.Apps[guid] = &AppItem{GUID: guid, Name: guid, Path: "C:/tools/" + guid + ".exe"}
		second.Slots = append(second.Slots, ptrString(guid))
	}
	targetSlot := 25
	second.Slots = append(second.Slots, ptrString("target"))
	v.refresh()
	tt.Frame()

	v.openSearch()
	tt.Frame()
	tt.Type("Locate Target")
	tt.Frame()
	if err := tt.Click("Locate in page"); err != nil {
		t.Fatalf("locate the hit: %v", err)
	}
	tt.Frame()

	want := cellRef{tab: "second", slot: targetSlot}
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("locating must show the item's page, active %q", v.prefs.ActiveTab)
	}
	if v.sel.Peek() != want || v.keyFocus.Peek() != want {
		t.Fatalf("locating must choose and focus the cell, sel %+v focus %+v want %+v", v.sel.Peek(), v.keyFocus.Peek(), want)
	}
	if !v.keyboardNav.Peek() || v.keySelTab != "second" || v.keySel != targetSlot {
		t.Fatalf("the located cell must be the keyboard's choice, nav=%v tab=%q slot=%d", v.keyboardNav.Peek(), v.keySelTab, v.keySel)
	}
	pv := v.pageState(v.app.tab("second"))
	if pv.gridScroll.Y() <= 0 {
		t.Fatalf("locating a cell below the fold must scroll the page, Y=%v", pv.gridScroll.Y())
	}
	r := v.cellRect(v.app.tab("second"), targetSlot, v.icons())
	if r.Y < headerHeight || r.Y+r.H > 300 {
		t.Fatalf("the located cell must show in the window, rect %+v", r)
	}
}

// addFillerItems puts n extra items named "Hit 00"… in the first tab: more
// cells than one screen of the grid holds, and more search hits than the
// results list shows at once.
func addFillerItems(t *testing.T, app *App, n int) {
	t.Helper()
	slots := app.store.Categories[0].Slots
	for i := range n {
		guid := fmt.Sprintf("hit-%02d", i)
		app.store.Apps[guid] = &AppItem{GUID: guid, Name: fmt.Sprintf("Hit %02d", i), Path: "C:/tools/hit.exe"}
		slots = append(slots, ptrString(guid))
	}
	app.store.Categories[0].Slots = slots
}

// TestViewTabsAddRename 验证页面的增、改名与切换：点新建只先打开名称弹窗，确认后才新建。
func TestViewTabsAddRename(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)

	if err := tt.Click("Add page"); err != nil {
		t.Fatalf("open the new page dialog: %v", err)
	}
	if len(app.store.Categories) != 1 {
		t.Fatalf("the page must not be created before its name is confirmed, got %+v", app.store.Categories)
	}
	if err := tt.Click("OK"); err != nil {
		t.Fatalf("confirm the new page: %v", err)
	}
	if len(app.store.Categories) != 2 {
		t.Fatalf("adding a page must append one, got %+v", app.store.Categories)
	}
	if !tt.HasText("New Page") {
		t.Fatalf("the new page must show in the strip, texts %q", tt.Texts())
	}

	if err := tt.RightClick("New Page"); err != nil {
		t.Fatalf("open the page menu: %v", err)
	}
	chooseMenu(t, tt, "Rename")
	if !tt.HasText("Rename Page") {
		t.Fatalf("the rename dialog must open, texts %q", tt.Texts())
	}
	tt.Type(" 2")
	if err := tt.Click("OK"); err != nil {
		t.Fatalf("confirm the rename: %v", err)
	}
	if !tt.HasText("New Page 2") {
		t.Fatalf("the renamed page must show, texts %q", tt.Texts())
	}
	if app.store.Categories[1].Name != "New Page 2" {
		t.Fatalf("the rename must be saved, got %q", app.store.Categories[1].Name)
	}
}

// TestViewAddPageDialogTakesName 验证新建页面弹窗的输入框带着默认名称，可以改成别的
// 名称；取消则什么都不新建。
func TestViewAddPageDialogTakesName(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)

	if err := tt.Click("Add page"); err != nil {
		t.Fatalf("open the new page dialog: %v", err)
	}
	tt.Type(" Custom")
	if err := tt.Click("OK"); err != nil {
		t.Fatalf("confirm the new page: %v", err)
	}
	if len(app.store.Categories) != 2 {
		t.Fatalf("confirming must append a page, got %+v", app.store.Categories)
	}
	if got := app.store.Categories[1].Name; got != "New Page Custom" {
		t.Fatalf("the new page must take the typed name, got %q", got)
	}
	if v.prefs.ActiveTab != app.store.Categories[1].GUID {
		t.Fatalf("the new page must be shown, active %q", v.prefs.ActiveTab)
	}

	if err := tt.Click("Add page"); err != nil {
		t.Fatalf("open the new page dialog again: %v", err)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("cancel the new page: %v", err)
	}
	if len(app.store.Categories) != 2 {
		t.Fatalf("cancelling must create no page, got %+v", app.store.Categories)
	}
}

// addPageByClick opens the new page dialog from the toolbar's + and confirms
// the default name.
func addPageByClick(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Add page"); err != nil {
		t.Fatalf("open the new page dialog: %v", err)
	}
	if err := tt.Click("OK"); err != nil {
		t.Fatalf("confirm the new page: %v", err)
	}
}

// TestViewLastPageCannotBeRemoved 验证只剩一个页面时菜单里没有「Remove」入口，
// 即使直接请求也不会删掉它。
func TestViewLastPageCannotBeRemoved(t *testing.T) {
	t.Run("only page", func(t *testing.T) {
		app, v, tt := newTestView(t, 720, 460)

		v.requestDeleteTab(app.store.Categories[0].GUID, "Default")
		if len(app.store.Categories) != 1 {
			t.Fatalf("the only page must stay, got %d pages", len(app.store.Categories))
		}
		if err := tt.RightClick("Default"); err != nil {
			t.Fatalf("open the page menu: %v", err)
		}
		if menuHas(tt, "Remove") {
			t.Fatalf("the only page must not offer Remove, menu %q", tt.Menu())
		}
	})
	t.Run("another page", func(t *testing.T) {
		_, v, tt := newTestView(t, 720, 460)
		v.addTab()
		tt.Frame()

		if err := tt.RightClick("Default"); err != nil {
			t.Fatalf("open the page menu: %v", err)
		}
		if !menuHas(tt, "Remove") {
			t.Fatalf("a page beside another must offer Remove, menu %q", tt.Menu())
		}
	})
}

// TestTabMenuLaunchesAllItems 验证页面右键菜单把一键启动整页放在创建副本下面、
// 不分隔，点击后先确认，确认后按槽位尝试启动页面里的每个条目，跳过空白。
func TestTabMenuLaunchesAllItems(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	app.store.Categories[0].Slots = []*string{ptrString("a"), nil, ptrString("b")}
	v.refresh()
	tt.Frame()

	if err := tt.RightClick("Default"); err != nil {
		t.Fatalf("open the page menu: %v", err)
	}
	menu := tt.Menu()
	if len(menu) != 4 || menu[0] != "Rename" || menu[1] != "Duplicate" || menu[2] != "Launch All Items" || menu[3] != "New" {
		t.Fatalf("the launch entry must follow Duplicate without a separator and New must follow it, menu %q", menu)
	}
	chooseMenu(t, tt, "Launch All Items")
	if !tt.HasText("Launch all items in page \"Default\"?") {
		t.Fatalf("launching the page must ask first, texts %q", tt.Texts())
	}
	if len(v.launchAt) != 0 {
		t.Fatalf("nothing may launch before the confirmation, launchAt %+v", v.launchAt)
	}
	if err := tt.Click("OK"); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	tt.Frame()

	for _, guid := range []string{"a", "b"} {
		if _, ok := v.launchAt[guid]; !ok {
			t.Fatalf("launching all items must attempt %q, launchAt %+v", guid, v.launchAt)
		}
	}
}

// TestItemMenuInsertsBlank 验证条目菜单提供「插入空白」。
func TestItemMenuInsertsBlank(t *testing.T) {
	_, _, tt := newTestView(t, 720, 460)

	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("open the item menu: %v", err)
	}
	if !menuHas(tt, "Insert blank") {
		t.Fatalf("a cell must offer Insert blank, menu %q", tt.Menu())
	}
}

// TestItemMenuReportsMissingFileActions 验证路径为空或不存在时，点「打开所在文件夹」
// 或「更新图标」会提示不可用，而不是没有反应。
func TestItemMenuReportsMissingFileActions(t *testing.T) {
	const missing = "This item's file or folder does not exist"
	_, v, tt := newTestView(t, 720, 460)

	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("open the item menu: %v", err)
	}
	chooseMenu(t, tt, "Open folder…")
	if !tt.HasText(missing) {
		t.Fatalf("a missing file must be reported, texts %q", tt.Texts())
	}

	tt.Close()
	tt = ui.NewTester(v.view, 720, 460)
	tt.SetFocused(true)
	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("open the item menu again: %v", err)
	}
	chooseMenu(t, tt, "Edit")
	if err := clickMenu(tt, "Icon actions", "Update icon"); err != nil {
		t.Fatalf("choose Update icon: %v", err)
	}
	if !tt.HasText(missing) {
		t.Fatalf("updating a missing file must be reported, texts %q", tt.Texts())
	}
}

// TestDialogsFitNarrowWindow 验证窗口很窄时，对话框的输入框和按钮仍留在窗口内。
func TestDialogsFitNarrowWindow(t *testing.T) {
	const width float32 = 420
	fit := func(t *testing.T, tt *ui.Tester, labels ...string) {
		t.Helper()
		for _, label := range labels {
			info, ok := tt.AccessNamed(label)
			if !ok {
				t.Fatalf("%q must show in the dialog, texts %q", label, tt.Texts())
			}
			if info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > width {
				t.Fatalf("%q must stay inside the window, bounds %+v", label, info.Bounds)
			}
		}
	}

	t.Run("item", func(t *testing.T) {
		_, v, tt := newTestView(t, int(width), 460)
		v.openEdit("a")
		tt.Frame()
		fit(t, tt, "Browse…", "System icons…", "Cancel", "Save", "More actions")
	})
	t.Run("rename", func(t *testing.T) {
		_, v, tt := newTestView(t, int(width), 460)
		v.openItemRename("a", "Alpha")
		tt.Frame()
		fit(t, tt, "Cancel", "OK")
	})
	t.Run("runtime", func(t *testing.T) {
		_, v, tt := newTestView(t, int(width), 460)
		v.openRuntime("a")
		tt.Frame()
		fit(t, tt, "Cancel", "Save")
	})
	t.Run("search", func(t *testing.T) {
		_, v, tt := newTestView(t, int(width), 460)
		v.openSearch()
		tt.Frame()
		field, ok := tt.AccessByRole(ui.RoleTextField, "")
		if !ok {
			t.Fatalf("the search must show its field, texts %q", tt.Texts())
		}
		if field.Bounds.X < 0 || field.Bounds.X+field.Bounds.W > width {
			t.Fatalf("the search field must stay inside the window, bounds %+v", field.Bounds)
		}
	})
}

// TestViewRunReportsMissingPath 验证启动条目时先检查路径，失效时提示。
func TestViewRunReportsMissingPath(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)

	v.runItem("a")
	tt.Frame()
	if !tt.HasText("This item's file or folder does not exist") {
		t.Fatalf("a missing path must be reported before the launch, texts %q", tt.Texts())
	}
}

// TestViewRuntimeFieldIsClickable 验证网格单元左上角的时长可以点开编辑。
func TestViewRuntimeFieldIsClickable(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)
	app.settings.AutoTime = true
	app.view.refresh()
	tt.Frame()

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	tt.MoveTo(ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	tt.Frame()
	runtime, ok := tt.AccessNamed("1h")
	if !ok {
		t.Fatalf("the hovered cell must show its runtime, texts %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: runtime.Bounds.X + runtime.Bounds.W/2, Y: runtime.Bounds.Y + runtime.Bounds.H/2})
	tt.Frame()
	if !tt.HasText("Edit runtime") {
		t.Fatalf("a click on the runtime must edit it, texts %q", tt.Texts())
	}
}

// TestViewHidesRuntimeForNonPrograms 验证文件夹、文件和 shell 目标不显示计时器：只
// 有会被跟踪启动的程序才有运行时长，它们的旧时长也不画。
func TestViewHidesRuntimeForNonPrograms(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)
	dir := filepath.Join(absBase, "Folder")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	app.store.Apps = map[string]*AppItem{
		"dir":  {GUID: "dir", Name: "Folder", Path: dir, RuntimeMs: 7_200_000},
		"file": {GUID: "file", Name: "Note", Path: filepath.Join(absBase, "note.txt")},
		"url":  {GUID: "url", Name: "Site", Path: "https://example.com"},
		"prog": {GUID: "prog", Name: "Tool", Path: "C:/tools/tool.exe", RuntimeMs: 3_600_000},
	}
	app.store.Categories[0].Slots = []*string{
		ptrString("dir"), ptrString("file"), ptrString("url"), ptrString("prog"),
	}
	app.settings.AutoTime = true
	app.view.refresh()
	app.runtimeStats["dir"], app.runtimeStats["prog"] = 7_200_000, 3_600_000
	tt.Frame()

	hover := func(name string) {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no cell %q, texts %q", name, tt.Texts())
		}
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Frame()
	}

	for _, name := range []string{"Folder", "Note", "Site"} {
		hover(name)
		if tt.HasText("2h") || tt.HasText("1h") || tt.HasText("--") {
			t.Fatalf("cell %q must show no timer, texts %q", name, tt.Texts())
		}
	}

	hover("Tool")
	if !tt.HasText("1h") {
		t.Fatalf("a program's cell must keep its timer, texts %q", tt.Texts())
	}
}

// TestViewOffersUpdateIcon 验证编辑条目的操作菜单始终提供「更新图标」，
// 不管当前图标是自动缓存、自定义还是应用目录外的路径。
func TestViewOffersUpdateIcon(t *testing.T) {
	for _, tc := range []struct{ name, icon string }{
		{"outside", `C:\pictures\a.png`},
		{"custom", "./" + customIconsDir + "/a.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _, tt := newTestView(t, 720, 460)
			app.store.Apps["a"].Icon = tc.icon
			tt.Frame()
			if err := tt.RightClick("Alpha"); err != nil {
				t.Fatalf("open the item menu: %v", err)
			}
			chooseMenu(t, tt, "Edit")
			if err := tt.Click("Icon actions"); err != nil {
				t.Fatalf("open the icon actions menu: %v", err)
			}
			if !tt.HasText("Update icon") {
				t.Fatalf("the icon actions menu must offer Update icon, texts %q", tt.Texts())
			}
		})
	}
}

// TestViewShowsIconIndexForPrograms 验证图标是程序或 DLL 时才显示序号输入框。
func TestViewShowsIconIndexForPrograms(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	v.openEdit("a")
	tt.Frame()
	if tt.HasText("Index") {
		t.Fatalf("an image icon needs no index, texts %q", tt.Texts())
	}
	v.editIcon.Set(`C:\Windows\System32\shell32.dll`)
	tt.Frame()
	if !tt.HasText("Index") {
		t.Fatalf("a DLL icon needs an index field, texts %q", tt.Texts())
	}
}

// TestViewIconPickerFillsFileAndIndex 验证「系统图标…」把选择器返回的文件和
// 序号一起写进图标字段，并且从当前程序图标和序号开始。
func TestViewIconPickerFillsFileAndIndex(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	v.openEdit("a")
	tt.Frame()

	old := showIconPicker
	t.Cleanup(func() { showIconPicker = old })

	type asked struct {
		path  string
		index int
	}
	var start asked
	showIconPicker = func(parent *mygo.Window, path string, index int) (string, int, bool) {
		start = asked{path, index}
		return `C:\Windows\System32\imageres.dll`, -101, true
	}
	if err := tt.Click("System icons…"); err != nil {
		t.Fatal(err)
	}
	if start.path != "" || start.index != 0 {
		t.Fatalf("an icon without an index must start the picker empty, asked %+v", start)
	}
	if got := absPath(v.editIcon.Peek()); got != `C:\Windows\System32\imageres.dll` {
		t.Fatalf("the picked file must fill the icon field, got %q", v.editIcon.Peek())
	}
	if v.editIconIndex.Peek() != "-101" {
		t.Fatalf("the picked index must fill the index field, got %q", v.editIconIndex.Peek())
	}
	tt.Frame()
	if !tt.HasText("Index") {
		t.Fatalf("an icon resource must show its index field, texts %q", tt.Texts())
	}

	v.editIcon.Set(`C:\Windows\System32\shell32.dll`)
	v.editIconIndex.Set("3")
	tt.Frame()
	showIconPicker = func(parent *mygo.Window, path string, index int) (string, int, bool) {
		start = asked{path, index}
		return "", 0, false
	}
	if err := tt.Click("System icons…"); err != nil {
		t.Fatal(err)
	}
	if start.index != 3 || !strings.EqualFold(filepath.Base(start.path), "shell32.dll") {
		t.Fatalf("the picker must start at the icon's file and index, asked %+v", start)
	}
	if v.editIcon.Peek() != `C:\Windows\System32\shell32.dll` || v.editIconIndex.Peek() != "3" {
		t.Fatalf("a cancelled picker must keep the fields, got %q %q", v.editIcon.Peek(), v.editIconIndex.Peek())
	}
}

// TestViewSettingsAppIconPicksFromShell 验证设置里的程序图标也能用系统图标
// 选择器，选中的图标被收进 custom-icons 并保存。
func TestViewSettingsAppIconPicksFromShell(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)

	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	if _, err := os.Stat(exe); err != nil {
		t.Skipf("no %s: %v", exe, err)
	}
	old := showIconPicker
	t.Cleanup(func() { showIconPicker = old })
	showIconPicker = func(parent *mygo.Window, path string, index int) (string, int, bool) {
		return exe, 0, true
	}
	if err := settings.Click("System icons…"); err != nil {
		t.Fatal(err)
	}
	if !isCustomIcon(v.prefs.AppIcon) {
		t.Fatalf("the picked icon must be stored in custom-icons, got %q", v.prefs.AppIcon)
	}
	if got := loadPrefs().AppIcon; got != v.prefs.AppIcon {
		t.Fatalf("the icon must be saved, got %q", got)
	}
}

// TestViewSettingsChangesWindowTitle 验证设置 → 外观的窗口标题：按钮打开输入框，
// 确定后标题写进偏好，空标题回到应用名。
func TestViewSettingsChangesWindowTitle(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)

	if v.appTitle() != appName {
		t.Fatalf("the default title must be the app name, got %q", v.appTitle())
	}
	if err := settings.Click("Edit"); err != nil {
		t.Fatalf("open the title dialog: %v", err)
	}
	if !settings.HasText("Window title") {
		t.Fatalf("the title dialog must open, texts %q", settings.Texts())
	}
	settings.Type("Work")
	if err := settings.Click("OK"); err != nil {
		t.Fatalf("confirm the title: %v", err)
	}
	if v.prefs.Title != "Work" {
		t.Fatalf("the title must be remembered, got %q", v.prefs.Title)
	}
	if got := loadPrefs().Title; got != "Work" {
		t.Fatalf("the title must be saved, got %q", got)
	}
	if !settings.HasText("Work") {
		t.Fatalf("the row must show the new title, texts %q", settings.Texts())
	}
	v.prefs.Title = "  "
	v.refresh()
	v.refresh()
	if v.appTitle() != appName {
		t.Fatalf("a blank title must fall back to the app name, got %q", v.appTitle())
	}
}

// TestViewSettingsChoosesLanguage 验证语言下拉框把选择写进 launcher-settings.json；
// 无头环境没有应用语言可改，所以只检查偏好。
func TestViewSettingsChoosesLanguage(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)

	if err := settings.Click("English"); err != nil {
		t.Fatalf("open the language dropdown: %v", err)
	}
	if err := settings.Click("简体中文"); err != nil {
		t.Fatalf("choose 简体中文: %v", err)
	}
	if v.prefs.Language != "zh-Hans" {
		t.Fatalf("the language must be remembered, got %q", v.prefs.Language)
	}
	if got := loadPrefs().Language; got != "zh-Hans" {
		t.Fatalf("the language must be saved, got %q", got)
	}

	settings.Frame()
	if err := settings.Click("简体中文"); err != nil {
		t.Fatalf("open the language dropdown again: %v", err)
	}
	if err := settings.Click("English"); err != nil {
		t.Fatalf("choose English: %v", err)
	}
	if v.prefs.Language != "en" {
		t.Fatalf("the language must change, got %q", v.prefs.Language)
	}
}

// TestViewSettingsTogglesBackgroundOnClose 验证「关闭后在托盘运行」默认开启，开关
// 写回 store。
func TestViewSettingsTogglesBackgroundOnClose(t *testing.T) {
	app, v, _ := newTestView(t, 720, 460)
	if !app.settings.BackgroundOnClose {
		t.Fatal("running in the background must be on by default")
	}
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Behavior")
	// The groups push the row below the window: scroll the page to it.
	settings.Scroll(ui.Point{X: 600, Y: 400}, 0, 400)
	settings.Frame()

	if err := settings.Click("Toggle keep running in the tray"); err != nil {
		t.Fatalf("run in background: %v", err)
	}
	if app.settings.BackgroundOnClose {
		t.Fatal("the toggle must turn running in the background off")
	}
	if loadPrefs().BackgroundOnClose {
		t.Fatal("the setting must be saved")
	}
	if err := settings.Click("Toggle keep running in the tray"); err != nil {
		t.Fatalf("run in background again: %v", err)
	}
	if !app.settings.BackgroundOnClose {
		t.Fatal("the toggle must turn running in the background back on")
	}
}

// TestViewSettingsTogglesTrayOnly 验证「不在任务栏显示」写回 launcher-settings.json，并且需要
// 「关闭后在托盘运行」：关掉后台运行时模式一起关掉，后台关闭时开关无效。
func TestViewSettingsTogglesTrayOnly(t *testing.T) {
	app, v, _ := newTestView(t, 720, 460)
	if v.prefs.TrayOnly {
		t.Fatal("the tray-only mode must be off by default")
	}
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Behavior")
	// The groups push the last row below the window: scroll the page to it.
	settings.Scroll(ui.Point{X: 600, Y: 400}, 0, 400)
	settings.Frame()
	if err := settings.Click("Toggle hide from taskbar"); err != nil {
		t.Fatalf("tray only: %v", err)
	}
	if !v.prefs.TrayOnly || !loadPrefs().TrayOnly {
		t.Fatal("the tray-only preference must be kept")
	}

	v.setBackgroundOnClose(false)
	if app.settings.BackgroundOnClose || v.prefs.TrayOnly || loadPrefs().TrayOnly {
		t.Fatal("the tray-only mode must go with running in the background")
	}

	settings.Frame()
	_ = settings.Click("Toggle hide from taskbar")
	if v.prefs.TrayOnly {
		t.Fatal("a disabled switch must not turn the mode on")
	}
}

// TestTrayOnlyNeedsBackgroundAtStartup 验证数据里留下「不在任务栏显示」、但后台运行已关时，
// 视图启动就把它关掉。
func TestTrayOnlyNeedsBackgroundAtStartup(t *testing.T) {
	app, _, _ := newTestView(t, 720, 460)
	prefs := loadPrefs()
	prefs.TrayOnly = true
	prefs.BackgroundOnClose = false
	savePrefs(prefs)
	app.view.refresh()

	v := newView(app)
	if v.prefs.TrayOnly || loadPrefs().TrayOnly {
		t.Fatal("the tray-only mode must turn off without running in the background")
	}
}

// TestViewSettingsTogglesGPU 验证设置里的 GPU 绘制开关写回 launcher-settings.json、默认开启，
// 换绘图方式要重启才生效，所以开关一动就重启程序。关掉的值必须写进文件：默认值也是
// 布尔真时，omitempty 会让「关」在下次启动时变回「开」。
func TestViewSettingsTogglesGPU(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	if !v.prefs.GPU {
		t.Fatal("drawing with the GPU must be the default")
	}
	old := relaunchApp
	relaunched := 0
	relaunchApp = func() { relaunched++ }
	t.Cleanup(func() { relaunchApp = old })

	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Behavior")
	if err := settings.Click("Toggle GPU drawing"); err != nil {
		t.Fatalf("toggle GPU drawing: %v", err)
	}
	if v.prefs.GPU || loadPrefs().GPU {
		t.Fatal("turning the GPU off must be kept, even though it is the default")
	}
	if relaunched != 1 {
		t.Fatalf("the app must restart itself once, restarted %d times", relaunched)
	}
}

// TestViewSettingsTogglesCustomWindowFrame 验证「自绘窗口边框」默认开启，开关写回
// launcher-settings.json，并且像背景材质和 GPU 绘制一样需要重启应用才生效。关掉的值必须
// 写进文件：默认值是布尔真时，omitempty 会让「关」在下次启动时变回「开」。
func TestViewSettingsTogglesCustomWindowFrame(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	if !v.prefs.CustomWindowFrame {
		t.Fatal("the custom window frame must be on by default")
	}
	old := relaunchApp
	relaunched := 0
	relaunchApp = func() { relaunched++ }
	t.Cleanup(func() { relaunchApp = old })

	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Appearance")
	if err := settings.Click("Toggle custom window frame"); err != nil {
		t.Fatalf("toggle custom window frame: %v", err)
	}
	if v.prefs.CustomWindowFrame || loadPrefs().CustomWindowFrame {
		t.Fatal("turning the custom window frame off must be kept")
	}
	if relaunched != 1 {
		t.Fatalf("the app must restart itself once, restarted %d times", relaunched)
	}
	if err := settings.Click("Toggle custom window frame"); err != nil {
		t.Fatalf("toggle custom window frame again: %v", err)
	}
	if !v.prefs.CustomWindowFrame || !loadPrefs().CustomWindowFrame {
		t.Fatal("turning the custom window frame back on must be kept")
	}
}

// TestCustomWindowFrameDrawsControls 验证主窗口自绘边框画出最小化、最大化与关闭
// 按钮；「不在任务栏显示」时隐藏最小化。设置窗口保持系统标题栏，不画自绘标题栏。
func TestCustomWindowFrameDrawsControls(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	tt.Frame()
	for _, name := range []string{"Minimize", "Maximize", "Close"} {
		if _, ok := tt.Find(name); !ok {
			t.Fatalf("the custom frame must draw %q, texts %q", name, tt.Texts())
		}
	}
	opts := mygo.WindowOptions{}
	applyWindowFrame(&opts, true, headerHeight)
	if !opts.HideWindowButtons {
		t.Fatal("the custom frame must draw its own window buttons")
	}

	v.prefs.TrayOnly = true
	v.refresh()
	tt.Frame()
	if _, ok := tt.Find("Minimize"); ok {
		t.Fatalf("tray-only mode must hide the minimize button, texts %q", tt.Texts())
	}
	for _, name := range []string{"Maximize", "Close"} {
		if _, ok := tt.Find(name); !ok {
			t.Fatalf("tray-only mode must still draw %q, texts %q", name, tt.Texts())
		}
	}

	settingsWindow := newTestSettings(t, v)
	settingsWindow.Frame()
	if settingsWindow.HasText("Settings - " + appName) {
		t.Fatalf("the settings window must keep the system title bar, texts %q", settingsWindow.Texts())
	}
	if _, ok := settingsWindow.Find("Close"); ok {
		t.Fatalf("the settings window must not draw a custom close button, texts %q", settingsWindow.Texts())
	}
}

// TestCustomFrameOpensSystemMenu 验证自绘标题栏点击左端图标切换布局、拖动空白处
// 移动窗口，右键标题栏打开窗口的系统菜单。
func TestCustomFrameOpensSystemMenu(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	v.prefs.Title = "Work"
	v.refresh()
	tt.Frame()

	old := showWindowSystemMenu
	opened := 0
	showWindowSystemMenu = func(*mygo.Window) { opened++ }
	t.Cleanup(func() { showWindowSystemMenu = old })

	if err := tt.Click("Switch layout"); err != nil {
		t.Fatalf("click the window icon: %v", err)
	}
	if opened != 0 {
		t.Fatalf("clicking the window icon must not open a menu, opened %d times", opened)
	}
	if !v.prefs.ScrollView || !loadPrefs().ScrollView {
		t.Fatal("clicking the window icon must switch to the scroll view")
	}
	tt.ClickAt(ui.Point{X: 400, Y: 20})
	if tt.WindowDrags() != 1 {
		t.Fatalf("the title bar must still move the window, dragged %d times", tt.WindowDrags())
	}
	tt.RightClickAt(ui.Point{X: 300, Y: 46})
	tt.Frame()
	if opened != 1 {
		t.Fatalf("right clicking the title bar must open the system menu, opened %d times", opened)
	}
}

// TestViewSettingsTogglesWheelPages 验证滚轮切换页面默认开启，开关写回
// launcher-settings.json。
func TestViewSettingsTogglesWheelPages(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	if !v.prefs.WheelPages {
		t.Fatal("the wheel must switch pages by default")
	}
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Behavior")
	if err := settings.Click("Toggle wheel page switching"); err != nil {
		t.Fatalf("toggle wheel page switching: %v", err)
	}
	if v.prefs.WheelPages || loadPrefs().WheelPages {
		t.Fatal("turning it off must be kept")
	}
	if err := settings.Click("Toggle wheel page switching"); err != nil {
		t.Fatalf("toggle wheel page switching again: %v", err)
	}
	if !v.prefs.WheelPages || !loadPrefs().WheelPages {
		t.Fatal("turning it back on must be kept")
	}
}

// TestWheelSwitchesPages 验证开启后滚轮上下切换页面，并绕过网格滚动。
func TestWheelSwitchesPages(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	first := app.store.Categories[0].GUID
	app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
	v.refresh()
	v.refresh()
	v.prefs.WheelPages = true
	v.refresh()
	v.refresh()
	tt.Frame()

	tt.Wheel(ui.Point{X: 360, Y: 300}, 0, 40, false, 0)
	tt.Frame()
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("a wheel down must show the next page, got %q", v.prefs.ActiveTab)
	}
	tt.Wheel(ui.Point{X: 360, Y: 300}, 0, -40, false, 0)
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("a wheel up must show the previous page, got %q", v.prefs.ActiveTab)
	}
}

// TestWheelOverActiveTabKeepsPage 验证光标停在当前页的胶囊上滚轮时，切过去的页面
// 不会被这个胶囊的悬停切换回来。
func TestWheelOverActiveTabKeepsPage(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	first := app.store.Categories[0].GUID
	app.store.Categories = append(app.store.Categories,
		CategoryNode{GUID: "second", Name: "Second"},
		CategoryNode{GUID: "third", Name: "Third"},
	)
	v.prefs.WheelPages = true
	v.refresh()
	v.refresh()
	tt.Frame()

	chip := v.tabRects[first]
	x, y := chip.X+chip.W/2, chip.Y+chip.H/2
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	tt.Wheel(ui.Point{X: x, Y: y}, 0, 40, false, 0)
	tt.Frame()
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("the wheel must show the next page, got %q", v.prefs.ActiveTab)
	}
	tt.Advance(2 * tabHoverDelay)
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("the chip under the pointer must not switch the page back, got %q", v.prefs.ActiveTab)
	}

	tt.Wheel(ui.Point{X: x, Y: y}, 0, 40, false, 0) // another turn while still on the same chip
	tt.Frame()
	if v.prefs.ActiveTab != "third" {
		t.Fatalf("another wheel must show the next page, got %q", v.prefs.ActiveTab)
	}
}

// TestWheelShiftSwapsPagesAndScroll 验证 Shift+滚轮与普通滚轮的用途互换：
// 开启切页时 Shift 滚动，关闭切页时 Shift 切页。
func TestWheelShiftSwapsPagesAndScroll(t *testing.T) {
	t.Run("enabled scrolls", func(t *testing.T) {
		app, v, tt := newTestView(t, 720, 460)
		for i := 0; i < 60; i++ {
			app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("a"))
		}
		app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
		v.prefs.WheelPages = true
		v.refresh()
		tt.Frame()
		first := v.prefs.ActiveTab

		if !v.wheelScroll(ui.ScrollEvent{DY: 40, Mods: ui.Shift, X: 360, Y: 300}) {
			t.Fatal("Shift+wheel must be taken")
		}
		tt.Frame()
		if v.prefs.ActiveTab != first {
			t.Fatalf("Shift+wheel must not change pages, got %q", v.prefs.ActiveTab)
		}
		if pv := v.pageState(v.tab()); pv.gridScroll.Y() == 0 {
			t.Fatalf("Shift+wheel must scroll the grid, Y=%v MaxY=%v", pv.gridScroll.Y(), pv.gridScroll.MaxY())
		}
	})

	t.Run("off switches", func(t *testing.T) {
		app, v, tt := newTestView(t, 720, 460)
		app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
		v.prefs.WheelPages = false
		tt.Frame()

		if !v.wheelScroll(ui.ScrollEvent{DY: 40, Mods: ui.Shift, X: 360, Y: 300}) {
			t.Fatal("Shift+wheel must be taken")
		}
		if v.prefs.ActiveTab != "second" {
			t.Fatalf("Shift+wheel must change pages when the wheel does not, got %q", v.prefs.ActiveTab)
		}
	})
}

// TestWheelTurnsOnePagePerEvent 验证一次滚轮事件即使滚动很远也只切一页，不会跳页。
func TestWheelTurnsOnePagePerEvent(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	app.store.Categories = append(app.store.Categories,
		CategoryNode{GUID: "second", Name: "Second"},
		CategoryNode{GUID: "third", Name: "Third"},
	)
	v.prefs.WheelPages = true
	v.refresh()
	v.refresh()
	tt.Frame()

	tt.Wheel(ui.Point{X: 360, Y: 300}, 0, 400, false, 0) // a wheel's notches, or a whole fling, in one event
	tt.Frame()
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("one wheel event must turn one page, got %q", v.prefs.ActiveTab)
	}

	tt.Scroll(ui.Point{X: 360, Y: 300}, 0, 400) // a touchpad's precise scroll, far in one event
	tt.Frame()
	if v.prefs.ActiveTab != "third" {
		t.Fatalf("one precise scroll must turn one page, got %q", v.prefs.ActiveTab)
	}
}

// TestWheelOverTabsKeepsPage 验证在页面胶囊上滚轮切页后，胶囊的悬停自动切换被
// 忽略，直到指针移到另一个胶囊。
func TestWheelOverTabsKeepsPage(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	first := app.store.Categories[0].GUID
	app.store.Categories = append(app.store.Categories,
		CategoryNode{GUID: "second", Name: "Second"},
		CategoryNode{GUID: "third", Name: "Third"},
	)
	v.prefs.WheelPages = true
	v.refresh()
	v.refresh()
	tt.Frame()

	third := v.tabRects["third"]
	x, y := third.X+third.W/2, third.Y+third.H/2
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	tt.Wheel(ui.Point{X: x, Y: y}, 0, 40, false, 0) // switches from the first page to the second
	tt.Frame()
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("the wheel must show the next page, got %q", v.prefs.ActiveTab)
	}
	tt.Advance(2 * tabHoverDelay)
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("resting on the wheel's chip must not switch back, got %q", v.prefs.ActiveTab)
	}

	// Another chip's hover works again, and shows its page.
	firstChip := v.tabRects[first]
	tt.MoveTo(ui.Point{X: firstChip.X + firstChip.W/2, Y: firstChip.Y + firstChip.H/2})
	tt.Advance(2 * tabHoverDelay)
	if v.prefs.ActiveTab != first {
		t.Fatalf("hovering another chip must show its page again, got %q", v.prefs.ActiveTab)
	}
}

// TestViewCloseHidesWhenRunningInBackground 验证关闭窗口时按设置隐藏到托盘，
// 退出应用时照常关闭。
func TestViewCloseHidesWhenRunningInBackground(t *testing.T) {
	app, v, _ := newTestView(t, 720, 460)

	e := &mygo.CloseEvent{}
	v.handleClose(e)
	if !e.DefaultPrevented() {
		t.Fatal("closing the window must hide it while the app runs in the background")
	}

	app.settings.BackgroundOnClose = false
	e = &mygo.CloseEvent{}
	v.handleClose(e)
	if e.DefaultPrevented() {
		t.Fatal("with running in the background off the window must close")
	}

	app.settings.BackgroundOnClose = true
	v.refresh()
	v.refresh()
	app.quitting = true
	e = &mygo.CloseEvent{}
	v.handleClose(e)
	if e.DefaultPrevented() {
		t.Fatal("a quit must close the window, not hide it")
	}
}

// TestViewSettingsTogglesAutoHide 验证设置窗口里的开关写回 store。
func TestViewSettingsTogglesAutoHide(t *testing.T) {
	app, v, _ := newTestView(t, 720, 460)
	app.settings.AutoHide = true
	v.refresh()
	v.refresh()
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Behavior")

	if err := settings.Click("Toggle minimize after launching an item"); err != nil {
		t.Fatalf("auto-hide: %v", err)
	}
	if app.settings.AutoHide {
		t.Fatal("the auto-hide toggle must turn the setting off")
	}
	if err := settings.Click("Toggle minimize after launching an item"); err != nil {
		t.Fatalf("auto-hide again: %v", err)
	}
	if !app.settings.AutoHide {
		t.Fatal("the auto-hide toggle must turn the setting back on")
	}
}

// TestViewRuntimeDialogAdjustsByHour 验证 -1h / +1h 只改待保存的分钟数，点保存
// 才写入已保存的时长，且不会减到负数。
func TestViewRuntimeDialogAdjustsByHour(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	v.openRuntime("a")
	tt.Frame()
	for _, label := range []string{"-1h", "-30m", "+30m", "+1h"} {
		if !tt.HasText(label) {
			t.Fatalf("the dialog must show %q, texts %q", label, tt.Texts())
		}
	}
	stored := app.store.Apps["a"].RuntimeMs

	if err := tt.Click("+1h"); err != nil {
		t.Fatalf("add an hour: %v", err)
	}
	if got := app.store.Apps["a"].RuntimeMs; got != stored {
		t.Fatalf("+1h must wait for Save, stored %dms", got)
	}
	if v.runtimeMinutes.Peek() != "120" {
		t.Fatalf("the minutes field must follow the buttons, got %q", v.runtimeMinutes.Peek())
	}
	if err := tt.Click("-1h"); err != nil {
		t.Fatalf("subtract an hour: %v", err)
	}
	if v.runtimeMinutes.Peek() != "60" {
		t.Fatalf("-1h must take an hour off the field, got %q", v.runtimeMinutes.Peek())
	}
	if err := tt.Click("+30m"); err != nil {
		t.Fatalf("add half an hour: %v", err)
	}
	if v.runtimeMinutes.Peek() != "90" {
		t.Fatalf("+30m must add half an hour, got %q", v.runtimeMinutes.Peek())
	}
	if err := tt.Click("-30m"); err != nil {
		t.Fatalf("subtract half an hour: %v", err)
	}
	if v.runtimeMinutes.Peek() != "60" {
		t.Fatalf("-30m must take half an hour off, got %q", v.runtimeMinutes.Peek())
	}

	v.runtimeMinutes.Set("0")
	v.adjustRuntime(-60)
	if v.runtimeMinutes.Peek() != "0" {
		t.Fatalf("the minutes must not go below zero, got %q", v.runtimeMinutes.Peek())
	}

	v.runtimeMinutes.Set("120")
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("save: %v", err)
	}
	if got := app.store.Apps["a"].RuntimeMs; got != 7_200_000 {
		t.Fatalf("Save must write the minutes, got %dms", got)
	}
}

// TestViewSettingsTogglesAutoTiming 验证设置窗口里的计时器开关写回 store。
func TestViewSettingsTogglesAutoTiming(t *testing.T) {
	app, v, _ := newTestView(t, 720, 460)
	app.settings.AutoTime = true
	v.refresh()
	v.refresh()
	v.runtimeOpen.Set(true)
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Behavior")

	if err := settings.Click("Toggle timer"); err != nil {
		t.Fatalf("timer: %v", err)
	}
	if app.settings.AutoTime {
		t.Fatal("the timer toggle must turn the setting off")
	}
	if v.runtimeOpen.Peek() {
		t.Fatal("turning the timer off must close its dialog")
	}
	if err := settings.Click("Toggle timer"); err != nil {
		t.Fatalf("timer again: %v", err)
	}
	if !app.settings.AutoTime {
		t.Fatal("the auto timing toggle must turn the setting back on")
	}
}

// TestViewSettingsGroupsBehavior 验证行为页分成启动与窗口、操作、后台与性能三组，
// 每组的第一行在自己的标题之后。
func TestViewSettingsGroupsBehavior(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Behavior")

	texts := settings.Texts()
	groups := []struct {
		title string
		first string
	}{
		{"Startup and window", "Start at login"},
		{"Actions", "Minimize after launching an item"},
		{"Background and performance", "GPU drawing"},
	}
	last := -1
	for _, group := range groups {
		title, first := indexOfText(texts, group.title), indexOfText(texts, group.first)
		if title < 0 || first < 0 {
			t.Fatalf("the behavior page must show the %q group with %q, texts %q", group.title, group.first, texts)
		}
		if title < last || first < title {
			t.Fatalf("%q must follow its title in order, texts %q", group.first, texts)
		}
		last = title
	}
}

// TestViewSettingsShowsItsChoices 验证设置窗口用侧栏列出各页，每页画出它的内容。
func TestViewSettingsShowsItsChoices(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	if !tt.HasText("Settings") {
		t.Fatalf("the window needs a Settings entry, texts %q", tt.Texts())
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click the settings entry: %v", err)
	}

	settings := newTestSettings(t, v)
	for _, page := range []string{"Appearance", "Behavior", "Data", "About"} {
		if !settings.HasText(page) {
			t.Fatalf("the sidebar must list %q, texts %q", page, settings.Texts())
		}
	}
	pages := []struct {
		name  string
		texts []string
	}{
		{"Appearance", []string{"Language", "Theme", "Accent color", "Program icon"}},
		{"Behavior", []string{"Timer", "Always on top", "Keep running in the tray"}},
		{"Data", []string{"Paths", "Absolute paths for new items", "Data", "Data directory", filepath.Join(absBase, dataDir)}},
		{"About", []string{"Version " + appVersion, "mygo v" + mygo.Version, "GitHub"}},
	}
	for _, page := range pages {
		openSettingsPage(t, settings, page.name)
		for _, text := range page.texts {
			if !settings.HasText(text) {
				t.Fatalf("the %s page must show %q, texts %q", page.name, text, settings.Texts())
			}
		}
	}
	openSettingsPage(t, settings, "Behavior")
	if settings.HasText("Accent color") {
		t.Fatalf("only the page shown must build, texts %q", settings.Texts())
	}
}

// TestViewSettingsChoosesAccent 验证默认是 --bang-1，明暗各有其色，并且色板能换成
// --bang-2。
func TestViewSettingsChoosesAccent(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	def, ok := presetColor(defaultAccent, false)
	if !ok {
		t.Fatalf("no %s preset", defaultAccent)
	}
	if got := accentColor("", false); got != def {
		t.Fatalf("the default accent must be %s, got %v", defaultAccent, got)
	}
	if accentColor(defaultAccent, false) == accentColor(defaultAccent, true) {
		t.Fatal("the presets must have a light and a dark color")
	}

	settings := newTestSettings(t, v)
	if err := settings.Click("Anon"); err != nil {
		t.Fatalf("choose the second accent: %v", err)
	}
	if v.prefs.Accent != "bang-2" {
		t.Fatalf("the accent must be remembered, got %q", v.prefs.Accent)
	}
	if got, want := accentColor(v.prefs.Accent, false), accentColor("bang-2", false); got != want {
		t.Fatalf("the chosen accent must apply, got %v want %v", got, want)
	}
}

// TestViewSettingsCustomAccent 验证强调色最右的自定义按钮：点开取色器，选中的颜色
// 以 #rrggbb 写进偏好。
func TestViewSettingsCustomAccent(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)
	if err := settings.Click("Custom accent color"); err != nil {
		t.Fatalf("open the custom accent picker: %v", err)
	}
	if !v.customAccentOpen.Peek() {
		t.Fatal("the custom accent picker must open")
	}
	if err := settings.Click("Red"); err != nil {
		t.Fatalf("choose a color: %v", err)
	}
	if !strings.HasPrefix(v.prefs.Accent, "#") {
		t.Fatalf("the custom accent must be a hex color, got %q", v.prefs.Accent)
	}
	settings.Advance(2 * accentPreviewDelay)
	if got := loadPrefs().Accent; got != v.prefs.Accent {
		t.Fatalf("the custom accent must be saved, got %q", got)
	}
}

// TestViewSettingsCustomAccentKeepsPickerInteractive 验证自定义强调色的取色器在拖动
// 色盘和逐字输入十六进制颜色时不会被设置页重建打断：主窗口跟着预览颜色，设置页和
// 取色器留在原地，输入框保留焦点与内容；关闭取色器后设置页再刷新成新颜色。
func TestViewSettingsCustomAccentKeepsPickerInteractive(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Appearance")
	if err := settings.Click("Custom accent color"); err != nil {
		t.Fatalf("open the custom accent picker: %v", err)
	}
	settings.Frame()
	if !v.customAccentOpen.Peek() {
		t.Fatal("the custom accent picker must open")
	}
	rev, mainRev := v.settingsRev.Peek(), v.structRev.Peek()

	sq, ok := settings.AccessByRole(ui.RoleSlider, "Saturation and brightness")
	if !ok || sq.Bounds.W <= 0 || sq.Bounds.H <= 0 {
		t.Fatalf("the picker must show its saturation and brightness square: %+v", sq.Bounds)
	}
	center := ui.Point{X: sq.Bounds.X + sq.Bounds.W/2, Y: sq.Bounds.Y + sq.Bounds.H/2}
	corner := ui.Point{X: sq.Bounds.X + 1, Y: sq.Bounds.Y + sq.Bounds.H - 1}
	settings.PressButton(center, 0, 1)
	settings.MoveTo(corner)
	settings.ReleaseButton(corner, 0)
	if got := v.settingsRev.Peek(); got != rev {
		t.Fatalf("dragging the picker must not rebuild the settings window, rev %d to %d", rev, got)
	}
	if got := v.structRev.Peek(); got != mainRev {
		t.Fatalf("dragging the picker must settle before rebuilding the main window, rev %d to %d", mainRev, got)
	}
	dragged, ok := parseAccentHex(v.prefs.Accent)
	if !ok || dragged.R > 16 || dragged.G > 16 || dragged.B > 16 {
		t.Fatalf("dragging to the dark corner must pick a dark color, got %q", v.prefs.Accent)
	}
	settings.Advance(2 * accentPreviewDelay)
	if got := v.structRev.Peek(); got == mainRev {
		t.Fatal("the settled accent must rebuild the main window")
	}
	if got := loadPrefs().Accent; got != v.prefs.Accent {
		t.Fatalf("the picked accent must be saved once it settles, got %q", got)
	}
	mainRev = v.structRev.Peek()

	if err := settings.Click("Hex"); err != nil {
		t.Fatalf("focus the hex field: %v", err)
	}
	settings.Key(ui.Cmd, ui.KeyA)
	for _, r := range "#00ff0080" {
		settings.Type(string(r))
	}
	field, ok := settings.AccessByRole(ui.RoleTextField, "Hex")
	if !ok || field.Value != "#00ff0080" {
		t.Fatalf("the hex field must keep the typed color, got %q", field.Value)
	}
	if v.prefs.Accent != "#00ff00" {
		t.Fatalf("the custom accent must be the picked rgb color, got %q", v.prefs.Accent)
	}
	if got := v.settingsRev.Peek(); got != rev {
		t.Fatalf("typing in the picker must not rebuild the settings window, rev %d to %d", rev, got)
	}
	settings.Advance(2 * accentPreviewDelay)
	if got := loadPrefs().Accent; got != v.prefs.Accent {
		t.Fatalf("the typed accent must be saved once it settles, got %q", got)
	}
	if got := v.structRev.Peek(); got == mainRev {
		t.Fatal("the typed accent must rebuild the main window")
	}

	v.customAccentOpen.Set(false)
	settings.Frame()
	if got := v.settingsRev.Peek(); got == rev {
		t.Fatal("closing the picker must refresh the settings window with the picked color")
	}
}

// TestViewSettingsChoosesIconSize 验证图标大小的三个挡位：默认中，选择小或大后记住
// 并写回 launcher-settings.json。
func TestViewSettingsChoosesIconSize(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	if v.prefs.IconSize != "medium" {
		t.Fatalf("the icon size must be medium by default, got %q", v.prefs.IconSize)
	}
	settings := newTestSettings(t, v)
	if err := settings.Click("Small"); err != nil {
		t.Fatalf("choose the small icons: %v", err)
	}
	if v.prefs.IconSize != "small" {
		t.Fatalf("the icon size must be remembered, got %q", v.prefs.IconSize)
	}
	if got := loadPrefs().IconSize; got != "small" {
		t.Fatalf("the icon size must be saved, got %q", got)
	}
	if err := settings.Click("Large"); err != nil {
		t.Fatalf("choose the large icons: %v", err)
	}
	if v.prefs.IconSize != "large" {
		t.Fatalf("the icon size must change, got %q", v.prefs.IconSize)
	}
}

// TestViewSettingsFitsItemNames 验证「名称适应宽度」默认关闭，开关写回 launcher-settings.json。
func TestViewSettingsFitsItemNames(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	if v.prefs.ItemNameFit {
		t.Fatal("fitting item names must be off by default")
	}
	settings := newTestSettings(t, v)
	if err := settings.Click("Toggle fitting item names"); err != nil {
		t.Fatalf("fit item names: %v", err)
	}
	if !v.prefs.ItemNameFit {
		t.Fatal("the toggle must turn fitting names on")
	}
	if !loadPrefs().ItemNameFit {
		t.Fatal("the setting must be saved")
	}
	if err := settings.Click("Toggle fitting item names"); err != nil {
		t.Fatalf("fit item names again: %v", err)
	}
	if v.prefs.ItemNameFit {
		t.Fatal("the toggle must turn fitting names off")
	}
}

// TestViewSettingsShowsFab 验证设置 → 外观可以显示右下角的 FAB 添加按钮：
// 默认隐藏，开关写回 launcher-settings.json，开启后主窗口才画出该按钮。
func TestViewSettingsShowsFab(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	if v.prefs.ShowFab {
		t.Fatal("the add button must be hidden by default")
	}
	if _, ok := tt.Find("Add"); ok {
		t.Fatalf("the hidden add button must not be drawn by default, texts %q", tt.Texts())
	}
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Appearance")
	settings.Resize(780, 820)
	settings.Frame()
	if err := settings.Click("Toggle showing the add button"); err != nil {
		t.Fatalf("show the add button: %v", err)
	}
	if !v.prefs.ShowFab || !loadPrefs().ShowFab {
		t.Fatal("showing the add button must be saved")
	}
	tt.Frame()
	if _, ok := tt.Find("Add"); !ok {
		t.Fatalf("the shown add button must be drawn, texts %q", tt.Texts())
	}
	if err := settings.Click("Toggle showing the add button"); err != nil {
		t.Fatalf("hide the add button again: %v", err)
	}
	if v.prefs.ShowFab || loadPrefs().ShowFab {
		t.Fatal("hiding the add button again must be saved")
	}
	tt.Frame()
	if _, ok := tt.Find("Add"); ok {
		t.Fatalf("the hidden add button must not be drawn again, texts %q", tt.Texts())
	}
}

// TestPageMenuHasNewSubmenu 验证页面标签右键菜单在移除下面提供「新建」子菜单，
// 内容复用添加菜单，并作用于该页面。
func TestPageMenuHasNewSubmenu(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	addPage(app, "second", "Second", "c")
	v.refresh()
	tt.Frame()

	if err := tt.RightClick("Default"); err != nil {
		t.Fatalf("open the page menu: %v", err)
	}
	menu := tt.Menu()
	removeAt, newAt := -1, -1
	for i, label := range menu {
		if label == "Remove" {
			removeAt = i
		}
		if label == "New" {
			newAt = i
		}
	}
	if removeAt < 0 || newAt != removeAt+1 {
		t.Fatalf("New must follow Remove in the page menu, menu %q", menu)
	}
	labels := submenuLabels(t, tt, "New")
	for _, want := range []string{"Add page", "Running windows", "System locations", "Pick files…", "Create…"} {
		if !slices.Contains(labels, want) {
			t.Fatalf("the New submenu must reuse the add menu with %q, labels %v", want, labels)
		}
	}
	if err := tt.ChooseMenuItem("New", "Create…"); err != nil {
		t.Fatalf("choose New > Create…: %v", err)
	}
	fillCreateDialog(t, tt, "Gamma")

	if got := tabSlots(app, 0); len(got) != 3 {
		t.Fatalf("the new item must be created on the page whose menu opened, got %v", got)
	}
	if got := tabSlots(app, 1); len(got) != 1 || got[0] != "c" {
		t.Fatalf("the other page must stay unchanged, got %v", got)
	}
}

// TestSettingsDataButtonsDisableWhileBusy 验证设置数据页的操作按钮在数据操作
// 运行期间全部禁用，结束后恢复。
func TestSettingsDataButtonsDisableWhileBusy(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Data")
	settings.Resize(780, 900)
	settings.Frame()

	labels := []string{"To absolute", "Make portable", "Update icons", "Check availability", "Choose CLaunch.ini…"}
	button := func(label string) ui.AccessInfo {
		t.Helper()
		info, ok := settings.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("no %q button on the data page, texts %q", label, settings.Texts())
		}
		return info
	}
	for _, label := range labels {
		if info := button(label); info.Disabled {
			t.Fatalf("%q must be enabled while idle", label)
		}
	}
	v.dataBusy.Set(true)
	settings.Frame()
	for _, label := range labels {
		if info := button(label); !info.Disabled {
			t.Fatalf("%q must be disabled while a data action runs", label)
		}
	}
	v.dataBusy.Set(false)
	settings.Frame()
	for _, label := range labels {
		if info := button(label); info.Disabled {
			t.Fatalf("%q must be enabled again after the action", label)
		}
	}
}

// TestDuplicateKeepsOriginalNames 验证创建副本不再给条目和页面名称加「副本」后缀。
func TestDuplicateKeepsOriginalNames(t *testing.T) {
	app, v, _ := newTestView(t, 720, 460)
	firstGUID := app.store.Categories[0].GUID
	v.duplicateTab(firstGUID)
	if len(app.store.Categories) != 2 || app.store.Categories[1].Name != "Default" {
		t.Fatalf("a duplicated page must keep its name, got %+v", app.store.Categories)
	}
	v.duplicateItem("a", firstGUID, 0)
	found := false
	for guid, item := range app.store.Apps {
		if guid == "a" || guid == "b" {
			continue
		}
		if item.Name != "Alpha" {
			t.Fatalf("a duplicated item must keep its name, got %q", item.Name)
		}
		found = true
	}
	if !found {
		t.Fatal("duplicating Alpha must create a copy")
	}
}

// TestViewItemTitleKeepsIconInPlace 验证名字折成两行时图标不被顶上去：一格一行的条目
// 和一格两行的条目，图标停在格子里的同一高度，第二行只往下长。
func TestViewItemTitleKeepsIconInPlace(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: "Programs and tools for the long run", Path: "C:/tools/gamma.exe"}
	app.view.refresh()
	app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("c"))
	app.view.refresh()
	tt.Frame()
	// The fallback icon draws the name's first letter, which tells where the
	// icon sits: a name of one line and a name of two keep their letters at
	// one height.
	one, ok := tt.AccessNamed("A")
	if !ok {
		t.Fatal("no Alpha icon")
	}
	two, ok := tt.AccessNamed("P")
	if !ok {
		t.Fatal("no Programs icon")
	}
	label, ok := tt.AccessNamed("Programs and tools for the long run")
	if !ok {
		t.Fatalf("no Programs label, texts %q", tt.Texts())
	}
	if label.Bounds.H <= 20 {
		t.Fatalf("the test needs a name of two lines, it takes %v", label.Bounds.H)
	}
	if one.Bounds.Y != two.Bounds.Y {
		t.Fatalf("a name of two lines must not lift its icon, %v against %v", two.Bounds.Y, one.Bounds.Y)
	}
}

// TestViewItemTitleFitsOneLine 验证一行放不下的名字压到一行：字距只收紧一点（字母之间仍
// 有间隙），不够时再把字号缩小，最终占一行。
func TestViewItemTitleFitsOneLine(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	v.prefs.ItemNameFit = true
	v.refresh()
	v.refresh()
	name := "VhdManager_x64"
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: name, Path: "C:/tools/gamma.exe"}
	v.refresh()
	v.refresh()
	app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("c"))
	v.refresh()
	v.refresh()
	tt.Frame()
	m := v.icons()
	title, ok := v.titles[titleKey{name: name, font: m.gridFont, width: m.titleWidth()}]
	if !ok {
		t.Fatalf("the name must be measured, titles %v", v.titles)
	}
	if title.spacing < -titleTight*title.size || title.spacing > 0 {
		t.Fatalf("the letters must stay apart, spacing %v at size %v", title.spacing, title.size)
	}
	label, ok := tt.AccessNamed(name)
	if !ok {
		t.Fatal("no label")
	}
	alpha, ok := tt.AccessNamed("Alpha")
	if !ok {
		t.Fatal("no Alpha label")
	}
	// One line, not the two this name takes at the grid's font.
	if label.Bounds.H*1.5 > alpha.Bounds.H*2 {
		t.Fatalf("the name must keep one line, it takes %v against one line's %v", label.Bounds.H, alpha.Bounds.H)
	}

	// Turned off, the name is set as it always was: the grid's font, wrapped.
	v.prefs.ItemNameFit = false
	v.refresh()
	v.refresh()
	tt.Frame()
	if label, ok := tt.AccessNamed(name); !ok || label.Bounds.H < alpha.Bounds.H*1.5 {
		t.Fatalf("with the setting off the name must wrap again, it takes %v", label.Bounds.H)
	}
}

// TestViewItemTitleShrinksWhatOneLineCannotHold 验证一行怎么都放不下的名字缩到最小字号，仍然
// 两行，并且字距不会挤到极限以外。
func TestViewItemTitleShrinksWhatOneLineCannotHold(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	v.prefs.ItemNameFit = true
	v.refresh()
	v.refresh()
	name := "MobaXterm_Personal_25.0"
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: name, Path: "C:/tools/gamma.exe"}
	v.refresh()
	v.refresh()
	app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("c"))
	v.refresh()
	v.refresh()
	tt.Frame()
	m := v.icons()
	title := v.titles[titleKey{name: name, font: m.gridFont, width: m.titleWidth()}]
	if title.size != max(titleMinSize, m.gridFont*0.7) {
		t.Fatalf("a name too long for one line must shrink as far as it goes, it keeps %v", title.size)
	}
	if title.spacing < -titleTight*title.size {
		t.Fatalf("the letters must stay apart, spacing %v at size %v", title.spacing, title.size)
	}
	label, ok := tt.AccessNamed(name)
	if !ok {
		t.Fatal("no label")
	}
	alpha, ok := tt.AccessNamed("Alpha")
	if !ok {
		t.Fatal("no Alpha label")
	}
	if label.Bounds.H < alpha.Bounds.H*1.5 {
		t.Fatalf("the name must keep two lines, it takes %v against one line's %v", label.Bounds.H, alpha.Bounds.H)
	}
}

// TestViewGridShowsRuntimeOnHover 验证网格单元左上角的时长默认不画，指针移到格子上
// 才出现；没有时长的条目只画计时图标，不画占位的「--」。
func TestViewGridShowsRuntimeOnHover(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)
	app.settings.AutoTime = true
	app.view.refresh()
	tt.Frame()
	if tt.HasText("1h") {
		t.Fatalf("an unhovered cell must not show its runtime, texts %q", tt.Texts())
	}
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	tt.MoveTo(ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	tt.Frame()
	if !tt.HasText("1h") {
		t.Fatalf("a hovered cell must show its runtime, texts %q", tt.Texts())
	}
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta cell")
	}
	tt.MoveTo(ui.Point{X: beta.X + beta.W/2, Y: beta.Y + beta.H/2})
	tt.Frame()
	if tt.HasText("--") {
		t.Fatalf("a cell without runtime must not show a placeholder, texts %q", tt.Texts())
	}
}

// TestViewChosenCellIsFilled 验证选中的格子自己画上底色：选中是信号，底色是格子里一个
// 绑定的子层，键选择中之后不重建网格也要出现（B2 起不再靠重建）。
func TestViewChosenCellIsFilled(t *testing.T) {
	_, _, tt := newTestView(t, 720, 460)
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta cell")
	}
	// A point inside each card, left of its icon and clear of its name.
	ax, ay := int(alpha.X-20), int(alpha.Y+alpha.H/2)
	bx := int(beta.X - 20)
	tt.Frame()
	if lit, other := tt.Image().At(ax, ay), tt.Image().At(bx, ay); lit != other {
		t.Fatalf("nothing is chosen yet, so no cell may be filled: %v against %v", lit, other)
	}
	tt.Key(0, ui.KeyRight) // the keys choose the first item
	tt.Frame()
	if chosen, other := tt.Image().At(ax, ay), tt.Image().At(bx, ay); chosen == other {
		t.Fatalf("the chosen cell must be filled, both %v", chosen)
	}
}

// TestViewKeyboardChoiceDiffersFromHover 验证键盘选中的条目用主题色底加描边，
// 指针悬停只用中性底色：两者能一眼分开，指针停在别处时键盘选中也不会跟着变。
func TestViewKeyboardChoiceDiffersFromHover(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	ax, ay := int(alpha.X-20), int(alpha.Y+alpha.H/2)
	tt.Frame()
	resting := tt.Image().At(ax, ay)
	tt.MoveTo(ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	tt.Frame()
	hover := tt.Image().At(ax, ay)
	if hover == resting {
		t.Fatalf("a hovered cell must be filled, both %v", hover)
	}

	tt.Key(0, ui.KeyQ) // the keys choose Alpha while the pointer still rests on it
	tt.Frame()
	if !v.keyboardNav.Peek() || v.sel.Peek().slot != 0 {
		t.Fatalf("the keys must choose Alpha, nav %v sel %+v", v.keyboardNav.Peek(), v.sel.Peek())
	}
	chosen := tt.Image().At(ax, ay)
	if chosen == hover {
		t.Fatalf("the keyboard choice must read apart from a hover, both %v", chosen)
	}

	tt.Key(0, ui.KeyW) // choose Beta; the pointer still rests on Alpha
	tt.Frame()
	if got := tt.Image().At(ax, ay); got != resting {
		t.Fatalf("a hovered cell must not stay lit while the keys choose another, %v not %v", got, resting)
	}
}

// TestViewHoverLightsOneItem 验证指针从一个条目移到相邻条目时只亮一个：走到的格子
// 当帧就画上悬停底色，走开的格子当帧必须让出，否则会同时看到两个条目被选中。
func TestViewHoverLightsOneItem(t *testing.T) {
	_, _, tt := newTestView(t, 720, 460)
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta cell")
	}
	// A point inside each card, left of its icon and clear of its name and of
	// the runtime in its corner: only the card's own fill colors it.
	ax, ay := int(alpha.X+alpha.W/2-32), int(alpha.Y+alpha.H/2)
	bx := int(beta.X + beta.W/2 - 32)
	tt.MoveTo(ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	tt.Frame()
	lit, dark := tt.Image().At(ax, ay), tt.Image().At(bx, ay)
	if lit == dark {
		t.Fatalf("a hovered cell must differ from a resting one, both %v", lit)
	}

	// One frame, as a window paints one per move: the pointer crossed onto
	// Beta, so Alpha must let go of the choice in that same frame.
	tt.MoveTo(ui.Point{X: beta.X + beta.W/2, Y: beta.Y + beta.H/2})
	tt.Advance(16 * time.Millisecond)
	if got := tt.Image().At(ax, ay); got == lit {
		t.Fatalf("Alpha must let go of the choice at once, it still fills %v", got)
	}
	if got := tt.Image().At(bx, ay); got == dark {
		t.Fatalf("the cell the pointer came onto must light at once, it fills %v", got)
	}
}

// TestViewHidesTimerWhenOff 验证计时器关闭后，格子里不再显示时长，运行中也不显示。
func TestViewHidesTimerWhenOff(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)
	app.settings.AutoTime = false
	app.view.refresh()
	tt.Frame()

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	tt.MoveTo(ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	tt.Frame()
	if tt.HasText("1h") || tt.HasText("--") {
		t.Fatalf("the timer off must hide the runtime, texts %q", tt.Texts())
	}

	app.running["a"] = &runningProc{start: time.Now()}
	tt.Frame()
	if tt.HasText("1h") {
		t.Fatalf("a running item must not show a runtime with the timer off, texts %q", tt.Texts())
	}
}

// fakeUpdater swaps the updater plugin's preferences for ones in memory, until
// the returned function puts them back: the plugin panics without useUpdater.
func fakeUpdater(checks, downloads, beta *bool, checked *int, last *time.Time, available *string) func() {
	check, getChecks, setChecks := checkForUpdates, updateChecks, setUpdateChecks
	getDownloads, setDownloads := updateDownloads, setUpdateDownloads
	lastFn, availableFn := lastUpdateCheck, availableUpdate
	setChannel := setUpdateChannel
	checkForUpdates = func() { *checked++ }
	updateChecks = func() bool { return *checks }
	setUpdateChecks = func(on bool) { *checks = on }
	updateDownloads = func() bool { return *downloads }
	setUpdateDownloads = func(on bool) { *downloads = on }
	setUpdateChannel = func(on bool) { *beta = on }
	lastUpdateCheck = func() time.Time { return *last }
	availableUpdate = func() string { return *available }
	return func() {
		checkForUpdates, updateChecks, setUpdateChecks = check, getChecks, setChecks
		updateDownloads, setUpdateDownloads = getDownloads, setDownloads
		setUpdateChannel = setChannel
		lastUpdateCheck, availableUpdate = lastFn, availableFn
	}
}

// TestSettingsUpdates 验证关于分组里的更新开关、手动检查和状态文字。
func TestSettingsUpdates(t *testing.T) {
	app, v, _ := newTestView(t, 720, 460)
	app.updates = true
	checks, downloads, beta, checked := true, false, false, 0
	var last time.Time
	available := ""
	defer fakeUpdater(&checks, &downloads, &beta, &checked, &last, &available)()

	tt := newTestSettings(t, v)
	openSettingsPage(t, tt, "About")
	if !tt.HasText("Not checked yet") {
		t.Fatalf("the about section must say no check ran, texts %q", tt.Texts())
	}
	if !tt.HasText("Update channel") || beta {
		t.Fatalf("the default channel must be stable, beta=%v texts %q", beta, tt.Texts())
	}
	if err := tt.Click("Beta"); err != nil {
		t.Fatalf("choose beta channel: %v", err)
	}
	if !beta || v.prefs.UpdateChannel != "beta" || loadPrefs().UpdateChannel != "beta" {
		t.Fatalf("beta channel must turn on prereleases and be saved, beta=%v prefs=%+v", beta, v.prefs)
	}
	if err := tt.Click("Stable"); err != nil {
		t.Fatalf("choose stable channel: %v", err)
	}
	if beta || v.prefs.UpdateChannel != "stable" || loadPrefs().UpdateChannel != "stable" {
		t.Fatalf("stable channel must turn prereleases off and be saved, beta=%v prefs=%+v", beta, v.prefs)
	}
	if err := tt.Click("Check for updates"); err != nil {
		t.Fatalf("check for updates: %v", err)
	}
	if checked != 1 {
		t.Fatalf("the button must check once, got %d", checked)
	}

	if err := tt.Click("Toggle automatic update checks"); err != nil {
		t.Fatalf("turn checks off: %v", err)
	}
	if checks {
		t.Fatal("automatic checks must be off")
	}
	if err := tt.Click("Toggle automatic update checks"); err != nil {
		t.Fatalf("turn checks on: %v", err)
	}
	if !checks {
		t.Fatal("automatic checks must be on")
	}
	if err := tt.Click("Toggle automatic update downloads"); err != nil {
		t.Fatalf("turn downloads on: %v", err)
	}
	if !downloads {
		t.Fatal("automatic downloads must be on")
	}

	available = "0.3.0"
	v.app.refresh()
	tt.Frame()
	if !tt.HasText("Version 0.3.0 is available") {
		t.Fatalf("the about section must show the new version, texts %q", tt.Texts())
	}
	available = ""
	last = time.Now()
	v.app.refresh()
	tt.Frame()
	if !tt.HasText("Last checked") {
		t.Fatalf("the about section must show the last check, texts %q", tt.Texts())
	}
}

// TestSettingsTabRebuildsOnlySettings 验证切换设置页只重建设置窗口，不重建
// 主窗口：设置页的 Dynamic 在自己的窗口 Update 里跑，不会在主窗口的上下文里
// 重算。
func TestSettingsTabRebuildsOnlySettings(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	defer tt.Close()
	settings := newTestSettings(t, v)
	defer settings.Close()
	openSettingsPage(t, settings, "Appearance")
	mainRev, settingsRev := v.structRev.Peek(), v.settingsRev.Peek()
	openSettingsPage(t, settings, "Behavior")
	if v.structRev.Peek() != mainRev {
		t.Fatalf("settings tab switch must not rebuild the main window, rev %d to %d", mainRev, v.structRev.Peek())
	}
	if v.settingsRev.Peek() == settingsRev {
		t.Fatal("settings tab switch must rebuild the settings window")
	}
	if !settings.HasText("Start at login") {
		t.Fatalf("the behavior page must show, texts %q", settings.Texts())
	}
}

// TestSettingsEscapeClosesWindow 验证设置窗口按 Esc 关闭，但对话框或弹出层打开时
// 只关闭子层，不关设置窗口。
func TestSettingsEscapeClosesWindow(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	oldClose := closeSettingsWindow
	closed := 0
	closeSettingsWindow = func(*mygo.Window) { closed++ }
	t.Cleanup(func() { closeSettingsWindow = oldClose })

	settings := newTestSettings(t, v)
	defer settings.Close()
	openSettingsPage(t, settings, "Appearance")

	// The window title dialog is a child: Escape closes only it.
	v.openTitleDialog()
	settings.Frame()
	if !v.titleOpen.Peek() {
		t.Fatal("the title dialog must open")
	}
	settings.Key(0, ui.KeyEscape)
	if v.titleOpen.Peek() || closed != 0 {
		t.Fatalf("Escape must close the dialog alone, titleOpen=%v closed=%d", v.titleOpen.Peek(), closed)
	}

	// A popover is a child too.
	v.customAccentOpen.Set(true)
	settings.Frame()
	settings.Key(0, ui.KeyEscape)
	if v.customAccentOpen.Peek() || closed != 0 {
		t.Fatalf("Escape must close the popover alone, open=%v closed=%d", v.customAccentOpen.Peek(), closed)
	}

	// With nothing on top, Escape closes the settings window.
	settings.Key(0, ui.KeyEscape)
	if closed != 1 {
		t.Fatalf("Escape must close the settings window once, closed=%d", closed)
	}
}

// TestAutoTimingGatesRuntime 验证关掉自动计时后，运行中的进程不再显示增量。
func TestAutoTimingGatesRuntime(t *testing.T) {
	app, v, _ := newTestView(t, 720, 460)
	app.settings.AutoTime = true
	v.refresh()
	v.refresh()
	app.running["a"] = &runningProc{start: time.Now().Add(-time.Hour)}
	v.states = app.state()

	if got := v.runtimeText("a"); !strings.Contains(got, "(+ ") {
		t.Fatalf("the running time must show while auto timing is on, got %q", got)
	}
	app.settings.AutoTime = false
	v.refresh()
	v.refresh()
	if got := v.runtimeText("a"); got != "1h" {
		t.Fatalf("auto timing off must leave the runtime alone, got %q", got)
	}
}

// TestFinishProcessRespectsAutoTiming 验证进程结束时是否把这段时长记进去。
func TestFinishProcessRespectsAutoTiming(t *testing.T) {
	app := newTestApp(t)
	app.store.Apps["a"] = &AppItem{GUID: "a", Name: "A"}
	app.runtimeStats["a"] = 5_000
	first := &runningProc{}
	app.running["a"] = first
	app.settings.AutoTime = false

	app.finishProcess("a", first, time.Hour.Milliseconds())
	if _, ok := app.running["a"]; ok {
		t.Fatal("the finished process must no longer be tracked")
	}
	if got := app.runtimeStats["a"]; got != 5_000 {
		t.Fatalf("with auto timing off the runtime must not move, got %dms", got)
	}

	second := &runningProc{timed: true}
	app.running["a"] = second
	app.settings.AutoTime = true
	app.finishProcess("a", second, 60_000)
	if got := app.runtimeStats["a"]; got != 65_000 {
		t.Fatalf("with auto timing on the time must be added, got %dms", got)
	}
}

// TestViewConfirmsRemove 验证移除条目要先确认，确认后从 store 与 tab 里都去掉。
func TestViewConfirmsRemove(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)

	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("right click on the row: %v", err)
	}
	chooseMenu(t, tt, "Remove")
	if !tt.HasText("Confirm") {
		t.Fatalf("removing must ask first, texts %q", tt.Texts())
	}
	if app.store.Apps["a"] == nil {
		t.Fatal("the item must stay until the dialog is accepted")
	}
	if err := tt.Click("OK"); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if app.store.Apps["a"] != nil {
		t.Fatal("accepting must remove the item")
	}
	for _, slot := range app.store.Categories[0].Slots {
		if slot != nil && *slot == "a" {
			t.Fatal("the removed item must leave the tab's slots")
		}
	}
}

// TestViewShowsChineseTexts 验证窗口按语言画出中文文案：MyGo 的原生测试器把语言
// 设成 zh-Hans 后，按钮和标题都跟着换。
func TestViewShowsChineseTexts(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	tt.SetLocale("zh-Hans")

	if !tt.HasText("设置") || !tt.HasText("搜索") {
		t.Fatalf("the window must say its texts in Chinese, texts %q", tt.Texts())
	}
	if tt.HasText("Settings") {
		t.Fatalf("the English texts must be gone, texts %q", tt.Texts())
	}

	settings := newTestSettings(t, v)
	settings.SetLocale("zh-Hans")
	for _, text := range []string{"外观", "语言", "行为", "数据", "关于"} {
		if !settings.HasText(text) {
			t.Fatalf("the settings must say %q in Chinese, texts %q", text, settings.Texts())
		}
	}
	openSettingsPage(t, settings, "数据")
	if !settings.HasText("路径") || !settings.HasText("数据目录") {
		t.Fatalf("the data page must say its groups in Chinese, texts %q", settings.Texts())
	}
}

// drag presses at from, moves in steps to to, and releases there: the gesture
// that drags a row, a cell or a tab.
func drag(tt *ui.Tester, from, to ui.Rect) {
	dragTo(tt, from, to.X+to.W/2, to.Y+to.H/2)
}

// dragTo drags from the middle of from and lets go at x2, y2, which picks the
// side of a drop target the item lands on.
func dragTo(tt *ui.Tester, from ui.Rect, x2, y2 float32) {
	x1, y1 := from.X+from.W/2, from.Y+from.H/2
	tt.Press(ui.Point{X: x1, Y: y1}, 0)
	glide(tt, x1, y1, x2, y2)
	tt.Release(ui.Point{X: x2, Y: y2})
}

// glide moves the pointer from one point to another in steps, as a drag does.
func glide(tt *ui.Tester, x1, y1, x2, y2 float32) {
	for i := 1; i <= 8; i++ {
		tt.MoveTo(ui.Point{X: x1 + (x2-x1)*float32(i)/8, Y: y1 + (y2-y1)*float32(i)/8})
	}
}

// cellPitch is the distance between the cells holding two names: a name sits in
// the middle of its cell, so their middles say where the cells are.
func cellPitch(a, b ui.Rect) float32 {
	return (b.X + b.W/2) - (a.X + a.W/2)
}

// tabSlots lists a tab's slots, "empty" for a nil one.
func tabSlots(app *App, index int) []string {
	out := make([]string, 0, len(app.store.Categories[index].Slots))
	for _, slot := range app.store.Categories[index].Slots {
		if slot == nil {
			out = append(out, "empty")
			continue
		}
		out = append(out, *slot)
	}
	return out
}

// TestViewDropsItemOnItsPageNothing 验证把条目拖到它当前所在的页面胶囊上放下，
// 什么都不改变。
func TestViewDropsItemOnItsPageNothing(t *testing.T) {
	app, _, tt := newTestView(t, 720, 520)
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha row")
	}
	chip, ok := tt.Find("Default")
	if !ok {
		t.Fatal("no Default page")
	}
	drag(tt, alpha, chip)
	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("slots = %v, want the drop on its own page to change nothing", got)
	}
}

// TestViewDropsItemAtEndOfPage 验证条目拖到没有落点的地方时落到页面末尾，
// 而不是取消拖动。
func TestViewDropsItemAtEndOfPage(t *testing.T) {
	app, _, tt := newTestView(t, 720, 520)
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha row")
	}
	dragTo(tt, alpha, 360, 350) // the empty part of the page
	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "b" || got[1] != "a" {
		t.Fatalf("slots = %v, want the dropped item at the end", got)
	}
}

// TestViewDropsBesideTarget 验证拖动的指示线决定落点：右半边插在目标之后，
// 左半边插在它之前。
func TestViewDropsBesideTarget(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: "Gamma", Path: "C:/tools/gamma.exe"}
	v.refresh()
	v.refresh()
	app.store.Categories[0].Slots = []*string{ptrString("a"), ptrString("b"), ptrString("c")}
	v.refresh()
	v.refresh()
	tt.Frame()

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta cell")
	}
	dragTo(tt, alpha, beta.X+beta.W/2+20, beta.Y+beta.H/2) // the right half: after it
	if got := tabSlots(app, 0); len(got) != 3 || got[0] != "b" || got[1] != "a" || got[2] != "c" {
		t.Fatalf("slots = %v, want the item after Beta", got)
	}

	// Beta and Gamma now swap places around Alpha: drag Gamma before Alpha.
	tt = ui.NewTester(v.view, 720, 520)
	tt.SetFocused(true)
	tt.Frame()
	alpha, ok = tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	gamma, ok := tt.Find("Gamma")
	if !ok {
		t.Fatal("no Gamma cell")
	}
	dragTo(tt, gamma, alpha.X-20, alpha.Y+alpha.H/2) // the left half: before it
	if got := tabSlots(app, 0); len(got) != 3 || got[0] != "b" || got[1] != "c" || got[2] != "a" {
		t.Fatalf("slots = %v, want the item before Alpha", got)
	}
}

// TestViewGridDragReorders 验证网格里拖动一格把条目换位，空槽留在原处。
func TestViewGridDragReorders(t *testing.T) {
	app, _, tt := newTestView(t, 720, 520)
	app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, nil)
	app.view.refresh()
	tt.Frame()

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta cell")
	}
	dragTo(tt, alpha, beta.X+beta.W/2+20, beta.Y+beta.H/2) // the cell's right half

	if got := tabSlots(app, 0); len(got) != 3 || got[0] != "b" || got[1] != "a" || got[2] != "empty" {
		t.Fatalf("slots = %v, want the dragged item first and the empty cell last", got)
	}
}

// TestViewDropsItemOnBlank 验证空白格是落点：条目拖到空白上就落在它的位置。
func TestViewDropsItemOnBlank(t *testing.T) {
	app, _, tt := newTestView(t, 720, 520)
	app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, nil)
	app.view.refresh()
	tt.Frame()

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta cell")
	}
	// The blank after Beta: one cell along the row.
	blankX := beta.X + beta.W/2 + cellPitch(alpha, beta)
	dragTo(tt, alpha, blankX+20, beta.Y+beta.H/2) // the blank's right half

	if got := tabSlots(app, 0); len(got) != 3 || got[0] != "b" || got[2] != "a" {
		t.Fatalf("slots = %v, want the dropped item in the blank", got)
	}
}

// TestViewBlankLightsOnlyForDrops 验证空白格只在对它拖放时点亮：指针停在上面
// 什么都不画（空白没有被选中，见 TestHoverBlankLeavesNoChoice），拖动经过时才
// 亮，作为落点的提示。
func TestViewBlankLightsOnlyForDrops(t *testing.T) {
	app, _, tt := newTestView(t, 720, 520)
	app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, nil)
	app.view.refresh()
	tt.Frame()

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta cell")
	}
	// The blank after Beta: its middle, and a point inside it but out of the
	// copy that follows the pointer, which covers where the pointer is.
	atX, atY := beta.X+beta.W/2+cellPitch(alpha, beta), alpha.Y-24
	seenX := atX + 30
	shade := func() uint32 {
		r, g, b, _ := tt.Image().RGBAAt(int(seenX), int(atY)).RGBA()
		return (r>>8)<<16 | (g>>8)<<8 | b>>8
	}

	tt.MoveTo(ui.Point{X: 360, Y: 460}) // the empty part of the page
	tt.Frame()
	resting := shade()
	tt.MoveTo(ui.Point{X: atX, Y: atY})
	tt.Frame()
	if got := shade(); got != resting {
		t.Fatalf("a blank must draw nothing under the resting pointer, %06x not %06x", got, resting)
	}

	// Carried over it, the blank lights; carried over the page's empty part,
	// it does not: the difference is the blank's own background, not the
	// copy following the pointer.
	tt.Press(ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2}, 0)
	glide(tt, alpha.X+alpha.W/2, alpha.Y+alpha.H/2, atX-30, atY)
	tt.Frame()
	over := shade()
	glide(tt, atX-30, atY, 360, 470)
	tt.Frame()
	away := shade()
	tt.Release(ui.Point{X: 360, Y: 470})
	if over == away {
		t.Fatalf("a blank must light up while an item is dragged over it, still %06x", over)
	}
}

// TestViewDragsBlankCell 验证空白格本身也能拖：把空位拖到别处，条目依次让位。
func TestViewDragsBlankCell(t *testing.T) {
	app, _, tt := newTestView(t, 720, 520)
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: "Gamma", Path: "C:/tools/gamma.exe"}
	app.view.refresh()
	app.store.Categories[0].Slots = []*string{ptrString("a"), nil, ptrString("c")}
	app.view.refresh()
	tt.Frame()

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	gamma, ok := tt.Find("Gamma")
	if !ok {
		t.Fatal("no Gamma cell")
	}
	// The hole between Alpha and Gamma sits one cell along, half their distance.
	pitch := cellPitch(alpha, gamma) / 2
	dragTo(tt, ui.Rect{X: alpha.X + pitch, Y: alpha.Y, W: alpha.W, H: alpha.H},
		gamma.X+gamma.W/2+20, gamma.Y+gamma.H/2)

	if got := tabSlots(app, 0); len(got) != 3 || got[0] != "a" || got[1] != "c" || got[2] != "empty" {
		t.Fatalf("slots = %v, want the hole moved after Gamma", got)
	}
}

// TestViewDragsItemToTab 验证把网格里的一格拖到另一个标签上，条目就搬过去。
func TestViewDragsItemToTab(t *testing.T) {
	app, _, tt := newTestView(t, 720, 520)
	addPageByClick(t, tt)
	app.store.Categories[1].Name = "Second"
	app.view.refresh()
	tt.Frame()
	if err := tt.Click("Default"); err != nil {
		t.Fatalf("show the first tab: %v", err)
	}
	tt.Frame()

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha row")
	}
	chip, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no Second tab")
	}
	drag(tt, alpha, chip)

	if got := tabSlots(app, 0); len(got) != 1 || got[0] != "b" {
		t.Fatalf("the first tab = %v, want only the other item", got)
	}
	if got := tabSlots(app, 1); len(got) != 1 || got[0] != "a" {
		t.Fatalf("the second tab = %v, want the dragged item", got)
	}
}

// TestViewDragOverTabShowsIt 验证拖着条目停在页面胶囊上一会儿，就自动切换到这个
// 页面，方便直接把条目放到它里面的某个位置。
func TestViewDragOverTabShowsIt(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	addPageByClick(t, tt)
	app.store.Categories[1].Name = "Second"
	v.refresh()
	v.refresh()
	tt.Frame()
	if err := tt.Click("Default"); err != nil {
		t.Fatalf("show the first page: %v", err)
	}
	tt.Frame()
	second := app.store.Categories[1].GUID

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha row")
	}
	chip, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no Second page")
	}
	x1, y1 := alpha.X+alpha.W/2, alpha.Y+alpha.H/2
	x2, y2 := chip.X+chip.W/2, chip.Y+chip.H/2
	tt.Press(ui.Point{X: x1, Y: y1}, 0)
	for i := 1; i <= 8; i++ {
		tt.MoveTo(ui.Point{X: x1 + (x2-x1)*float32(i)/8, Y: y1 + (y2-y1)*float32(i)/8})
	}
	if v.prefs.ActiveTab == second {
		t.Fatal("the page must not show at once on a passing drag")
	}
	// A dragged item waits the longer drag delay, not a resting pointer's
	// short hover delay.
	tt.Advance(tabHoverDelay + 50*time.Millisecond)
	tt.Frame()
	if v.prefs.ActiveTab == second {
		t.Fatal("dragging over a page chip must use dragTabHoverDelay, not tabHoverDelay")
	}
	tt.Advance(dragTabHoverDelay)
	tt.Frame()
	if v.prefs.ActiveTab != second {
		t.Fatalf("resting on a page must show it, active %q want %q", v.prefs.ActiveTab, second)
	}
	tt.Release(ui.Point{X: x2, Y: y2})
	tt.Frame()
	if got := tabSlots(app, 1); len(got) != 1 || got[0] != "a" {
		t.Fatalf("the second page = %v, want the dragged item", got)
	}
	// The drag ended with the drop: a later click must not drop it again.
	if err := tt.Click("Default"); err != nil {
		t.Fatalf("show the first page again: %v", err)
	}
	tt.Frame()
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta row")
	}
	tt.ClickAt(ui.Point{X: beta.X + beta.W/2, Y: beta.Y + beta.H/2})
	tt.Frame()
	if got := tabSlots(app, 0); len(got) != 1 || got[0] != "b" {
		t.Fatalf("the first page = %v, want the drop not to repeat", got)
	}
}

// TestViewDragKeepsGhostAfterPageSwitch 验证拖着条目自动切到另一页之后，跟着指针
// 的 ghost 仍然画着，即使它的源格子已经在隐藏的原页上。
func TestViewDragKeepsGhostAfterPageSwitch(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	addPageByClick(t, tt)
	app.store.Categories[1].Name = "Second"
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: "Gamma", Path: "C:/tools/gamma.exe"}
	app.store.Categories[1].Slots = []*string{ptrString("c")}
	v.refresh()
	tt.Frame()
	if err := tt.Click("Default"); err != nil {
		t.Fatalf("show the first page: %v", err)
	}
	tt.Frame()
	second := app.store.Categories[1].GUID

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha row")
	}
	chip, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no Second page")
	}
	x1, y1 := alpha.X+alpha.W/2, alpha.Y+alpha.H/2
	x2, y2 := chip.X+chip.W/2, chip.Y+chip.H/2
	tt.Press(ui.Point{X: x1, Y: y1}, 0)
	for i := 1; i <= 8; i++ {
		tt.MoveTo(ui.Point{X: x1 + (x2-x1)*float32(i)/8, Y: y1 + (y2-y1)*float32(i)/8})
	}
	tt.Advance(dragTabHoverDelay + 100*time.Millisecond)
	tt.Frame()
	if v.prefs.ActiveTab != second {
		t.Fatalf("resting on a page must show it, active %q want %q", v.prefs.ActiveTab, second)
	}

	// Move the carried card over the empty part of the second page, where a
	// missing ghost leaves one flat background.
	at := ui.Point{X: 100, Y: 430}
	tt.MoveTo(at)
	tt.Frame()
	img := tt.Image()
	bg := img.At(600, 450)
	diff := 0
	for x := int(at.X - 80); x <= int(at.X+80); x++ {
		for y := int(at.Y - 70); y <= int(at.Y+70); y++ {
			if img.At(x, y) != bg {
				diff++
			}
		}
	}
	if diff == 0 {
		t.Fatal("the ghost must stay painted after the drag switches pages")
	}
	tt.Release(at)
	tt.Frame()
}

// TestViewDragHidesOtherPages 验证拖着条目时为了保住拖动而建着的其他页面一点也
// 不画：窗口有材质时当前页是透明的，别的页面的条目就会从材质里透出来（只有开了
// 背景材质才看得见），所以那些页面只能留着状态，不能留下颜色。
func TestViewDragHidesOtherPages(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	addPageByClick(t, tt)
	app.store.Categories[1].Name = "Second"
	v.refresh()
	v.refresh()
	tt.Frame()
	if err := tt.Click("Default"); err != nil {
		t.Fatalf("show the first page: %v", err)
	}
	tt.SetVibrancy(true)
	tt.Frame()
	second := app.store.Categories[1].GUID

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha row")
	}
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta row")
	}
	chip, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no Second page")
	}
	// Hold a drag over the other page's chip, until it shows: the first page
	// stays built so the drag goes on, though it is no longer shown.
	x1, y1 := alpha.X+alpha.W/2, alpha.Y+alpha.H/2
	x2, y2 := chip.X+chip.W/2, chip.Y+chip.H/2
	tt.Press(ui.Point{X: x1, Y: y1}, 0)
	for i := 1; i <= 8; i++ {
		tt.MoveTo(ui.Point{X: x1 + (x2-x1)*float32(i)/8, Y: y1 + (y2-y1)*float32(i)/8})
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if v.prefs.ActiveTab != second {
		t.Fatalf("resting on a page must show it, active %q want %q", v.prefs.ActiveTab, second)
	}

	// Beta's cell is far from the pointer: with the page under the copy not
	// painted, the cell's box holds one flat color, the tint over the
	// material. Were it painted, its icon and name would break the flatness.
	img := tt.Image()
	first := img.At(int(beta.X+beta.W*0.3), int(beta.Y+beta.H*0.15))
	flat := true
	for x := int(beta.X + beta.W*0.15); flat && x < int(beta.X+beta.W*0.85); x++ {
		for y := int(beta.Y + beta.H*0.1); flat && y < int(beta.Y+beta.H*0.5); y++ {
			if img.At(x, y) != first {
				flat = false
			}
		}
	}
	tt.Release(ui.Point{X: x2, Y: y2})
	tt.Frame()
	if !flat {
		t.Fatalf("a page kept for the drag must paint nothing, %v broke the cell's flatness", img.At(int(beta.X+beta.W*0.5), int(beta.Y+beta.H*0.2)))
	}
}

// TestViewDropsItemInAnotherPage 验证拖着条目停在另一个页面上切过去后，能直接落到
// 那个页面的条目旁，而不是卡在原页面。
func TestViewDropsItemInAnotherPage(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	addPageByClick(t, tt)
	app.store.Categories[1].Name = "Second"
	v.refresh()
	v.refresh()
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: "Gamma", Path: "C:/tools/gamma.exe"}
	v.refresh()
	v.refresh()
	app.store.Categories[1].Slots = []*string{ptrString("c")}
	v.refresh()
	v.refresh()
	tt.Frame()
	if err := tt.Click("Default"); err != nil {
		t.Fatalf("show the first page: %v", err)
	}
	tt.Frame()
	second := app.store.Categories[1].GUID

	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha row")
	}
	chip, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no Second page")
	}
	x1, y1 := alpha.X+alpha.W/2, alpha.Y+alpha.H/2
	x2, y2 := chip.X+chip.W/2, chip.Y+chip.H/2
	tt.Press(ui.Point{X: x1, Y: y1}, 0)
	for i := 1; i <= 8; i++ {
		tt.MoveTo(ui.Point{X: x1 + (x2-x1)*float32(i)/8, Y: y1 + (y2-y1)*float32(i)/8})
	}
	tt.Advance(time.Second)
	tt.Frame()
	if v.prefs.ActiveTab != second {
		t.Fatalf("resting on a page must show it, active %q want %q", v.prefs.ActiveTab, second)
	}

	gamma, ok := tt.Find("Gamma")
	if !ok {
		t.Fatalf("no Gamma row after switching, texts %q", tt.Texts())
	}
	x3, y3 := gamma.X, gamma.Y+gamma.H/2
	tt.MoveTo(ui.Point{X: x3, Y: y3})
	tt.Frame()
	tt.Release(ui.Point{X: x3, Y: y3})
	tt.Frame()

	if got := tabSlots(app, 0); len(got) != 1 || got[0] != "b" {
		t.Fatalf("the first page = %v, want the dragged item gone", got)
	}
	if got := tabSlots(app, 1); len(got) != 2 || got[0] != "a" || got[1] != "c" {
		t.Fatalf("the second page = %v, want the item before Gamma", got)
	}
}

// TestViewDropsFiles 验证把文件从资源管理器拖到窗口，条目加入当前标签。
func TestViewDropsFiles(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)
	path := filepath.Join(t.TempDir(), "gamma.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !tt.DropFiles(ui.Point{X: 360, Y: 300}, path) {
		t.Fatal("the window must take dropped files")
	}
	if got := tabSlots(app, 0); len(got) != 3 {
		t.Fatalf("slots = %v, want the dropped file appended", got)
	}
	item := app.store.Apps[*app.store.Categories[0].Slots[2]]
	if item == nil || item.Name != "gamma" {
		t.Fatalf("dropped item = %+v", item)
	}
}

// TestViewDropsFilesAtPosition 验证文件拖到某个单元格旁时插在那个位置，而不是
// 加到末尾。
func TestViewDropsFilesAtPosition(t *testing.T) {
	app, _, tt := newTestView(t, 720, 520)
	path := filepath.Join(t.TempDir(), "gamma.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	if !tt.DropFiles(ui.Point{X: alpha.X + alpha.W/2 + 20, Y: alpha.Y + alpha.H/2}, path) {
		t.Fatalf("the cell must take dropped files, slots %v", tabSlots(app, 0))
	}
	if got := tabSlots(app, 0); len(got) != 3 || got[0] != "a" || got[2] != "b" || got[1] == "a" || got[1] == "b" {
		t.Fatalf("slots = %v, want the file after Alpha", got)
	}

	tt.Frame()
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta cell")
	}
	if !tt.DropFiles(ui.Point{X: beta.X + beta.W/2 - 15, Y: beta.Y + beta.H/2}, path) {
		t.Fatal("the cell must take dropped files")
	}
	got := tabSlots(app, 0)
	if len(got) != 4 || got[0] != "a" || got[3] != "b" {
		t.Fatalf("slots = %v, want the file before Beta", got)
	}
}

// TestViewDropsFilesOnGridHalf 验证网格单元多出或收起运行时字段（悬停）时，文件仍按
// 左右半边插在条目前或后，不因卡片子元素数量变化而丢失位置。
func TestViewDropsFilesOnGridHalf(t *testing.T) {
	for _, hover := range []bool{false, true} {
		name := "unhovered"
		if hover {
			name = "hovered"
		}
		t.Run(name, func(t *testing.T) {
			app, _, tt := newTestView(t, 720, 520)
			path := filepath.Join(t.TempDir(), "gamma.txt")
			if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			alpha, ok := tt.Find("Alpha")
			if !ok {
				t.Fatal("no Alpha cell")
			}
			cx, cy := alpha.X+alpha.W/2, alpha.Y+alpha.H/2
			if hover {
				tt.MoveTo(ui.Point{X: cx, Y: cy})
				tt.Frame()
			}
			if !tt.DropFiles(ui.Point{X: cx + 20, Y: cy}, path) {
				t.Fatal("the cell's right half must take files")
			}
			if got := tabSlots(app, 0); len(got) != 3 || got[0] != "a" || got[2] != "b" {
				t.Fatalf("slots = %v, want the file after Alpha", got)
			}
		})
	}
}

// TestViewDropsFilesOnTab 验证拖到某个标签上的文件加入该标签。
func TestViewDropsFilesOnTab(t *testing.T) {
	app, _, tt := newTestView(t, 900, 520)
	addPageByClick(t, tt)
	app.store.Categories[1].Name = "Second"
	app.view.refresh()
	tt.Frame()
	chip, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no Second tab")
	}

	path := filepath.Join(t.TempDir(), "delta.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !tt.DropFiles(ui.Point{X: chip.X + chip.W/2, Y: chip.Y + chip.H/2}, path) {
		t.Fatal("the tab must take dropped files")
	}
	if got := tabSlots(app, 1); len(got) != 1 {
		t.Fatalf("second tab = %v, want the dropped file", got)
	}
	if got := tabSlots(app, 0); len(got) != 2 {
		t.Fatalf("first tab = %v, want it unchanged", got)
	}
	item := app.store.Apps[*app.store.Categories[1].Slots[0]]
	if item == nil || item.Name != "delta" {
		t.Fatalf("dropped item = %+v", item)
	}
}

// TestViewTabDragReorders 验证拖动标签改它们的顺序。
func TestViewTabDragReorders(t *testing.T) {
	app, _, tt := newTestView(t, 720, 520)
	addPageByClick(t, tt)
	app.store.Categories[1].Name = "Second"
	app.view.refresh()
	tt.Frame()

	first, ok := tt.Find("Default")
	if !ok {
		t.Fatal("no Default tab")
	}
	second, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no Second tab")
	}
	drag(tt, second, first)

	if app.store.Categories[0].Name != "Second" || app.store.Categories[1].Name != "Default" {
		t.Fatalf("tabs = %q, %q, want the dragged tab first",
			app.store.Categories[0].Name, app.store.Categories[1].Name)
	}
}

// TestViewDraggingTabDoesNotSwitchPage 验证拖动页面标签经过别的标签时，悬停不会自动
// 激活被经过的页面。
func TestViewDraggingTabDoesNotSwitchPage(t *testing.T) {
	app, v, tt := newTestView(t, 900, 520)
	app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
	v.refresh()
	tt.Frame()
	first := app.store.Categories[0].GUID
	source, target := v.tabRects[first], v.tabRects["second"]
	x1, y1 := source.X+source.W/2, source.Y+source.H/2
	x2, y2 := target.X+target.W/2, target.Y+target.H/2
	tt.Press(ui.Point{X: x1, Y: y1}, 0)
	glide(tt, x1, y1, x2, y2)
	tt.Advance(2 * tabHoverDelay)
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("dragging a page over another must not show it, active %q want %q", v.prefs.ActiveTab, first)
	}
	tt.Release(ui.Point{X: x2, Y: y2})
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("the dragged-from page must stay shown after the drop, active %q", v.prefs.ActiveTab)
	}
}

// TestViewContextMenuIsNativeAndComplete 验证右键菜单走平台原生菜单，
// 窗口再小也列出全部条目：原生菜单自己处理超出屏幕时的滚动与翻转，不会被裁成半截。
func TestViewContextMenuIsNativeAndComplete(t *testing.T) {
	app, v, tt := newTestView(t, 420, 260)
	addFillerItems(t, app, 18) // enough cells that a press lands in the middle
	v.refresh()
	tt.Frame()

	tt.RightClickAt(ui.Point{X: 300, Y: 130})
	tt.Frame()
	menu := tt.Menu()
	if len(menu) == 0 {
		t.Fatalf("the context menu must open, texts %q", tt.Texts())
	}
	for _, want := range []string{"Edit", "Duplicate", "Insert blank", "Open folder…", "Rename", "Remove", "System menu…", "Properties"} {
		if !menuHas(tt, want) {
			t.Fatalf("the menu must hold %q, menu %q", want, menu)
		}
	}
	// A drawn menu would put its rows in the window's element tree.
	if tt.HasText("Edit") {
		t.Fatalf("the menu must be the platform's, not drawn in the window, texts %q", tt.Texts())
	}
	tt.CloseMenu()
}

// TestViewResizeReflowsWithoutRemake 验证改变窗口尺寸不重建整棵树：网格列数、背景与导航区
// 跟着绑定/效果更新，单元格的排列随之变化，交互状态不会被一次缩放冲掉。
func TestViewResizeReflowsWithoutRemake(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	tt.Frame()
	before := len(tt.Remakes())
	beforeCols, beforeTrack := v.gridGeometry(v.icons())
	navBefore := v.navRect.W

	tt.Resize(420, 460)
	tt.Frame()
	if got := len(tt.Remakes()); got != before {
		t.Fatalf("resizing the window must not remake the body: %d -> %d", before, got)
	}
	if v.bgWindowW != 420 {
		t.Fatalf("the background size must follow the window, got %v", v.bgWindowW)
	}
	if v.navRect.W >= navBefore {
		t.Fatalf("the nav strip must narrow with the window: %v -> %v", navBefore, v.navRect.W)
	}
	afterCols, afterTrack := v.gridGeometry(v.icons())
	if afterCols == beforeCols || afterTrack == beforeTrack {
		t.Fatalf("the grid must reflow: cols %d -> %d, track %v -> %v", beforeCols, afterCols, beforeTrack, afterTrack)
	}
}

// TestViewActionsWriteNoSignalsInOwnedScopes 验证常见交互不在 build 的只读作用域里写信号，
// 也不触发无谓的整树重建：对话框与搜索层随打开信号开关、消息条走 posted 回调、待执行动作
// 作为事件处理器运行。MyGo 开发版会把这些写入报成警告，Tester 把它们记在 OwnedWrites 等处。
func TestViewActionsWriteNoSignalsInOwnedScopes(t *testing.T) {
	app, v, tt := newTestView(t, 900, 600)
	addFillerItems(t, app, 75)
	v.refresh()
	tt.Frame()
	before := len(tt.Remakes())

	// Opening and closing the item dialog only toggles its signal and layer,
	// not the body.
	for range 3 {
		if err := tt.RightClick("Alpha"); err != nil {
			t.Fatalf("open the item menu: %v", err)
		}
		chooseMenu(t, tt, "Edit")
		tt.Frame()
		if !tt.HasText("Edit item") {
			t.Fatalf("the dialog must open, texts %q", tt.Texts())
		}
		if err := tt.Click("Cancel"); err != nil {
			t.Fatalf("close the dialog: %v", err)
		}
		tt.Frame()
	}
	if got := len(tt.Remakes()); got != before {
		t.Fatalf("opening and closing dialogs must not remake the body: %d -> %d", before, got)
	}

	// A toast is shown from a posted handler, not while the body builds.
	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("open the item menu: %v", err)
	}
	chooseMenu(t, tt, "Open folder…")
	tt.Frame()
	if !tt.HasText("This item's file or folder does not exist") {
		t.Fatalf("the missing file must be reported, texts %q", tt.Texts())
	}
	if got := len(tt.Remakes()); got != before {
		t.Fatalf("a toast must not remake the body: %d -> %d", before, got)
	}

	// Confirmation asks through a signal, and locating a search hit binds the
	// cell's highlight instead of rebuilding.
	if err := tt.RightClick("Beta"); err != nil {
		t.Fatalf("open the item menu: %v", err)
	}
	chooseMenu(t, tt, "Remove")
	tt.Frame()
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("cancel removing: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Search"); err != nil {
		t.Fatalf("open search: %v", err)
	}
	tt.Type("bet")
	if err := tt.Click("Locate in page"); err != nil {
		t.Fatalf("locate the hit: %v", err)
	}
	tt.Frame()
	tt.Advance(2 * time.Second)

	if got := tt.OwnedWrites(); len(got) != 0 {
		t.Fatalf("interactions wrote signals in owned scopes: %v", got)
	}
	if got := tt.Untracked(); len(got) != 0 {
		t.Fatalf("the body read signals outside a binding: %v", got)
	}
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Fatalf("static effects were made: %v", got)
	}
	if got := tt.StoreWrites(); len(got) != 0 {
		t.Fatalf("the store was changed outside Update: %v", got)
	}
}

// TestViewUpdateIconUsesDraftPath 验证对话框里的「更新图标」按草稿路径重新生成，
// 不等保存就更新图标字段，并把图标放进 cached-icons。
func TestViewUpdateIconUsesDraftPath(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	notepad := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	if _, err := os.Stat(notepad); err != nil {
		t.Skipf("no %s: %v", notepad, err)
	}
	v.openEdit("a")
	tt.Frame()
	v.editPath.Set(notepad)
	v.editIcon.Set("")
	v.updateIconFromDialog()
	icon := v.editIcon.Peek()
	if !isAutoIcon(icon) || !strings.Contains(icon, "cached-icons") {
		t.Fatalf("update icon must regenerate into cached-icons, got %q", icon)
	}
	if _, err := os.Stat(absPath(icon)); err != nil {
		t.Fatalf("the generated icon must exist: %v", err)
	}
	if got := app.store.Apps["a"].Icon; got != "" {
		t.Fatalf("the stored item must stay unchanged until Save, got %q", got)
	}
}

// TestViewUpdateIconResolvesBarePwsh 验证路径只填 pwsh 时，「更新图标」按 PATH
// 找到程序并取出真实的图标资源，而不是给通用空白图标。
func TestViewUpdateIconResolvesBarePwsh(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	if _, err := exec.LookPath("pwsh"); err != nil {
		t.Skipf("pwsh is not on PATH: %v", err)
	}
	app, v, tt := newTestView(t, 720, 520)
	v.openEdit("a")
	tt.Frame()
	v.editPath.Set("pwsh")
	v.editIcon.Set("")
	v.updateIconFromDialog()
	icon := v.editIcon.Peek()
	if !isAutoIcon(icon) || !strings.Contains(icon, "cached-icons") {
		t.Fatalf("pwsh icon must be cached in cached-icons, got %q", icon)
	}
	data, err := os.ReadFile(absPath(icon))
	if err != nil || len(data) == 0 {
		t.Fatalf("pwsh icon must be written: %v", err)
	}
	if got := app.store.Apps["a"].Icon; got != "" {
		t.Fatalf("the stored item must stay unchanged until Save, got %q", got)
	}
}

// TestViewUpdateIconFindsChromeAppIcon 验证 Chrome 应用的 .lnk 不在时，更新图标
// 仍能从 Chrome 配置的 Web Applications 里找到应用图标并写进 cached-icons。
func TestViewUpdateIconFindsChromeAppIcon(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	app, v, tt := newTestView(t, 720, 520)
	base := t.TempDir()
	const appID = "hlkiljennkpbmeljijnckllnkcgfehij"
	iconDir := filepath.Join(base, "Profile 3", "Web Applications", "Manifest Resources", appID, "Icons")
	if err := os.MkdirAll(iconDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestPNG(t, filepath.Join(iconDir, "64.png"), 64, 64)
	proxy := filepath.Join(base, "chrome_proxy.exe")
	if err := os.WriteFile(proxy, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	item := app.store.Apps["a"]
	item.Path = proxy
	item.Link = filepath.Join(base, "missing.lnk")
	item.Args = `--user-data-dir="` + base + `" --profile-directory="Profile 3" --app-id=` + appID
	v.openEdit("a")
	tt.Frame()
	v.editIcon.Set("")
	v.updateIconFromDialog()
	icon := v.editIcon.Peek()
	if !isAutoIcon(icon) || !strings.Contains(icon, "cached-icons") {
		t.Fatalf("Chrome app icon must be cached in cached-icons, got %q", icon)
	}
	if _, err := os.Stat(absPath(icon)); err != nil {
		t.Fatalf("the Chrome app icon file must exist: %v", err)
	}
}

// TestViewFileDragMarksClear 验证从资源管理器拖文件经过多个格子后，标记始终只有
// 当前一个，离开窗口后清空，且拖动过程不重建界面（否则旧目标收不到离开通知，
// 会留下多条消不掉的 |）。
func TestViewFileDragMarksClear(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	tt.Frame()
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha cell")
	}
	beta, ok := tt.Find("Beta")
	if !ok {
		t.Fatal("no Beta cell")
	}
	tab := app.store.Categories[0].GUID
	rev := v.structRev.Peek()
	rightAlpha := ui.Point{X: alpha.X + alpha.W/2 + 20, Y: alpha.Y + alpha.H/2}
	if !tt.DragFiles(rightAlpha) {
		t.Fatal("the right half of Alpha must take files")
	}
	want := cellKey(tab, 0) + ">"
	if got := v.fileMark.Peek(); got != want {
		t.Fatalf("file mark after Alpha = %q, want %q", got, want)
	}
	tt.Frame()
	leftBeta := ui.Point{X: beta.X + beta.W/2 - 15, Y: beta.Y + beta.H/2}
	if !tt.DragFiles(leftBeta) {
		t.Fatal("the left half of Beta must take files")
	}
	want = cellKey(tab, 1) + "<"
	if got := v.fileMark.Peek(); got != want {
		t.Fatalf("file mark after Beta = %q, want %q", got, want)
	}
	tt.Frame()
	if got := v.structRev.Peek(); got != rev {
		t.Fatalf("dragging files must change only bindings, struct rev %d to %d", rev, got)
	}
	tt.DragFilesOut()
	tt.Frame()
	if got := v.fileMark.Peek(); got != "" {
		t.Fatalf("file mark must clear when the drag leaves, got %q", got)
	}
}

// TestSetBusyDoesNotRebuildView 验证忙碌条由信号绑定：开始或结束一个后台任务只改底部
// 这条，不重建整棵树（拖拽文件添加条目时以前会连着重建几次，画面闪一下）。
func TestSetBusyDoesNotRebuildView(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	tt.Frame()
	rev := v.structRev.Peek()
	app.setBusy("Adding files")
	if got := v.structRev.Peek(); got != rev {
		t.Fatalf("setting the busy line must not rebuild, rev %d to %d", rev, got)
	}
	tt.Frame()
	if !tt.HasText("Adding files") {
		t.Fatalf("the busy line must show, texts %q", tt.Texts())
	}
	app.setBusy("")
	if got := v.structRev.Peek(); got != rev {
		t.Fatalf("clearing the busy line must not rebuild, rev %d to %d", rev, got)
	}
	tt.Frame()
	if tt.HasText("Adding files") {
		t.Fatalf("the busy line must hide, texts %q", tt.Texts())
	}
}

// TestViewAddFileRebuildsOnce 验证添加文件只重建一次：写入自己的数据文件后，
// 监听器看到的是自己的写入，不该再重建一遍。
func TestViewAddFileRebuildsOnce(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	tt.Frame()
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("note"), 0o644); err != nil {
		t.Fatal(err)
	}
	rev := v.structRev.Peek()
	app.addPaths([]string{file}, app.store.Categories[0].GUID)
	app.handleStoreFileEvent() // what the watcher delivers for the app's own write
	tt.Frame()
	if got := v.structRev.Peek(); got != rev+1 {
		t.Fatalf("adding one file must rebuild once, rev %d to %d", rev, got)
	}
	if !tt.HasText("note") {
		t.Fatalf("the added file must show, texts %q", tt.Texts())
	}
}

// TestViewBrowseIconImportsToCustomIcons 验证在图标字段里浏览选择的文件会立刻
// 复制进 custom-icons，字段显示的是相对路径而不是用户的原文件。
func TestViewBrowseIconImportsToCustomIcons(t *testing.T) {
	_, v, tt := newTestView(t, 720, 520)
	src := filepath.Join(t.TempDir(), "picked.png")
	writeTestPNG(t, src, 64, 64)
	v.openEdit("a")
	tt.Frame()
	v.importIconFile(src)
	icon := v.editIcon.Peek()
	if !isCustomIcon(icon) || !strings.HasPrefix(icon, "./") || strings.Contains(icon, `\`) {
		t.Fatalf("a browsed icon must be stored as a relative custom-icons path, got %q", icon)
	}
	if _, err := os.Stat(absPath(icon)); err != nil {
		t.Fatalf("the copied icon must exist: %v", err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("the user's own file must stay: %v", err)
	}
	if v.editIconIndex.Peek() != "0" {
		t.Fatalf("the icon index must reset to 0, got %q", v.editIconIndex.Peek())
	}
}

// TestViewItemDialogIDSelectableAndCopyable 验证编辑条目右侧的 id 可以选中并用
// Ctrl+C 复制到剪贴板。
func TestViewItemDialogIDSelectableAndCopyable(t *testing.T) {
	_, v, tt := newTestView(t, 720, 520)
	v.openEdit("a")
	tt.Frame()
	id, ok := tt.Find("id: a")
	if !ok {
		t.Fatalf("the item dialog must show the id, texts %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: id.X + id.W/2, Y: id.Y + id.H/2})
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != "id: a" {
		t.Fatalf("Ctrl+C on the selected id must copy it, got %q", got)
	}
}
