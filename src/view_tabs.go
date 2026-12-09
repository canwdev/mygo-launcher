package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tabHoverDelay is how long the pointer rests on a page before the page shows
// itself. dragTabHoverDelay is the longer rest for something being dragged, so
// that passing over a chip on the way to a cell does not switch the page.
const (
	tabHoverDelay     = 200 * time.Millisecond
	dragTabHoverDelay = 300 * time.Millisecond
)

// tabChip is one tab of the top navigation: it takes the click that shows it,
// drags onto another place in the strip, takes items dragged onto it (moving
// them, or copying them with Cmd/Ctrl held), and opens its menu on a right
// click.
func (v *view) tabChip(index int) {
	c := ui.Current()
	tab := &v.app.store.Categories[index]
	guid, name := tab.GUID, tab.Name
	selected := guid == v.prefs.ActiveTab
	p := v.pal

	// An element takes one type of dragged value, so the chip inside takes
	// the items and this wrapper, its place in the strip, takes the tabs
	// dragged over it.
	slot := ui.Row().Style(s.Align(s.Center))
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	_, overTab := ui.DragOver[dragTab](slot)

	slot.Children(func() {
		b := ui.ButtonBase().Key(guid).Style(s.Height(32), s.Padding(0, 12, 0, 12), s.Gap(4), s.Radius(7), s.Align(s.Center)).FocusRing(false).Label(name)
		v.tabRects[guid] = b.Bounds()
		// The chip under the pointer, selected or not: a page turned by the
		// keys from under the pointer must not be turned back by its hover,
		// as a wheel turning it there would not.
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			v.hoveredTab = guid
		} else if v.hoveredTab == guid {
			v.hoveredTab = ""
		}
		// The chip being dragged draws no line of its own: the copy following
		// the pointer would carry it, and its own place is no destination.
		// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
		dragging := b.Dragging()
		// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if dragged, ok := ui.Drop[dragTab](slot); ok && dragged.index != index {
			at := index
			if dropAfter(b, true) {
				at++
			}
			to := dropTo(dragged.index, at, false)
			v.later(func() { v.moveTab(dragged.index, to) })
		}

		// Files from Explorer dropped on a tab are added to it, rather than
		// to the active tab.
		// TODO(mygo 1.0): DroppedFiles() is gone: use .OnFileDrop(func(files []string) { … })
		if files := b.DroppedFiles(); len(files) > 0 {
			v.app.addPaths(files, guid)
		}
		// TODO(mygo 1.0): FileDragOver() is gone: use .OnFileDragOver(func(over bool) { … })
		filesOver := b.FileDragOver()

		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case selected:
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(p.press)
		case b.Hovered() && !v.keyboardNav:
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(p.hover)
		}
		// The line shows where a dragged page lands: at the left edge of the
		// chip when the pointer aims before it, at the right edge when after; a
		// finger's drag of a chip says the same through its own target.
		switch {
		case overTab && !dragging:
			insertLine(b, true, dropAfter(b, true), p)
		case v.touchChipDragging() && v.touchDrag.over.tab == guid:
			insertLine(b, true, v.touchDrag.over.after, p)
		}
		// The page a finger holds, or drags, looks lifted too.
		if v.touchChipSource(guid) {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			b.Style(ui.LiveOpacity(0.4))
		}

		// An item dragged over the tab: dropping moves it there, Cmd/Ctrl
		// copies. Resting on it a moment shows the page, so the drop can aim
		// at a place in it; files from Explorer do the same. A hole belongs to
		// its page and is no item: a chip takes neither it nor the pause.
		draggedItem, overItem := ui.DragOver[dragItem](b)
		overItem = overItem && !draggedItem.blank
		// A finger dragging an item onto another page's chip aims at the end of
		// that page; its own page's chip is no destination, as for the mouse.
		itemOver := v.touchGrab != nil && v.touchGrab.kind == touchGrabItem && v.touchDrag != nil &&
			v.touchDrag.over.slot < 0 && v.touchDrag.over.tab == guid && guid != v.tabGUID()
		if (overItem || filesOver) && !overTab || itemOver {
			// The chip takes an item: outline it without a border, which would
			// take room and move its name.
			b.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				pt.Border(r, p.accent, 2, 7)
			})
		}
		if overItem || filesOver {
			if v.dragHoverTab != guid {
				v.dragHoverTab, v.dragHoverSince = guid, c.Now()
			}
			if !selected {
				// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
				c.After(dragTabHoverDelay)
				if c.Now().Sub(v.dragHoverSince) >= dragTabHoverDelay {
					v.later(func() { v.setActiveTab(guid) })
				}
			}
		} else if v.dragHoverTab == guid {
			v.dragHoverTab = ""
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if dragged, ok := ui.Drop[dragItem](b); ok && !dragged.blank {
			copyItem := c.Modifiers()&ui.Cmd != 0
			// Dropping an item on the page it already belongs to changes
			// nothing; copying it there still makes another.
			if copyItem || dragged.tab != guid {
				v.later(func() { v.moveItemToTab(dragged.guid, guid, copyItem) })
			}
		}

		// Tabs themselves reorder by dragging.
		b.Drag(dragTab{index: index})
		if dragging {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			b.Style(ui.LiveOpacity(0.4))
		}
		// TODO(mygo 1.0): this handler changes v.centerNav, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			v.centerNav = true
			v.setActiveTab(guid)
		})
		// Hovering another chip lets its hover work again after a wheel
		// switched the page; resting on the one the wheel was used on does not.
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() && v.hoverIgnoredTab != "" && v.hoverIgnoredTab != guid {
			v.hoverIgnoredTab = ""
		}
		// Resting the pointer on a page shows it after a moment. A finger has
		// no hover: it shows a page by tapping it, and a finger resting on a
		// chip is how a hold's menu begins, so it must not turn the page under
		// it while it rests.
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() && !selected && !overItem && !filesOver && !v.keyboardNav && !v.touchHolds && guid != v.hoverIgnoredTab {
			if v.hoverTab != guid {
				v.hoverTab, v.hoverSince = guid, c.Now()
			}
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(tabHoverDelay)
			if c.Now().Sub(v.hoverSince) >= tabHoverDelay {
				v.later(func() { v.setActiveTab(guid) })
			}
		} else if v.hoverTab == guid {
			v.hoverTab = ""
		}
		v.contextMenu(b, tabMenuKey(guid), func() []menuEntry {
			return v.tabMenu(guid, name)
		})

		b.Children(func() {
			color, weight := p.muted, 500
			if selected {
				color, weight = p.text, 600
			}
			// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Weight(weight)), s.TextColor(color), s.SingleLine(true))
		})
	})
}

