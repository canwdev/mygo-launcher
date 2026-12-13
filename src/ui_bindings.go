package main

import "github.com/egoist/mygo/ui"

// 1.0's widgets take a signal, where 0.x took a pointer to a field. A view's
// long-lived state is a signal of its own now (a dialog's drafts, the search's
// query, the chosen cell), so a widget takes that signal directly. What is left
// here is how the settings write the app's own state, which is kept in plain
// fields and in the store: the widget edits a signal made for it, and the signal
// writes the field back.

// switchTo is a switch on a field: the user turns it, the field follows, and
// onChange runs after it.
func switchTo(p *bool, label string, onChange func()) ui.Element {
	sig := ui.NewSignal(*p)
	return switchOn(sig, label).OnChange(func() {
		*p = sig.Peek()
		onChange()
	})
}

// switchFunc is a switch on a value that functions read and write.
func switchFunc(get func() bool, label string, onChange func(bool)) ui.Element {
	sig := ui.NewSignal(get())
	return switchOn(sig, label).OnChange(func() { onChange(sig.Peek()) })
}

// switchOn is a switch of the track's own width whose label is its accessible
// name, not text beside it: the settings row already says what it turns, and
// ui.Switch's label would be drawn a second time. An empty label also gives it
// the look of a track alone.
func switchOn(on *ui.Signal[bool], label string) ui.Element {
	return ui.Switch(on, "").Label(label)
}

// sliderTo is a slider on a field, which follows it as the user moves it.
func sliderTo(p *float64, lo, hi float64, label string, onChange func(float64)) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Slider(sig, lo, hi).Label(label).OnChange(func() {
		*p = sig.Peek()
		onChange(*p)
	})
}
