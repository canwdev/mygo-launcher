package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// folderPanelWidth is how wide the folder panel is, folderRowHeight how tall
// one entry is, and folderPanelRows the most entries it shows before its list
// scrolls.
const (
	folderPanelWidth float32 = 320
	folderRowHeight  float32 = 36
	folderPanelRows          = 10
	// folderPanelMargin is the room the panel keeps from the window's edges.
	folderPanelMargin float32 = 8
	// folderPanelChrome is what the panel takes besides its list: its padding,
	// the header and the line below it.
	folderPanelChrome float32 = 54
)

// openEntryFile opens a file of the folder panel with the system's default
// handler, as a launch of a file item does; tests replace it.
var openEntryFile = func(path string) error { return openFile(path, nil, filepath.Dir(path), false) }

// showEntryMenu shows a folder panel entry's shell menu; tests replace it.
var showEntryMenu = showShellMenu

// folderEntry is one row of the folder panel: a folder it can enter, or a file
// it opens.
type folderEntry struct {
	path string // absolute
	name string
	dir  bool
}

// folderOfItem reports the folder an item names, or "" when it names something
// else. A folder item lists its contents when its cell is clicked; a file, a
// program, a URL and a shell target launch as they always did. A folder that is
// gone reports "" too, so the click says the path is missing rather than
// showing an empty panel.
func folderOfItem(item *AppItem) string {
	if item == nil {
		return ""
	}
	path := ""
	switch {
	case item.Path != "":
		if isShellTarget(item.Path) {
			return ""
		}
		path = resolveLaunchPath(item.Path)
	case item.WorkingDir != "":
		path = absPath(item.WorkingDir)
	}
	if path == "" {
		return ""
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return ""
	}
	return path
}

// readFolder lists the entries of dir, folders first and then by name, as a
// file manager shows them. Hidden and system entries stay out, as they do in
// Explorer. It reads the disk.
func readFolder(dir string) ([]folderEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	list := make([]folderEntry, 0, len(entries))
	for _, e := range entries {
		info, _ := e.Info()
		if skipFolderEntry(e.Name(), info) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		dir := e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 {
			// A link to a folder enters as the folder itself would.
			if info, err := os.Stat(path); err == nil && info.IsDir() {
				dir = true
			}
		}
		list = append(list, folderEntry{path: path, name: e.Name(), dir: dir})
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.dir != b.dir {
			return a.dir
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})
	return list, nil
}

// openFolderMenu lists the contents of the folder an item names, in a panel
// centered on the pointer that opened it.
func (v *view) openFolderMenu(guid, dir string, atX, atY float32) {
	v.folderGUID = guid
	v.folderRoot = dir
	v.folderAtX, v.folderAtY = atX, atY
	// The icons of the files browsed stay with the session: going back up
	// shows them at once.
	v.folderIcons = map[string]ui.ImageSource{}
	v.folderIconWanted = map[string]bool{}
	v.folderIconQueue, v.folderIconBusy = nil, false
	v.folderList.ScrollTo(0, s.Start)
	v.loadFolder(dir)
	v.refresh()
}

// closeFolderMenu drops the panel, and what it read.
func (v *view) closeFolderMenu() {
	v.folderGUID, v.folderRoot, v.folderDir = "", "", ""
	v.folderItems, v.folderErr = nil, nil
	v.folderLoading = false
	// A read still running must not land on the next panel.
	v.folderGen++
	v.folderIcons, v.folderIconWanted = nil, nil
	v.folderIconQueue, v.folderIconBusy = nil, false
	v.refresh()
}

// loadFolder lists dir for the panel: on a goroutine while there is a window,
// so a slow disk or a network folder does not stall the frame; at once without
// one, as in tests.
func (v *view) loadFolder(dir string) {
	v.folderGen++
	gen := v.folderGen
	v.folderDir, v.folderItems, v.folderErr = dir, nil, nil
	v.folderLoading = true
	v.folderList.ScrollTo(0, s.Start)
	if v.app.win == nil {
		v.folderItems, v.folderErr = readFolder(dir)
		v.folderLoading = false
		return
	}
	go func() {
		items, err := readFolder(dir)
		v.app.dispatch(func() {
			if gen != v.folderGen {
				return
			}
			v.folderLoading = false
			v.folderItems, v.folderErr = items, err
			v.refresh()
		})
	}()
}

