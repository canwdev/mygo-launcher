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
	slot.OnDragOver(func(_ dragTab, over bool) {
		if on := v.tabOver[guid]; on != over {
			v.tabOver[guid] = over
			v.refresh()
		}
	})
	slot.OnDrop(func(dragged dragTab, at ui.Point) {
		if dragged.index == index {
			return
		}
		to := dropTo(dragged.index, index, false)
		if v.dropAfterAt(at, slot, true) {
			to = dropTo(dragged.index, index+1, false)
		}
		v.later(func() { v.moveTab(dragged.index, to) })
	})

	slot.Children(func() {
		b := ui.ButtonBase().Key(guid).Style(
			s.Height(32), s.Padding(0, 12, 0, 12), s.Gap(4), s.Radius(7), s.Align(s.Center),
			s.Hover(s.Background(p.hover)),
		).FocusRing(false).Label(name)
		if selected {
			// The chip shown is pressed, and the pointer marks another one.
			b.Style(s.Background(p.press))
		}
		v.tabRects[guid] = b.Bounds()

		// The chip under the pointer, selected or not: a page turned by the
		// keys from under the pointer must not be turned back by its hover,
		// as a wheel turning it there would not.
		b.OnHover(func(in bool) {
			if !in {
				if v.hoveredTab == guid {
					v.hoveredTab = ""
				}
				if v.hoverTab == guid {
					v.hoverTab = ""
				}
				return
			}
			v.hoveredTab = guid
			// Hovering another chip lets its hover work again after a wheel
			// switched the page; resting on the one the wheel was used on does
			// not.
			if v.hoverIgnoredTab != "" && v.hoverIgnoredTab != guid {
				v.hoverIgnoredTab = ""
			}
			// Resting the pointer on a page shows it after a moment. A finger
			// has no hover: it shows a page by tapping it, and a finger resting
			// on a chip is how a hold's menu begins, so it must not turn the
			// page under it while it rests.
			v.hoverTab, v.hoverSince = guid, c.Now()
			c.After(tabHoverDelay, func() {
				if v.hoverTab != guid || v.keyboardNav || v.touchHolds || v.hoverIgnoredTab == guid {
					return
				}
				if c.Now().Sub(v.hoverSince) < tabHoverDelay {
					return
				}
				if guid != v.prefs.ActiveTab {
					v.later(func() { v.setActiveTab(guid) })
				}
			})
		})

		// Files from Explorer dropped on a tab are added to it, rather than
		// to the active tab.
		b.OnFileDrop(func(files []string) {
			v.app.addPaths(files, guid)
		})
		b.OnFileDragOver(func(over bool) {
			key := "tab:" + guid
			if v.fileOver[key] != over {
				v.fileOver[key] = over
				v.refresh()
			}
		})
		filesOver := v.fileOver["tab:"+guid]

		// An item dragged over the tab: dropping moves it there, Cmd/Ctrl
		// copies. Resting on it a moment shows the page, so the drop can aim
		// at a place in it; files from Explorer do the same. A hole belongs to
		// its page and is no item: a chip takes neither it nor the pause.
		b.OnDragOver(func(dragged dragItem, over bool) {
			over = over && !dragged.blank
			if v.itemOver[guid] == over {
				return
			}
			v.itemOver[guid] = over
			v.refresh()
			if !over {
				if v.dragHoverTab == guid {
					v.dragHoverTab = ""
				}
				return
			}
			v.dragHoverTab, v.dragHoverSince = guid, c.Now()
			if guid == v.prefs.ActiveTab {
				return
			}
			c.After(dragTabHoverDelay, func() {
				if v.dragHoverTab != guid || v.keyboardNav {
					return
				}
				if c.Now().Sub(v.dragHoverSince) < dragTabHoverDelay {
					return
				}
				v.later(func() { v.setActiveTab(guid) })
			})
		})
		b.OnDrop(func(dragged dragItem, _ ui.Point) {
			if dragged.blank {
				return
			}
			copyItem := ui.Current().Modifiers()&ui.Cmd != 0
			// Dropping an item on the page it already belongs to changes
			// nothing; copying it there still makes another.
			if copyItem || dragged.tab != guid {
				v.later(func() { v.moveItemToTab(dragged.guid, guid, copyItem) })
			}
		})

		overItem := v.itemOver[guid]
		overTab := v.tabOver[guid]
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
		// The line shows where a dragged page lands: at the left edge of the
		// chip when the pointer aims before it, at the right edge when after; a
		// finger's drag of a chip says the same through its own target.
		switch {
		case overTab && v.tabDragging != guid:
			insertLine(b, true, v.dropAfter(b, true), p)
		case v.touchChipDragging() && v.touchDrag.over.tab == guid:
			insertLine(b, true, v.touchDrag.over.after, p)
		}

		// Tabs themselves reorder by dragging, and a chip being dragged looks
		// lifted.
		b.Drag(dragTab{index: index})
		b.OnDragging(func(dragging bool) {
			lifted := ""
			if dragging {
				lifted = guid
			}
			if v.tabDragging != lifted {
				v.tabDragging = lifted
				v.refresh()
			}
		})
		if v.tabDragging == guid || v.touchChipSource(guid) {
			b.Style(ui.LiveOpacity(0.4))
		}
		b.OnClick(func() {
			v.centerNav = true
			v.setActiveTab(guid)
		})
		v.contextMenu(b, tabMenuKey(guid), func() []menuEntry {
			return v.tabMenu(guid, name)
		})

		b.Children(func() {
			color, weight := p.muted, 500
			if selected {
				color, weight = p.text, 600
			}
			ui.Text(name).Style(s.FontSize(13), s.FontWeight(s.Weight(weight)), s.TextColor(color), s.SingleLine(true))
		})
	})
}

