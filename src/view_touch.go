package main

import (
	"math"
	"time"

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
	// touchHoldPoll is how often a frame comes while a finger rests, to see the
	// hold elapse: a still finger sends no event of its own.
	touchHoldPoll = 50 * time.Millisecond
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

// touchWatching reports whether the view follows a finger, and so keeps where
// the cells are for what a hold picks up and a drag drops on.
func (v *view) touchWatching() bool {
	return v.touchState == touchHeld || v.touchState == touchArmed || v.touchState == touchDragging
}

// noteTouchCell keeps where a cell of the page shown was, for the finger that
// holds an item there and the one that drags another over it.
func (v *view) noteTouchCell(slot int, cell ui.Element) {
	if !v.touchWatching() {
		return
	}
	if v.touchCells == nil {
		v.touchCells = map[int]ui.Rect{}
	}
	v.touchCells[slot] = cell.Bounds()
}

// touchSource reports whether the item at slot of tabGUID is the one a hold
// picked up, which is drawn as lifted while it is held and dragged.
func (v *view) touchSource(tabGUID string, slot int) bool {
	grab := v.touchGrab
	return grab != nil && grab.kind == touchGrabItem && grab.tab == tabGUID && grab.slot == slot
}

// touchChipSource reports whether the chip of guid is the page a hold picked up.
func (v *view) touchChipSource(guid string) bool {
	grab := v.touchGrab
	return grab != nil && grab.kind == touchGrabChip && grab.tab == guid
}

// touchChipDragging reports whether a finger drags a page's chip.
func (v *view) touchChipDragging() bool {
	return v.touchGrab != nil && v.touchGrab.kind == touchGrabChip && v.touchDrag != nil
}

// trackTouches reads the fingers on the page: whether one rests there, for the
// wheel and the chips' hover, and the hold, drag and drop of the one the view
// follows.
func (v *view) trackTouches(c *ui.Context, page ui.Element) {
	v.touchHolds = false
	var mine, first ui.Touch
	var hasMine, hasFirst, lifted, canceled bool
	down := 0
	for _, touch := range page.Touches() {
		if touch.Phase >= ui.TouchEnded {
			if touch.ID == v.touchFinger {
				mine, hasMine = touch, true
				lifted, canceled = true, touch.Phase == ui.TouchCanceled
			}
			continue
		}
		down++
		if !hasFirst {
			first, hasFirst = touch, true
		}
		if touch.ID == v.touchFinger {
			mine, hasMine = touch, true
		}
	}
	v.touchHolds = down > 0

	switch v.touchState {
	case touchScrolling:
		// MyGo scrolls or pinches what the view gave up; it follows a finger
		// again once they all lift.
		if down == 0 {
			v.endTouch()
		}
		return
	case touchIdle:
		if down != 1 {
			return
		}
		v.touchState, v.touchFinger = touchHeld, first.ID
		v.touchStart = c.Now()
		v.touchGrab, v.touchDrag = nil, nil
		return
	}

	// The finger followed: lifted, taken away, or joined by another, which is a
	// pinch or a scroll of its own.
	if lifted || !hasMine || down != 1 {
		if lifted && !canceled && v.touchState == touchDragging {
			v.dropTouchDrag(mine.X, mine.Y)
		}
		if down > 0 {
			v.touchState, v.touchGrab, v.touchDrag = touchScrolling, nil, nil
		} else {
			v.endTouch()
		}
		return
	}

	switch v.touchState {
	case touchHeld:
		if touchMoved(mine) {
			// It scrolls, as a finger does everywhere: the panel's wheel and the
			// page's chips leave it alone (view_tabs.go).
			v.touchState = touchScrolling
			return
		}
		if c.Now().Sub(v.touchStart) < touchHold {
			c.After(touchHoldPoll)
			return
		}
		grab := v.touchGrabAt(mine.StartX, mine.StartY)
		if grab == nil {
			// Nothing to pick up: a hold on the page itself is just a hold, and
			// a move scrolls.
			v.touchState = touchScrolling
			return
		}
		v.touchGrab, v.touchState = grab, touchArmed
	case touchArmed:
		if touchMoved(mine) {
			v.touchState = touchDragging
			v.touchDrag = &touchDrag{x: mine.X, y: mine.Y, over: v.touchDropAt(v.touchGrab, mine.X, mine.Y)}
		}
	case touchDragging:
		v.touchDrag.x, v.touchDrag.y = mine.X, mine.Y
		v.touchDrag.over = v.touchDropAt(v.touchGrab, mine.X, mine.Y)
	}
}

// endTouch stops following the finger, without landing a drag: what it held goes
// back.
func (v *view) endTouch() {
	v.touchState, v.touchFinger = touchIdle, 0
	v.touchGrab, v.touchDrag = nil, nil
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
	for slot, r := range v.touchCells {
		if slot < 0 || slot >= len(tab.Slots) || tab.Slots[slot] == nil {
			continue
		}
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return &touchGrab{kind: touchGrabItem, guid: *tab.Slots[slot], slot: slot, tab: tab.GUID}
		}
	}
	return nil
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
	for slot, r := range v.touchCells {
		if slot < 0 || slot >= len(tab.Slots) {
			continue
		}
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return touchDrop{tab: tab.GUID, slot: slot, after: x > r.X+r.W/2}
		}
	}
	if g := v.touchGrid; g.W > 0 && x >= g.X && x < g.X+g.W && y >= g.Y && y < g.Y+g.H {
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
func (v *view) touchPreview(c *ui.Context) {
	drag, grab := v.touchDrag, v.touchGrab
	if drag == nil || grab == nil {
		return
	}
	if grab.kind == touchGrabChip {
		v.touchChipPreview(c, grab, drag)
		return
	}
	item := v.app.item(grab.guid)
	if item == nil {
		return
	}
	p, m := v.pal, v.icons()
	width, height := c.Size()
	left := min(max(drag.x-m.cellWidth/2, 4), max(4, width-m.cellWidth-4))
	top := min(max(drag.y-m.cellHeight/2, 4), max(4, height-m.cellHeight-4))
	ui.Overlay(c, func() {
		card := ui.Column(c).Absolute().Left(left).Top(top).
			Width(m.cellWidth).Height(m.cellHeight).Radius(10).Gap(cellGap).
			AlignItems(ui.Center).Justify(ui.Start).
			Background(p.bg).Border(1, p.hairline).
			Shadow(0, 10, 26, -6, ui.RGBA(0, 0, 0, 0.35)).
			IgnoreInput(true).AccessHidden(true)
		card.Children(func() {
			v.itemIcon(c, item, m.gridIcon, item.RunAsAdmin, v.app.isMissing(item.GUID)).
				Margin(titleTop(m), 0, 0, 0)
			v.itemTitle(c, item.Name, m, p.text)
		})
	})
}

// touchChipPreview draws the page's chip a finger drags under the finger, the
// size of the chip it came from.
func (v *view) touchChipPreview(c *ui.Context, grab *touchGrab, drag *touchDrag) {
	tab := v.app.tab(grab.tab)
	if tab == nil {
		return
	}
	p := v.pal
	width, height := c.Size()
	chipWidth, chipHeight := float32(96), float32(32)
	if r := v.tabRects[grab.tab]; r.W > 0 {
		chipWidth, chipHeight = r.W, r.H
	}
	left := min(max(drag.x-chipWidth/2, 4), max(4, width-chipWidth-4))
	top := min(max(drag.y-chipHeight/2, 4), max(4, height-chipHeight-4))
	ui.Overlay(c, func() {
		chip := ui.Row(c).Absolute().Left(left).Top(top).
			Width(chipWidth).Height(chipHeight).Padding(0, 12).Radius(7).Gap(4).
			AlignItems(ui.Center).
			Background(p.bg).Border(1, p.hairline).
			Shadow(0, 8, 20, -6, ui.RGBA(0, 0, 0, 0.35)).
			IgnoreInput(true).AccessHidden(true)
		chip.Children(func() {
			ui.Text(c, tab.Name).FontSize(13).FontWeight(600).TextColor(p.text).SingleLine()
		})
	})
}
