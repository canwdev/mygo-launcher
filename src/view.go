package main

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"go-launcher/locales"
)

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// view is the window's interface: a function of the app's state, rebuilt for
// every frame. Everything in it is main thread state, as the store is.
type view struct {
	app *App
	win *mygo.Window

	// tray is the notification area icon, while the app keeps running in the
	// background.
	tray *mygo.Tray

	prefs uiPrefs

	// openAtLogin is what the user's Run entry says about starting the
	// launcher at login, read when the settings open and after each change.
	openAtLogin bool

	// pal is the palette the frame draws with, from the theme's appearance.
	pal palette

	// lang is the language the window shows, which its texts are said in.
	lang string

	// ctx is the window's context, kept to ask for another build from an
	// action that runs between frames. structRev is the version of the
	// structure the body shows: it changes when the set of elements changes,
	// and the body reads it, so bumping it builds the body anew. It does not
	// stand for a chosen cell, a hover, a runtime appearing or a drag: those
	// are attributes of elements already there, and a binding's job
	// (docs/MIGRATION-1.0-HANDOFF.md, the five rules).
	ctx       *ui.Context
	structRev *ui.Signal[int]

	// states is what the app reports of each item for this frame.
	states map[string]ItemState

	// titles keeps the size and the letter spacing each item's name is drawn
	// at, by the name and the metrics it was measured with, so that a frame
	// measures a name once (see view.titleFit).
	titles map[titleKey]title

	// pending holds state changes asked for while the view was building, which
	// run before the next build pass, so a collection is never changed in the
	// loop that builds it.
	pending []func()

	// busy is the line shown while a long task runs.
	busy string

	// customAccentOpen says the settings' custom accent picker shows.
	customAccentOpen *ui.Signal[bool]

	// material says a vibrancy material shows behind this frame's window, so
	// the panes paint see-through and leave it visible.
	material bool

	// settingsPage is the page the settings sidebar shows; empty shows the
	// first one.
	settingsPage string

	// dragHoverTab is the page an item being dragged rests on, and
	// dragHoverSince when it came to rest there: the page shows itself after
	// dragTabHoverDelay.
	dragHoverTab   string
	dragHoverSince time.Time

	navScroll  *ui.ScrollState
	navRect    ui.Rect            // the tab strip's box
	tabRects   map[string]ui.Rect // each page's chip
	centerNav  bool               // center the active chip next frame
	hoverTab   string             // the page chip the pointer rests on
	hoveredTab string             // the page chip under the pointer, selected or not
	hoverSince time.Time

	// pointerX and pointerY are where the pointer last was, in the window:
	// a drop from another app says which element it is over, not where in it,
	// so the halves of a cell look the pointer up here (dropAfter).
	pointerX float32
	pointerY float32

	// fileOver says which half of a cell has files from another app over it,
	// by the key of the half, so that the cell shows it would take them.
	// tabOver and itemOver say the same of a page chip, and tabDragging is the
	// chip being dragged. A drag from another app is the system's, and a build
	// does not end it, so these still show by rebuilding.
	fileOver    map[string]bool
	tabOver     map[string]bool
	itemOver    map[string]bool
	tabDragging string

	// sel is the chosen cell, which the keyboard, the pointer and a search all
	// come to; hover is the cell the pointer rests on; keyFocus the cell the
	// keyboard's focus sits in; dragMark the cell a drag would drop beside, and
	// dragSource the cell being carried. They are signals, made once: a change
	// of any of them is a binding's, not a rebuild's, so the pointer can cross a
	// cell, choose it, show its runtime and drag it without the grid going away
	// under the pointer. keySel and keySelTab mirror sel for the code that walks
	// the grid, and only choose writes them.
	sel        *ui.Signal[cellRef]
	hover      *ui.Signal[cellRef]
	keyFocus   *ui.Signal[cellRef]
	dragMark   *ui.Signal[dropMark]
	dragSource *ui.Signal[cellRef]

	// keyboardNav is set while the keys choose items or pages: the pointer's
	// hover no longer paints or chooses until it moves again.
	keyboardNav bool

	// bgImage is the custom background decoded once, bgImageKey the path it
	// came from, and bgWindowW/H the window it covers, so the header and the
	// content show one continuous picture.
	bgImage    *ui.Bitmap
	bgImageKey string
	bgWindowW  float32
	bgWindowH  float32

	// wheelSum is how far a wheel has turned toward the next page while the
	// wheel switches pages; hoverIgnoredTab is the chip it was used on, which
	// must not switch the page back until another chip is hovered.
	wheelSum        float32
	hoverIgnoredTab string

	// touchHolds says a finger rests on the page this frame, and wheelTurn the
	// page a precise scroll asked for, which the next frame turns unless the
	// finger was the scroll's. A finger's scroll pans the grid where the wheel
	// and the touchpad turn pages, and MyGo gives both as precise scrolls, so
	// the fingers are what tells them apart (view_tabs.go).
	touchHolds bool
	wheelTurn  int

	// touchState is what the view makes of the finger it follows: the hold that
	// picks an item up, the drag that moves it, or the scroll it gives up to.
	// touchFinger is the finger followed, touchStart when it landed, touchGrab
	// what the hold picked up, and touchDrag where it drags it (view_touch.go).
	touchState  touchState
	touchFinger uint64
	touchStart  time.Time
	touchIDs    map[uint64]bool // the fingers down now
	touchGrab   *touchGrab
	touchDrag   *touchDrag

	// iconTimer redraws the app icons after the accent picker settles;
	// aboutIcon is the tinted icon of the settings' About row, kept until the
	// accent or appearance changes.
	iconTimer    *time.Timer
	aboutIcon    ui.ImageSource
	aboutIconKey string

	// pages is what each page keeps of its own: where it scrolls, and how
	// many cells its grid row holds.
	pages map[string]*pageView

	// menus keeps whether each context menu shows, by the element it belongs
	// to, as MyGo's ContextMenuBase asks for.
	menus map[menuKey]*ui.Signal[bool]

	// folderGUID is the folder item whose contents the panel lists, "" while
	// it is closed; folderDir is the folder listed and folderRoot the folder of
	// the item, which going up never passes. folderItems is what the last read
	// found, folderGen drops a read a newer one replaced, folderAnchored says
	// the item's cell built this frame, and folderAtX/Y where the pointer was
	// when the panel opened, which it centers on.
	folderGUID       string
	folderDir        string
	folderRoot       string
	folderItems      []folderEntry
	folderErr        error
	folderLoading    bool
	folderGen        int
	folderAnchored   bool
	folderAtX        float32
	folderAtY        float32
	folderList       *ui.ScrollState
	folderSel        *ui.Signal[string]
	folderIcons      map[string]ui.ImageSource
	folderIconWanted map[string]bool
	folderIconQueue  []string
	folderIconBusy   bool

	// itemDragging says an item was dragged in the last frame, and
	// itemDraggingNow whether one is now: while it is, every page stays
	// built, so that showing another page does not end the drag.
	itemDragging    bool
	itemDraggingNow bool

	// locate is the item a search result brought into view, highlighted for a
	// moment.
	locate     string
	locateTill time.Time

	// keySel is the slot the keyboard chose, -1 while it chose none, and
	// keySelTab the page it belongs to, both as sel says. keySelX/Y is its
	// cell's center in the window, where a folder panel opened by Enter centers.
	keySel    int
	keySelTab string
	keySelX   float32
	keySelY   float32

	// launchAt throttles launches per item, so a double click runs once.
	launchAt map[string]time.Time

	// dialogs
	editOpen      *ui.Signal[bool]
	editNew       bool
	editGUID      string
	editName      string
	editPath      string
	editArgs      string
	editWorkDir   string
	editIcon      string
	editIconIndex string
	editAdmin     bool

	runtimeOpen    *ui.Signal[bool]
	runtimeGUID    string
	runtimeMinutes string

	renameOpen    *ui.Signal[bool]
	renameTitle   string
	renameName    string
	renameGUID    string // an item, when set
	renameTabGUID string // a tab, when set

	// titleOpen says the settings' window title dialog shows, titleDraft the
	// title being typed.
	titleOpen  *ui.Signal[bool]
	titleDraft string

	confirmOpen   *ui.Signal[bool]
	confirmMsg    string
	confirmAction func()

	// windowPicker lists the programs with a window open, to add one as an
	// item; pickerIcons keeps their icons by executable, and pickerLoading
	// says a goroutine still reads them.
	pickerOpen       *ui.Signal[bool]
	pickerMenu       pickerMenuKind // the second-level list the picker shows
	pickerWindows    []runningWindow
	pickerIcons      map[string]ui.ImageSource
	pickerScroll     *ui.ScrollState
	pickerLoading    bool
	pickerIconReload bool // a list opened while the icons still load

	// registeredShortcut is the accelerator the app has bound at the system,
	// and the rest is the settings' shortcut record: whether it listens for a
	// chord, the text input that takes it, and why the last change failed.
	registeredShortcut string
	shortcutRecording  *ui.Signal[bool]
	shortcutDraft      string
	shortcutInput      ui.Element

	// migrateStatus says how the last CLaunch import went, shown in the
	// settings' migration row; empty while none ran.
	migrateStatus string

	searchOpen   *ui.Signal[bool]
	searchQuery  string
	searchChosen int
	searchInput  ui.Element
	searchScroll *ui.ScrollState
	searchSel    *ui.Signal[string]
}

