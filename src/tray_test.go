package main

import (
	"testing"

	"github.com/egoist/mygo"

	"go-launcher/locales"
)

// trayTestLabels returns a menu's labels, with "-" for its separators.
func trayTestLabels(items []*mygo.MenuItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		if it.Type == mygo.MenuItemSeparator {
			out = append(out, "-")
		} else {
			out = append(out, it.Label)
		}
	}
	return out
}

// TestTrayMenuPutsTabsUnderOneSubmenu 验证托盘菜单把页面都放在「启动」子菜单
// 下，每个页面是条目的子菜单，点击单个条目只启动该条目；空页面不列出，菜单每次
// 按当前 store 生成。
func TestTrayMenuPutsTabsUnderOneSubmenu(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	defer tt.Close()

	app.store.Categories = append(app.store.Categories, CategoryNode{Name: "Empty"})
	menu := v.trayMenuFor(locales.In("en"))
	items := menu.Items()
	want := []string{"Open", "Settings", "-", "Launch", "-", "Exit"}
	if got := trayTestLabels(items); len(got) != len(want) {
		t.Fatalf("tray menu = %q, want %q", got, want)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("tray menu = %q, want %q", got, want)
			}
		}
	}
	launch := items[3]
	if len(launch.Submenu) != 1 || launch.Submenu[0].Label != "Default" {
		t.Fatalf("the launch submenu must hold only the non-empty page, got %+v", launch.Submenu)
	}
	page := launch.Submenu[0]
	if got := trayTestLabels(page.Submenu); len(got) != 2 || got[0] != "Alpha" || got[1] != "Beta" {
		t.Fatalf("the page submenu must hold its items, got %q", got)
	}

	// Choosing one item launches only that item.
	beta := page.Submenu[1]
	beta.Click(beta, nil)
	tt.Frame()
	if _, ok := v.launchAt["b"]; !ok {
		t.Fatalf("choosing Beta must launch Beta, launchAt %+v", v.launchAt)
	}
	if _, ok := v.launchAt["a"]; ok {
		t.Fatalf("choosing Beta must not launch Alpha, launchAt %+v", v.launchAt)
	}

	// The menu is rebuilt from the store as it is when opened.
	app.store.Apps["c"] = &AppItem{GUID: "c", Name: "Gamma"}
	app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("c"))
	fresh := v.trayMenuFor(locales.In("en")).Items()[3].Submenu[0]
	if got := trayTestLabels(fresh.Submenu); len(got) != 3 || got[2] != "Gamma" {
		t.Fatalf("a new item must show when the menu is built again, got %q", got)
	}

	// The parent submenu follows the language.
	zh := v.trayMenuFor(locales.In("zh-Hans")).Items()[3]
	if zh.Label != "启动" {
		t.Fatalf("the launch submenu must be translated, got %q", zh.Label)
	}

	// A custom window title names the submenu instead.
	v.prefs.Title = "Work"
	if title := v.trayMenuFor(locales.In("zh-Hans")).Items()[3].Label; title != "Work" {
		t.Fatalf("a custom window title must name the launch submenu, got %q", title)
	}
}
