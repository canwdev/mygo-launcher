package main

import (
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gridMargin is the small room the page keeps around the grid, and the larger
// trailing room it keeps for the add button, so the last row stays clear of it
// while the rest scrolls under it.
var gridMargin = [4]float32{8, 8, 68, 8}

// The header's height (view_header.go) is where the grid starts: the content
// under the bar, so where a cell is in the window is headerHeight plus the
// cell's place in the page.

// cellGap is the room between an item's icon and the name under it.
const cellGap float32 = 6

// cellRef names a cell: the page it is on and the slot it holds. The chosen
// cell, the hovered one, the one the keyboard's focus sits in and the one a drag
// carries are all cellRefs. The zero value is no cell: a page's guid is never
// empty.
type cellRef struct {
	tab  string
	slot int
}

// ok reports whether the ref names a cell at all.
func (r cellRef) ok() bool { return r.tab != "" }

// dropMark is where a drop would land: beside a cell, before its middle or
// after it, or at the end of a scroll section when section names its page.
type dropMark struct {
	cell    cellRef
	after   bool
	section string
}

// slotRef is one slot of a page: its index, and the item it holds, nil for a
// blank.
type slotRef struct {
	i    int
	guid *string
}

// slotsOf hands the grid the slots of a page, each as a row of its own.
func (v *view) slotsOf(tab *CategoryNode) []slotRef {
	out := make([]slotRef, len(tab.Slots))
	for i, slot := range tab.Slots {
		out[i] = slotRef{i: i, guid: slot}
	}
	return out
}

// gridFit returns how many columns the grid has and how wide one is: the room
// the margins leave, shared by the columns that fit the least cell. A window
// or page with no room takes the least cell width.
func gridFit(width float32, m iconMetrics) (cols int, track float32) {
	room := width - gridMargin[1] - gridMargin[3]
	if room <= 0 {
		return 1, m.cellWidth
	}
	cols = max(1, int(math.Floor(float64(room/m.cellWidth))))
	return cols, room / float32(cols)
}

// gridGeometry is gridFit for the window's size as it is now, read without
// following it: handlers and bindings that already follow the size ask here.
func (v *view) gridGeometry(m iconMetrics) (int, float32) {
	width := float32(0)
	if v.ctx != nil {
		width = v.ctx.Size().Peek().Width
	}
	return gridFit(width, m)
}

// cellRect is where a slot's cell is in the window, computed from the grid's own
// geometry: the room the page keeps around it, the columns it holds, the width
// they share, and how far the page scrolled. A cell made this frame has no
// Bounds yet, so a drop, a hold and the keyboard's focus look the cell up here
// instead of reading it back from the element.
func (v *view) cellRect(tab *CategoryNode, slot int, m iconMetrics) ui.Rect {
	cols, track := v.gridGeometry(m)
	x := gridMargin[3] + float32(slot%cols)*track
	if v.prefs.ScrollView {
		y := float32(0)
		if v.scrollState != nil {
			y = v.scrollState.Y()
		}
		y = headerHeight + v.scrollSectionTop(tab.GUID, cols, m.cellHeight) +
			scrollHeadHeight + scrollGridMargin[0] + float32(slot/cols)*m.cellHeight - y
		return ui.Rect{X: x, Y: y, W: track, H: m.cellHeight}
	}
	pv := v.pageState(tab)
	y := headerHeight + gridMargin[0] + float32(slot/cols)*m.cellHeight - pv.gridScroll.Y()
	return ui.Rect{X: x, Y: y, W: track, H: m.cellHeight}
}

// anchorOf is the point something opened from a cell hangs off: the pointer,
// while it is on the cell, and the cell's middle when it is not.
func anchorOf(r ui.Rect, x, y float32) (float32, float32) {
	if x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H {
		return x, y
	}
	return r.X + r.W/2, r.Y + r.H/2
}

// gridBody shows the tab as a grid of cells, empty ones included: they are what
// gives the tab its arrangement. The cells pack together with no gap, and the
// page's padding belongs to the grid itself, so that the content scrolls under
// the add button instead of stopping above it.
func (v *view) gridBody(tab *CategoryNode) {
	if len(tab.Slots) == 0 {
		v.emptyState(tab)
		return
	}
	m := v.icons()
	m.titleBox = titleRoom(m.gridFont)
	pv := v.pageState(tab)
	scroll := ui.ScrollView().Style(s.Grow(1)).TrackScroll(pv.gridScroll)
	scroll.Children(func() { v.gridGrid(tab, m, gridMargin) })
}

// gridGrid shows a page's cells in columns, with the given padding around the
// rows. The paged layout scrolls it in its own scroll view; the scroll layout
// stacks the grids of every page in one scroll instead.
func (v *view) gridGrid(tab *CategoryNode, m iconMetrics, margin [4]float32) {
	ui.Box().Style(
		// The columns follow the window's size by binding, so a resize
		// reflows the grid without rebuilding its cells.
		s.Columns(func() s.TrackList {
			cols, _ := gridFit(ui.Current().Size().Get().Width, m)
			return s.Repeat(cols, s.Fr(1))
		}), s.Gap(0),
		s.Padding(margin[0], margin[1], margin[2], margin[3]),
	).Role(ui.RoleList).Children(func() {
		// The rows are keyed by the slot, not by the item: a cell is a
		// place, and a blank is a place too. A rearrangement moves the rows
		// that stay, so what the pointer holds does not go with them.
		ui.For(func() []slotRef { return v.slotsOf(tab) },
			func(r slotRef) int { return r.i },
			func(r slotRef) { v.gridCell(tab, r.i, r.guid, m) })
	})
}

// cellKey names a cell for the maps that keep what is over it.
func cellKey(tabGUID string, index int) string {
	return tabGUID + "#" + strconv.Itoa(index)
}

// gridCell builds one cell: an item card, or the empty cell it may be. The card
// draws no background of its own; the pointer shows one, as the states do.
func (v *view) gridCell(tab *CategoryNode, index int, guid *string, m iconMetrics) {
	if guid == nil {
		v.emptyCell(tab, index, m)
		return
	}
	item := v.app.item(*guid)
	if item == nil {
		v.emptyCell(tab, index, m)
		return
	}
	st := v.states[item.GUID]
	p := v.pal
	key := cellRef{tab: tab.GUID, slot: index}
	// The halves a native drop names are keyed by the cell's name, as the
	// engine finds them by ID.
	name := cellKey(tab.GUID, index)

	card := ui.Column().Style(
		s.Height(m.cellHeight), s.Radius(8), s.Gap(cellGap),
		s.Align(s.Center), s.Justify(s.Start),
		s.Cursor(s.CursorPointer),
	).Role(ui.RoleListItem).Description(item.Name)
	// The search result's moment's highlight, and a running process' tint,
	// are read by the card's background: locating an item changes no structure.
	located := p.accent.Alpha(0.12)
	running := p.accent.Alpha(0.07)
	switch {
	case st.Running:
		card.Style(s.Background(func() s.Color {
			if v.locate.Get() == item.GUID {
				return located
			}
			return running
		}))
	default:
		card.Style(s.Background(func() s.Color {
			if v.locate.Get() == item.GUID {
				return located
			}
			return s.Color{}
		}))
	}
	// An item being carried fades where it stands, by the pointer or by a
	// finger, so the grid still says where it came from.
	card.Style(s.Opacity(func() float64 {
		if v.lifted(key) {
			return 0.4
		}
		return 1
	}))

	// Resting on an item chooses it, as if the keyboard had come to it: the
	// arrows go on from there. A change of the hovered cell alone chooses, so
	// arrows can leave the item the pointer still rests on.
	card.OnHover(func(in bool) {
		if in {
			v.pointerOn(key)
			v.armItemTip(key, item.Name)
			return
		}
		v.pointerOff(key)
		v.hideItemTip(key)
	})
	card.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			v.hideItemTip(key)
		}
	})
	card.Drag(dragItem{guid: item.GUID, slot: index, tab: tab.GUID})
	card.OnDragging(func(on bool) {
		if on {
			v.dragSource.Set(key)
			v.hideItemTip(key)
			return
		}
		if v.dragSource.Peek() == key {
			v.dragSource.Set(cellRef{})
		}
	})
	// What the drag is over says where it lands, in the cell's own terms: the
	// pointer is past the cell's middle when it goes after it.
	card.OnDragMove(func(_ dragItem, at ui.Point) {
		r := v.cellRect(tab, index, m)
		v.dragMark.Set(dropMark{cell: key, after: at.X > r.X+r.W/2})
	})
	card.OnDragOver(func(_ dragItem, over bool) {
		if !over && v.dragMark.Peek().cell == key {
			v.dragMark.Set(dropMark{})
		}
	})
	card.OnDrop(func(dragged dragItem, at ui.Point) {
		at_ := index
		// The pointer let go past the cell's middle: the item lands after it.
		if r := v.cellRect(tab, index, m); at.X > r.X+r.W/2 {
			at_++
		}
		copyItem := ui.Current().Modifiers()&ui.Cmd != 0
		v.dropDragged(dragged, tab, at_, copyItem)
	})
	card.OnClick(func() {
		v.hideItemTip(key)
		// A click runs the item; a running one asks before it stops. A folder
		// lists its contents instead, in a panel centered on the pointer.
		dir := folderOfItem(item)
		switch {
		case st.Running:
			name := item.Name
			v.ask(v.msgs().StopConfirm(name), func() { v.stopItem(item.GUID) })
		case dir != "":
			// The panel hangs off the cell the click landed on: where the
			// pointer is while it is on that cell, the cell's middle when it
			// is not (a stale pointer, a finger's click that moved nothing).
			r := v.cellRect(tab, index, m)
			atX, atY := anchorOf(r, v.pointerX, v.pointerY)
			v.openFolderMenu(item.GUID, dir, atX, atY)
		default:
			v.runItem(item.GUID)
		}
	})
	// The panel goes with the cell of the item it lists, which this build made.
	if item.GUID == v.folderGUID {
		v.folderAnchored = true
	}
	v.contextMenu(card, func() []menuEntry {
		return v.itemMenu(item, tab.GUID, index)
	})

	card.Children(func() {
		// The pointer's hover sits under everything the cell shows, and the
		// keys' choice wears the accent with an edge, so the two read apart.
		// Neither is the card's own background: a change of hover or choice
		// then paints a layer instead of touching every cell's base fill.
		ui.Box().Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Radius(8), s.Background(p.hover),
		).IgnoreInput(true).Hidden(func() bool {
			return v.hover.Get() != key || v.keyboardNav.Get()
		})
		ui.Box().Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Radius(8), s.Background(p.selection()),
			s.BorderWidth(1.5), s.BorderColor(p.accent),
		).IgnoreInput(true).Hidden(func() bool {
			return !v.keyboardNav.Get() || v.sel.Get() != key
		})
		// While the keys choose items, the focus sits in the chosen cell
		// rather than on a button clicked earlier: Enter then reaches the
		// item's own action through the window shortcut, not that button's.
		ui.Box().Key("key-focus").Style(s.Position(s.Absolute), s.Width(0), s.Height(0)).
			Focusable().FocusRing(false).FocusBind(v.keyFocus, key)

		missing := v.app.isMissing(item.GUID)
		// The icon sits at a height of its own, so that a name taking two
		// lines grows down under it rather than lifting it.
		v.itemIcon(item, m.gridIcon, item.RunAsAdmin, missing).Style(s.Margin(titleTop(m), 0, 0, 0))
		titleColor := p.text
		if missing {
			titleColor = p.muted // the item no longer has anything to launch
		}
		v.itemTitle(item.Name, m, titleColor)

		// Files land before or after the cell, as its two halves take them.
		left := ui.Box().Key("file-before").Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Width(s.Percent(50)))
		right := ui.Box().Key("file-after").Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(s.Percent(50)))
		v.fileDropHalf(left, name+"<", tab.GUID, index)
		v.fileDropHalf(right, name+">", tab.GUID, index+1)

		// The runtime shows in a cell's corner only while the pointer is over
		// it, or while the process behind it runs, and only for an item that is
		// timed at all: a folder or a file has no runtime to show. It is built
		// after the drop halves, so a click on it reaches it, and always, hidden
		// or not, so the halves keep their places from build to build: a native
		// drop names the element it lands on by its ID.
		runtime := v.runtimeField(item, st, key).Style(s.Position(s.Absolute), s.Top(2), s.Left(4)).
			Hidden(func() bool { return !v.showsRuntime(key, item, st) })
		v.fileDropHalf(runtime, name+"@", tab.GUID, index)

		v.dropLines(key, p)
		v.fileDropLine(name+"<", false, p)
		v.fileDropLine(name+">", true, p)
		v.fileDropLine(name+"@", false, p)
	})
	v.itemTooltip(card, key, item.Name, p)
}

