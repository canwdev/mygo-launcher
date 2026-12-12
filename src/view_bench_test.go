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

// benchFrame measures one frame of the window's view with n items, which is
// what a scroll, a hover or a drag spends to redraw. Under 1.0 a frame that
// changes nothing builds nothing, so this is the idle cost: it must stay at
// zero allocs however many items there are.
func benchFrame(b *testing.B, n int) {
	old := absBase
	absBase = b.TempDir()
	b.Cleanup(func() { absBase = old })
	app := &App{
		store:        loadStore(),
		runtimeStats: map[string]int64{},
		running:      map[string]*runningProc{},
		icons:        map[string]ui.ImageSource{},
	}
	seedMany(app, n)
	v := newView(app)
	tt := ui.NewTester(v.view, 900, 600)
	tt.SetFocused(true)
	tt.Frame()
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
// grid and the chips must bring down (docs/MIGRATION-1.0-HANDOFF.md): a
// chosen cell, a hover, a runtime appearing must not rebuild the tree.
func benchRefresh(b *testing.B, n int) {
	old := absBase
	absBase = b.TempDir()
	b.Cleanup(func() { absBase = old })
	app := &App{
		store:        loadStore(),
		runtimeStats: map[string]int64{},
		running:      map[string]*runningProc{},
		icons:        map[string]ui.ImageSource{},
	}
	seedMany(app, n)
	v := newView(app)
	tt := ui.NewTester(v.view, 900, 600)
	tt.SetFocused(true)
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.refresh()
		tt.Frame()
	}
}

func BenchmarkRefresh75(b *testing.B)  { benchRefresh(b, 75) }
func BenchmarkRefresh200(b *testing.B) { benchRefresh(b, 200) }
