package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// submenuLabels returns the labels of the submenu labeled label in the system
// menu showing.
func submenuLabels(t *testing.T, tt *ui.Tester, label string) []string {
	t.Helper()
	menu := tt.SystemMenu()
	if menu == nil {
		t.Fatalf("no menu shows, want %q", label)
	}
	for _, it := range menu.Items {
		if it.Label == label {
			if it.Submenu == nil {
				t.Fatalf("menu item %q has no submenu", label)
			}
			labels := make([]string, 0, len(it.Submenu.Items))
			for _, sub := range it.Submenu.Items {
				labels = append(labels, sub.Label)
			}
			return labels
		}
	}
	t.Fatalf("no menu item %q, menu %v", label, tt.Menu())
	return nil
}

// submenuItem returns the item labeled want of the submenu labeled label.
func submenuItem(t *testing.T, tt *ui.Tester, label, want string) {
	t.Helper()
	menu := tt.SystemMenu()
	if menu == nil {
		t.Fatalf("no menu shows, want %q", label)
	}
	for _, it := range menu.Items {
		if it.Label != label || it.Submenu == nil {
			continue
		}
		for _, sub := range it.Submenu.Items {
			if sub.Label == want {
				return
			}
		}
	}
	t.Fatalf("submenu %q has no item %q, labels %v", label, want, submenuLabels(t, tt, label))
}

// TestWindowPickerAddsProgram 打开添加按钮的原生菜单，选择运行中的窗口后，
// 程序被追加到当前页面。
func TestWindowPickerAddsProgram(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	showAddButton(v, tt)
	old := listWindows
	listWindows = func() []runningWindow {
		return []runningWindow{{
			Name:  "Notepad",
			Title: "Untitled - Notepad",
			Path:  `C:\Windows\notepad.exe`,
			PID:   42,
		}}
	}
	t.Cleanup(func() { listWindows = old })

	if err := tt.Click("Add"); err != nil {
		t.Fatalf("open the add menu: %v", err)
	}
	for _, want := range []string{"Running windows", "System locations", "Pick files…", "Create…"} {
		if !slices.Contains(tt.Menu(), want) {
			t.Fatalf("the add menu must offer %q, menu %v", want, tt.Menu())
		}
	}
	submenuItem(t, tt, "Running windows", "Notepad")
	if _, ok := tt.AccessNamed("Notepad"); ok {
		t.Fatal("the menu must not be drawn in the window")
	}
	menu := tt.SystemMenu()
	for _, it := range menu.Items {
		if it.Label != "Running windows" || it.Submenu == nil {
			continue
		}
		for _, sub := range it.Submenu.Items {
			if sub.Label == "Notepad" && sub.Subtitle != "Untitled - Notepad" {
				t.Fatalf("the window item's subtitle = %q, want its title", sub.Subtitle)
			}
		}
	}
	if err := tt.ChooseMenuItem("Running windows", "Notepad"); err != nil {
		t.Fatalf("choose the window: %v", err)
	}
	tt.Frame()

	tab := app.store.Categories[0]
	if len(tab.Slots) != 3 {
		t.Fatalf("the item must be appended, slots %d", len(tab.Slots))
	}
	item := app.store.Apps[*tab.Slots[2]]
	if item == nil || item.Name != "Notepad" || !strings.Contains(item.Path, "notepad.exe") {
		t.Fatalf("the item must be the window's program, got %+v", item)
	}
	if tt.Menu() != nil {
		t.Fatalf("the menu must close after choosing, menu %v", tt.Menu())
	}
}

// TestAddMenuOrder 验证添加菜单的顺序：选择文件、手动创建、运行中的窗口、
// 系统位置、新建页面，分组之间用分隔线隔开。
func TestAddMenuOrder(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	showAddButton(v, tt)
	if err := tt.Click("Add"); err != nil {
		t.Fatalf("open the add menu: %v", err)
	}
	want := []string{"Pick files…", "Create…", "-", "Running windows", "System locations", "-", "Add page"}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Fatalf("add menu order = %v, want %v", got, want)
	}
}

