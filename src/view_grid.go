package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gridMargin is the small room the page keeps around the grid, and the larger
// trailing room it keeps for the add button, so the last row stays clear of it
// while the rest scrolls under it.
var gridMargin = [4]float32{8, 8, 68, 8}

// cellGap is the room between an item's icon and the name under it.
const cellGap float32 = 6

// gridCellBuild is an item's cell and the slot it shows, kept as the grid
// builds so that the chosen one can be painted once the whole grid is there.
type gridCellBuild struct {
	index int
	card  ui.Element
}

// gridBody shows the tab as a grid of cells, empty ones included: they are what
// gives the tab its arrangement. The cells pack together with no gap, and the
// page's padding belongs to the grid itself, so that the content scrolls under
// the add button instead of stopping above it.
func (v *view) gridBody(tab *CategoryNode) {
	c := ui.Current()
	slots := tab.Slots
	if len(slots) == 0 {
		v.emptyState(tab)
		return
	}
	m := v.icons()
	m.titleBox = titleRoom(m.gridFont)
	pv := v.pageState(tab)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, _ := c.Size()
	room := width - gridMargin[1] - gridMargin[3]
	pv.gridCols = max(1, int(math.Floor(float64(room/m.cellWidth))))
	var cells []gridCellBuild
	scroll := ui.ScrollView().Style(s.Grow(1)).TrackScroll(&pv.gridScroll)
	if v.touchWatching() && tab.GUID == v.tabGUID() {
		// Where the cells are, for the finger that holds one and drags it: a
		// hold looks up what it picked up, a drag what it is over (view_touch.go).
		clear(v.touchCells)
		v.touchGrid = scroll.Bounds()
	}
	scroll.Children(func() {
		// TODO(mygo 1.0): .Columns(pv.gridCols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		ui.Box().Style(s.Columns(s.Repeat(pv.gridCols, s.Fr(1))), s.Gap(0)).Padding(gridMargin[:]...).Role(ui.RoleList).Children(func() {
			for i := range slots {
				v.gridCell(tab, i, slots[i], m, &cells)
			}
		})
	})
	// The chosen cell is painted now that the grid is whole: the pointer
	// coming onto a cell chooses it as that cell builds, so a cell built
	// before it still has the old choice and would paint itself as chosen
	// too, lighting two items while the pointer crosses from one to the next.
	if v.keySelTab == tab.GUID {
		for _, cell := range cells {
			if cell.index == v.keySel {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				cell.card.Background(v.pal.hover)
			}
		}
	}
}

// gridCell builds one cell: an item card, or the empty cell it may be. The card
// draws no background of its own; the pointer shows one, as the states do.
// cells collects the card built, for the grid to paint if it ends up chosen.
func (v *view) gridCell(tab *CategoryNode, index int, guid *string, m iconMetrics, cells *[]gridCellBuild) {
	c := ui.Current()
	if guid == nil {
		v.emptyCell(index, m)
		return
	}
	item := v.app.item(*guid)
	if item == nil {
		v.emptyCell(index, m)
		return
	}
	st := v.states[item.GUID]
	p := v.pal

	// TODO(mygo 1.0): .Height(m.cellHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Style(s.Height(m.cellHeight), s.Radius(8), s.Gap(cellGap), s.Align(s.Center), s.Justify(s.Start)).Role(ui.RoleListItem)
	// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
	card.Cursor(s.CursorPointer)
	*cells = append(*cells, gridCellBuild{index: index, card: card})
	// Resting on an item chooses it, as if the keyboard had come to it: the
	// arrows go on from there. A change of the hovered cell alone chooses,
	// so arrows can leave the item the pointer still rests on.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered() && !v.keyboardNav
	if hovered {
		if v.hoverSlotTab != tab.GUID || v.hoverSlot != index {
			v.hoverSlotTab, v.hoverSlot = tab.GUID, index
			v.keySelTab, v.keySel = tab.GUID, index
		}
	} else if v.hoverSlotTab == tab.GUID && v.hoverSlot == index {
		v.hoverSlotTab, v.hoverSlot = "", -1
	}
	selected := v.keySelTab == tab.GUID && index == v.keySel
	card.Tooltip(item.Name)
	// The pointer's item looks chosen. The chosen item itself is painted by
	// the grid once it is whole, so that a choice made here reaches the cells
	// built before this one (see gridBody).
	switch {
	case hovered:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		card.Background(p.hover)
	case v.isLocated(item.GUID):
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		card.Background(p.accent.Alpha(0.12))
	case st.Running:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		card.Background(p.accent.Alpha(0.07))
	}

	if tab.GUID == v.tabGUID() {
		v.noteTouchCell(index, card)
	}
	if d := v.touchDrag; d != nil && d.over.tab == tab.GUID && d.over.slot == index {
		insertLine(card, true, d.over.after, p)
	}

	card.Drag(dragItem{guid: item.GUID, slot: index, tab: tab.GUID})
	// The line shows where the drop lands: at the left edge of the cell when
	// the pointer aims before it, at the right edge when after it. The cell
	// dragging draws no line: the copy following the pointer would carry it,
	// and a drop on the cell it came from moves nothing.
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	dragging := card.Dragging()
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if _, over := ui.DragOver[dragItem](card); over && !dragging {
		insertLine(card, true, dropAfter(card, true), p)
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, ok := ui.Drop[dragItem](card); ok {
		copyItem := c.Modifiers()&ui.Cmd != 0
		at := index
		// The frame that sees the drop no longer reports the drag over the
		// cell, but still knows where the pointer let go.
		if dropAfter(card, true) {
			at++
		}
		v.dropDragged(dragged, tab, at, copyItem)
	}
	if dragging {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		card.Style(ui.LiveOpacity(0.4))
		v.itemDraggingNow = true
	}
	// An item a finger holds, or drags, looks lifted too.
	if v.touchSource(tab.GUID, index) {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		card.Style(ui.LiveOpacity(0.4))
	}

	card.OnClick(func() {
		// A click runs the item; a running one asks before it stops. A folder
		// lists its contents instead, in a panel centered on the pointer.
		dir := folderOfItem(item)
		switch {
		case st.Running:
			name := item.Name
			v.ask(v.msgs().StopConfirm(name), func() { v.stopItem(item.GUID) })
		case dir != "":
			// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
			x, y, _ := card.PointerPosition()
			atX, atY := card.LocalToWindow(x, y)
			v.openFolderMenu(item.GUID, dir, atX, atY)
		default:
			v.runItem(item.GUID)
		}
	})
	// The panel goes with the cell of the item it lists, which this frame built.
	if item.GUID == v.folderGUID {
		v.folderAnchored = true
	}
	key := itemMenuKey(tab.GUID, item.GUID, index)
	v.contextMenu(card, key, func() []menuEntry {
		return v.itemMenu(item, tab.GUID, index)
	})

	if selected {
		// Where Enter opens a folder panel, and what the keyboard scrolls to
		// when it chose this cell.
		b := card.Bounds()
		v.keySelX, v.keySelY = b.X+b.W/2, b.Y+b.H/2
		if v.keySelReveal {
			// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
			card.ScrollIntoView()
		}
	}

	card.Children(func() {
		// While the keys choose items, the focus sits in the chosen cell
		// rather than on a button clicked earlier: Enter then reaches the
		// item's own action through the window shortcut, not that button's.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if selected && v.keyboardFocus {
			// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
			ui.Box().Key("key-focus").Style(s.Position(s.Absolute), s.Width(0), s.Height(0)).
				Focusable().FocusRing(false).Focus()
		}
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
		v.fileDropHalf(card, left, tab.GUID, index, true, false, p)
		v.fileDropHalf(card, right, tab.GUID, index+1, true, true, p)

		// The runtime shows in a cell's corner only while the pointer is over
		// it, or while the process behind it runs, and only for an item that is
		// timed at all: a folder or a file has no runtime to show. It is built
		// after the drop halves, so a click on it reaches it, and always, hidden
		// or not, so the halves keep their places from frame to frame: a native
		// drop names the element it lands on by its ID.
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		showRuntime := timeableItem(item) && v.app.store.Settings.AutoTime &&
			(st.Running || (card.Hovered() && !v.keyboardNav))
		runtime := v.runtimeField(item, st).Style(s.Position(s.Absolute), s.Top(2), s.Left(4)).
			Hidden(!showRuntime)
		v.fileDropHalf(card, runtime, tab.GUID, index, true, false, p)
	})
}

