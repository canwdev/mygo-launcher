package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The touch tests send what MyGo's Windows backend sends for a finger: the
// finger's own events (TouchDown, TouchMove, TouchUp), and for each move past
// the slop a precise scroll of what it moved, as the touch gesture makes of it.
// They do not use Tester.FingerDown: that turns on MyGo's touch handling for the
// whole test process, the way its phones have it, which a window on Windows
// does not.

// TestFingerScrollPansTheGrid 验证手指在页面上滑动滚动网格，不切换页面：MyGo 把
// 手指的滚动和触摸板的一样报成精确滚动，只有页面上的手指能区分二者。
func TestFingerScrollPansTheGrid(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	for i := 0; i < 60; i++ {
		app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("a"))
	}
	app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
	v.refresh()
	v.refresh()
	v.prefs.WheelPages = true
	v.refresh()
	v.refresh()
	tt.Frame()
	first := v.prefs.ActiveTab

	tt.Touch(1, ui.TouchBegan, ui.Point{X: 360, Y: 300})
	tt.Scroll(ui.Point{X: 360, Y: 300}, 0, 140)
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("a finger's scroll must not turn the page, got %q", v.prefs.ActiveTab)
	}
	if pv := v.pageState(v.tab()); pv.gridScroll.Y() == 0 {
		t.Fatalf("a finger's scroll must pan the grid, Y=%v MaxY=%v", pv.gridScroll.Y(), pv.gridScroll.MaxY())
	}

	tt.Touch(1, ui.TouchEnded, ui.Point{X: 360, Y: 160})
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("lifting the finger must not turn the page either, got %q", v.prefs.ActiveTab)
	}
}

// TestFingerScrollDoesNotTurnPagesWhenTheWheelDoesNot 验证关掉滚轮切页时手指的
// 滚动照旧滚动网格，而不是什么都不做。
func TestFingerScrollDoesNotTurnPagesWhenTheWheelDoesNot(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	for i := 0; i < 60; i++ {
		app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("a"))
	}
	app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
	v.refresh()
	v.refresh()
	v.prefs.WheelPages = false
	v.refresh()
	v.refresh()
	tt.Frame()
	first := v.prefs.ActiveTab

	tt.Touch(1, ui.TouchBegan, ui.Point{X: 360, Y: 300})
	tt.Scroll(ui.Point{X: 360, Y: 300}, 0, 100)
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("a finger's scroll must not turn the page, got %q", v.prefs.ActiveTab)
	}
	if pv := v.pageState(v.tab()); pv.gridScroll.Y() < 100 {
		t.Fatalf("a finger's scroll must pan the grid by what it moved, Y=%v", pv.gridScroll.Y())
	}
	tt.Touch(1, ui.TouchEnded, ui.Point{X: 360, Y: 200})
	tt.Frame()
}

// TestFingerScrollBeforeTheFrameSeesIt 验证手指刚落下、帧还没看见它时到来的第一次
// 滚动也不切页：平台把手指的移动和它滚动一起送来，帧稍后才建。
func TestFingerScrollBeforeTheFrameSeesIt(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
	v.refresh()
	v.refresh()
	v.prefs.WheelPages = true
	v.refresh()
	v.refresh()
	tt.Frame()
	first := v.prefs.ActiveTab

	tt.Touch(1, ui.TouchBegan, ui.Point{X: 360, Y: 300})
	v.touchHolds = false // what the frame before the scroll would have had
	if !v.wheelScroll(ui.ScrollEvent{DY: 400, Precise: true, X: 360, Y: 300}) {
		t.Fatal("a precise scroll is taken, its page turn waiting for the frame")
	}
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("a finger's scroll must not turn the page before the frame sees it either, got %q", v.prefs.ActiveTab)
	}
	tt.Touch(1, ui.TouchEnded, ui.Point{X: 360, Y: 300})
	tt.Frame()
}