// TestWindowPickerAddsSystemLocation 在系统位置二级菜单里选择回收站后，它作为 shell
// 目标条目加入当前页面，路径原样保存、不填工作目录。
func TestWindowPickerAddsSystemLocation(t *testing.T) {
	if len(systemLocations) == 0 {
		t.Skip("no system locations on this platform")
	}
	app, v, tt := newTestView(t, 720, 460)
	showAddButton(v, tt)
	old := listWindows
	listWindows = func() []runningWindow { return nil }
	t.Cleanup(func() { listWindows = old })

	if err := tt.Click("Add"); err != nil {
		t.Fatalf("open the add menu: %v", err)
	}
	locations := submenuLabels(t, tt, "System locations")
	for _, name := range []string{
		"Recycle Bin", "This PC", "Control Panel", "User folder", "Network",
		"Startup", "Recent", "Desktop", "Downloads", "Documents", "Pictures",
		"Music", "Videos",
	} {
		if !slices.Contains(locations, name) {
			t.Fatalf("the location menu must list %q, labels %v", name, locations)
		}
	}
	if err := tt.ChooseMenuItem("System locations", "Recycle Bin"); err != nil {
		t.Fatalf("choose the location: %v", err)
	}
	tt.Frame()

	tab := app.store.Categories[0]
	if len(tab.Slots) != 3 {
		t.Fatalf("the item must be appended, slots %d", len(tab.Slots))
	}
	item := app.store.Apps[*tab.Slots[2]]
	if item == nil || item.Name != "Recycle Bin" ||
		item.Path != "::{645FF040-5081-101B-9F08-00AA002F954E}" || item.WorkingDir != "" {
		t.Fatalf("the item must be the Recycle Bin, got %+v", item)
	}
}

// TestWindowPickerMarksAddedLocation 验证已在页面上的系统位置被勾选，再选它只会定位
// 到已有条目，不再重复添加。
func TestWindowPickerMarksAddedLocation(t *testing.T) {
	if len(systemLocations) == 0 {
		t.Skip("no system locations on this platform")
	}
	app, v, tt := newTestView(t, 720, 460)
	showAddButton(v, tt)
	old := listWindows
	listWindows = func() []runningWindow { return nil }
	t.Cleanup(func() { listWindows = old })

	if err := tt.Click("Add"); err != nil {
		t.Fatalf("open the add menu: %v", err)
	}
	if err := tt.ChooseMenuItem("System locations", "Recycle Bin"); err != nil {
		t.Fatalf("add the Recycle Bin: %v", err)
	}
	tt.Frame()
	tab := app.store.Categories[0]
	if len(tab.Slots) != 3 {
		t.Fatalf("the Recycle Bin must be added, slots %d", len(tab.Slots))
	}
	app.store.Apps[*tab.Slots[2]].Name = "My Bin"
	app.view.refresh()
	tt.Frame()

	if err := tt.Click("Add"); err != nil {
		t.Fatalf("open the add menu again: %v", err)
	}
	menu := tt.SystemMenu()
	if menu == nil {
		t.Fatal("the add menu must open")
	}
	checked := false
	for _, it := range menu.Items {
		if it.Label != "System locations" || it.Submenu == nil {
			continue
		}
		for _, sub := range it.Submenu.Items {
			if sub.Label == "Recycle Bin" {
				checked = sub.Checked
			}
		}
	}
	if !checked {
		t.Fatal("an added location must be marked checked")
	}
	if err := tt.ChooseMenuItem("System locations", "Recycle Bin"); err != nil {
		t.Fatalf("choose the added location: %v", err)
	}
	tt.Frame()
	if len(tab.Slots) != 3 {
		t.Fatalf("an added location must not be added twice, slots %d", len(tab.Slots))
	}
}

// TestWindowPickerReloadsRunningWindows 验证每次打开添加菜单都会重新枚举运行中的窗口。
func TestWindowPickerReloadsRunningWindows(t *testing.T) {
	calls := 0
	old := listWindows
	listWindows = func() []runningWindow {
		calls++
		return []runningWindow{{
			Name:  fmt.Sprintf("App%d", calls),
			Title: "Window",
			Path:  fmt.Sprintf(`C:\tools\app%d.exe`, calls),
			PID:   uint32(calls),
		}}
	}
	t.Cleanup(func() { listWindows = old })

	_, v, tt := newTestView(t, 720, 460)
	showAddButton(v, tt)
	if err := tt.Click("Add"); err != nil {
		t.Fatalf("open the add menu: %v", err)
	}
	if calls != 1 || !slices.Contains(submenuLabels(t, tt, "Running windows"), "App1") {
		t.Fatalf("the first open must load, calls %d, labels %v", calls, submenuLabels(t, tt, "Running windows"))
	}
	tt.CloseMenu()
	if err := tt.Click("Add"); err != nil {
		t.Fatalf("open the add menu again: %v", err)
	}
	if calls != 2 || !slices.Contains(submenuLabels(t, tt, "Running windows"), "App2") {
		t.Fatalf("reopening must reload, calls %d, labels %v", calls, submenuLabels(t, tt, "Running windows"))
	}
	tt.CloseMenu()
	if tt.Menu() != nil {
		t.Fatalf("closing must dismiss the menu, menu %v", tt.Menu())
	}
}