// pointerOn records that the pointer rests on a cell, and lets it choose: what a
// cell does as the pointer comes onto it.
func (v *view) pointerOn(key cellRef) {
	v.hover.Set(key)
	if !v.keyboardNav.Peek() {
		v.choose(key, false)
	}
}

// pointerOff records that the pointer left a cell, if it was the one it rested
// on.
func (v *view) pointerOff(key cellRef) {
	if v.hover.Peek() == key {
		v.hover.Set(cellRef{})
	}
}

// showsRuntime reports whether a cell shows its accumulated time: the pointer is
// over it, or the process runs, and the item is timed at all. It reads the hover
// so that resting on a cell shows the time in that frame, without the grid being
// built again.
func (v *view) showsRuntime(key cellRef, item *AppItem, st ItemState) bool {
	if !timeableItem(item) || !v.app.store.Settings.AutoTime {
		return false
	}
	return st.Running || v.hover.Get() == key && !v.keyboardNav.Get()
}

// dropLines makes a cell show where a drop lands: one round accent bar centered
// on the boundary with the cell before or after it. Being centered on the edge,
// the bar lands in the same place whichever of the two cells the pointer is
// over. The bars are part of the cell, bound to the mark, rather than a paint
// over it, so that a drag over the cell changes a binding and nothing else.
func (v *view) dropLines(key cellRef, p palette) {
	for _, after := range [2]bool{false, true} {
		v.dropBar(after, p).Hidden(func() bool { return !v.dropLineAt(key, after) })
	}
}

