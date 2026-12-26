package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The touch tests send what MyGo's Windows backend sends for a finger: the raw
// TouchDown/Move/Up events for OnTouch, and the Touch: true pointer events of
// MyGo's touch engine (FingerDown/Move/Up/Cancel) for taps, panning, long
// press, scrolling with inertia and drags (docs/TOUCH.md). A real finger sends
// both sets, in that order; fingerDown and friends do the same.

// fingerDown puts a finger on the window at p: the raw touch event first, then
// MyGo's pointer events and the frame that follows them.
func fingerDown(tt *ui.Tester, p ui.Point) {
	tt.Touch(1, ui.TouchBegan, p)
	tt.FingerDown(p)
}

// fingerMove moves the finger to p and draws the frame.
func fingerMove(tt *ui.Tester, p ui.Point) {
	tt.Touch(1, ui.TouchMoved, p)
	tt.FingerMove(p)
	tt.Frame()
}

// fingerUp lifts the finger at p, as the platform does after the raw event.
func fingerUp(tt *ui.Tester, p ui.Point) {
	tt.Touch(1, ui.TouchEnded, p)
	tt.FingerUp(p)
}

// fingerCancel takes the finger away: the raw cancel and the system's cancel
// of the press.
func fingerCancel(tt *ui.Tester, p ui.Point) {
	tt.Touch(1, ui.TouchCanceled, p)
	tt.FingerCancel()
}

// TestFingerScrollPansTheGrid 验证手指在页面上滑动滚动网格，不切换页面：
// MyGo 的触摸引擎把手势当成滚动，启动器的滚轮切页不插手。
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

	fingerDown(tt, ui.Point{X: 360, Y: 300})
	fingerMove(tt, ui.Point{X: 360, Y: 240})
	fingerMove(tt, ui.Point{X: 360, Y: 160})
	if v.prefs.ActiveTab != first {
		t.Fatalf("a finger's move must not turn the page, got %q", v.prefs.ActiveTab)
	}
	if pv := v.pageState(v.tab()); pv.gridScroll.Y() == 0 {
		t.Fatalf("a finger's move must pan the grid, Y=%v MaxY=%v", pv.gridScroll.Y(), pv.gridScroll.MaxY())
	}

	fingerUp(tt, ui.Point{X: 360, Y: 160})
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("lifting the finger must not turn the page either, got %q", v.prefs.ActiveTab)
	}
}

// TestFingerScrollDoesNotTurnPagesWhenTheWheelDoesNot 验证关掉滚轮切页时手指的
// 滑动照旧滚动网格，而不是什么都不做。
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

	fingerDown(tt, ui.Point{X: 360, Y: 300})
	fingerMove(tt, ui.Point{X: 360, Y: 250})
	fingerMove(tt, ui.Point{X: 360, Y: 200})
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("a finger's move must not turn the page, got %q", v.prefs.ActiveTab)
	}
	if pv := v.pageState(v.tab()); pv.gridScroll.Y() == 0 {
		t.Fatalf("a finger's move must pan the grid, Y=%v", pv.gridScroll.Y())
	}
	fingerUp(tt, ui.Point{X: 360, Y: 200})
	tt.Frame()
}

