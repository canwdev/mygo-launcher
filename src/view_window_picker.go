package main

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// listWindows is the add menu's source of running windows, replaced in tests.
var listWindows = listRunningWindows

// pickerMenuItemIcons keeps the shell icons of the add menu's entries by path,
// so a menu opening does not extract the same program's icon again. A path
// whose icon could not be read is kept as nil as well.
var pickerMenuItemIcons = map[string]*mygo.MenuIcon{}

// pickerMenuItemIcon returns the native menu icon of the item at path, or the
// fallback SVG when the shell has none. A test window has no shell to ask, so
// it uses the fallback only.
func (v *view) pickerMenuItemIcon(path string, fallback *ui.SVG) *mygo.MenuIcon {
	if path == "" || v.app.win == nil {
		return menuIcon(fallback)
	}
	if ic, ok := pickerMenuItemIcons[path]; ok {
		if ic != nil {
			return ic
		}
		return menuIcon(fallback)
	}
	var ic *mygo.MenuIcon
	if data, err := mygo.Shell.FileIcon(path, iconPixelsFor(20)); err == nil && len(data) > 0 {
		ic, _ = mygo.NewMenuIcon(data, false)
	}
	pickerMenuItemIcons[path] = ic
	if ic != nil {
		return ic
	}
	return menuIcon(fallback)
}

// addMenu fills the add button's native menu for the page the window shows.
func (v *view) addMenu(m *ui.Menu) {
	v.addMenuFor(m, v.tabGUID())
}

// addMenuFor fills the add menu for the page with tabGUID: picking files and
// creating an item by hand, the running programs and system locations as
// second-level menus, then a new page. The FAB, a right click on blank space
// and a page menu's New submenu open the same menu for the page they target.
// The system shows it where it fits and handles the submenus, scrolling and keys.
func (v *view) addMenuFor(m *ui.Menu, tab string) {
	msgs := v.msgs()
	m.Item(msgs.PickFiles()).Icon(menuIcon(iconBox)).OnClick(func() {
		v.later(func() { v.app.addFiles(tab) })
	})
	m.Item(msgs.Create()).Icon(menuIcon(iconEdit)).OnClick(func() {
		target := tab
		v.later(func() { v.openCreateIn(target) })
	})
	m.Separator()
	windows := m.Submenu(msgs.RunningWindows(), func(sub *ui.Menu) {
		list := listWindows()
		if len(list) == 0 {
			sub.Item(msgs.NoRunningWindows()).Disabled(true)
			return
		}
		for _, w := range list {
			w := w
			item := sub.Item(w.Name).Icon(v.pickerMenuItemIcon(w.Path, iconBox))
			if w.Title != "" {
				item.Subtitle(w.Title)
			}
			item.OnClick(func() { v.later(func() { v.app.addRunningWindow(w, tab) }) })
		}
	})
	windows.Icon(menuIcon(iconBox))
	locations := m.Submenu(msgs.SystemLocations(), func(sub *ui.Menu) {
		for _, loc := range systemLocations {
			loc := loc
			name := loc.Name(msgs)
			item := sub.Item(name).Icon(v.pickerMenuItemIcon(loc.Path, iconFolder))
			if existing := v.tabItemByPath(tab, loc.Path); existing != nil {
				item.Checked(true)
				guid := existing.GUID
				item.OnClick(func() { v.later(func() { v.locateItem(guid, tab) }) })
				continue
			}
			item.OnClick(func() { v.later(func() { v.app.addSystemLocation(loc, name, tab) }) })
		}
	})
	locations.Icon(menuIcon(iconFolder))
	m.Separator()
	m.Item(msgs.AddTab()).Icon(menuIcon(iconPlus)).OnClick(func() {
		after := tab
		v.later(func() { v.openAddTabAfter(after) })
	})
}

// tabItemByPath returns the item of a tab with path, so the add menu can mark
// a location the page already holds and locate it instead of adding it twice.
func (v *view) tabItemByPath(tabGUID, path string) *AppItem {
	tab := v.app.tab(tabGUID)
	if tab == nil {
		return nil
	}
	for _, slot := range tab.Slots {
		if slot == nil {
			continue
		}
		if item := v.app.item(*slot); item != nil && strings.EqualFold(item.Path, path) {
			return item
		}
	}
	return nil
}
