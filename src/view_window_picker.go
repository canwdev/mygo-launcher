package main

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// listWindows is the picker's source of running windows, replaced in tests.
var listWindows = listRunningWindows

// pickerMenuKind is the second-level list the add menu shows.
type pickerMenuKind uint8

const (
	pickerClosed pickerMenuKind = iota
	pickerWindows
	pickerLocations
)

// pickerEntry is one choice of a second-level list: a running program or a
// system location, with the path its icon comes from.
type pickerEntry struct {
	Path     string
	Name     string
	Title    string // a second line, for a running window
	Icon     *ui.SVG
	Existing string // the guid of the item already on the page, if any
	Add      func()
}

// openWindowPicker shows the add menu above the add button. The running
// windows are read when their list opens, not here.
func (v *view) openWindowPicker() {
	v.pickerOpen = true
	v.pickerMenu = pickerClosed
	v.pickerWindows = nil
	v.pickerScroll.ScrollTo(0, 0, ui.Animation{})
	v.loadPickerIcons()
	v.refresh()
}

func (v *view) closeWindowPicker() {
	v.pickerOpen = false
	v.pickerMenu = pickerClosed
	v.refresh()
}

// loadPickerIcons reads the icons of the listed programs off the main thread,
// as they take a few milliseconds each.
func (v *view) loadPickerIcons() {
	if v.app.win == nil {
		return
	}
	if v.pickerLoading {
		// A list opened while the icons still load: read the paths it added
		// once the running batch is done.
		v.pickerIconReload = true
		return
	}
	v.pickerIconReload = false
	if v.pickerIcons == nil {
		v.pickerIcons = map[string]ui.ImageSource{}
	}
	var missing []string
	seen := map[string]bool{}
	add := func(path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		if _, ok := v.pickerIcons[path]; !ok {
			missing = append(missing, path)
		}
	}
	for _, w := range v.pickerWindows {
		add(w.Path)
	}
	for _, loc := range systemLocations {
		add(loc.Path)
	}
	if len(missing) == 0 {
		return
	}
	v.pickerLoading = true
	go func() {
		type loadedIcon struct {
			path string
			data []byte
		}
		var got []loadedIcon
		for _, path := range missing {
			if data, err := mygo.Shell.FileIcon(path, iconPixelsFor(20)); err == nil && len(data) > 0 {
				got = append(got, loadedIcon{path, data})
			}
		}
		v.app.dispatch(func() {
			if v.pickerIcons == nil {
				v.pickerIcons = map[string]ui.ImageSource{}
			}
			for _, icon := range got {
				if src, err := ui.DecodeImage(icon.data); err == nil {
					v.pickerIcons[icon.path] = src
				}
			}
			v.pickerLoading = false
			if v.pickerIconReload {
				v.loadPickerIcons()
			}
			v.refresh()
		})
	}()
}

// windowPicker shows the add menu above the add button: its two lists open as
// second-level panels beside the entry that asks for them, and files or
// hand-made items are added below them.
func (v *view) windowPicker(anchor ui.Element) {
	c := ui.Current()
	if !v.pickerOpen {
		return
	}
	p := v.pal
	m := v.msgs()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, _ := c.Size()
	panelWidth := min(220, width-40)

	ui.Overlay(func() {
		back := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, func() {
			v.closeWindowPicker()
		})
		back.OnClick(v.closeWindowPicker)
		back.Children(func() {
			// TODO(mygo 1.0): .Width(panelWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
			panel := ui.Column().Style(s.Width(panelWidth), s.Padding(6), s.Radius(12), s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.hairline), s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -6, Color: s.RGBA(0, 0, 0, 0.3)}), s.Margin(0, 0, 8, 0)).Role(ui.RolePopup).OnClick(func() {}).
				AttachTo(anchor, s.AnchorTopRight, s.AnchorBottomRight)
			var windowsRow, locationsRow ui.Element
			panel.Children(func() {
				windowsRow = v.pickerCategory(iconBox, m.RunningWindows(), v.pickerMenu == pickerWindows, func() {
					v.openPickerMenu(pickerWindows)
				})
				locationsRow = v.pickerCategory(iconFolder, m.SystemLocations(), v.pickerMenu == pickerLocations, func() {
					v.openPickerMenu(pickerLocations)
				})
				// TODO(mygo 1.0): .Background(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Height(1), s.Margin(4, 6), s.Background(p.hairline))
				v.pickerAction(iconBox, m.PickFiles(), func() {
					v.pickerOpen = false
					v.later(func() { v.app.addFiles(v.tabGUID()) })
				})
				v.pickerAction(iconEdit, m.Create(), func() {
					v.pickerOpen = false
					v.later(v.openCreate)
				})
			})
			switch v.pickerMenu {
			case pickerWindows:
				v.pickerSubmenu(windowsRow, m.RunningWindows(), v.windowEntries(), m.NoRunningWindows())
			case pickerLocations:
				v.pickerSubmenu(locationsRow, m.SystemLocations(), v.locationEntries(), "")
			}
		})
	})
}

