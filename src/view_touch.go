package main

import "github.com/egoist/mygo/ui"

// onTouch tracks the fingers resting on a page, for the wheel and the chips'
// hover: a finger on the page keeps a precise scroll from turning pages, and a
// finger resting on a chip does not open its page. Drags of items and pages
// are MyGo's own Drag, fed by the Touch:true pointer events its Windows backend
// sends for every finger; MyGo's touch engine handles the long press that picks
// a Drag source up, the copy under the finger and the drop, the same path the
// mouse takes (docs/TOUCH.md).
func (v *view) onTouch(t ui.Touch) {
	if v.touchIDs == nil {
		v.touchIDs = map[uint64]bool{}
	}
	switch t.Phase {
	case ui.TouchBegan:
		v.touchIDs[t.ID] = true
		v.touchHolds = true
	case ui.TouchEnded, ui.TouchCanceled:
		delete(v.touchIDs, t.ID)
		v.touchHolds = len(v.touchIDs) > 0
		if !v.touchHolds {
			v.restOnChipAgain()
		}
	}
}