// emptyCell is a cell holding nothing: it takes a dropped item, its hole drags,
// and its menu adds or removes empty cells. The pointer merely resting on it
// lights nothing — it has nothing to choose, so a background would read as an
// item being chosen — while what is dragged over it lights it: that is how it
// says it takes a drop.
func (v *view) emptyCell(index int, m iconMetrics) {
	p := v.pal
	// TODO(mygo 1.0): .Height(m.cellHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Style(s.Height(m.cellHeight))
	// The pointer resting on a blank leaves nothing chosen, as the keys never
	// rest on one; without this the item it left keeps the background of the
	// choice, and two cells look chosen. Clearing only while something is
	// chosen keeps it to the move onto the blank, so a pointer that rests there
	// cannot take back what the keys chose.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if box.Hovered() && !v.keyboardNav && (v.hoverSlotTab != "" || v.keySel >= 0) {
		v.hoverSlotTab, v.hoverSlot = "", -1
		v.keySelTab, v.keySel = "", -1
	}
	v.noteTouchCell(index, box)
	// The hole drags too, so that it can be moved: a blank has nothing to show,
	// so its copy is an outline of the cell and the cell it leaves fades, as an
	// item's does.
	box.Drag(dragItem{slot: index, tab: v.tabGUID(), blank: true})
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	dragging := box.Dragging()
	if dragging {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		box.Style(ui.LiveOpacity(0.4))
		box.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			pt.Border(r, p.muted, 2, 8)
		})
		// Every page stays built while the hole is carried, as for an item, so
		// that showing another page does not end the drag.
		v.itemDraggingNow = true
	}
	// taking is what lights the blank: something is over it to be dropped.
	taking := false
	if d := v.touchDrag; d != nil && d.over.tab == v.tabGUID() && d.over.slot == index {
		taking = true
		insertLine(box, true, d.over.after, p)
	}
	// A cell does not take what it drags: the line and the light would promise
	// a drop there, which changes nothing.
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if _, over := ui.DragOver[dragItem](box); over && !dragging {
		taking = true
		insertLine(box, true, dropAfter(box, true), p)
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if dragged, ok := ui.Drop[dragItem](box); ok {
		at := index
		if dropAfter(box, true) {
			at++
		}
		v.dropDragged(dragged, v.tab(), at, false)
	}
	box.Children(func() {
		left := ui.Box().Key("file-before").Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Width(s.Percent(50)))
		right := ui.Box().Key("file-after").Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(s.Percent(50)))
		taking = v.fileDropHalf(box, left, v.tabGUID(), index, true, false, p) || taking
		taking = v.fileDropHalf(box, right, v.tabGUID(), index+1, true, true, p) || taking
	})
	if taking {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(p.hover)
	}
	v.contextMenu(box, emptyMenuKey(v.tabGUID(), index), func() []menuEntry {
		return v.emptyMenu(index)
	})
}