func newView(app *App) *view {
	v := &view{
		app:               app,
		prefs:             loadPrefs(),
		states:            map[string]ItemState{},
		pages:             map[string]*pageView{},
		tabRects:          map[string]ui.Rect{},
		centerNav:         true,
		keySel:            -1,
		editOpen:          ui.NewSignal(false),
		runtimeOpen:       ui.NewSignal(false),
		renameOpen:        ui.NewSignal(false),
		titleOpen:         ui.NewSignal(false),
		confirmOpen:       ui.NewSignal(false),
		pickerOpen:        ui.NewSignal(false),
		searchOpen:        ui.NewSignal(false),
		customAccentOpen:  ui.NewSignal(false),
		shortcutRecording: ui.NewSignal(false),
		pickerScroll:      ui.NewScrollState(),
		sel:               ui.NewSignal(cellRef{slot: -1}),
		hover:             ui.NewSignal(cellRef{slot: -1}),
		keyFocus:          ui.NewSignal(cellRef{slot: -1}),
		dragMark:          ui.NewSignal(dropMark{cell: cellRef{slot: -1}}),
		dragSource:        ui.NewSignal(cellRef{slot: -1}),
		launchAt:          map[string]time.Time{},
		fileOver:          map[string]bool{},
		tabOver:           map[string]bool{},
		itemOver:          map[string]bool{},
		runtimeMinutes:    "0",
		editIconIndex:     "0",
	}
	// Without a window, as in tests, App.refresh redraws through the view.
	app.view = v
	// The tray-only mode needs the background setting: without a tray, a
	// window with no taskbar button and no minimize would have no way back.
	if v.prefs.TrayOnly && !app.store.Settings.BackgroundOnClose {
		v.prefs.TrayOnly = false
		savePrefs(v.prefs)
	}
	return v
}