// openPickerMenu shows a second-level list, or closes it when it already
// shows. The running windows are read again each time their list opens, so
// windows that appeared or closed show as they are now.
func (v *view) openPickerMenu(kind pickerMenuKind) {
	if v.pickerMenu == kind {
		v.pickerMenu = pickerClosed
		v.pickerScroll.ScrollTo(0, 0, ui.Animation{})
		v.refresh()
		return
	}
	if kind == pickerWindows {
		v.pickerWindows = listWindows()
		v.loadPickerIcons()
	}
	v.pickerMenu = kind
	v.pickerScroll.ScrollTo(0, 0, ui.Animation{})
	v.refresh()
}

// pickerCategory is a menu row that opens a second-level list, and returns the
// element the list is attached to.
func (v *view) pickerCategory(icon *ui.SVG, label string, active bool, action func()) ui.Element {
	p := v.pal
	row := ui.Row().Style(s.Height(40), s.Padding(0, 8), s.Gap(10), s.Radius(8), s.Align(s.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if active {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(p.press)
	} else if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(p.hover)
	}
	row.OnClick(func() {
		action()
	})
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.Grow(1), s.SingleLine(true), s.FontSize(13), s.TextColor(p.text))
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconChevronRight).Style(s.Width(14), s.Height(14), s.TextColor(p.faint))
	})
	return row
}

// pickerSubmenu shows one second-level list beside the row that opened it.
// Both lists use pickerRow, so they scroll and add items the same way.
func (v *view) pickerSubmenu(anchor ui.Element, title string, entries []pickerEntry, empty string) {
	c := ui.Current()
	p := v.pal
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, height := c.Size()
	panelWidth := min(320, width-40)
	listMax := min(float32(288), height-40)
	if listMax < 44 {
		listMax = 44
	}
	// Cut at a row's edge, so the list does not end halfway down one.
	listMax = float32(int(listMax/44)) * 44
	if listMax < 44 {
		listMax = 44
	}
	listHeight := min(float32(len(entries))*44, listMax)
	if listHeight < 44 {
		listHeight = 44
	}

	// TODO(mygo 1.0): .Width(panelWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .AttachTo is not in 1.0: see docs/ui/migration.md
	panel := ui.Column().Style(s.Width(panelWidth), s.Padding(6), s.Radius(12), s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.hairline), s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -6, Color: s.RGBA(0, 0, 0, 0.3)}), s.Margin(0, 8, 0, 0)).Role(ui.RolePopup).OnClick(func() {}).
		AttachTo(anchor, s.AnchorTopLeft, s.AnchorTopRight)
	panel.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title).Style(s.FontSize(11), s.TextColor(p.muted), s.Padding(2, 8))
		// TODO(mygo 1.0): .Height(listHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.ScrollView().TrackScroll(&v.pickerScroll).Style(s.Height(listHeight)).Children(func() {
			ui.Column().Children(func() {
				if len(entries) == 0 && empty != "" {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(empty).Style(s.FontSize(12), s.TextColor(p.muted), s.Padding(10, 8))
				}
				for _, entry := range entries {
					v.pickerRow(entry)
				}
			})
		})
	})
}

