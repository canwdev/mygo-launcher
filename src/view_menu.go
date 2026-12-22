package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// menuEntry is one row of a context menu: its icon, its label and what it
// runs. A separator has no label.
type menuEntry struct {
	icon    *ui.SVG
	label   string
	action  func()
	submenu func(m *ui.Menu)
}

// menuIconCache keeps the menu icons made from the app's SVGs: MyGo asks for
// one icon per item and says to make each once, not as the menu builds.
var menuIconCache = map[*ui.SVG]*mygo.MenuIcon{}

// menuIcon returns the mygo menu icon of an SVG, making it once.
func menuIcon(icon *ui.SVG) *mygo.MenuIcon {
	if icon == nil {
		return nil
	}
	if made, ok := menuIconCache[icon]; ok {
		return made
	}
	made, err := mygo.NewMenuIconSVG(icon, true)
	if err != nil {
		return nil
	}
	menuIconCache[icon] = made
	return made
}

// contextMenu gives target a right-click menu with the system's own menu,
// through MyGo: it opens at the pointer, scrolls and flips as the platform's
// menus do, and the items take the keyboard while it shows. entries builds the
// menu's rows, and runs only while the menu opens: a menu that is closed costs
// nothing to keep on an element.
func (v *view) contextMenu(target ui.Element, entries func() []menuEntry) {
	target.ContextMenu(func(m *ui.Menu) {
		for _, entry := range entries() {
			if entry.label == "" {
				m.Separator()
				continue
			}
			if entry.submenu != nil {
				sub := m.Submenu(entry.label, entry.submenu)
				if ic := menuIcon(entry.icon); ic != nil {
					sub.Icon(ic)
				}
				continue
			}
			item := m.Item(entry.label)
			if ic := menuIcon(entry.icon); ic != nil {
				item.Icon(ic)
			}
			if entry.action != nil {
				item.OnClick(entry.action)
			}
		}
	})
}

// emptyMenu is an empty cell's menu: it adds another empty cell there, or
// takes this one away, on the cell's own page.
func (v *view) emptyMenu(tabGUID string, slot int) []menuEntry {
	msgs := v.msgs()
	return []menuEntry{
		{icon: iconSquarePlus, label: msgs.InsertEmpty(), action: func() {
			v.later(func() { v.insertEmptyAt(tabGUID, slot) })
		}},
		{icon: iconSquareMinus, label: msgs.RemoveEmpty(), action: func() {
			v.later(func() { v.deleteSlotAt(tabGUID, slot) })
		}},
	}
}