// later runs fn before the next build pass: actions that change the collection
// being built go through it.
func (v *view) later(fn func()) {
	v.pending = append(v.pending, fn)
	v.refresh()
}

// refresh asks for another build, because the structure of what the window
// shows changed: the store was replaced, a page or a cell was added, removed or
// moved, a dialog opened or closed, or the theme or the accent changed. What
// those cost is measured by BenchmarkRefresh*.
//
// Nothing else goes through here. A chosen cell, a hover, a runtime appearing, a
// drag's insertion line, a message are attributes of elements that are already
// on the screen: they change by binding, and a rebuild would lose what they
// carry (the press a context menu needs, the identity a drag keeps, the focus a
// keyboard user put somewhere).
//
// The judgement is one question: did the set of elements change, or a property
// of one that stays?
func (v *view) refresh() {
	if v.structRev == nil {
		return
	}
	v.structRev.Update(func(n int) int { return n + 1 })
}

// drain runs the actions queued for this build pass, and reports whether any
// ran: the frame they change needs another one.
func (v *view) drain() bool {
	ran := false
	for len(v.pending) > 0 {
		fns := v.pending
		v.pending = nil
		for _, fn := range fns {
			fn()
			ran = true
		}
	}
	return ran
}

// view is the window's component: it runs once, when the window opens, and
// makes the body a ui.Dynamic, which builds it again whenever structRev changes.
// The body still looks like 0.x's view—a function of the app's state—but it is
// meant to run once per structural change, not once per frame.
func (v *view) view() {
	c := ui.Current()
	v.ctx = c
	v.lang = c.Locale()
	if v.structRev == nil {
		v.structRev = ui.NewSignal(0)
	}
	// MyGo's own theme takes the accent once, outside the body: it is a signal
	// the body would wake in a loop if it set it while building.
	applyPalette(v.prefs.Accent)
	ui.Dynamic(func() { v.build() })
}

