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
	dragTabHoverDelay = 400 * time.Millisecond
)

// tabChip is one page of the top navigation: it takes the click that shows it,
// drags onto another place in the strip, takes items dragged onto it (moving
// them, or copying them with Cmd/Ctrl held), and opens its menu on a right
// click. Everything it shows of the moment — the page shown, whether it would
// take what is dragged, whether it is the one carried — is a binding: a chip
// never has to be built again for a page to turn or a drag to pass over it.
func (v *view) tabChip(tab *CategoryNode) {
	c := ui.Current()
	guid, name := tab.GUID, tab.Name
	p := v.pal
	// Where a page dropped beside this chip goes: the strip between chips, which
	// cellRef names with no slot.
	beside := cellRef{tab: guid, slot: -1}

	// An element takes one type of dragged value, so the chip inside takes
	// the items and this wrapper, its place in the strip, takes the tabs
	// dragged over it.
	slot := ui.Row().Style(s.Align(s.Center))
	slot.OnDragMove(func(_ dragTab, at ui.Point) {
		r := v.tabRects[guid]
		v.dragMark.Set(dropMark{cell: beside, after: at.X > r.X+r.W/2})
	})
	slot.OnDragOver(func(_ dragTab, over bool) {
		if !over && v.dragMark.Peek().cell == beside {
			v.dragMark.Set(dropMark{})
		}
	})
	slot.OnDrop(func(dragged dragTab, at ui.Point) {
		from, to := v.tabIndexByGUID(dragged.guid), v.tabIndexByGUID(guid)
		if from < 0 || to < 0 || from == to {
			return
		}
		// The pointer let go past the chip's middle: the page lands after it.
		at_ := to
		if r := v.tabRects[guid]; at.X > r.X+r.W/2 {
			at_++
		}
		if landed := dropTo(from, at_, false); landed != from {
			v.later(func() { v.moveTab(from, landed) })
		}
	})

	slot.Children(func() {
		b := ui.ButtonBase().Key(guid).Style(
			s.Height(chipHeight), s.Padding(0, chipPadX), s.Gap(4), s.Radius(7), s.Align(s.Center),
			s.Hover(s.Background(p.hover)),
			// The page shown is pressed, and the one being dragged looks
			// lifted, without either asking for a build.
			s.Background(func() s.Color {
				if v.shownTab() == guid {
					return p.press
				}
				return s.Color{}
			}),
			s.Opacity(func() float64 {
				if v.chipLifted(guid) {
					return 0.4
				}
				return 1
			}),
		).FocusRing(false).Label(name)

		// The chip under the pointer, shown or not: a page turned by the keys
		// from under the pointer must not be turned back by its hover, as a
		// wheel turning it there would not.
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
			// page under it while it rests. While a page is being dragged,
			// passing over the other chips must not turn them either.
			if v.chipDragging.Peek() == "" && !v.dragSource.Peek().ok() {
				v.restOnChip(guid)
			}
		})

		// Files from Explorer dropped on a tab are added to it, rather than
		// to the active tab.
		b.OnFileDrop(func(files []string) {
			v.setFileOver("tab:"+guid, false)
			v.app.addPaths(files, guid)
		})
		b.OnFileDragOver(func(over bool) {
			v.setFileOver("tab:"+guid, over)
		})

		// An item dragged over the tab: dropping moves it there, Cmd/Ctrl
		// copies. Resting on it a moment shows the page, so the drop can aim
		// at a place in it; files from Explorer do the same. A hole belongs to
		// its page and is no item: a chip takes neither it nor the pause.
		b.OnDragOver(func(dragged dragItem, over bool) {
			over = over && !dragged.blank
			if over != (v.chipOver.Peek() == guid) {
				if over {
					v.chipOver.Set(guid)
				} else {
					v.chipOver.Set("")
				}
			}
			if !over {
				if v.dragHoverTab == guid {
					v.dragHoverTab = ""
				}
				return
			}
			v.dragHoverTab, v.dragHoverSince = guid, c.Now()
			if guid == v.active.Peek() {
				return
			}
			c.After(dragTabHoverDelay, func() {
				if v.dragHoverTab != guid || v.keyboardNav.Peek() {
					return
				}
				if c.Now().Sub(v.dragHoverSince) < dragTabHoverDelay {
					return
				}
				v.showPage(guid)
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

		// Pages themselves reorder by dragging, and the chip being dragged
		// looks lifted.
		b.Drag(dragTab{guid: guid})
		b.OnDragging(func(dragging bool) {
			lifted := ""
			if dragging {
				lifted = guid
				// Cancel the hover timer armed when the pointer landed on the
				// chip: carrying the page is not resting on it.
				v.hoverTab = ""
			}
			if v.chipDragging.Peek() != lifted {
				v.chipDragging.Set(lifted)
			}
		})
		b.OnClick(func() {
			v.setActiveTab(guid)
		})
		v.contextMenu(b, func() []menuEntry {
			return v.tabMenu(guid, name)
		})

		b.Children(func() {
			ui.Text(name).Style(
				s.FontSize(chipFont), s.SingleLine(true),
				// The page shown says its name darker and heavier, as MyGo
				// Music marks the tab it shows.
				s.FontWeight(func() s.Weight {
					if v.shownTab() == guid {
						return 600
					}
					return 500
				}),
				s.TextColor(func() s.Color {
					if v.shownTab() == guid {
						return p.text
					}
					return p.muted
				}),
			)
			// The chip takes an item: outline it without a border, which would
			// take room and move its name.
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
				s.Radius(7), s.BorderWidth(2), s.BorderColor(p.accent),
			).IgnoreInput(true).Hidden(func() bool { return !v.chipTakes(guid) })
			// The line shows where a dragged page lands: at the left edge of the
			// chip when the pointer aims before it, at the right edge when
			// after, and a finger's drag of a chip says the same.
			v.chipLines(guid, beside, p)
		})
	})
}

// restOnChip shows a page once the pointer has rested on its chip a moment. A
// finger has no hover, so the chip under the pointer is armed again as the last
// finger leaves it (restOnChipAgain).
func (v *view) restOnChip(guid string) {
	// A dragged item uses its own, longer delay (dragTabHoverDelay) on the
	// chip's OnDragOver. MyGo re-hovers the pointer under a drag every frame,
	// which would otherwise arm this short hover timer too.
	if v.dragSource.Peek().ok() {
		return
	}
	c := ui.Current()
	v.hoverTab, v.hoverSince = guid, c.Now()
	c.After(tabHoverDelay, func() {
		if v.hoverTab != guid || v.keyboardNav.Peek() || v.touchHolds || v.hoverIgnoredTab == guid || v.chipDragging.Peek() != "" || v.dragSource.Peek().ok() {
			return
		}
		if c.Now().Sub(v.hoverSince) < tabHoverDelay {
			return
		}
		if guid != v.active.Peek() {
			v.showPage(guid)
		}
	})
}

// restOnChipAgain arms the chip the pointer rests on once the last finger leaves
// the window: the finger held the page still, and the pointer that rests there
// shows it again. A build used to do this by making the chips anew, and a finger
// over the chip says nothing about where the pointer rests, so the pointer's own
// place answers.
func (v *view) restOnChipAgain() {
	if v.touchHolds {
		return
	}
	guid := v.tabAt(v.pointerX, v.pointerY)
	if guid == "" || guid == v.active.Peek() || v.hoverIgnoredTab == guid {
		return
	}
	v.restOnChip(guid)
}

// showPage shows a page, as a press on its chip does.
func (v *view) showPage(guid string) {
	v.setActiveTab(guid)
}

// chipTakes reports whether a chip would take what is dragged over it: an item
// for its page, or files from another app.
func (v *view) chipTakes(guid string) bool {
	return v.chipOver.Get() == guid || v.fileOver("tab:"+guid)
}

// chipLifted reports whether a chip is being carried, by the pointer or by a
// finger.
func (v *view) chipLifted(guid string) bool {
	if v.chipDragging.Get() == guid {
		return true
	}
	touch := v.touch.Get()
	return touch.held && touch.grab.kind == touchGrabChip && touch.grab.tab == guid
}

// chipLines makes a chip show where a dragged page lands: one accent bar in the
// middle of the gap before or after it, the same bar whichever of the two chips
// the pointer is over.
func (v *view) chipLines(guid string, beside cellRef, p palette) {
	inset := dropLineInset(chipGap)
	lineY := (chipHeight - dropLineHeight) / 2
	for _, after := range [2]bool{false, true} {
		e := ui.Box().Style(
			s.Position(s.Absolute), s.Top(lineY), s.Bottom(lineY), s.Width(dropLineWidth),
			s.Radius(dropLineRadius), s.Background(p.accent),
		)
		if after {
			e.Style(s.Right(-inset))
		} else {
			e.Style(s.Left(-inset))
		}
		e.IgnoreInput(true).Hidden(func() bool {
			if v.chipLifted(guid) {
				return true
			}
			m := v.dragMark.Get()
			return m.cell != beside || m.after != after
		})
	}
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
	if v.prefs.ScrollView {
		// The scroll layout is one vertical scroll: the wheel always scrolls
		// it and never turns a page.
		v.wheelSum = 0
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
		v.noteTouch()
		return true
	case touchDragging:
		if v.touchDrag == nil {
			return false
		}
		v.touchDrag.x, v.touchDrag.y = ev.X, ev.Y
		v.touchDrag.over = v.touchDropAt(v.touchGrab, ev.X, ev.Y)
		v.noteTouch()
		return true
	}
	return false
}

// pointerBack ends keyboard navigation when the pointer moves or presses, and
// hands the choice to the cell under the pointer: the keys' choice gives way to
// it, as it did while a build read where the pointer was. A pointer that rests
// where it was sends no move, so the keys keep their choice.
func (v *view) pointerBack() {
	if !v.keyboardNav.Peek() {
		return
	}
	v.keyboardNav.Set(false)
	if key := v.hover.Peek(); key.ok() {
		v.choose(key, false)
	}
}

// turnPage turns to the next or previous page. A precise scroll is the
// touchpad's or a finger's: with a finger down it is the grid's to pan (the
// scroll event itself pans it), so no page turns. The fingers are known from
// the touch handler, before the scroll it moves arrives.
func (v *view) turnPage(delta int, precise bool) {
	if precise && (v.touchHolds || len(v.touchIDs) > 0) {
		return
	}
	v.switchPage(delta)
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
		{icon: iconPlay, label: msgs.LaunchAllItems(), action: func() {
			v.later(func() {
				v.ask(msgs.LaunchAllItemsConfirm(name), func() { v.launchTabItems(guid) })
			})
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
	entries = append(entries, menuEntry{
		icon: iconPlus, label: msgs.NewMenu(),
		submenu: func(m *ui.Menu) { v.addMenuFor(m, guid) },
	})
	return entries
}

// openAddTab asks for the new page's name before creating it after the current
// page.
func (v *view) openAddTab() {
	v.openAddTabAfter(v.tabGUID())
}

// openAddTabAfter asks for the new page's name and inserts it after page after.
func (v *view) openAddTabAfter(after string) {
	v.renameOpen.Set(true)
	v.renameTitle = v.msgs().AddTab()
	v.renameName.Set(v.msgs().NewTabName())
	v.renameGUID = ""
	v.renameTabGUID = ""
	v.renameNewTab = true
	v.renameNewAfter = after
}

// openTabRename asks for a tab's new name.
func (v *view) openTabRename(guid, name string) {
	v.renameOpen.Set(true)
	v.renameTitle = v.msgs().RenameTab()
	v.renameName.Set(name)
	v.renameGUID = ""
	v.renameTabGUID = guid
	v.renameNewTab = false
	v.renameNewAfter = ""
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
	v.confirmMsg.Set(message)
	v.confirmAction = action
	v.confirmOpen.Set(true)
}