// pageInput hands the page's input to the wheel and notes a pointer back on
// the page: the mouse takes over from the keys, and its hover shows again.
func (v *view) pageInput(ev ui.InputEvent) bool {
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	switch ev.Kind {
	case ui.InputPointerDown:
		v.pointerBack()
	case ui.InputPointerMove:
		v.pointerBack()
	}
	if ev.Kind == ui.InputScroll && (v.touchState == touchArmed || v.touchState == touchDragging) {
		// The finger that holds an item moves it, not the grid under it.
		return true
	}
	return v.wheelInput(ev)
}

// pointerBack ends keyboard navigation when the pointer moves or presses.
func (v *view) pointerBack() {
	if v.keyboardNav {
		v.keyboardNav = false
		v.refresh()
	}
}

// wheelInput switches pages with a vertical wheel when the preference asks, and
// takes the wheel so that the grid does not scroll. Shift swaps the two: while
// the wheel switches pages, Shift+wheel scrolls, and while it does not, Shift
// turns it on. A finger on the page is not the wheel: its scroll pans the grid,
// whatever the preference says (trackTouches). The whole window content is the
// target; the system's title bar is outside it.
func (v *view) wheelInput(ev ui.InputEvent) bool {
	if v.folderGUID != "" {
		// The folder panel takes the wheel: its list scrolls, and nothing turns
		// the page behind it.
		return false
	}
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	if ev.Kind != ui.InputScroll || ev.DY == 0 {
		return false
	}
	if ev.Mods != 0 && ev.Mods != ui.Shift {
		return false
	}
	if ev.Precise && v.touchHolds {
		// A finger scrolls what it rests on, as it does everywhere: the grid
		// pans, and no page turns. The wheel's notches are not precise, so the
		// mouse keeps turning pages, as does a touchpad with no finger down.
		v.wheelSum = 0
		return false
	}
	if ev.Mods == ui.Shift && v.prefs.WheelPages {
		v.scrollPage(ev.DY)
		return true
	}
	if ev.Mods == 0 && !v.prefs.WheelPages {
		return false
	}
	if ev.Momentum {
		return true // a touchpad's fling would turn page after page
	}
	if guid := v.tabAt(ev.X, ev.Y); guid != "" {
		// The wheel switches the page under the pointer; resting on this chip
		// must not switch it back after its hover delay. The chip may be the
		// one shown already, which has no hover timer of its own.
		v.hoverIgnoredTab = guid
	}
	// A wheel's notch is one step; a touchpad needs more travel, since its
	// moves come in small pieces. One event turns at most one page, however
	// far it scrolls, so a fast wheel or a fling cannot skip pages.
	step := float32(40)
	if ev.Precise {
		step = 120
	}
	if ev.DY > 0 && v.wheelSum < 0 || ev.DY < 0 && v.wheelSum > 0 {
		v.wheelSum = 0 // the other way starts over
	}
	v.wheelSum += ev.DY
	switch {
	case v.wheelSum >= step:
		v.wheelSum = 0
		v.turnPage(1, ev.Precise)
	case v.wheelSum <= -step:
		v.wheelSum = 0
		v.turnPage(-1, ev.Precise)
	}
	return true
}