// dropBar is the round accent bar marking a drop at a cell's left or right
// edge, shared by item drags and files dragged from another app.
func (v *view) dropBar(after bool, p palette) ui.Element {
	inset := dropLineInset(0) // cells sit side by side with no gap: straddle the edge
	e := ui.Box().Style(
		s.Position(s.Absolute), s.Top(10), s.Bottom(10), s.Width(dropLineWidth),
		s.Radius(dropLineRadius), s.Background(p.accent),
	)
	if after {
		e.Style(s.Right(-inset))
	} else {
		e.Style(s.Left(-inset))
	}
	return e.IgnoreInput(true)
}

// dropLineAt reports whether the cell shows the insertion line on its side: the
// drag would land there, and the cell is not the one being carried, whose copy
// would carry the line with it.
func (v *view) dropLineAt(key cellRef, after bool) bool {
	m := v.dragMark.Get()
	return m.cell == key && m.after == after && !v.lifted(key)
}

// lifted reports whether a cell is being carried, by the pointer or by a finger:
// it is drawn as picked up, so that what stays behind says where it came from.
func (v *view) lifted(key cellRef) bool {
	if v.dragSource.Get() == key {
		return true
	}
	touch := v.touch.Get()
	return touch.held && touch.grab.kind == touchGrabItem && touch.grab.tab == key.tab && touch.grab.slot == key.slot
}