// TestTouchpadTurnsPagesAfterAFingerLeaves 验证手指离开后触摸板照旧切页。
func TestTouchpadTurnsPagesAfterAFingerLeaves(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
	v.refresh()
	v.refresh()
	v.prefs.WheelPages = true
	v.refresh()
	v.refresh()
	tt.Frame()

	tt.Touch(1, ui.TouchBegan, ui.Point{X: 360, Y: 300})
	tt.Touch(1, ui.TouchEnded, ui.Point{X: 360, Y: 300})
	tt.Frame()

	tt.Scroll(ui.Point{X: 360, Y: 300}, 0, 140)
	tt.Frame()
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("a touchpad must turn pages once no finger is on the page, got %q", v.prefs.ActiveTab)
	}
}

// TestFingerOnChipKeepsThePage 验证手指停在页面胶囊上不会像指针悬停那样切页：
// 手指没有悬停，停在那里是长按的开始。
func TestFingerOnChipKeepsThePage(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	first := app.store.Categories[0].GUID
	app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
	v.refresh()
	tt.Frame()
	chip := v.tabRects["second"]
	x, y := chip.X+chip.W/2, chip.Y+chip.H/2

	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Frame()
	tt.Touch(1, ui.TouchBegan, ui.Point{X: x, Y: y})
	tt.Advance(2 * tabHoverDelay)
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("a finger resting on a chip must not show its page, got %q", v.prefs.ActiveTab)
	}

	// The pointer's hover works again once the finger is gone.
	tt.Touch(1, ui.TouchEnded, ui.Point{X: x, Y: y})
	tt.Advance(tabHoverDelay)
	tt.Frame()
	if v.prefs.ActiveTab != "second" {
		t.Fatalf("the pointer's hover must show the page again, got %q", v.prefs.ActiveTab)
	}
}

// TestFingerHoldDragsAnItem 验证按住条目半秒再移动就是拖拽：落到另一个条目的右半边
// 排到它后面，网格本身不跟着滚。
func TestFingerHoldDragsAnItem(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	// A grid taller than its view, so that a scroll under the drag would show.
	for i := 0; i < 60; i++ {
		app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("b"))
	}
	cells := touchCells(t, tt, "Alpha", "Beta")
	alpha, beta := cells[0], cells[1]

	tt.Touch(1, ui.TouchBegan, ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	holdFinger(tt)
	if v.touchState != touchArmed {
		t.Fatalf("a hold on an item must arm the drag, state %v", v.touchState)
	}

	x, y := beta.X+beta.W*0.9, beta.Y+beta.H/2
	tt.Touch(1, ui.TouchMoved, ui.Point{X: x, Y: y})
	tt.Scroll(ui.Point{X: x, Y: y}, 0, 30) // the platform's precise scroll of the finger's move
	tt.Frame()
	if v.touchDrag == nil {
		t.Fatal("moving an armed finger must drag the item")
	}
	if got := v.touchDrag.over; got.tab != app.store.Categories[0].GUID || got.slot != 1 || !got.after {
		t.Fatalf("the drag aims at %+v, want after Beta", got)
	}
	if pv := v.pageState(&app.store.Categories[0]); pv.gridScroll.Y() != 0 {
		t.Fatalf("the grid must not scroll under a dragged item, Y=%v", pv.gridScroll.Y())
	}

	tt.Touch(1, ui.TouchEnded, ui.Point{X: x, Y: y})
	tt.Frame()
	if got := tabSlots(app, 0); len(got) != 62 || got[0] != "b" || got[1] != "a" {
		t.Fatalf("slots = %v, want Alpha moved after Beta", got)
	}
	if v.touchState != touchIdle || v.touchGrab != nil || v.touchDrag != nil {
		t.Fatalf("the drag must end with the finger, state %v", v.touchState)
	}
}

