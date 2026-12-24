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

// TestScrollViewSetting 验证设置 → 外观 → 自定义里的「视图」用分段按钮切换分页与卷轴。
func TestScrollViewSetting(t *testing.T) {
	_, v, _ := newTestView(t, 720, 460)
	settings := newTestSettings(t, v)
	openSettingsPage(t, settings, "Appearance")
	for _, label := range []string{"View", "Paged", "Scroll"} {
		if !settings.HasText(label) {
			t.Fatalf("the view row must show %q, texts %q", label, settings.Texts())
		}
	}
	if err := settings.Click("Scroll"); err != nil {
		t.Fatalf("choose the scroll view: %v", err)
	}
	if !v.prefs.ScrollView || !loadPrefs().ScrollView {
		t.Fatal("choosing the scroll view must be saved")
	}
	if err := settings.Click("Paged"); err != nil {
		t.Fatalf("choose the paged view: %v", err)
	}
	if v.prefs.ScrollView || loadPrefs().ScrollView {
		t.Fatal("choosing the paged view must be saved")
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

// TestScrollViewMovesBlankAcrossSections 验证卷轴视图里空白格可以拖到另一组。
func TestScrollViewMovesBlankAcrossSections(t *testing.T) {
	app, v, tt := newTestView(t, 720, 600)
	app.store.Categories[0].Slots = []*string{ptrString("a"), nil}
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: "Gamma", Path: "C:/tools/gamma.exe"}
	app.store.Categories = append(app.store.Categories, CategoryNode{
		GUID: "second", Name: "Second", Slots: []*string{ptrString("c")},
	})
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	first := &app.store.Categories[0]
	second := &app.store.Categories[1]
	from := v.cellRect(first, 1, v.icons())
	to := v.cellRect(second, 0, v.icons())
	dragTo(tt, from, to.X+to.W*0.75, to.Y+to.H/2)
	tt.Frame()

	if got := tabSlots(app, 0); len(got) != 1 || got[0] != "a" {
		t.Fatalf("the source section = %v, want only Alpha", got)
	}
	if got := tabSlots(app, 1); len(got) != 2 || got[0] != "c" || got[1] != "empty" {
		t.Fatalf("the target section = %v, want the hole after Gamma", got)
	}
}

// TestScrollViewBlankMenuChangesItsSection 验证卷轴视图里某一组的空白格菜单插入或
// 删除的是该组自己的槽位，而不是顶部那一组。
func TestScrollViewBlankMenuChangesItsSection(t *testing.T) {
	app, v, tt := newTestView(t, 720, 600)
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: "Gamma", Path: "C:/tools/gamma.exe"}
	app.store.Apps["d"] = &AppItem{GUID: "d", Name: "Delta", Path: "C:/tools/delta.exe"}
	app.store.Categories = append(app.store.Categories, CategoryNode{
		GUID: "second", Name: "Second", Slots: []*string{ptrString("c"), nil, ptrString("d")},
	})
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	second := &app.store.Categories[1]
	blank := v.cellRect(second, 1, v.icons())
	tt.RightClickAt(ui.Point{X: blank.X + blank.W/2, Y: blank.Y + blank.H/2})
	tt.Frame()
	chooseMenu(t, tt, "Insert blank")
	tt.Frame()
	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("the first section must stay unchanged, got %v", got)
	}
	if got := tabSlots(app, 1); len(got) != 4 || got[0] != "c" || got[1] != "empty" || got[2] != "empty" || got[3] != "d" {
		t.Fatalf("the second section = %v, want another blank inserted before it", got)
	}

	blank = v.cellRect(&app.store.Categories[1], 1, v.icons())
	tt.RightClickAt(ui.Point{X: blank.X + blank.W/2, Y: blank.Y + blank.H/2})
	tt.Frame()
	chooseMenu(t, tt, "Remove blank")
	tt.Frame()
	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("the first section must stay unchanged, got %v", got)
	}
	if got := tabSlots(app, 1); len(got) != 3 || got[0] != "c" || got[1] != "empty" || got[2] != "d" {
		t.Fatalf("the second section = %v, want one blank removed", got)
	}
}