// build makes the body as the state is now. It runs once per structural change
// (see refresh), so what it reads it reads once: a plain field is the value at
// the build, and a value that changes as the user interacts must be bound to the
// element that shows it rather than read here.
//
// The reads that do subscribe are these, and each rebuilds the whole body when
// it changes, which is what its change means: structRev (the structure), the
// window's size and its material (the layout changes with them), and the locale
// (every text in the body is said in it). Anything else read here with .Get()
// would rebuild on a hover or a click.
func (v *view) build() {
	c := ui.Current()
	v.ctx = c
	// The body follows the revision the actions set.
	v.structRev.Get()
	v.lang = c.Locale()
	deferred := v.drain()
	v.states = v.app.state()
	// The folder panel anchors to the cell of the item it lists, which must be
	// built this frame: a page switch takes it away.
	v.folderAnchored = false
	v.showMessages()

	// A runtime display that counts up needs a frame now and then; the clock
	// goroutine redraws while this says so.
	v.app.tick.Store(v.anyRunning() && v.app.store.Settings.AutoTime)

	v.keyboard()
	size := c.Size().Get()
	v.bgWindowW, v.bgWindowH = size.Width, size.Height

	// Without a backdrop the material reports nothing, and the window keeps
	// its own background.
	v.material = c.Vibrancy().Get()
	p := paletteOf(v.prefs.Accent)
	v.pal = p
	// The material paints behind the whole window: the top bar shows it as it
	// is, and the content below it lays the palette's tint over its own area.
	c.Root().Style(s.Background(v.surface(p.bg)))

	page := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	// The whole window takes the wheel and the pointer: the wheel turns pages,
	// and the pointer ends the keys' navigation (see view_tabs.go). A move
	// without a press comes only as OnPointerMove; a press and what it drags
	// come as OnPointer.
	page.OnScroll(func(ev ui.ScrollEvent) bool {
		return v.wheelScroll(ev)
	})
	page.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove {
			v.pointerX, v.pointerY = ev.Window.X, ev.Window.Y
			v.pointerBack()
		}
	})
	page.OnPointerMove(func(x, y float32) {
		// The page is the window's whole content, so where the pointer is in it
		// is where it is in the window.
		v.pointerX, v.pointerY = x, y
		v.pointerBack()
	})
	page.OnTouch(v.onTouch)
	v.turnPendingPage()
	// The whole window takes files dragged from Explorer: those over a tab
	// chip go to that tab (see tabChip), the rest to the active one.
	page.OnFileDrop(func(files []string) {
		v.app.addPaths(files, v.tabGUID())
	})
	// An item dropped where no row, cell or page chip takes it lands at the
	// end of the page shown, rather than nowhere.
	page.OnDrop(func(dragged dragItem, _ ui.Point) {
		at := 0
		if tab := v.tab(); tab != nil {
			at = len(tab.Slots)
		}
		if dragged.blank {
			// A hole let go past every cell moves to the end of its page.
			v.dropDragged(dragged, v.tab(), at, false)
		} else {
			copyItem := c.Modifiers()&ui.Cmd != 0
			guid := v.tabGUID()
			v.later(func() { v.moveItemToTabAt(dragged.guid, guid, at, copyItem) })
		}
	})
	page.Children(func() {
		v.header()
		// The content lays the palette's tint over the material, at
		// materialTintAlpha, so the grid's texts keep a known tone. The top
		// bar above it paints nothing and shows the material itself.
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Background(v.windowFill(p.bg))).Children(func() {
			v.body()
			v.folderMenu()
			v.busyLine()
			v.addFab()
		})
	})
	v.dialogs()
	v.search()
	v.touchPreview()

	// What this build saw of a drag serves the next one.
	v.itemDragging, v.itemDraggingNow = v.itemDraggingNow, false

	// The page shown is where the strip centers, after the wheel or a click
	// chose it.
	if v.centerNav && v.navRect.W > 0 {
		if r, ok := v.tabRects[v.prefs.ActiveTab]; ok {
			x := v.navScroll.X() + (r.X + r.W/2) - (v.navRect.X + v.navRect.W/2)
			x = max(0, min(x, v.navScroll.MaxX()))
			v.navScroll.ScrollTo(x, v.navScroll.Y())
		}
		v.centerNav = false
	}

	// The chosen cell scrolled into view when it was chosen (choose); a build
	// leaves the page where the user scrolled it.

	if deferred {
		// An action queued for this pass changed the state this build shows
		// the old value of: build once more.
		v.refresh()
	}
}

