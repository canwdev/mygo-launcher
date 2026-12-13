package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// menuEntry is one row of a context menu: its icon, its label and what it
// runs. A separator has no label.
type menuEntry struct {
	icon   *ui.SVG
	label  string
	action func()
}

// menuKey names a menu by the element it belongs to, so that two cells of the
// same item keep their own open state. It is a value, not a built string: every
// cell asks for its key on every build, and joining strings there would
// allocate one per cell per build.
type menuKey struct {
	kind    string
	tabGUID string
	guid    string
	slot    int
}

func itemMenuKey(tabGUID, guid string, slot int) menuKey {
	return menuKey{kind: "item", tabGUID: tabGUID, guid: guid, slot: slot}
}

func emptyMenuKey(tabGUID string, slot int) menuKey {
	return menuKey{kind: "empty", tabGUID: tabGUID, slot: slot}
}

func tabMenuKey(guid string) menuKey { return menuKey{kind: "tab", guid: guid} }

// menuOpen returns the signal that keeps a context menu open: MyGo's
// ContextMenuBase shows the menu while it is true. The menu's state lives in
// the view, by the element it belongs to, so that a rebuild that makes the
// element anew finds the menu as it was.
func (v *view) menuOpen(key menuKey) *ui.Signal[bool] {
	if v.menus == nil {
		v.menus = map[menuKey]*ui.Signal[bool]{}
	}
	open := v.menus[key]
	if open == nil {
		open = ui.NewSignal(false)
		v.menus[key] = open
	}
	return open
}

// contextMenu gives target a right-click menu, drawn in the window as MyGo
// draws its popover menus: the items take the keyboard, Escape and a press
// outside close it. entries builds the menu's rows, and runs only while the
// menu shows: a menu that is closed costs nothing to keep on an element.
func (v *view) contextMenu(target ui.Element, key menuKey, entries func() []menuEntry) {
	parts := ui.ContextMenuBase(target, v.menuOpen(key))
	parts.Popup(func(panel ui.Element) {
		v.menuPanel(parts, panel, entries())
	})
}

// menuPanel styles a menu and builds its rows. The item under the pointer takes
// the accent color, as the menus MyGo draws do.
func (v *view) menuPanel(parts *ui.MenuParts, panel ui.Element, entries []menuEntry) {
	p := v.pal
	panel.Style(
		s.MinWidth(176), s.Padding(5), s.Radius(10),
		s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.hairline),
		// A menu taller than the room it has scrolls, as MyGo's own menus do:
		// without this its last rows paint past the panel's background and out
		// of the window.
		s.Overflow(s.Scroll),
		s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.18)}),
	)
	for _, entry := range entries {
		entry := entry
		if entry.label == "" {
			ui.Box().Style(s.Height(1), s.Margin(5, 4), s.Background(p.hairline))
			continue
		}
		item := parts.Item().Style(
			s.Height(32), s.Padding(0, 8), s.Gap(10), s.Radius(6),
			s.Align(s.Center),
			s.Hover(s.Background(p.accent)),
		).Label(entry.label)
		item.OnClick(func() { entry.action() })
		item.Children(func() {
			if entry.icon != nil {
				ui.Icon(entry.icon).Style(s.Width(16), s.Height(16), s.TextColor(p.text))
			} else {
				// A row without an icon keeps the icons' column, so its label
				// lines up with the others.
				ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true))
			}
			ui.Text(entry.label).Style(s.FontSize(13), s.TextColor(p.text), s.SingleLine(true), s.Grow(1))
		})
	}
}

// emptyMenu is an empty cell's menu: it adds another empty cell there, or
// takes this one away.
func (v *view) emptyMenu(slot int) []menuEntry {
	msgs := v.msgs()
	return []menuEntry{
		{icon: iconSquarePlus, label: msgs.InsertEmpty(), action: func() {
			v.later(func() { v.insertEmptyAt(slot) })
		}},
		{icon: iconSquareMinus, label: msgs.RemoveEmpty(), action: func() {
			v.later(func() { v.deleteSlotAt(slot) })
		}},
	}
}