// turnPage turns to the next or previous page. A precise scroll's turn waits for
// the next frame, which knows whether a finger sent it: the platform sends a
// finger's move and the scroll it makes of it before the frame that would see
// the finger, and that scroll pans the grid rather than turning the page
// (view.go's turnPendingPage).
func (v *view) turnPage(delta int, precise bool) {
	if precise {
		v.wheelTurn = delta
		v.refresh()
		return
	}
	v.switchPage(delta)
}

// turnPendingPage turns the page a precise scroll asked for, unless a finger on
// the page sent that scroll.
func (v *view) turnPendingPage() {
	if v.wheelTurn == 0 {
		return
	}
	turn := v.wheelTurn
	v.wheelTurn = 0
	if v.touchHolds {
		return // a finger's scroll pans the grid instead
	}
	v.switchPage(turn)
}

// scrollPage scrolls the page's grid by dy, for Shift+wheel while the wheel
// switches pages.
func (v *view) scrollPage(dy float32) {
	tab := v.tab()
	if tab == nil {
		return
	}
	pv := v.pageState(tab)
	pv.gridScroll.Y = max(0, min(pv.gridScroll.Y+dy, pv.gridScroll.MaxY))
	v.refresh()
}

// tabAt returns the page chip at a point of the window, if there is one.
func (v *view) tabAt(x, y float32) string {
	for guid, r := range v.tabRects {
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return guid
		}
	}
	return ""
}

// switchPage shows the page delta places after the active one, wrapping
// around.
func (v *view) switchPage(delta int) {
	tabs := v.app.store.Categories
	if len(tabs) < 2 {
		return
	}
	at := 0
	for i := range tabs {
		if tabs[i].GUID == v.prefs.ActiveTab {
			at = i
			break
		}
	}
	at = (at + delta%len(tabs) + len(tabs)) % len(tabs)
	v.centerNav = true
	v.setActiveTab(tabs[at].GUID)
}

// tabItemCount is how many items a tab holds, empty cells aside.
func tabItemCount(tab *CategoryNode) int {
	n := 0
	for _, slot := range tab.Slots {
		if slot != nil {
			n++
		}
	}
	return n
}

// tabMenu is a tab's menu, opened by a right click on its chip.
func (v *view) tabMenu(guid, name string) []menuEntry {
	msgs := v.msgs()
	// The last page stays: it is the window's only place for its items.
	removable := len(v.app.store.Categories) > 1
	entries := []menuEntry{
		{icon: iconRename, label: msgs.Rename(), action: func() {
			v.later(func() { v.openTabRename(guid, name) })
		}},
		{icon: iconCopy, label: msgs.Duplicate(), action: func() {
			v.later(func() { v.duplicateTab(guid) })
		}},
	}
	if removable {
		entries = append(entries,
			menuEntry{},
			menuEntry{icon: iconTrash, label: msgs.Remove(), action: func() {
				v.later(func() { v.requestDeleteTab(guid, name) })
			}},
		)
	}
	return entries
}

// openTabRename asks for a tab's new name.
func (v *view) openTabRename(guid, name string) {
	v.renameOpen = true
	v.renameTitle = v.msgs().RenameTab()
	v.renameName = name
	v.renameGUID = ""
	v.renameTabGUID = guid
}

// requestDeleteTab deletes an empty tab at once, and asks about one with items.
func (v *view) requestDeleteTab(guid, name string) {
	if len(v.app.store.Categories) <= 1 {
		return
	}
	tab := v.app.tab(guid)
	if tab == nil {
		return
	}
	if tabItemCount(tab) == 0 {
		v.removeTab(guid)
		return
	}
	v.ask(v.msgs().RemoveTabConfirm(name), func() { v.removeTab(guid) })
}

// ask opens the confirmation alert, which runs action when it is accepted.
func (v *view) ask(message string, action func()) {
	v.confirmMsg = message
	v.confirmAction = action
	v.confirmOpen = true
}
