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
// cell asks for its key on every frame, and joining strings there would
// allocate one per cell per frame.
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

// menuOpen returns the flag that keeps a context menu open: MyGo's
// ContextMenuBase shows the menu while it is true, and the menu state lives as
// long as the element it belongs to.
func (v *view) menuOpen(key menuKey) *bool {
	if v.menus == nil {
		v.menus = map[menuKey]*bool{}
	}
	open := v.menus[key]
	if open == nil {
		open = new(bool)
		v.menus[key] = open
	}
	return open
}

// contextMenu gives target a right-click menu, drawn in the window as MyGo
// draws its popover menus: the items take the keyboard, Escape and a press
// outside close it. entries builds the menu's rows, and runs only while the
// menu shows: a menu that is closed costs nothing to keep on an element, where
// building its rows for every cell of the grid every frame cost most of a
// frame's allocations.
func (v *view) contextMenu(target ui.Element, key menuKey, entries func() []menuEntry) {
	parts := ui.ContextMenuBase(target, v.menuOpen(key))
	parts.Popup(func(panel ui.Element) {
		v.menuPanel(parts, panel, entries())
	})
}

// menuPanel styles a menu and builds its rows. The item highlighted by the
// pointer or the keys takes the accent color, as the menus MyGo draws do.
func (v *view) menuPanel(parts ui.MenuParts, panel ui.Element, entries []menuEntry) {
	p := v.pal
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
	panel.MinWidth(176).Padding(5).Radius(10).Background(p.bg).Border(1, p.hairline).
		Shadow(0, 8, 24, 0, s.RGBA(0, 0, 0, 0.18))
	for _, entry := range entries {
		if entry.label == "" {
			// TODO(mygo 1.0): .Background(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Height(1), s.Margin(5, 4), s.Background(p.hairline))
			continue
		}
		item := parts.Item().Height(32).Padding(0, 8).Gap(10).Radius(6).
			AlignItems(s.Center).Label(entry.label)
		color := p.text
		if item.Highlighted() {
			color = p.onAccent
			item.Background(p.accent).TextColor(color)
		}
		item.Children(func() {
			if entry.icon != nil {
				// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(entry.icon).Style(s.Width(16), s.Height(16), s.TextColor(color))
			} else {
				// A row without an icon keeps the icons' column, so its label
				// lines up with the others.
				ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true))
			}
			// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(entry.label).Style(s.FontSize(13), s.TextColor(color), s.SingleLine(true), s.Grow(1))
		})
		if item.Clicked() {
			entry.action()
		}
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
