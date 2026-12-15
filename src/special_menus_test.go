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

// TestItemDialogActions 验证编辑已有条目时，更新图标和路径转换在按钮行最左侧
// 图标按钮的菜单里，不在弹窗正文；新建条目时没有这个按钮。
func TestItemDialogActions(t *testing.T) {
	_, _, tt := newTestView(t, 720, 520)
	if err := tt.RightClick("Alpha"); err != nil {
		t.Fatalf("open the item menu: %v", err)
	}
	chooseMenu(t, tt, "Edit")
	for _, hidden := range []string{"Update icon", "Convert to absolute path", "Make portable"} {
		if tt.HasText(hidden) {
			t.Fatalf("%q belongs in the actions menu, texts %q", hidden, tt.Texts())
		}
	}
	if err := tt.Click("More actions"); err != nil {
		t.Fatalf("open the actions menu: %v", err)
	}
	for _, want := range []string{"Update icon", "Convert to absolute path", "Make portable"} {
		if !tt.HasText(want) {
			t.Fatalf("the actions menu must offer %q, texts %q", want, tt.Texts())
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
	for _, unwanted := range []string{"More actions", "Update icon", "Convert to absolute path", "Make portable"} {
		if tt.HasText(unwanted) {
			t.Fatalf("a new item has no stored icon or path to change, texts %q", tt.Texts())
		}
	}
	tt.Click("Cancel")
}