// TestFingerScrollBeforeTheFrameSeesIt 验证手指落下后、帧还没跑时到来的精确滚动
// 也不切页：手指的点按和滚动由 MyGo 的触摸引擎处理，启动器只看 touchIDs 兜底。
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
	v.touchHolds = false // what a frame that has not seen the raw touch yet would have
	if !v.wheelScroll(ui.ScrollEvent{DY: 400, Precise: true, X: 360, Y: 300}) {
		t.Fatal("a precise scroll is taken, its page turn waiting for the finger")
	}
	tt.Frame()
	if v.prefs.ActiveTab != first {
		t.Fatalf("a precise scroll while a finger rests must not turn the page, got %q", v.prefs.ActiveTab)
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
	for tt.Animating() {
		tt.Frame()
	}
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
// 排到它后面，网格本身不跟着滚。拖动走 MyGo 的 Drag，和鼠标同一条路。
func TestFingerHoldDragsAnItem(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	// A grid taller than its view, so that a scroll under the drag would show.
	for i := 0; i < 60; i++ {
		app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("b"))
	}
	cells := touchCells(t, tt, "Alpha", "Beta")
	alpha, beta := cells[0], cells[1]
	tab := app.store.Categories[0].GUID

	fingerDown(tt, ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	holdFinger(tt)

	x, y := beta.X+beta.W*0.9, beta.Y+beta.H/2
	fingerMove(tt, ui.Point{X: x, Y: y})
	tt.Frame()
	if got := v.dragSource.Peek(); got != (cellRef{tab: tab, slot: 0}) {
		t.Fatalf("a held item moved must drag, source %+v", got)
	}
	if got := v.dragMark.Peek(); got.cell != (cellRef{tab: tab, slot: 1}) || !got.after {
		t.Fatalf("the drag aims at %+v, want after Beta", got)
	}
	if pv := v.pageState(&app.store.Categories[0]); pv.gridScroll.Y() != 0 {
		t.Fatalf("the grid must not scroll under a dragged item, Y=%v", pv.gridScroll.Y())
	}

	fingerUp(tt, ui.Point{X: x, Y: y})
	tt.Frame()
	if got := tabSlots(app, 0); len(got) != 62 || got[0] != "b" || got[1] != "a" {
		t.Fatalf("slots = %v, want Alpha moved after Beta", got)
	}
	if v.dragSource.Peek().ok() || v.dragMark.Peek().cell.ok() {
		t.Fatalf("the drag must end with the finger: source %+v mark %+v", v.dragSource.Peek(), v.dragMark.Peek())
	}
}

// TestFingerHoldLiftKeepsTheItem 验证按住后松手不拖动任何东西：MyGo 把这次长按
// 当成右键，在松手时打开菜单。
func TestFingerHoldLiftKeepsTheItem(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	tt.Frame()
	alpha := touchCells(t, tt, "Alpha", "Beta")[0]
	at := ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2}

	fingerDown(tt, at)
	holdFinger(tt)
	if v.dragSource.Peek().ok() {
		t.Fatalf("a hold alone must not start a drag, source %+v", v.dragSource.Peek())
	}
	fingerUp(tt, at)
	tt.Frame()
	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("slots = %v, want them as they were", got)
	}
	if len(tt.Menu()) == 0 {
		t.Fatal("holding an item and letting go must open its menu")
	}
	tt.CloseMenu()
	if v.dragSource.Peek().ok() || v.dragMark.Peek().cell.ok() {
		t.Fatalf("the hold must leave no drag behind: source %+v mark %+v", v.dragSource.Peek(), v.dragMark.Peek())
	}
}