// dropAfterAt reports whether a drop at a point of an element aims past its
// middle: a drop of a dragged page onto a chip says where it landed, unlike a
// native one.
func (v *view) dropAfterAt(at ui.Point, e ui.Element, vertical bool) bool {
	b := e.Bounds()
	if b.W == 0 || b.H == 0 {
		return false
	}
	if vertical {
		return at.X > b.W/2
	}
	return at.Y > b.H/2
}

// wheelScroll switches pages with a vertical wheel when the preference asks, and
// takes the wheel so that the grid does not scroll. Shift swaps the two: while
// the wheel switches pages, Shift+wheel scrolls, and while it does not, Shift
// turns it on. A finger on the page is not the wheel: its scroll pans the grid,
// whatever the preference says (trackTouches). The whole window content is the
// target; the system's title bar is outside it.
func (v *view) wheelScroll(ev ui.ScrollEvent) bool {
	// A finger's move comes as a scroll, not as a pointer's move, so the scroll
	// is what tells a held finger it moved, and what moves what it drags.
	if v.onFingerScroll(ev) {
		return true
	}
	if v.folderGUID != "" {
		// The folder panel takes the wheel: its list scrolls, and nothing turns
		// the page behind it.
		return false
	}
	if ev.DY == 0 {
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

// onFingerScroll reads a finger's move, which the platform sends as a scroll: a
// held finger that moves gives its scroll to the grid, and a drag follows it. It
// reports whether the finger took the scroll.
func (v *view) onFingerScroll(ev ui.ScrollEvent) bool {
	switch v.touchState {
	case touchHeld:
		// It scrolls, as a finger does everywhere: the wheel's page turn leaves
		// it alone, and the grid pans.
		v.touchState = touchScrolling
		return false
	case touchArmed:
		if v.touchGrab == nil {
			return false
		}
		v.touchState = touchDragging
		v.touchDrag = &touchDrag{x: ev.X, y: ev.Y, over: v.touchDropAt(v.touchGrab, ev.X, ev.Y)}
		v.markTouchDrop()
		v.refresh()
		return true
	case touchDragging:
		if v.touchDrag == nil {
			return false
		}
		v.touchDrag.x, v.touchDrag.y = ev.X, ev.Y
		v.touchDrag.over = v.touchDropAt(v.touchGrab, ev.X, ev.Y)
		v.markTouchDrop()
		v.refresh()
		return true
	}
	return false
}

// pointerBack ends keyboard navigation when the pointer moves or presses, and
// hands the choice to the cell under the pointer: the keys' choice gives way to
// it, as it did while a build read where the pointer was. A pointer that rests
// where it was sends no move, so the keys keep their choice.
func (v *view) pointerBack() {
	if !v.keyboardNav {
		return
	}
	v.keyboardNav = false
	if key := v.hover.Peek(); key.ok() {
		v.choose(key, false)
	}
}

// turnPage turns to the next or previous page. A precise scroll's turn waits for
// the next build, which knows whether a finger sent it: the platform sends a
// finger's move and the scroll it makes of it before the build that would see
// the finger, and that scroll pans the grid rather than turning the page
// (build's turnPendingPage).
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
	y := max(0, min(pv.gridScroll.Y()+dy, pv.gridScroll.MaxY()))
	pv.gridScroll.ScrollTo(pv.gridScroll.X(), y)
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
	v.renameOpen.Set(true)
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
	v.confirmOpen.Set(true)
	// The alert's layer is made while the view builds, so opening it asks for
	// a build.
	v.refresh()
}