// TestFingerHoldLiftKeepsTheItem 验证按住后松手不拖动任何东西：那一次松手是 MyGo
// 的右键，菜单由它打开（测试模拟不了平台补发的那次按下和抬起）。
func TestFingerHoldLiftKeepsTheItem(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	tt.Frame()
	alpha := touchCells(t, tt, "Alpha", "Beta")[0]

	tt.Touch(1, ui.TouchBegan, ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	holdFinger(tt)
	if v.touchState != touchArmed {
		t.Fatalf("a hold on an item must arm the drag, state %v", v.touchState)
	}
	tt.Touch(1, ui.TouchEnded, ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	tt.Frame()
	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("slots = %v, want them as they were", got)
	}
	if v.touchState != touchIdle {
		t.Fatalf("the hold must end with the finger, state %v", v.touchState)
	}
}

// TestFingerQuickMoveScrollsInsteadOfDragging 验证手指没有按住就滑走是滚动，不是
// 拖拽：MyGo 的触摸手势这时已经把移动当成了滚动。
func TestFingerQuickMoveScrollsInsteadOfDragging(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	for i := 0; i < 60; i++ {
		app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("a"))
	}
	v.refresh()
	tt.Frame()
	alpha := touchCells(t, tt, "Alpha", "Beta")[0]
	cx, cy := alpha.X+alpha.W/2, alpha.Y+alpha.H/2

	tt.Touch(1, ui.TouchBegan, ui.Point{X: cx, Y: cy})
	tt.Touch(1, ui.TouchMoved, ui.Point{X: cx, Y: cy - 60})
	tt.Scroll(ui.Point{X: cx, Y: cy}, 0, 60)
	tt.Frame()
	if v.touchState != touchScrolling || v.touchGrab != nil || v.touchDrag != nil {
		t.Fatalf("a finger that moves at once scrolls, state %v", v.touchState)
	}
	if pv := v.pageState(v.tab()); pv.gridScroll.Y() == 0 {
		t.Fatal("the finger's scroll must pan the grid")
	}
	if got := tabSlots(app, 0); len(got) != 62 || got[0] != "a" {
		t.Fatalf("slots = %v, want them unmoved", got)
	}
}

// TestFingerDragsAnItemToAnotherPage 验证把条目拖到另一个页面的胶囊上，它就落到
// 那个页面的末尾。
func TestFingerDragsAnItemToAnotherPage(t *testing.T) {
	app, v, tt := newTestView(t, 900, 460)
	app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
	v.refresh()
	v.refresh()
	tt.Frame()
	tt.Frame() // a chip's rect is the previous frame's
	alpha := touchCells(t, tt, "Alpha", "Beta")[0]
	second, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no Second tab")
	}

	tt.Touch(1, ui.TouchBegan, ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	holdFinger(tt)
	x, y := second.X+second.W/2, second.Y+second.H/2
	tt.Touch(1, ui.TouchMoved, ui.Point{X: x, Y: y})
	tt.Frame()
	if v.touchDrag == nil || v.touchDrag.over.tab != "second" || v.touchDrag.over.slot != -1 {
		t.Fatalf("the drag aims at %+v, want the Second tab", v.touchDrag)
	}

	tt.Touch(1, ui.TouchEnded, ui.Point{X: x, Y: y})
	tt.Frame()
	if got := tabSlots(app, 1); len(got) != 1 || got[0] != "a" {
		t.Fatalf("second tab = %v, want Alpha moved there", got)
	}
	if got := tabSlots(app, 0); len(got) != 1 || got[0] != "b" {
		t.Fatalf("first tab = %v, want Beta alone", got)
	}
}

// TestFingerDragCancelDropsNothing 验证被系统接管的拖拽什么都不落下。
func TestFingerDragCancelDropsNothing(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	tt.Frame()
	cells := touchCells(t, tt, "Alpha", "Beta")
	alpha, beta := cells[0], cells[1]

	tt.Touch(1, ui.TouchBegan, ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	holdFinger(tt)
	x, y := beta.X+beta.W*0.9, beta.Y+beta.H/2
	tt.Touch(1, ui.TouchMoved, ui.Point{X: x, Y: y})
	tt.Frame()
	if v.touchDrag == nil {
		t.Fatal("moving an armed finger must drag the item")
	}
	// The system takes the finger: a TouchCanceled for the one followed, which
	// is what the platform sends a window that hears fingers.
	tt.Touch(1, ui.TouchCanceled, ui.Point{X: x, Y: y})
	tt.Frame()
	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("slots = %v, want them as they were", got)
	}
	if v.touchState != touchIdle {
		t.Fatalf("the canceled drag must end, state %v", v.touchState)
	}
}

