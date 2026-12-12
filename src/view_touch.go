package main

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A finger's move comes to MyGo as a scroll, not as a pointer's move, so an item
// is dragged by holding it still first, as the touch screens' launchers do: a
// hold that moves drags the item, and a hold that lifts opens the context menu
// MyGo's touch gesture right-clicks for it. The hold and the slop match the
// gesture's own (MyGo's internal/platform/touch.go), so that a hold which arms
// the drag is one that would otherwise right-click (docs/TOUCH.md).
const (
	touchSlop float32 = 8 // DIPs
	touchHold         = 500 * time.Millisecond
)

// touchState is what the view makes of the one finger it follows.
type touchState uint8

const (
	touchIdle touchState = iota
	// touchHeld is a finger waiting: it moves, which scrolls, or it holds long
	// enough to pick up what it landed on.
	touchHeld
	// touchArmed is a hold that picked up an item: moving now drags it.
	touchArmed
	// touchDragging is an item following the finger.
	touchDragging
	// touchScrolling is a finger given up to MyGo's scrolling or to a pinch: no
	// finger is followed again until all lift.
	touchScrolling
)

// touchGrabKind is what a hold picked up.
type touchGrabKind uint8

const (
	touchGrabItem touchGrabKind = iota // an item's cell
	touchGrabChip                      // a page's chip
)

// touchGrab is what a hold picked up: an item's cell, and the page it is on, or
// a page's chip.
type touchGrab struct {
	kind touchGrabKind
	guid string // the item, empty for a chip
	slot int    // the item's cell, -1 for a chip
	tab  string // the page of the item, or of the chip
}

// touchDrag is a held item being moved: where the finger is, and where the item
// would land.
type touchDrag struct {
	x, y float32
	over touchDrop
}

// touchDrop is where a touch drag would land: a cell of a page, before its middle
// or after it, or the page itself at slot -1, at its end.
type touchDrop struct {
	tab   string
	slot  int
	after bool
}

// touchWatching reports whether the view follows a finger.
func (v *view) touchWatching() bool {
	return v.touchState == touchHeld || v.touchState == touchArmed || v.touchState == touchDragging
}

// markTouchDrop tells the window where a finger's drag would land, in the same
// signals the pointer's drag writes: the cells and the chips show their
// insertion line, and a chip says it would take the item, without anything being
// built for the finger to move.
func (v *view) markTouchDrop() {
	var over touchDrop
	if v.touchDrag != nil {
		over = v.touchDrag.over
	}
	grab := v.touchGrab
	v.dragMark.Set(dropMark{})
	v.chipOver.Set("")
	switch {
	case grab == nil || over.tab == "":
		return
	case grab.kind == touchGrabChip:
		// A page dragged along the strip lands between the chips.
		v.dragMark.Set(dropMark{cell: cellRef{tab: over.tab, slot: -1}, after: over.after})
	case over.slot < 0:
		// An item over another page's chip aims at that page's end.
		if over.tab != grab.tab {
			v.chipOver.Set(over.tab)
		}
	default:
		v.dragMark.Set(dropMark{cell: cellRef{tab: over.tab, slot: over.slot}, after: over.after})
	}
}

// onTouch reads a finger on the page: whether one rests there, for the wheel and
// the chips' hover, and the hold, drag and drop of the one the view follows.
func (v *view) onTouch(t ui.Touch) {
	c := ui.Current()
	if v.touchIDs == nil {
		v.touchIDs = map[uint64]bool{}
	}
	switch t.Phase {
	case ui.TouchBegan:
		v.touchIDs[t.ID] = true
		v.touchHolds = true
		switch {
		case len(v.touchIDs) == 1 && v.touchState == touchIdle:
			v.touchState, v.touchFinger = touchHeld, t.ID
			v.touchStart = c.Now()
			v.touchGrab, v.touchDrag = nil, nil
			id, x, y := t.ID, t.StartX, t.StartY
			// A still finger sends no event of its own, so the hold is timed
			// from where it landed.
			c.After(touchHold, func() {
				if v.touchState != touchHeld || v.touchFinger != id {
					return
				}
				grab := v.touchGrabAt(x, y)
				if grab == nil {
					// Nothing to pick up: a hold on the page itself is just a
					// hold, and a move scrolls.
					v.touchState = touchScrolling
					return
				}
				v.touchGrab, v.touchState = grab, touchArmed
				v.refresh()
			})
		case len(v.touchIDs) > 1 && v.touchState != touchIdle && v.touchState != touchScrolling:
			// A second finger is a pinch or a scroll of its own: the view gives
			// the one it followed up.
			v.touchState, v.touchGrab, v.touchDrag = touchScrolling, nil, nil
		}
		v.refresh()
	case ui.TouchMoved:
		if t.ID != v.touchFinger {
			return
		}
		switch v.touchState {
		case touchHeld:
			if touchMoved(t) {
				// It scrolls, as a finger does everywhere: the panel's wheel
				// and the page's chips leave it alone (view_tabs.go).
				v.touchState = touchScrolling
			}
		case touchArmed:
			if touchMoved(t) {
				v.touchState = touchDragging
				v.touchDrag = &touchDrag{x: t.X, y: t.Y, over: v.touchDropAt(v.touchGrab, t.X, t.Y)}
				v.markTouchDrop()
				v.refresh()
			}
		case touchDragging:
			v.touchDrag.x, v.touchDrag.y = t.X, t.Y
			v.touchDrag.over = v.touchDropAt(v.touchGrab, t.X, t.Y)
			v.markTouchDrop()
			v.refresh()
		}
	case ui.TouchEnded, ui.TouchCanceled:
		delete(v.touchIDs, t.ID)
		v.touchHolds = len(v.touchIDs) > 0
		if t.ID != v.touchFinger {
			if len(v.touchIDs) == 0 && v.touchState == touchScrolling {
				v.endTouch()
				v.refresh()
			}
			return
		}
		if t.Phase == ui.TouchEnded && v.touchState == touchDragging {
			v.dropTouchDrag(t.X, t.Y)
		}
		if len(v.touchIDs) > 0 {
			v.touchState, v.touchGrab, v.touchDrag = touchScrolling, nil, nil
		} else {
			v.endTouch()
		}
		v.refresh()
	}
}