// TestScrollViewShowsDropTargetFeedback 验证卷轴视图拖着条目时，目标分组会亮起
// 作为落点反馈：组标题和它的格子都算目标，源格不点亮自己的组。
func TestScrollViewShowsDropTargetFeedback(t *testing.T) {
	app, v, tt := newTestView(t, 720, 600)
	app.store.Categories[0].Slots = []*string{ptrString("a"), ptrString("b")}
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: "Gamma", Path: "C:/tools/gamma.exe"}
	app.store.Categories = append(app.store.Categories, CategoryNode{
		GUID: "second", Name: "Second", Slots: []*string{ptrString("c")},
	})
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	first := app.store.Categories[0].GUID
	second := app.store.Categories[1].GUID
	alpha, ok := tt.Find("Alpha")
	if !ok {
		t.Fatal("no Alpha row")
	}
	gamma, ok := tt.Find("Gamma")
	if !ok {
		t.Fatal("no Gamma row")
	}
	head, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no Second section header")
	}

	// A point of the second header away from the pointer and the ghost.
	probeX, probeY := 650, int(head.Y+head.H/2)
	before := tt.Image().At(probeX, probeY)
	tt.Press(ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2}, 0)
	tt.MoveTo(ui.Point{X: head.X + head.W/2, Y: head.Y + head.H/2})
	tt.Frame()
	if !v.sectionDropTarget(second) {
		t.Fatal("dragging over a section header must mark that section as the drop target")
	}
	if v.sectionDropTarget(first) {
		t.Fatal("the source section must not be marked while the drag is over another section")
	}
	if after := tt.Image().At(probeX, probeY); after == before {
		t.Fatal("the target section must show drop target feedback")
	}

	// Over one of its cells the section stays marked.
	tt.MoveTo(ui.Point{X: gamma.X + gamma.W/2, Y: gamma.Y + gamma.H/2})
	tt.Frame()
	if !v.sectionDropTarget(second) {
		t.Fatal("dragging over a cell of a section must keep that section marked")
	}
	if m := v.dragMark.Peek(); m.cell.tab != second || m.cell.slot != 0 {
		t.Fatalf("the cell drop mark = %+v, want Gamma's cell of the second section", m)
	}

	// Back over the source cell, neither section is a target feedback.
	tt.MoveTo(ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	tt.Frame()
	if v.sectionDropTarget(second) || v.sectionDropTarget(first) {
		t.Fatal("the source cell must not mark its own section as a drop target")
	}
	tt.Release(ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	tt.Frame()
	if v.sectionDropTarget(second) || v.sectionDropTarget(first) {
		t.Fatal("no section may stay marked after the drag ends")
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

// TestScrollViewSearchLocateSelectsAndScrolls 验证卷轴视图里从搜索结果定位会滚到目标
// 分组里目标条目所在的行，并把它设为键盘选择和焦点；目标不在顶部时不能因为当前滚动
// 位置而在错误的页面里找。
func TestScrollViewSearchLocateSelectsAndScrolls(t *testing.T) {
	app, v, tt := newTestView(t, 720, 300)
	first := &app.store.Categories[0]
	first.Slots = nil
	for i := range 20 {
		guid := fmt.Sprintf("top-%02d", i)
		app.store.Apps[guid] = &AppItem{GUID: guid, Name: guid, Path: "C:/tools/" + guid + ".exe"}
		first.Slots = append(first.Slots, ptrString(guid))
	}
	addPage(app, "second", "Second", "target")
	app.store.Apps["target"].Name = "Locate Target"
	second := &app.store.Categories[1]
	second.Slots = nil
	for i := range 25 {
		guid := fmt.Sprintf("low-%02d", i)
		app.store.Apps[guid] = &AppItem{GUID: guid, Name: guid, Path: "C:/tools/" + guid + ".exe"}
		second.Slots = append(second.Slots, ptrString(guid))
	}
	targetSlot := 25
	second.Slots = append(second.Slots, ptrString("target"))
	v.prefs.ScrollView = true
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
	if v.scrollState.Y() <= 0 {
		t.Fatalf("locating a cell below the fold must scroll the view, Y=%v", v.scrollState.Y())
	}
	if v.sel.Peek() != want || v.keyFocus.Peek() != want {
		t.Fatalf("locating must choose and focus the cell, sel %+v focus %+v want %+v", v.sel.Peek(), v.keyFocus.Peek(), want)
	}
	if !v.keyboardNav.Peek() || v.keySelTab != "second" || v.keySel != targetSlot {
		t.Fatalf("the located cell must be the keyboard's choice, nav=%v tab=%q slot=%d", v.keyboardNav.Peek(), v.keySelTab, v.keySel)
	}
	r := v.cellRect(v.app.tab("second"), targetSlot, v.icons())
	if r.Y < headerHeight || r.Y+r.H > 300 {
		t.Fatalf("the located cell must show in the window, rect %+v", r)
	}
}

// TestScrollViewKeyboardKeepsShortSection 验证卷轴视图里下面一组短到滚不到顶时，
// 键盘从上一组跨进它后仍留在这一组，而不会被卷轴顶端的组拉回去。
func TestScrollViewKeyboardKeepsShortSection(t *testing.T) {
	app, v, tt := newTestView(t, 720, 600)
	addPage(app, "second", "Second", "c")
	app.store.Apps["d"] = &AppItem{GUID: "d", Name: "Delta", Path: "C:/tools/delta.exe"}
	app.store.Categories[1].Slots = append(app.store.Categories[1].Slots, ptrString("d"))
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()
	if v.scrollState.MaxY() > 0 {
		t.Fatalf("the two short sections must fit the window, MaxY=%v", v.scrollState.MaxY())
	}

	tt.Key(0, ui.KeyDown)
	if v.keySel != 0 || v.keySelTab != app.store.Categories[0].GUID {
		t.Fatalf("Down chooses the first item, sel=%d tab=%q", v.keySel, v.keySelTab)
	}
	tt.Key(0, ui.KeyDown) // the only row: the keys turn to the second page
	if v.keySel != 0 || v.keySelTab != "second" {
		t.Fatalf("Down on the last row must choose the second page's first item, sel=%d tab=%q", v.keySel, v.keySelTab)
	}
	tt.Key(0, ui.KeyRight)
	if v.keySel != 1 || v.keySelTab != "second" {
		t.Fatalf("Right must stay in the second page, sel=%d tab=%q", v.keySel, v.keySelTab)
	}
	tt.Key(0, ui.KeyQ)
	if v.keySel != 0 || v.keySelTab != "second" {
		t.Fatalf("Q must choose the second page's first slot, sel=%d tab=%q", v.keySel, v.keySelTab)
	}
	tt.Key(0, ui.KeyLeft)
	if v.keySel != 0 || v.keySelTab != app.store.Categories[0].GUID {
		t.Fatalf("Left on the second page's first item must turn back a page, sel=%d tab=%q", v.keySel, v.keySelTab)
	}
}

// TestScrollViewKeyboardSkipsEmptySection 验证卷轴视图里顶部是空页面时，方向键跨
// 过它选到后面的条目。
func TestScrollViewKeyboardSkipsEmptySection(t *testing.T) {
	app, v, tt := newTestView(t, 720, 600)
	app.store.Categories[0].Slots = nil
	addPage(app, "second", "Second", "c")
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	tt.Key(0, ui.KeyDown)
	if v.keySel != 0 || v.keySelTab != "second" {
		t.Fatalf("Down must skip the empty page and choose the second page's item, sel=%d tab=%q", v.keySel, v.keySelTab)
	}
}

// TestScrollViewKeyboardFollowsVisibleSection 验证选中项被滚出视野后，方向键回到
// 卷轴顶部可见的那一组，而不是把视野拉回旧选中项。
func TestScrollViewKeyboardFollowsVisibleSection(t *testing.T) {
	app, v, tt := newTestView(t, 720, 380)
	addFillerItems(t, app, 20)
	addPage(app, "second", "Second", "c")
	for i := range 20 {
		guid := fmt.Sprintf("more-%d", i)
		app.store.Apps[guid] = &AppItem{GUID: guid, Name: guid, Path: "C:/tools/more.exe"}
		app.store.Categories[1].Slots = append(app.store.Categories[1].Slots, ptrString(guid))
	}
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	tt.Key(0, ui.KeyDown)
	if v.keySelTab != app.store.Categories[0].GUID {
		t.Fatalf("Down chooses in the first section, tab=%q", v.keySelTab)
	}
	m := v.icons()
	cols, _ := v.gridGeometry(m)
	v.scrollState.ScrollTo(0, v.scrollSectionTop("second", cols, m.cellHeight))
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if v.keySelTab != "second" {
		t.Fatalf("after scrolling to the second section the keys must choose there, sel=%d tab=%q", v.keySel, v.keySelTab)
	}
}

// TestScrollViewKeyboardKeepsColumnAcrossSections 验证卷轴视图里上下键跨分组时沿
// 同一列落到相邻分组：从上一组最后一行的条目按向下，选中的是下一组第一行同一列
// 的条目（而不是下一组的第一个），向上则回到上一组最后一行对应的列。
func TestScrollViewKeyboardKeepsColumnAcrossSections(t *testing.T) {
	app, v, tt := newTestView(t, 720, 600)
	m := v.icons()
	cols, _ := v.gridGeometry(m)
	if cols < 2 {
		t.Fatalf("the test needs at least two columns, got %d", cols)
	}
	fill := func(tab *CategoryNode, prefix string, n int) {
		for i := range n {
			guid := fmt.Sprintf("%s-%d", prefix, i)
			app.store.Apps[guid] = &AppItem{GUID: guid, Name: guid, Path: "C:/tools/" + prefix + ".exe"}
			tab.Slots = append(tab.Slots, ptrString(guid))
		}
	}
	first := &app.store.Categories[0]
	first.Slots = nil
	fill(first, "top", 2*cols)
	addPage(app, "second", "Second", "c")
	second := &app.store.Categories[1]
	second.Slots = nil
	fill(second, "bottom", cols)
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	// The item at the right end of the first section's last row.
	v.setSelection(first, 2*cols-1)
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	if v.keySel != cols-1 || v.keySelTab != "second" {
		t.Fatalf("Down from the first section's last row must choose the same column in the second section, sel=%d tab=%q", v.keySel, v.keySelTab)
	}
	tt.Key(0, ui.KeyUp)
	if v.keySel != 2*cols-1 || v.keySelTab != first.GUID {
		t.Fatalf("Up from the second section's first row must return to the same column in the previous section, sel=%d tab=%q", v.keySel, v.keySelTab)
	}
}