// pickerRow is one choice of a second-level list: its icon, its name and, for
// a running program, its window title. Choosing it adds the item and closes
// the menu.
func (v *view) pickerRow(entry pickerEntry) {
	p := v.pal
	row := ui.Row().Style(s.Height(44), s.Padding(0, 8), s.Gap(10), s.Radius(8), s.Align(s.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(p.hover)
	}
	// TODO(mygo 1.0): this handler changes v.pickerOpen, v.pickerMenu, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		v.pickerOpen = false
		v.pickerMenu = pickerClosed
		if entry.Existing != "" {
			v.later(func() { v.locateItem(entry.Existing, v.tabGUID()) })
		} else {
			v.later(entry.Add)
		}
	})
	row.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if src := v.pickerIcons[entry.Path]; src != nil {
			ui.Image(src).Style(s.Width(20), s.Height(20))
		} else {
			icon := entry.Icon
			if icon == nil {
				icon = iconBox
			}
			// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(20), s.Height(20), s.Radius(6), s.Background(p.hover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icon).Style(s.Width(12), s.Height(12), s.TextColor(p.faint))
			})
		}
		if entry.Title != "" {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(entry.Name).Style(s.SingleLine(true), s.FontSize(13), s.TextColor(p.text))
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(entry.Title).Style(s.SingleLine(true), s.FontSize(11), s.TextColor(p.muted))
			})
		} else {
			// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(entry.Name).Style(s.SingleLine(true), s.FontSize(13), s.TextColor(p.text), s.Grow(1))
		}
		if entry.Existing != "" {
			// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconCheck).Style(s.Width(14), s.Height(14), s.TextColor(p.accent))
		}
	})
}

// windowEntries lists the running programs as second-level entries.
func (v *view) windowEntries() []pickerEntry {
	tab := v.tabGUID()
	entries := make([]pickerEntry, 0, len(v.pickerWindows))
	for _, w := range v.pickerWindows {
		w := w
		entries = append(entries, pickerEntry{
			Path: w.Path, Name: w.Name, Title: w.Title, Icon: iconBox,
			Add: func() { v.app.addRunningWindow(w, tab) },
		})
	}
	return entries
}

// locationEntries lists the system folders as second-level entries.
func (v *view) locationEntries() []pickerEntry {
	tab := v.tabGUID()
	m := v.msgs()
	entries := make([]pickerEntry, 0, len(systemLocations))
	for _, loc := range systemLocations {
		loc := loc
		name := loc.Name(m)
		existing := ""
		if item := v.tabItemByPath(tab, loc.Path); item != nil {
			existing = item.GUID
		}
		entries = append(entries, pickerEntry{
			Path: loc.Path, Name: name, Icon: iconFolder, Existing: existing,
			Add: func() { v.app.addSystemLocation(loc, name, tab) },
		})
	}
	return entries
}

// tabItemByPath returns the item of a tab with path, so the picker can mark a
// location the page already holds and locate it instead of adding it twice.
func (v *view) tabItemByPath(tabGUID, path string) *AppItem {
	tab := v.app.tab(tabGUID)
	if tab == nil {
		return nil
	}
	for _, slot := range tab.Slots {
		if slot == nil {
			continue
		}
		if item := v.app.item(*slot); item != nil && strings.EqualFold(item.Path, path) {
			return item
		}
	}
	return nil
}

// pickerAction is a row of the picker below the windows, as the add menu's
// items were.
func (v *view) pickerAction(icon *ui.SVG, label string, action func()) {
	p := v.pal
	row := ui.Row().Style(s.Height(40), s.Padding(0, 8), s.Gap(10), s.Radius(8), s.Align(s.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(p.hover)
	}
	row.OnClick(func() {
		action()
	})
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(p.muted))
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(13), s.TextColor(p.text))
	})
}