// emptyCell is a cell holding nothing: it takes a dropped item, its hole drags,
// and its menu adds or removes empty cells. The pointer merely resting on it
// lights nothing — it has nothing to choose, so a background would read as an
// item being chosen — while what is dragged over it lights it: that is how it
// says it takes a drop.
func (v *view) emptyCell(tab *CategoryNode, index int, m iconMetrics) {
	p := v.pal
	key := cellRef{tab: tab.GUID, slot: index}
	box := ui.Box().Style(s.Height(m.cellHeight))
	name := cellKey(tab.GUID, index)
	// The pointer resting on a blank leaves nothing chosen, as the keys never
	// rest on one; without this the item it left keeps the background of the
	// choice, and two cells look chosen. Clearing only while something is
	// chosen keeps it to the move onto the blank, so a pointer that rests there
	// cannot take back what the keys chose.
	box.OnHover(func(in bool) {
		if !in {
			if v.hover.Peek() == key {
				v.hover.Set(cellRef{})
			}
			return
		}
		// Whether something was chosen is what decides, before this blank
		// says the pointer rests on it: a blank has nothing to choose, so
		// resting on one leaves nothing chosen, and a pointer already there
		// does not keep clearing.
		had := v.sel.Peek().ok()
		v.hover.Set(key)
		if v.prefs.ScrollView && v.active.Peek() != tab.GUID {
			v.setActive(tab.GUID)
		}
		if v.keyboardNav.Peek() {
			return
		}
		if had {
			v.choose(cellRef{}, false)
		}
	})
	// The hole drags too, so that it can be moved: a blank has nothing to show,
	// so its copy is an outline of the cell and the cell it leaves fades, as an
	// item's does.
	box.Drag(dragItem{slot: index, tab: tab.GUID, blank: true})
	box.OnDragging(func(on bool) {
		if on {
			v.dragSource.Set(key)
			return
		}
		if v.dragSource.Peek() == key {
			v.dragSource.Set(cellRef{})
		}
	})
	box.Style(s.Opacity(func() float64 {
		if v.lifted(key) {
			return 0.4
		}
		return 1
	}))
	box.OnDragMove(func(_ dragItem, at ui.Point) {
		r := v.cellRect(tab, index, m)
		v.dragMark.Set(dropMark{cell: key, after: at.X > r.X+r.W/2})
	})
	// A cell does not take what it drags: the line and the light would promise
	// a drop there, which changes nothing.
	box.OnDragOver(func(_ dragItem, over bool) {
		if !over && v.dragMark.Peek().cell == key {
			v.dragMark.Set(dropMark{})
		}
	})
	box.OnDrop(func(dragged dragItem, at ui.Point) {
		at_ := index
		if r := v.cellRect(tab, index, m); at.X > r.X+r.W/2 {
			at_++
		}
		v.dropDragged(dragged, tab, at_, false)
	})
	box.Children(func() {
		left := ui.Box().Key("file-before").Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Width(s.Percent(50)))
		right := ui.Box().Key("file-after").Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(s.Percent(50)))
		v.fileDropHalf(left, name+"<", tab.GUID, index)
		v.fileDropHalf(right, name+">", tab.GUID, index+1)
		v.dropLines(key, p)
		v.fileDropLine(name+"<", false, p)
		v.fileDropLine(name+">", true, p)
		// A blank draws nothing of its own, so while it is carried an outline
		// stands for it: the ghost under the pointer shows the cell, and the
		// cell it leaves keeps the same outline faded, as an item's does.
		ui.Box().Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Radius(8), s.BorderWidth(2), s.BorderColor(p.muted),
		).IgnoreInput(true).Hidden(func() bool { return !v.lifted(key) })
	})
	// A blank lights when something is over it to be dropped, an item or files
	// from another app: that is what says it would take them. Its own floating
	// over it is no drop, and the item it carries draws the line.
	box.Style(s.Background(func() s.Color {
		if v.dragMark.Get().cell == key && v.dragSource.Peek() != key || v.fileOverCell(name) {
			return p.hover
		}
		return s.Color{}
	}))
	v.contextMenu(box, func() []menuEntry {
		return v.emptyMenu(tab.GUID, index)
	})
}