// endTouch stops following the finger, without landing a drag: what it held goes
// back.
func (v *view) endTouch() {
	v.touchState, v.touchFinger = touchIdle, 0
	v.touchGrab, v.touchDrag = nil, nil
	v.markTouchDrop()
}

// touchMoved reports whether a finger has left where it landed, by more than a
// tap allows.
func touchMoved(t ui.Touch) bool {
	return math.Hypot(float64(t.X-t.StartX), float64(t.Y-t.StartY)) >= float64(touchSlop)
}

// touchGrabAt returns what a hold at x, y picks up, if there is something there:
// a page's chip, or an item's cell of the page shown. Empty cells have nothing to
// pick up.
func (v *view) touchGrabAt(x, y float32) *touchGrab {
	if guid := v.tabAt(x, y); guid != "" {
		return &touchGrab{kind: touchGrabChip, slot: -1, tab: guid}
	}
	tab := v.tab()
	if tab == nil {
		return nil
	}
	slot, ok := v.slotAt(tab, x, y)
	if !ok || tab.Slots[slot] == nil {
		return nil
	}
	return &touchGrab{kind: touchGrabItem, guid: *tab.Slots[slot], slot: slot, tab: tab.GUID}
}

// slotAt returns the slot of the page whose cell is at a point of the window, if
// a cell is: the cells are where the grid's geometry puts them (cellRect), which
// is how a hold and a drag find them, an element made this frame having no
// bounds of its own yet.
func (v *view) slotAt(tab *CategoryNode, x, y float32) (int, bool) {
	m := v.icons()
	pv := v.pageState(tab)
	cols := max(1, pv.gridCols)
	x0 := x - gridMargin[3]
	y0 := y - headerHeight - gridMargin[0] + pv.gridScroll.Y()
	if x0 < 0 || y0 < 0 {
		return 0, false
	}
	col := int(x0 / pv.track(m))
	if col >= cols {
		return 0, false
	}
	slot := int(y0/m.cellHeight)*cols + col
	if slot < 0 || slot >= len(tab.Slots) {
		return 0, false
	}
	return slot, true
}

// gridBox is where the page's grid is in the window: the content under the
// header bar, which the grid scrolls in.
func (v *view) gridBox() ui.Rect {
	if v.ctx == nil {
		return ui.Rect{}
	}
	size := v.ctx.Size().Peek()
	return ui.Rect{X: 0, Y: headerHeight, W: size.Width, H: max(0, size.Height-headerHeight)}
}

// touchDropAt returns where a drag at x, y would land. An item lands on a page's
// chip, which takes it to that page's end, on a cell of the page shown, which
// puts it before or after itself, or on the rest of the grid, which puts it at
// the end of the page. A page lands between chips, or at the strip's end.
func (v *view) touchDropAt(grab *touchGrab, x, y float32) touchDrop {
	if grab != nil && grab.kind == touchGrabChip {
		return v.touchChipDropAt(x, y)
	}
	if guid := v.tabAt(x, y); guid != "" {
		return touchDrop{tab: guid, slot: -1}
	}
	tab := v.tab()
	if tab == nil {
		return touchDrop{}
	}
	if slot, ok := v.slotAt(tab, x, y); ok {
		r := cellRect(v.pageState(tab), slot, v.icons())
		return touchDrop{tab: tab.GUID, slot: slot, after: x > r.X+r.W/2}
	}
	if g := v.gridBox(); g.W > 0 && x >= g.X && x < g.X+g.W && y >= g.Y && y < g.Y+g.H {
		return touchDrop{tab: tab.GUID, slot: max(0, len(tab.Slots)-1), after: true}
	}
	return touchDrop{}
}