// folderMenu shows the folder panel below the cell of the item it lists. It
// leaves the window's edge room, and its list scrolls when the folder holds
// more entries than it shows.
func (v *view) folderMenu() {
	c := ui.Current()
	if v.folderGUID == "" {
		return
	}
	if !v.folderAnchored {
		// The item left the page, by another page or its removal: the panel
		// goes with it.
		v.closeFolderMenu()
		return
	}
	p := v.pal
	m := v.msgs()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	width, height := c.Size()
	// The panel is centered on the pointer that opened it, and kept inside the
	// window: the room it finds decides how many entries it shows.
	panelWidth := min(folderPanelWidth, width-2*folderPanelMargin)
	rows := int((height - 2*folderPanelMargin - folderPanelChrome) / folderRowHeight)
	rows = max(1, min(rows, len(v.folderItems), folderPanelRows))
	listHeight := float32(rows) * folderRowHeight
	panelHeight := folderPanelChrome + listHeight
	left := max(folderPanelMargin, min(v.folderAtX-panelWidth/2, width-panelWidth-folderPanelMargin))
	top := max(folderPanelMargin, min(v.folderAtY-panelHeight/2, height-panelHeight-folderPanelMargin))

	ui.Overlay(func() {
		back := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, func() {
			v.closeFolderMenu()
		})
		back.OnClick(v.closeFolderMenu)
		back.Children(func() {
			// TODO(mygo 1.0): .Width(panelWidth) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Left(left) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			panel := ui.Column().Style(s.Width(panelWidth), s.Padding(6), s.Radius(12), s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.hairline), s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 30, Spread: -6, Color: s.RGBA(0, 0, 0, 0.3)}), s.Position(s.Absolute), s.Left(left), s.Top(top)).Role(ui.RolePopup).Label(m.FolderContents()).OnClick(func() {})

			panel.Children(func() {
				v.folderHeader()
				// TODO(mygo 1.0): .Background(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Height(1), s.Margin(4, 2), s.Background(p.hairline))
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case v.folderLoading:
					v.folderNote(m.FolderLoading(), true)
				case v.folderErr != nil:
					v.folderNote(m.FolderUnreadable(), false)
				case len(v.folderItems) == 0:
					v.folderNote(m.EmptyFolder(), false)
				default:
					// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
					// TODO(mygo 1.0): .Height(listHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.List(&v.folderList, len(v.folderItems), func(i int) {
						v.folderRow(i)
					}).Style(s.Height(listHeight)).KeepScrollbars(len(v.folderItems) > rows)
				}
			})
		})
	})
}

// folderHeader is the panel's top row: the way up to the item's own folder,
// the folder it lists, with the item's folder icon at the root, and the way to
// open it in the file manager.
func (v *view) folderHeader() {
	p := v.pal
	m := v.msgs()
	row := ui.Row().Style(s.Height(32), s.Gap(2), s.Align(s.Center))
	root := v.folderDir == v.folderRoot
	item := v.app.item(v.folderGUID)
	name := filepath.Base(v.folderDir)
	if root {
		name = ""
		if item != nil {
			name = item.Name
		}
	}
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = v.folderDir
	}
	row.Children(func() {
		if !root {
			up := iconButton(iconArrowLeft, 15, p.muted, m.ParentFolder())
			up.Tooltip(m.ParentFolder())
			up.OnClick(func() {
				dir := filepath.Dir(v.folderDir)
				v.later(func() { v.loadFolder(dir) })
			})
		}
		if root {
			v.folderTitleIcon(item)
		}
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(name).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true), s.TextColor(p.text), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Padding(2, 0))
		open := iconButton(iconArrowUpRight, 15, p.muted, m.OpenFolderInExplorer())
		open.Tooltip(m.OpenFolderInExplorer())
		open.OnClick(func() {
			v.later(v.openFolderInExplorer)
		})
	})
}

// folderTitleIcon is the icon beside the root title: the folder item's own
// icon, as its cell shows it, or the folder the window draws when it has none.
// Its margins keep it off the panel's edge and apart from the title, where the
// back button of a folder below the root leaves the title.
func (v *view) folderTitleIcon(item *AppItem) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if src := v.app.iconImage(item); src != nil {
		ui.Image(src).Fit(ui.Contain).Style(s.Width(18), s.Height(18), s.MarginStart(6), s.MarginEnd(4))
		return
	}
	// TODO(mygo 1.0): .TextColor(v.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Icon(iconFolder).Style(s.Width(16), s.Height(16), s.TextColor(v.pal.muted), s.MarginStart(6), s.MarginEnd(4))
}

// folderNote is a line of the panel in place of its list: the folder is being
// read, holds nothing, or cannot be read.
func (v *view) folderNote(text string, spinner bool) {
	p := v.pal
	row := ui.Row().Style(s.Height(folderRowHeight), s.Padding(0, 8), s.Gap(8), s.Align(s.Center))
	row.Children(func() {
		if spinner {
			ui.Spinner().Style(s.Width(12), s.Height(12))
		}
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(s.FontSize(12.5), s.TextColor(p.muted), s.SingleLine(true))
	})
}