// holdFinger rests the finger longer than the hold, a frame at a time: a still
// finger sends no event, and the frames that could see the hold elapse come from
// After, which the Tester's clock only reaches as Advance runs.
func holdFinger(tt *ui.Tester) {
	// The hold is timed from where the finger landed, so the clock moves past
	// it and the callback that arms the drag runs.
	tt.Advance(touchHold + 100*time.Millisecond)
	tt.Frame()
}

// touchCells returns where the cells of two items are, as the grid saw them in
// the frame before: an element's box is the previous frame's.
func touchCells(t *testing.T, tt *ui.Tester, names ...string) []ui.Rect {
	t.Helper()
	tt.Frame()
	rects := make([]ui.Rect, len(names))
	for i, name := range names {
		// The name is centered in its cell, so the text's box is the cell's
		// middle: a point on it is a point on the cell.
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no %s cell", name)
		}
		rects[i] = r
	}
	return rects
}

// TestFingerHoldDragsAPage 验证按住页面胶囊半秒再移动会拖动它：落到另一个胶囊的
// 左半边就排到它前面，条目跟着自己的页面走，显示中的页面不变。
func TestFingerHoldDragsAPage(t *testing.T) {
	app, v, tt := newTestView(t, 900, 460)
	first := app.store.Categories[0].GUID
	app.store.Categories = append(app.store.Categories,
		CategoryNode{GUID: "second", Name: "Second"},
		CategoryNode{GUID: "third", Name: "Third"},
	)
	v.refresh()
	tt.Frame()
	third, ok := tt.Find("Third")
	if !ok {
		t.Fatal("no Third chip")
	}
	defaultChip, ok := tt.Find("Default")
	if !ok {
		t.Fatal("no Default chip")
	}

	tt.Touch(1, ui.TouchBegan, ui.Point{X: third.X + third.W/2, Y: third.Y + third.H/2})
	holdFinger(tt)
	if v.touchGrab == nil || v.touchGrab.kind != touchGrabChip || v.touchGrab.tab != "third" {
		t.Fatalf("a hold on a chip must pick the page up, grab %+v", v.touchGrab)
	}

	x, y := defaultChip.X+2, defaultChip.Y+defaultChip.H/2
	tt.Touch(1, ui.TouchMoved, ui.Point{X: x, Y: y})
	tt.Frame()
	if v.touchDrag == nil || v.touchDrag.over.tab != first || v.touchDrag.over.after {
		t.Fatalf("the drag aims at %+v, want before the first page", v.touchDrag)
	}
	tt.Touch(1, ui.TouchEnded, ui.Point{X: x, Y: y})
	tt.Frame()
	if got := categoryGUIDs(app); len(got) != 3 || got[0] != "third" || got[1] != first || got[2] != "second" {
		t.Fatalf("pages = %v, want Third moved before the first", got)
	}
	if v.prefs.ActiveTab != first {
		t.Fatalf("the page shown must stay, got %q", v.prefs.ActiveTab)
	}
	if got := tabSlots(app, 0); len(got) != 0 {
		t.Fatalf("Third's page = %v, want it empty", got)
	}
	if got := tabSlots(app, 1); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("the first page's items = %v, want them with their page", got)
	}
}