// applyTheme sets the appearance the preference asks for. It runs when the
// preference changes and once at startup, not on every frame: a view stays a
// function of the state, and the appearance is the window's.
func (v *view) applyTheme() {
	switch v.prefs.Theme {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// showMessages hands the toasts and the busy line that goroutines queued to
// this frame.
func (v *view) showMessages() {
	c := ui.Current()
	toasts, busy := v.app.takeMessages()
	for _, msg := range toasts {
		c.Toast(msg)
	}
	v.busy = busy
}

// busyLine is the strip at the foot of the window shown while a long task
// runs.
func (v *view) busyLine() {
	if v.busy == "" {
		return
	}
	p := v.pal
	// TODO(mygo 1.0): .BorderColor(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Height(30), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.BorderColor(p.hairline), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.Spinner().Style(s.Width(12), s.Height(12))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(v.busy).Style(s.FontSize(12), s.TextColor(p.muted))
	})
}

// addFab is the round button at the window's bottom right corner: it opens the
// add menu, files from disk or an item made by hand.
func (v *view) addFab() {
	p := v.pal
	m := v.msgs()
	b := ui.ButtonBase().Style(
		s.Position(s.Absolute), s.Bottom(20), s.Right(20),
		s.Width(46), s.Height(46), s.Radius(999),
		s.Align(s.Center), s.Justify(s.Center),
		s.Background(p.accent), s.TextColor(p.onAccent),
		s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 22, Spread: -6, Color: s.RGBA(0, 0, 0, 0.35)}),
		s.Hover(s.Background(p.accent.Mix(s.RGB(255, 255, 255), 0.12))),
		s.Pressed(s.Scale(0.92)),
		ui.Animate(&ui.Transition{
			Colors:    true,
			Pose:      true,
			Animation: ui.Animation{Duration: 120 * time.Millisecond},
		}),
	).Label(m.AddButton()).
		Tooltip(m.AddButtonHint()).FocusRing(false)
	b.Children(func() { ui.Icon(iconPlus).Style(s.Width(20), s.Height(20)) })
	b.OnClick(func() {
		if v.pickerOpen.Peek() {
			v.closeWindowPicker()
			return
		}
		v.openWindowPicker()
	})
	v.windowPicker(b)
}

// tabGUID is the guid of the active tab, or "" when there is none.
func (v *view) tabGUID() string {
	if tab := v.tab(); tab != nil {
		return tab.GUID
	}
	return ""
}

// dropAfter reports whether the pointer aims past the middle of e: right of
// side-by-side items, as a grid's cells and pages, or below a stacked row. A
// native drop, as files from Explorer, knows where it landed but not that the
// pointer is over e, so the position the pointer last had in the window decides.
func (v *view) dropAfter(e ui.Element, vertical bool) bool {
	x, y := v.pointerX, v.pointerY
	b := e.Bounds()
	if b.W == 0 || b.H == 0 {
		return false
	}
	if vertical {
		return x > b.X+b.W/2
	}
	return y > b.Y+b.H/2
}