// TestFingerQuickMoveScrollsInsteadOfDragging 验证手指没有按住就滑走是滚动，不是
// 拖拽：MyGo 的触摸引擎这时把它当滚动。
func TestFingerQuickMoveScrollsInsteadOfDragging(t *testing.T) {
	app, v, tt := newTestView(t, 720, 460)
	for i := 0; i < 60; i++ {
		app.store.Categories[0].Slots = append(app.store.Categories[0].Slots, ptrString("a"))
	}
	v.refresh()
	tt.Frame()
	alpha := touchCells(t, tt, "Alpha", "Beta")[0]
	cx, cy := alpha.X+alpha.W/2, alpha.Y+alpha.H/2

	fingerDown(tt, ui.Point{X: cx, Y: cy})
	fingerMove(tt, ui.Point{X: cx, Y: cy - 60})
	fingerMove(tt, ui.Point{X: cx, Y: cy - 120})
	tt.Frame()
	if pv := v.pageState(v.tab()); pv.gridScroll.Y() == 0 {
		t.Fatal("the finger's move must pan the grid")
	}
	if got := tabSlots(app, 0); len(got) != 62 || got[0] != "a" {
		t.Fatalf("slots = %v, want them unmoved", got)
	}
	if v.dragSource.Peek().ok() || v.dragMark.Peek().cell.ok() {
		t.Fatalf("a quick move must not drag anything: source %+v mark %+v", v.dragSource.Peek(), v.dragMark.Peek())
	}
	fingerUp(tt, ui.Point{X: cx, Y: cy - 120})
	tt.Frame()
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

	fingerDown(tt, ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	holdFinger(tt)
	x, y := second.X+second.W/2, second.Y+second.H/2
	fingerMove(tt, ui.Point{X: x, Y: y})
	tt.Frame()
	if v.chipOver.Peek() != "second" {
		t.Fatalf("the drag aims at chip %q, want second", v.chipOver.Peek())
	}

	fingerUp(tt, ui.Point{X: x, Y: y})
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

	fingerDown(tt, ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	holdFinger(tt)
	x, y := beta.X+beta.W*0.9, beta.Y+beta.H/2
	fingerMove(tt, ui.Point{X: x, Y: y})
	tt.Frame()
	if !v.dragSource.Peek().ok() {
		t.Fatal("moving a held finger must start a drag")
	}
	// The system takes the finger: the raw cancel and the cancel of the press.
	fingerCancel(tt, ui.Point{X: x, Y: y})
	tt.CancelPress()
	tt.Frame()
	if got := tabSlots(app, 0); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("slots = %v, want them as they were", got)
	}
	if v.dragSource.Peek().ok() || v.dragMark.Peek().cell.ok() {
		t.Fatalf("the canceled drag must end: source %+v mark %+v", v.dragSource.Peek(), v.dragMark.Peek())
	}
}

// holdFinger rests the finger longer than the hold, a frame at a time: a still
// finger sends no event, and the frames that could see the hold elapse come from
// the timer MyGo armed, which the Tester's clock only reaches as Advance runs.
func holdFinger(tt *ui.Tester) {
	tt.Advance(600 * time.Millisecond)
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

	fingerDown(tt, ui.Point{X: third.X + third.W/2, Y: third.Y + third.H/2})
	holdFinger(tt)

	x, y := defaultChip.X+2, defaultChip.Y+defaultChip.H/2
	fingerMove(tt, ui.Point{X: x, Y: y})
	tt.Frame()
	if v.chipDragging.Peek() != "third" {
		t.Fatalf("the dragged page must be third, got %q", v.chipDragging.Peek())
	}
	if got := v.dragMark.Peek(); got.cell != (cellRef{tab: first, slot: -1}) || got.after {
		t.Fatalf("the drag aims at %+v, want before the first page", got)
	}
	fingerUp(tt, ui.Point{X: x, Y: y})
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

	fingerDown(tt, ui.Point{X: chip.X + chip.W/2, Y: chip.Y + chip.H/2})
	holdFinger(tt)
	strip := v.navRect
	x, y := strip.X+strip.W-6, strip.Y+strip.H/2
	fingerMove(tt, ui.Point{X: x, Y: y})
	tt.Frame()
	if got := v.dragMark.Peek(); got.cell != (cellRef{tab: "third", slot: -1}) || !got.after {
		t.Fatalf("the drag aims at %+v, want the end of the strip", got)
	}
	fingerUp(tt, ui.Point{X: x, Y: y})
	tt.Frame()
	if got := categoryGUIDs(app); len(got) != 3 || got[0] != "second" || got[1] != "third" || got[2] != first {
		t.Fatalf("pages = %v, want the first moved to the end", got)
	}
}

// TestFingerHoldLiftOnAChipKeepsThePages 验证按住胶囊后松手不改变顺序：那一次松手
// 是打开的右键菜单。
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
	at := ui.Point{X: chip.X + chip.W/2, Y: chip.Y + chip.H/2}

	fingerDown(tt, at)
	holdFinger(tt)
	if v.chipDragging.Peek() != "" {
		t.Fatalf("a hold alone must not drag a page, got %q", v.chipDragging.Peek())
	}
	fingerUp(tt, at)
	tt.Frame()
	if got := categoryGUIDs(app); len(got) != 2 || got[0] == "second" {
		t.Fatalf("pages = %v, want them as they were", got)
	}
	if len(tt.Menu()) == 0 {
		t.Fatal("holding a chip and letting go must open its menu")
	}
	tt.CloseMenu()
	if v.chipDragging.Peek() != "" {
		t.Fatalf("the hold must leave no dragged page behind, got %q", v.chipDragging.Peek())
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
	app, v, tt := newTestView(t, 720, 460)
	tt.Frame()
	cells := touchCells(t, tt, "Alpha", "Beta")
	alpha, beta := cells[0], cells[1]
	tab := app.store.Categories[0].GUID

	fingerDown(tt, ui.Point{X: alpha.X + alpha.W/2, Y: alpha.Y + alpha.H/2})
	holdFinger(tt)
	rev := v.structRev.Peek()

	x, y := beta.X+beta.W*0.9, beta.Y+beta.H/2
	fingerMove(tt, ui.Point{X: x, Y: y})
	tt.Frame()
	fingerMove(tt, ui.Point{X: x + 6, Y: y})
	tt.Frame()
	if got := v.structRev.Peek(); got != rev {
		t.Fatalf("dragging with a finger must ask for no build, the structure went %d → %d", rev, got)
	}
	if got := v.dragMark.Peek(); !got.cell.ok() || got.cell.tab != tab || got.cell.slot != 1 || !got.after {
		t.Fatalf("the finger must be dragging over Beta, mark %+v", got)
	}
}