// TestBuildRunningItemKeepsPackageTarget 打包应用按 shell 路径保存，不填工作
// 目录（它不是文件路径）。
func TestBuildRunningItemKeepsPackageTarget(t *testing.T) {
	newTestApp(t)
	w := runningWindow{
		Name:  "计算器",
		Title: "计算器",
		Path:  `shell:AppsFolder\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`,
		PID:   1,
	}
	item := buildRunningItem(w, false, false)
	if item == nil {
		t.Fatal("the item must build")
	}
	if item.Name != "计算器" || item.Path != w.Path || item.WorkingDir != "" {
		t.Fatalf("the package item must keep its target, got %+v", item)
	}
}

// TestWindowPickerEmpty 没有可添加的窗口时，菜单保留两个添加入口，并在运行中的窗口
// 二级菜单里说明为空。
func TestWindowPickerEmpty(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	showAddButton(v, tt)
	old := listWindows
	listWindows = func() []runningWindow { return nil }
	t.Cleanup(func() { listWindows = old })

	if err := tt.Click("Add"); err != nil {
		t.Fatalf("open the add menu: %v", err)
	}
	for _, want := range []string{"Pick files…", "Create…"} {
		if !slices.Contains(tt.Menu(), want) {
			t.Fatalf("the add menu must keep %q, menu %v", want, tt.Menu())
		}
	}
	if labels := submenuLabels(t, tt, "Running windows"); !slices.Contains(labels, "No windows to add") {
		t.Fatalf("the menu must say it is empty, labels %v", labels)
	}
	tt.CloseMenu()
	if tt.Menu() != nil {
		t.Fatalf("closing must dismiss the add menu, menu %v", tt.Menu())
	}
}

// TestWindowPickerListsBothSubmenus 验证两个二级菜单同时可用，各自列出自己的条目。
func TestWindowPickerListsBothSubmenus(t *testing.T) {
	if len(systemLocations) == 0 {
		t.Skip("no system locations on this platform")
	}
	_, v, tt := newTestView(t, 720, 460)
	showAddButton(v, tt)
	old := listWindows
	listWindows = func() []runningWindow { return nil }
	t.Cleanup(func() { listWindows = old })

	if err := tt.Click("Add"); err != nil {
		t.Fatalf("open the add menu: %v", err)
	}
	if labels := submenuLabels(t, tt, "Running windows"); !slices.Contains(labels, "No windows to add") {
		t.Fatalf("running windows must show its empty entry, labels %v", labels)
	}
	if labels := submenuLabels(t, tt, "System locations"); !slices.Contains(labels, "Recycle Bin") {
		t.Fatalf("system locations must list Recycle Bin, labels %v", labels)
	}
	tt.CloseMenu()
}

// fillCreateDialog fills the Create dialog and saves the item under name with
// a path that is not on disk.
func fillCreateDialog(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click("Name"); err != nil {
		t.Fatalf("focus the name field: %v", err)
	}
	tt.Type(name)
	if err := tt.Click("Path or command"); err != nil {
		t.Fatalf("focus the path field: %v", err)
	}
	tt.Type("C:/tools/" + name + ".exe")
	if err := tt.Click("Save"); err != nil {
		t.Fatalf("save the new item: %v", err)
	}
	tt.Frame()
}

// createItemFromMenu fills the Create dialog the add menu opens and saves the
// item under name with a path that is not on disk.
func createItemFromMenu(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	chooseMenu(t, tt, "Create…")
	fillCreateDialog(t, tt, name)
}

// TestBlankRightClickOpensAddMenuForCurrentPage 验证分页视图里在页面空白处
// 单击右键弹出与 FAB 相同的添加菜单，并把新建条目加到当前页面。
func TestBlankRightClickOpensAddMenuForCurrentPage(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	addPage(app, "second", "Second", "c")
	v.setActiveTab("second")
	v.refresh()
	tt.Frame()

	tt.RightClickAt(ui.Point{X: 600, Y: 400})
	tt.Frame()
	for _, want := range []string{"Add page", "Running windows", "System locations", "Pick files…", "Create…"} {
		if !menuHas(tt, want) {
			t.Fatalf("right clicking blank space must open the add menu with %q, menu %q", want, tt.Menu())
		}
	}
	createItemFromMenu(t, tt, "Gamma")

	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("the other page must stay unchanged, got %v", got)
	}
	second := app.store.Categories[1]
	if len(second.Slots) != 2 {
		t.Fatalf("the item must be added to the page shown, slots %v", tabSlots(app, 1))
	}
	if item := app.store.Apps[*second.Slots[1]]; item == nil || item.Name != "Gamma" {
		t.Fatalf("the new item must be Gamma, got %+v", item)
	}
}