// TestFingerDragsAPageToTheStripEnd 验证拖到胶囊条末尾的空白处，页面就排到最后。
func TestFingerDragsAPageToTheStripEnd(t *testing.T) {
	app, v, tt := newTestView(t, 900, 460)
	first := app.store.Categories[0].GUID
	app.store.Categories = append(app.store.Categories,
		CategoryNode{GUID: "second", Name: "Second"},
		CategoryNode{GUID: "third", Name: "Third"},
	)
	v.refresh()
	tt.Frame()
	chip, ok := tt.Find("Default")
	if !ok {
		t.Fatal("no Default chip")
	}

	tt.Touch(1, ui.TouchBegan, ui.Point{X: chip.X + chip.W/2, Y: chip.Y + chip.H/2})
	holdFinger(tt)
	strip := v.navRect
	x, y := strip.X+strip.W-6, strip.Y+strip.H/2
	tt.Touch(1, ui.TouchMoved, ui.Point{X: x, Y: y})
	tt.Frame()
	if v.touchDrag == nil || v.touchDrag.over.tab != "third" || !v.touchDrag.over.after {
		t.Fatalf("the drag aims at %+v, want the end of the strip", v.touchDrag)
	}
	tt.Touch(1, ui.TouchEnded, ui.Point{X: x, Y: y})
	tt.Frame()
	if got := categoryGUIDs(app); len(got) != 3 || got[0] != "second" || got[1] != "third" || got[2] != first {
		t.Fatalf("pages = %v, want the first moved to the end", got)
	}
}

// TestFingerHoldLiftOnAChipKeepsThePages 验证按住胶囊后松手不改变顺序：那一次松手
// 是平台的右键菜单。
func TestFingerHoldLiftOnAChipKeepsThePages(t *testing.T) {
	app, v, tt := newTestView(t, 900, 460)
	app.store.Categories = append(app.store.Categories, CategoryNode{GUID: "second", Name: "Second"})
	v.refresh()
	v.refresh()
	tt.Frame()
	tt.Frame()
	chip, ok := tt.Find("Second")
	if !ok {
		t.Fatal("no Second chip")
	}

	tt.Touch(1, ui.TouchBegan, ui.Point{X: chip.X + chip.W/2, Y: chip.Y + chip.H/2})
	holdFinger(tt)
	if v.touchState != touchArmed {
		t.Fatalf("a hold on a chip must arm its drag, state %v", v.touchState)
	}
	tt.Touch(1, ui.TouchEnded, ui.Point{X: chip.X + chip.W/2, Y: chip.Y + chip.H/2})
	tt.Frame()
	if got := categoryGUIDs(app); len(got) != 2 || got[0] == "second" {
		t.Fatalf("pages = %v, want them as they were", got)
	}
	if v.touchState != touchIdle {
		t.Fatalf("the hold must end with the finger, state %v", v.touchState)
	}
}

// categoryGUIDs returns the pages' guids in order.
func categoryGUIDs(app *App) []string {
	out := make([]string, 0, len(app.store.Categories))
	for _, tab := range app.store.Categories {
		out = append(out, tab.GUID)
	}
	return out
}

// TestFingerDragAsksForNoBuild 验证按住拖一格整个过程不要求重建：手势只写信号，结构版本
// 不动——这是 B0 表里 BenchmarkTouchMove 要量的那件事（松手改的是 store，那时才该重建）。
func TestFingerDragAsksForNoBuild(t *testing.T) {
	_, v, tt := newTestView(t, 720, 460)
	tt.Frame()
	cells := touchCells(t, tt, "Alpha", "Beta")
	alpha, beta := cells[0], cells[1]

	tt.Touch(1, ui.TouchBegan, ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	holdFinger(tt)
	rev := v.structRev.Peek()

	x, y := beta.X+beta.W*0.9, beta.Y+beta.H/2
	tt.Touch(1, ui.TouchMoved, ui.Point{X: x, Y: y})
	tt.Frame()
	tt.Touch(1, ui.TouchMoved, ui.Point{X: x + 6, Y: y})
	tt.Frame()
	if got := v.structRev.Peek(); got != rev {
		t.Fatalf("dragging with a finger must ask for no build, the structure went %d → %d", rev, got)
	}
	if v.touchDrag == nil || v.touchDrag.over.slot != 1 {
		t.Fatalf("the finger must be dragging over Beta, %+v", v.touchDrag)
	}
}