// fileDropHalf makes half of an item a target for files dragged from another
// app, inserting them at at, and shows the insertion line on the item it is
// half of. A native drop says which element it is over, not where in it, so
// the halves say before or after. It reports whether files are over it, for
// the cell to show it would take them.
func (v *view) fileDropHalf(parent, half ui.Element, key string, tabGUID string, at int, vertical, after bool, p palette) bool {
	half.OnFileDrop(func(files []string) {
		del := key
		v.fileOver[del] = false
		v.later(func() { v.app.addPathsAt(files, tabGUID, at) })
	})
	half.OnFileDragOver(func(over bool) {
		if v.fileOver[key] != over {
			v.fileOver[key] = over
			v.refresh()
		}
	})
	over := v.fileOver[key]
	if over {
		insertLine(parent, vertical, after, p)
	}
	return over
}

// insertLine shows where a drop lands: a vertical line at the left or right
// edge of side-by-side items, as between a grid's cells, or a horizontal line
// above or below a row, as between a list's rows. It paints over the element
// instead of drawing a border, so it takes no room from the icon or the text
// and does not bend around the element's rounded corners; the line stops short
// of the corners.
func insertLine(e ui.Element, vertical, after bool, p palette) {
	e.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		const width, end float32 = 2, 6
		var line ui.Rect
		if vertical {
			x := r.X
			if after {
				x = r.X + r.W - width
			}
			line = ui.Rect{X: x, Y: r.Y + end, W: width, H: max(0, r.H-2*end)}
		} else {
			y := r.Y
			if after {
				y = r.Y + r.H - width
			}
			line = ui.Rect{X: r.X + end, Y: y, W: max(0, r.W-2*end), H: width}
		}
		pt.Fill(line, p.accent, width/2)
	})
}

// dropTo turns the side a drop aims at into the index moveSlot takes: at is
// index when left of the slot, index+1 when right, in the slots as they are; a
// moved slot lands one place earlier once it leaves.
func dropTo(from, at int, copyItem bool) int {
	if copyItem || from >= at {
		return at
	}
	return at - 1
}

// body shows the active page: a grid of cells. While an item is dragged every
// page builds, though hidden, so that showing another page does not end the
// drag: the item's cell stays mounted, and the drop can land anywhere in the
// page the pointer shows.
func (v *view) body() {
	active := v.tab()
	if active == nil {
		v.emptyState(nil)
		return
	}
	tabs := v.app.store.Categories
	ui.Box().Style(s.Grow(1)).Children(func() {
		// The pages kept mounted while an item is dragged go under the active
		// one, which paints last over them. They themselves paint nothing: a
		// page that only keeps a drag alive must never be seen, and with a
		// material behind the window the active page paints no background
		// either, so it could not hide them. The copy that follows the pointer
		// is painted from the dragged cell itself, not through its page.
		for activePass := 0; activePass < 2; activePass++ {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i := range tabs {
				tab := &tabs[i]
				isActive := tab.GUID == active.GUID
				if isActive != (activePass == 1) {
					continue
				}
				if !isActive && !v.itemDragging {
					continue
				}
				// TODO(mygo 1.0): .Background(v.surface(v.pal.bg)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				page := ui.Box().Key(tab.GUID).Style(
					s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill),
					s.Background(v.surface(v.pal.bg)),
					// A page kept only to hold a drag alive stays unseen.
					s.Invisible(!isActive),
				)
				if v.backgroundShown() {
					page.Draw(v.drawBackground)
				}
				page.Children(func() {
					v.gridBody(tab)
				})
			}
		}
	})
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// pageView is what the window keeps for a page of its own.
type pageView struct {
	gridScroll *ui.ScrollState
	gridCols   int
	// gridTrack is the width of one column: the room the page gives the grid,
	// shared by the columns it holds. Where a cell is follows from it (cellRect).
	gridTrack float32
}

// track is the width of one of the page's columns: the room the grid is given,
// shared by the columns it holds. A page never built has none, and falls back to
// the least width a cell takes.
func (pv *pageView) track(m iconMetrics) float32 {
	if pv.gridTrack > 0 {
		return pv.gridTrack
	}
	return m.cellWidth
}

