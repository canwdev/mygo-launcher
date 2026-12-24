package main

import "github.com/egoist/mygo"

// placeWindowAtCursor puts a window of width×height around cursor, kept inside
// work. A window larger than the work area starts at its edge: there is no
// placement that fits it.
func placeWindowAtCursor(width, height int, cursor mygo.Point, work mygo.Rectangle) (x, y int) {
	x, y = cursor.X-width/2, cursor.Y-height/2
	if work.Width <= 0 || work.Height <= 0 {
		return x, y
	}
	return clampAxis(x, width, work.X, work.Width), clampAxis(y, height, work.Y, work.Height)
}

// placeWindowInCenter puts a window of width×height in the middle of work, the
// work area of the display the window belongs on. A window larger than it
// starts at its edge, as one placed at the pointer does.
func placeWindowInCenter(width, height int, work mygo.Rectangle) (x, y int) {
	if work.Width <= 0 || work.Height <= 0 {
		return -width / 2, -height / 2
	}
	x, y = work.X+(work.Width-width)/2, work.Y+(work.Height-height)/2
	return clampAxis(x, width, work.X, work.Width), clampAxis(y, height, work.Y, work.Height)
}

// clampAxis keeps a span of size starting at pos inside the span at start.
func clampAxis(pos, size, start, span int) int {
	if size >= span {
		return start
	}
	return max(start, min(pos, start+span-size))
}

// settingsWindowGap is the space left between the main window and a settings
// window placed beside it.
const settingsWindowGap = 12

// placeSettingsNearMain puts a settings window next to the main window, choosing
// the side with the least overlap: right, left, below or above it, kept inside
// the work area. When a side fits without covering the main window it is used;
// when the screen has no such room the overlap is kept as small as possible.
func placeSettingsNearMain(width, height int, main, work mygo.Rectangle) (x, y int) {
	if main.Width <= 0 || main.Height <= 0 {
		return placeWindowInCenter(width, height, work)
	}
	if work.Width <= 0 || work.Height <= 0 {
		return main.X + main.Width + settingsWindowGap, main.Y
	}
	centeredY := main.Y + (main.Height-height)/2
	centeredX := main.X + (main.Width-width)/2
	candidates := [][2]int{
		{main.X + main.Width + settingsWindowGap, centeredY},  // right
		{main.X - width - settingsWindowGap, centeredY},       // left
		{centeredX, main.Y + main.Height + settingsWindowGap}, // below
		{centeredX, main.Y - height - settingsWindowGap},      // above
	}
	bestX, bestY := candidates[0][0], candidates[0][1]
	bestOverlap := -1
	for _, c := range candidates {
		cx := clampAxis(c[0], width, work.X, work.Width)
		cy := clampAxis(c[1], height, work.Y, work.Height)
		r := mygo.Rectangle{X: cx, Y: cy, Width: width, Height: height}
		overlap := rectOverlapArea(r, main)
		if bestOverlap < 0 || overlap < bestOverlap {
			bestX, bestY, bestOverlap = cx, cy, overlap
		}
	}
	return bestX, bestY
}