// touchChipDropAt returns where a page's chip lands: the chip it comes before, or
// the last one's end. The chips are taken in the order of the pages, by their
// middles, so that the gaps between them, and the strip's empty end, take the
// page too.
func (v *view) touchChipDropAt(x, y float32) touchDrop {
	strip := v.navRect
	if strip.W == 0 || x < strip.X || x >= strip.X+strip.W || y < strip.Y || y >= strip.Y+strip.H {
		return touchDrop{}
	}
	last := ""
	for _, tab := range v.app.store.Categories {
		r, ok := v.tabRects[tab.GUID]
		if !ok || r.W == 0 {
			continue
		}
		if x < r.X+r.W/2 {
			return touchDrop{tab: tab.GUID, slot: -1}
		}
		last = tab.GUID
	}
	if last == "" {
		return touchDrop{}
	}
	return touchDrop{tab: last, slot: -1, after: true}
}

// dropTouchDrag lands what the finger dragged where it left it, as the mouse's
// drag does: an item reorders its page, moves to the cell of another, or to the
// end of the page whose chip it was dropped on; a page moves between chips.
func (v *view) dropTouchDrag(x, y float32) {
	grab := v.touchGrab
	if v.touchDrag == nil || grab == nil {
		return
	}
	over := v.touchDropAt(grab, x, y)
	v.touchGrab, v.touchDrag = nil, nil
	if over.tab == "" {
		return
	}
	if grab.kind == touchGrabChip {
		v.dropTouchChip(grab, over)
		return
	}
	if over.slot < 0 {
		if over.tab != grab.tab {
			guid, tabGUID := grab.guid, over.tab
			v.later(func() { v.moveItemToTab(guid, tabGUID, false) })
		}
		return
	}
	at := over.slot
	if over.after {
		at++
	}
	v.dropDragged(dragItem{guid: grab.guid, slot: grab.slot, tab: grab.tab}, v.app.tab(over.tab), at, false)
}

// dropTouchChip moves the page the finger dragged to before or after over's chip,
// as the mouse's drag of a chip does.
func (v *view) dropTouchChip(grab *touchGrab, over touchDrop) {
	tabs := v.app.store.Categories
	from, at := -1, -1
	for i := range tabs {
		switch tabs[i].GUID {
		case grab.tab:
			from = i
		case over.tab:
			at = i
		}
	}
	if from < 0 || at < 0 {
		return
	}
	if over.after {
		at++
	}
	to := dropTo(from, at, false)
	if to == from {
		return
	}
	v.later(func() { v.moveTab(from, to) })
}

// touchPreview draws the item a finger drags under the finger, so that what is
// held shows while the grid itself stays put.
func (v *view) touchPreview() {
	c := ui.Current()
	drag, grab := v.touchDrag, v.touchGrab
	if drag == nil || grab == nil {
		return
	}
	if grab.kind == touchGrabChip {
		v.touchChipPreview(grab, drag)
		return
	}
	item := v.app.item(grab.guid)
	if item == nil {
		return
	}
	p, m := v.pal, v.icons()
	size := c.Size().Get()
	left := min(max(drag.x-m.cellWidth/2, 4), max(4, size.Width-m.cellWidth-4))
	top := min(max(drag.y-m.cellHeight/2, 4), max(4, size.Height-m.cellHeight-4))
	ui.Overlay(func() {
		card := ui.Column().Style(
			s.Position(s.Absolute), s.Left(left), s.Top(top),
			s.Width(m.cellWidth), s.Height(m.cellHeight), s.Radius(10), s.Gap(cellGap),
			s.Align(s.Center), s.Justify(s.Start),
			s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.hairline),
			s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -6, Color: s.RGBA(0, 0, 0, 0.35)}),
		).IgnoreInput(true).AccessHidden(true)
		card.Children(func() {
			v.itemIcon(item, m.gridIcon, item.RunAsAdmin, v.app.isMissing(item.GUID)).
				Style(s.Margin(titleTop(m), 0, 0, 0))
			v.itemTitle(item.Name, m, p.text)
		})
	})
}

// touchChipPreview draws the page's chip a finger drags under the finger, the
// size of the chip it came from.
func (v *view) touchChipPreview(grab *touchGrab, drag *touchDrag) {
	c := ui.Current()
	tab := v.app.tab(grab.tab)
	if tab == nil {
		return
	}
	p := v.pal
	size := c.Size().Get()
	chipWidth, chipHeight := float32(96), float32(32)
	if r := v.tabRects[grab.tab]; r.W > 0 {
		chipWidth, chipHeight = r.W, r.H
	}
	left := min(max(drag.x-chipWidth/2, 4), max(4, size.Width-chipWidth-4))
	top := min(max(drag.y-chipHeight/2, 4), max(4, size.Height-chipHeight-4))
	ui.Overlay(func() {
		chip := ui.Row().Style(
			s.Position(s.Absolute), s.Left(left), s.Top(top),
			s.Width(chipWidth), s.Height(chipHeight), s.Padding(0, 12), s.Radius(7), s.Gap(4),
			s.Align(s.Center), s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.hairline),
			s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 20, Spread: -6, Color: s.RGBA(0, 0, 0, 0.35)}),
		).IgnoreInput(true).AccessHidden(true)
		chip.Children(func() {
			ui.Text(tab.Name).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text), s.SingleLine(true))
		})
	})
}
