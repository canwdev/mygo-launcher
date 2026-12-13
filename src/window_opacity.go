package main

// minWindowOpacity is the least opaque the window goes: lower would leave the
// texts unreadable and the window hard to find again.
const minWindowOpacity = 0.35

// windowTransparency is the slider's value for an opacity: 0 is fully opaque.
func windowTransparency(opacity float64) float64 {
	return 1 - min(1, max(minWindowOpacity, opacity))
}

// windowOpacityFrom is the preference the transparency slider stores.
func windowOpacityFrom(transparency float64) float64 {
	return 1 - min(1-minWindowOpacity, max(0, transparency))
}

// applyWindowOpacity paints the window at the opacity the preference gives.
// Windows are layered for it on the fly, so the settings show the change as
// it is made and no restart is needed.
func (v *view) applyWindowOpacity() {
	w := v.app.win
	if w == nil {
		// Without a window, as in tests, there is nothing to paint.
		return
	}
	w.SetOpacity(min(1, max(minWindowOpacity, v.prefs.WindowOpacity)))
}

// setWindowOpacity keeps the new opacity and paints the window at it. It is a
// repaint, not a build: the slider that made the change stays under the pointer,
// so the drag goes on.
func (v *view) setWindowOpacity(opacity float64) {
	v.prefs.WindowOpacity = min(1, max(minWindowOpacity, opacity))
	savePrefs(v.prefs)
	v.applyWindowOpacity()
	v.app.invalidate()
}

// setBackgroundOpacity keeps the new opacity of the background picture, which
// the window reads as it draws: a repaint shows it, and the slider keeps its
// place.
func (v *view) setBackgroundOpacity(value float64) {
	v.prefs.BackgroundOpacity = value
	savePrefs(v.prefs)
	v.app.invalidate()
}