// folderRow is one entry: its icon and name, a chevron for a folder it enters,
// and the whole row is the target.
func (v *view) folderRow(i int) {
	p := v.pal
	entry := v.folderItems[i]
	row := ui.Row().Style(s.Height(folderRowHeight), s.Padding(0, 8), s.Gap(10), s.Radius(8), s.Align(s.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(p.hover)
	}
	row.OnClick(func() {
		// Reading the folder or opening the file happens between frames, so
		// the panel is not changed while its rows build.
		v.later(func() { v.chooseFolderEntry(entry) })
	})
	// TODO(mygo 1.0): RightClicked() is gone: use .ContextMenu or .OnPointer
	if row.RightClicked() && canUseShellActions(entry.path) {
		// The shell's own menu, as in Explorer. It blocks until closed; the
		// panel then reads the folder again, for a rename or a delete.
		path, dir := entry.path, v.folderDir
		v.later(func() {
			v.app.dispatch(func() {
				v.app.notifyErr(showEntryMenu(path))
				if dir != "" && v.folderGUID != "" {
					v.loadFolder(dir)
				}
			})
		})
	}
	row.Children(func() {
		v.folderEntryIcon(entry)
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(entry.name).Style(s.FontSize(13), s.TextColor(p.text), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if entry.dir {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconChevronRight).Style(s.Width(13), s.Height(13), s.TextColor(p.faint))
		}
	})
}

// chooseFolderEntry takes a row of the panel: a folder is entered, a file opens
// with the system's handler, and the panel goes either way.
func (v *view) chooseFolderEntry(entry folderEntry) {
	if entry.dir {
		v.loadFolder(entry.path)
		return
	}
	v.closeFolderMenu()
	if err := openEntryFile(entry.path); err != nil {
		v.app.notify(err.Error())
		return
	}
	if v.app.store.Settings.AutoHide {
		v.app.minimize()
	}
}

// openFolderInExplorer opens the folder the panel lists in the file manager.
func (v *view) openFolderInExplorer() {
	dir := v.folderDir
	v.closeFolderMenu()
	if err := openPath(dir); err != nil {
		v.app.notify(err.Error())
	}
}

// folderEntryIcon shows an entry's icon: its shell icon, read a screenful at a
// time, or the folder and file icons the window draws while it is on its way.
func (v *view) folderEntryIcon(entry folderEntry) {
	p := v.pal
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if src := v.folderIcons[entry.path]; src != nil {
		ui.Image(src).Fit(ui.Contain).Style(s.Width(20), s.Height(20))
		return
	}
	v.ensureFolderIcon(entry.path)
	icon := iconFile
	if entry.dir {
		icon = iconFolder
	}
	// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(p.muted))
}

// ensureFolderIcon asks for the shell icon of an entry the list shows, on a
// goroutine: only the rows in view ask, so a folder of a thousand files reads a
// screenful's icons at a time. Without a window, as in tests, the shell calls
// behind the icons would wait for a main thread that never runs: the drawn
// folder and file icons stand in.
func (v *view) ensureFolderIcon(path string) {
	if v.app.win == nil || v.folderIcons == nil || v.folderIconWanted == nil {
		return
	}
	if _, ok := v.folderIcons[path]; ok || v.folderIconWanted[path] {
		return
	}
	v.folderIconWanted[path] = true
	v.folderIconQueue = append(v.folderIconQueue, path)
	v.startFolderIcons()
}

// startFolderIcons reads the icons asked for so far, a batch at a time, and
// shows them as they come back.
func (v *view) startFolderIcons() {
	if v.folderIconBusy || len(v.folderIconQueue) == 0 {
		return
	}
	v.folderIconBusy = true
	paths := v.folderIconQueue
	v.folderIconQueue = nil
	go func() {
		icons := make(map[string]ui.ImageSource, len(paths))
		for _, path := range paths {
			data, err := mygo.Shell.FileIcon(path, iconPixelsFor(20))
			if err != nil || len(data) == 0 {
				continue
			}
			if src, err := ui.DecodeImage(data); err == nil {
				icons[path] = src
			}
		}
		v.app.dispatch(func() {
			v.folderIconBusy = false
			if v.folderGUID == "" {
				return
			}
			if v.folderIcons == nil {
				v.folderIcons = map[string]ui.ImageSource{}
			}
			if v.folderIconWanted == nil {
				v.folderIconWanted = map[string]bool{}
			}
			for path, src := range icons {
				v.folderIcons[path] = src
			}
			v.refresh()
			v.startFolderIcons()
		})
	}()
}