// TestScrollBlankRightClickTargetsSection 验证卷轴视图里在某一组的空白处
// 右键打开添加菜单，并把新条目加到指针所在的分组而不是顶部当前页。
func TestScrollBlankRightClickTargetsSection(t *testing.T) {
	app, v, tt := newTestView(t, 720, 600)
	addPage(app, "second", "Second", "c")
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	second := &app.store.Categories[1]
	cell := v.cellRect(second, 0, v.icons())
	tt.RightClickAt(ui.Point{X: 700, Y: cell.Y + cell.H/2})
	tt.Frame()
	for _, want := range []string{"Add page", "Running windows", "System locations", "Pick files…", "Create…"} {
		if !menuHas(tt, want) {
			t.Fatalf("right clicking a scroll section's blank space must open the add menu with %q, menu %q", want, tt.Menu())
		}
	}
	createItemFromMenu(t, tt, "Gamma")

	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("the first section must stay unchanged, got %v", got)
	}
	if got := tabSlots(app, 1); len(got) != 2 || got[0] != "c" {
		t.Fatalf("the item must be added to the section under the pointer, got %v", got)
	}
	if item := app.store.Apps[*second.Slots[1]]; item == nil || item.Name != "Gamma" {
		t.Fatalf("the new item must be Gamma, got %+v", item)
	}
}

// TestScrollAddPageInsertsAfterCurrent 验证卷轴视图右键添加菜单里的「新建页面」
// 把新页面直接插在右键分组之后，而不是追加到末尾。
func TestScrollAddPageInsertsAfterCurrent(t *testing.T) {
	app, v, tt := newTestView(t, 720, 600)
	addPage(app, "second", "Second", "c")
	addPage(app, "third", "Third", "d")
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	second := &app.store.Categories[1]
	cell := v.cellRect(second, 0, v.icons())
	tt.RightClickAt(ui.Point{X: 700, Y: cell.Y + cell.H/2})
	tt.Frame()
	chooseMenu(t, tt, "Add page")
	if err := tt.Click("OK"); err != nil {
		t.Fatalf("confirm the new page: %v", err)
	}
	tt.Frame()

	names := make([]string, len(app.store.Categories))
	for i, cat := range app.store.Categories {
		names[i] = cat.Name
	}
	want := []string{"Default", "Second", "New Page", "Third"}
	if !slices.Equal(names, want) {
		t.Fatalf("the new page must be inserted after Second, names %v want %v", names, want)
	}
}

// TestScrollHeaderMenuNewTargetsSection 验证卷轴标题右键菜单的「新建」子菜单
// 也作用于该分组。
func TestScrollHeaderMenuNewTargetsSection(t *testing.T) {
	app, v, tt := newTestView(t, 720, 600)
	addPage(app, "second", "Second", "c")
	v.prefs.ScrollView = true
	v.refresh()
	tt.Frame()

	if err := tt.RightClick("Second"); err != nil {
		t.Fatalf("open the section header menu: %v", err)
	}
	if !menuHas(tt, "New") {
		t.Fatalf("the section header menu must offer New, menu %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("New", "Create…"); err != nil {
		t.Fatalf("choose New > Create…: %v", err)
	}
	fillCreateDialog(t, tt, "Gamma")

	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("the first section must stay unchanged, got %v", got)
	}
	if got := tabSlots(app, 1); len(got) != 2 {
		t.Fatalf("the new item must be created in the section whose header opened, got %v", got)
	}
}

// TestPagedAddMenuAddsPageAfterCurrent 验证分页视图的添加菜单也提供新建页面，
// 并把新页面插在当前页面之后。
func TestPagedAddMenuAddsPageAfterCurrent(t *testing.T) {
	app, v, tt := newTestView(t, 720, 520)
	addPage(app, "second", "Second", "c")
	v.refresh()
	tt.Frame()

	tt.RightClickAt(ui.Point{X: 600, Y: 400})
	tt.Frame()
	chooseMenu(t, tt, "Add page")
	if err := tt.Click("OK"); err != nil {
		t.Fatalf("confirm the new page: %v", err)
	}
	tt.Frame()

	names := make([]string, len(app.store.Categories))
	for i, cat := range app.store.Categories {
		names[i] = cat.Name
	}
	want := []string{"Default", "New Page", "Second"}
	if !slices.Equal(names, want) {
		t.Fatalf("the new page must be inserted after the current page, names %v want %v", names, want)
	}
}