// pageState returns what a page keeps, making it the first time.
func (v *view) pageState(tab *CategoryNode) *pageView {
	pv := v.pages[tab.GUID]
	if pv == nil {
		pv = &pageView{gridScroll: ui.NewScrollState()}
		v.pages[tab.GUID] = pv
	}
	return pv
}

// choose makes ref the chosen cell, the one the keys, the pointer and a search
// all come to. A blank and a slot holding nothing choose none: only a cell with
// an item is a choice. It writes one signal, which the chosen cells read, so the
// grid is not built again; reveal scrolls it into view, for a choice the pointer
// did not make.
func (v *view) choose(ref cellRef, reveal bool) {
	if ref.ok() {
		tab := v.app.tab(ref.tab)
		if tab == nil || ref.slot < 0 || ref.slot >= len(tab.Slots) || tab.Slots[ref.slot] == nil {
			ref = cellRef{}
		}
	}
	if v.sel.Peek() == ref {
		if reveal {
			v.revealCell(ref)
		}
		return
	}
	v.sel.Set(ref)
	// The grid's walkers read the choice as fields: they are its mirror, and
	// this is the only place that writes them.
	v.keySel, v.keySelTab = -1, ""
	if ref.ok() {
		v.keySel, v.keySelTab = ref.slot, ref.tab
		if r := v.cellRectOf(ref); r.W > 0 {
			v.keySelX, v.keySelY = r.X+r.W/2, r.Y+r.H/2
		}
	}
	if reveal {
		v.revealCell(ref)
	}
}

// cellRectOf is where a cell of a page is in the window, as far as this frame
// knows: a page that was never built has no grid to measure.
func (v *view) cellRectOf(ref cellRef) ui.Rect {
	pv := v.pages[ref.tab]
	if pv == nil || ref.slot < 0 {
		return ui.Rect{}
	}
	return cellRect(pv, ref.slot, v.icons())
}

// revealCell scrolls a page so that the chosen cell shows: the choice was made
// by the keys, which scrolled the grid themselves before it was a signal. The
// cell's place is computed, so the scroll moves without building anything.
func (v *view) revealCell(ref cellRef) {
	pv := v.pages[ref.tab]
	if pv == nil || v.ctx == nil || ref.tab != v.tabGUID() {
		return
	}
	size := v.ctx.Size().Peek()
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	r := cellRect(pv, ref.slot, v.icons())
	top, bottom := headerHeight+gridMargin[0], size.Height-gridMargin[2]
	y := pv.gridScroll.Y()
	switch {
	case r.Y < top:
		y -= top - r.Y
	case r.Y+r.H > bottom:
		y += r.Y + r.H - bottom
	}
	y = max(0, min(y, pv.gridScroll.MaxY()))
	if y != pv.gridScroll.Y() {
		pv.gridScroll.ScrollTo(pv.gridScroll.X(), y)
	}
}

func (v *view) anyRunning() bool {
	for _, st := range v.states {
		if st.Running {
			return true
		}
	}
	return false
}

func (v *view) runningCount() int {
	n := 0
	for _, st := range v.states {
		if st.Running {
			n++
		}
	}
	return n
}

// emptyState says how to fill a tab without items.
func (v *view) emptyState(tab *CategoryNode) {
	p := v.pal
	m := v.msgs()
	ui.Column().Style(s.Grow(1), s.Padding(28), s.Gap(6), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(44), s.Height(44), s.Radius(12), s.Background(p.hover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconBox).Style(s.Width(20), s.Height(20), s.TextColor(p.faint))
		})
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(m.NoFilesTitle()).Style(s.FontSize(14), s.FontWeight(500), s.TextColor(p.text))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(m.NoFilesHint()).
			Style(s.FontSize(12), s.TextColor(p.muted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if tab != nil {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(tab.Name).Style(s.FontSize(11), s.TextColor(p.faint))
		}
	})
}

// msgs says the app's texts in the language the window shows.
func (v *view) msgs() locales.Messages { return locales.In(v.lang) }

// savePrefs writes the view's own settings.
func (v *view) savePrefs() {
	savePrefs(v.prefs)
	v.refresh()
}
