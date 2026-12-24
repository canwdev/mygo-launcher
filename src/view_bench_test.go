package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// seedMany puts n items in the first tab, with names of the lengths a user's
// items have, and a runtime on each so the cells draw their timers.
func seedMany(app *App, n int) {
	slots := make([]*string, 0, n)
	for i := 0; i < n; i++ {
		guid := fmt.Sprintf("item-%03d", i)
		name := fmt.Sprintf("Program %d", i)
		if i%3 == 0 {
			name = fmt.Sprintf("A rather longer program name %d", i)
		}
		app.store.Apps[guid] = &AppItem{GUID: guid, Name: name, Path: "C:/tools/" + guid + ".exe"}
		app.runtimeStats[guid] = int64(i) * 60_000
		g := guid
		slots = append(slots, &g)
	}
	app.store.Categories[0].Name = "Default"
	app.store.Categories[0].Slots = slots
}

// benchView makes an app with n items, its view, and a tester with one frame
// drawn, which the benchmarks start from.
func benchView(b *testing.B, n int) (*App, *view, *ui.Tester) {
	b.Helper()
	old := absBase
	absBase = b.TempDir()
	b.Cleanup(func() { absBase = old })
	app := &App{
		store:        loadStore(),
		settings:     loadPrefs(),
		runtimeStats: map[string]int64{},
		running:      map[string]*runningProc{},
		icons:        map[string]ui.ImageSource{},
	}
	seedMany(app, n)
	v := newView(app)
	tt := ui.NewTester(v.view, 900, 600)
	tt.SetFocused(true)
	tt.Frame()
	return app, v, tt
}

// benchFrame measures one frame of the window's view with n items, which is
// what a scroll, a hover or a drag spends to redraw. Under 1.0 a frame that
// changes nothing builds nothing, so this is the idle cost: it must stay at
// zero allocs however many items there are.
func benchFrame(b *testing.B, n int) {
	_, _, tt := benchView(b, n)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Frame()
	}
}

func BenchmarkFrameEmpty(b *testing.B) { benchFrame(b, 0) }
func BenchmarkFrame75(b *testing.B)    { benchFrame(b, 75) }
func BenchmarkFrame200(b *testing.B)   { benchFrame(b, 200) }
func BenchmarkFrame600(b *testing.B)   { benchFrame(b, 600) }

// benchRefresh measures what an action that asks for a rebuild spends with n
// items: view.refresh() and the frame that follows. Under 1.0 only what a
// signal changed costs anything, so this number is what the rewrite of the
// grid and the chips must bring down (docs/MIGRATION-1.0.md): a
// chosen cell, a hover, a runtime appearing must not rebuild the tree.
func benchRefresh(b *testing.B, n int) {
	_, v, tt := benchView(b, n)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.refresh()
		tt.Frame()
	}
}

func BenchmarkRefresh75(b *testing.B)  { benchRefresh(b, 75) }
func BenchmarkRefresh200(b *testing.B) { benchRefresh(b, 200) }

// benchSelect measures choosing a cell and drawing the frame it takes, with n
// items: what an arrow key, a hover or a search result costs. Under 1.0 the
// choice is a signal the cells read, so this must not build the grid again:
// the number to compare with is BenchmarkRefresh*'s, a whole rebuild.
func benchSelect(b *testing.B, n int) {
	app, v, tt := benchView(b, n)
	tab := app.store.Categories[0].GUID
	// Two cells, so that every write changes the choice.
	at := []cellRef{{tab: tab, slot: 0}, {tab: tab, slot: 1}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.choose(at[i%2], false)
		tt.Frame()
	}
}

// benchHover measures resting the pointer on a cell and drawing the frame it
// takes, with n items: the cell lights, its runtime shows and the choice
// follows, all by binding. The move itself is the tester's, whose hit-testing
// walks the window (Tester.MoveTo spends about 150 allocations of MyGo's own,
// the same with 75 items as with 600), so what is measured here is what the view
// does with it: what OnHover writes, and the frame that follows.
func benchHover(b *testing.B, n int) {
	app, v, tt := benchView(b, n)
	// With the timer on, the cell the pointer rests on shows its runtime: what a
	// hover must not rebuild the grid for.
	app.settings.AutoTime = true
	v.refresh()
	tt.Frame()
	tab := app.store.Categories[0].GUID
	at := []cellRef{{tab: tab, slot: 0}, {tab: tab, slot: 1}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.pointerOn(at[i%2])
		tt.Frame()
	}
}

func BenchmarkSelect75(b *testing.B)  { benchSelect(b, 75) }
func BenchmarkSelect200(b *testing.B) { benchSelect(b, 200) }
func BenchmarkHover75(b *testing.B)   { benchHover(b, 75) }
func BenchmarkHover200(b *testing.B)  { benchHover(b, 200) }

// benchTouchMove measures a finger that drags a cell along, and the frame that
// follows with n items: the copy under the finger follows it, the insertion line
// moves and the cell it came from stays lifted, all by binding. What B0's table
// asks of this is that the gesture asks for no build at all
// (TestFingerDragAsksForNoBuild says so); this is what a frame of it costs.
func benchTouchMove(b *testing.B, n int) {
	app, v, tt := benchView(b, n)
	tab := app.store.Categories[0].GUID
	held := *app.store.Categories[0].Slots[0]
	v.touchGrab = &touchGrab{kind: touchGrabItem, guid: held, slot: 0, tab: tab}
	v.touchState = touchArmed
	v.noteTouch()
	tt.Frame()
	at := []ui.Point{{X: 60, Y: 120}, {X: 150, Y: 120}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := at[i%2]
		// What the platform sends for a finger that moves: a precise scroll.
		v.onFingerScroll(ui.ScrollEvent{X: p.X, Y: p.Y, DY: 2, Precise: true})
		tt.Frame()
	}
}

func BenchmarkTouchMove75(b *testing.B)  { benchTouchMove(b, 75) }
func BenchmarkTouchMove200(b *testing.B) { benchTouchMove(b, 200) }