// rectOverlapArea is the area two rectangles share.
func rectOverlapArea(a, b mygo.Rectangle) int {
	w := min(a.X+a.Width, b.X+b.Width) - max(a.X, b.X)
	h := min(a.Y+a.Height, b.Y+b.Height) - max(a.Y, b.Y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// fallbackSettingsPosition places the settings window when there is no visible
// main window to sit beside: it follows the window-position preference.
// "last" uses the main window's last remembered rectangle, and the pointer
// position when none was ever saved.
func fallbackSettingsPosition(width, height int, place windowPlace, cursor mygo.Point, work mygo.Rectangle, lastMain *mygo.Rectangle, lastWork mygo.Rectangle) (x, y int) {
	switch place {
	case placeCenter:
		return placeWindowInCenter(width, height, work)
	case placeLast:
		if lastMain != nil && lastMain.Width > 0 && lastMain.Height > 0 {
			if lastWork.Width <= 0 || lastWork.Height <= 0 {
				lastWork = work
			}
			return placeSettingsNearMain(width, height, *lastMain, lastWork)
		}
	}
	return placeWindowAtCursor(width, height, cursor, work)
}

// settingsWindowPosition picks where the settings window opens: beside the
// visible main window when there is one, otherwise where the window-position
// preference asks.
func (v *view) settingsWindowPosition(width, height int) (x, y int) {
	cursor := mygo.Screen.CursorScreenPoint()
	work := mygo.Screen.DisplayNearestPoint(cursor).WorkArea
	if w := v.app.win; w != nil && w.IsVisible() && !w.IsMinimized() {
		b := w.Bounds()
		mainRect := mygo.Rectangle{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}
		if mainRect.Width > 0 && mainRect.Height > 0 {
			mainWork := mygo.Screen.DisplayNearestPoint(mygo.Point{X: mainRect.X + mainRect.Width/2, Y: mainRect.Y + mainRect.Height/2}).WorkArea
			if mainWork.Width <= 0 || mainWork.Height <= 0 {
				mainWork = work
			}
			return placeSettingsNearMain(width, height, mainRect, mainWork)
		}
	}
	place := v.startupPlace(launchOptions{})
	var lastMain *mygo.Rectangle
	var lastWork mygo.Rectangle
	if place == placeLast {
		if states, err := (windowStateStore{}).LoadWindowStates(); err == nil {
			if st, ok := states[windowStateKey]; ok && st.Width > 0 && st.Height > 0 {
				r := mygo.Rectangle{X: st.X, Y: st.Y, Width: st.Width, Height: st.Height}
				lastMain = &r
				lastWork = mygo.Screen.DisplayNearestPoint(mygo.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}).WorkArea
			}
		}
	}
	return fallbackSettingsPosition(width, height, place, cursor, work, lastMain, lastWork)
}

// windowPlace is where the main window shows whenever it is brought up.
type windowPlace string

const (
	// placeLast shows it where it was left: the geometry kept in
	// window-state.json.
	placeLast windowPlace = "last"
	// placeCursor shows it around the pointer.
	placeCursor windowPlace = "cursor"
	// placeCenter shows it in the middle of the display the pointer is on.
	placeCenter windowPlace = "center"
)

// startupPlace is where the window opens: --position asks for a place whatever
// the preference says, which otherwise picks between the saved position, the
// pointer and the middle of the display.
func (v *view) startupPlace(opts launchOptions) windowPlace {
	if opts.place != "" {
		return opts.place
	}
	switch place := windowPlace(v.prefs.WindowPosition); place {
	case placeLast, placeCenter:
		return place
	}
	return placeCursor
}

// startupWindow is how a launch opens its window.
type startupWindow struct {
	hidden bool
	// showAt is where to show it once it is ready; empty means it needs no
	// positioning, as it shows by itself or stays hidden.
	showAt windowPlace
}

// startupWindowFor decides how a launch opens. A silent launch stays hidden,
// and a window opening anywhere but its saved position shows once it has its
// place. A silent launch must not be shown on ready: MyGo fires OnReadyToShow
// even for a window created Hidden.
func startupWindowFor(silent bool, place windowPlace) startupWindow {
	w := startupWindow{hidden: silent || place != placeLast}
	if !silent && place != placeLast {
		w.showAt = place
	}
	return w
}

// showMainAtPreference brings the main window up where the preference says:
// from the tray, from the global shortcut, or on the first frame of a window
// opened away from its saved position.
func (v *view) showMainAtPreference() {
	v.showMainAt(v.startupPlace(launchOptions{}))
}

// showMainAt brings the main window up at place, restoring it first: a window
// called for from anywhere should appear where the user is looking. A maximized
// window keeps its maximized state (and is not moved while zoomed); Restore
// brings a minimized zoomed window back maximized.
func (v *view) showMainAt(place windowPlace) {
	w := v.app.win
	if w == nil {
		return
	}
	w.Restore()
	if showMainNeedsPlace(place, w.IsMaximized()) {
		// The pointer's display is the one the window belongs on, both
		// centered on the pointer and in its middle.
		cursor := mygo.Screen.CursorScreenPoint()
		work := mygo.Screen.DisplayNearestPoint(cursor).WorkArea
		b := w.Bounds()
		var x, y int
		switch place {
		case placeCenter:
			x, y = placeWindowInCenter(b.Width, b.Height, work)
		default:
			x, y = placeWindowAtCursor(b.Width, b.Height, cursor, work)
		}
		w.SetPosition(x, y)
	}
	w.Show()
	w.Focus()
}

// showMainNeedsPlace reports whether bringing the window up should move it: a
// maximized window stays maximized where it is, and placeLast leaves it where
// it was left.
func showMainNeedsPlace(place windowPlace, maximized bool) bool {
	return place != placeLast && !maximized
}
