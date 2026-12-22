package main

import "testing"

// TestItemMenuOpensShellTargets 验证 shell 目标和网址的菜单显示「打开」，而不是
// 「打开所在文件夹」。
func TestItemMenuOpensShellTargets(t *testing.T) {
	app, _, tt := newTestView(t, 720, 460)
	app.store.Apps["b"].Path = "https://example.com"
	app.view.refresh()
	tt.Frame()

	if err := tt.RightClick("Beta"); err != nil {
		t.Fatalf("open the item menu: %v", err)
	}
	if !menuHas(tt, "Open") {
		t.Fatalf("a shell target must offer Open, menu %q", tt.Menu())
	}
	if menuHas(tt, "Open folder…") {
		t.Fatalf("a shell target has no folder to show, menu %q", tt.Menu())
	}
}

// TestItemMenuKeepsRevealForFiles 验证普通文件的菜单仍是「打开所在文件夹」。
func TestItemMenuKeepsRevealForFiles(t *testing.T) {
	_, _, tt := newTestView(t, 720, 460)
	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("open the item menu: %v", err)
	}
	if !menuHas(tt, "Open folder…") {
		t.Fatalf("a file must still be shown in its folder, menu %q", tt.Menu())
	}
}

// TestItemMenuEndsWithoutSeparator 验证没有 shell 菜单和属性的条目不会以分割线
// 结尾。
func TestItemMenuEndsWithoutSeparator(t *testing.T) {
	app, v, _ := newTestView(t, 720, 460)
	item := app.store.Apps["b"]
	item.Path = `shell:AppsFolder\Foo!App`
	entries := v.itemMenu(item, app.store.Categories[0].GUID, 1)
	if len(entries) == 0 || entries[len(entries)-1].label == "" {
		t.Fatalf("the menu must not end with a separator: %+v", entries)
	}
}

// TestItemDialogActions 验证编辑条目时，图标行的「图标操作」菜单有清除和更新图标，
// 按钮行最左侧的原「更多操作」菜单保留路径转换；新建条目也有图标操作菜单，但没有
// 原「更多操作」菜单。
func TestItemDialogActions(t *testing.T) {
	_, v, tt := newTestView(t, 720, 520)
	showAddButton(v, tt)
	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("open the item menu: %v", err)
	}
	chooseMenu(t, tt, "Edit")
	for _, hidden := range []string{"Clear", "Update icon", "Convert to absolute path", "Make portable"} {
		if tt.HasText(hidden) {
			t.Fatalf("%q belongs in a menu, texts %q", hidden, tt.Texts())
		}
	}
	if err := tt.Click("Icon actions"); err != nil {
		t.Fatalf("open the icon actions menu: %v", err)
	}
	for _, want := range []string{"Clear", "Update icon"} {
		if !tt.HasText(want) {
			t.Fatalf("the icon actions menu must offer %q, texts %q", want, tt.Texts())
		}
	}
	for _, unwanted := range []string{"Convert to absolute path", "Make portable"} {
		if tt.HasText(unwanted) {
			t.Fatalf("path actions belong in the more actions menu, texts %q", tt.Texts())
		}
	}
	if err := tt.Click("More actions"); err != nil {
		t.Fatalf("open the more actions menu: %v", err)
	}
	for _, want := range []string{"Convert to absolute path", "Make portable"} {
		if !tt.HasText(want) {
			t.Fatalf("the more actions menu must offer %q, texts %q", want, tt.Texts())
		}
	}
	for _, unwanted := range []string{"Clear", "Update icon"} {
		if tt.HasText(unwanted) {
			t.Fatalf("icon actions belong in the icon actions menu, texts %q", tt.Texts())
		}
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("close the editor: %v", err)
	}
	tt.Frame()

	if err := tt.Click("Add"); err != nil {
		t.Fatalf("open the add menu: %v", err)
	}
	chooseMenu(t, tt, "Create…")
	if tt.HasText("More actions") {
		t.Fatalf("a new item has no stored path to convert, texts %q", tt.Texts())
	}
	if err := tt.Click("Icon actions"); err != nil {
		t.Fatalf("open the icon actions menu for a new item: %v", err)
	}
	for _, want := range []string{"Clear", "Update icon"} {
		if !tt.HasText(want) {
			t.Fatalf("a new item's icon actions menu must offer %q, texts %q", want, tt.Texts())
		}
	}
	tt.Click("Cancel")
}
