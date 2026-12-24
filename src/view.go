package main

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"go-launcher/locales"
)

// view is the window's interface: a function of the app's state, rebuilt for
// every frame. Everything in it is main thread state, as the store is.
type view struct {
	app *App
	win *mygo.Window

	// tray is the notification area icon, while the app keeps running in the
	// background.
	tray *mygo.Tray

	prefs *uiPrefs

	// openAtLogin is what the user's Run entry says about starting the
	// launcher at login, read when the settings open and after each change.
	// openAtLoginOn is the settings switch on it: the system may refuse a
	// change, and the switch then goes back to what the entry says
	// (open_at_login.go).
	openAtLogin   bool
	openAtLoginOn *ui.Signal[bool]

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
	// (AGENTS.md, the five rules). settingsRev is the same for the settings
	// window, so switching its page rebuilds only that window and never runs
	// its tree inside the main window's context.
	ctx         *ui.Context
	settingsCtx *ui.Context
	structRev   *ui.Signal[int]
	settingsRev *ui.Signal[int]

	// states is what the app reports of each item for this frame.
	states map[string]ItemState

	// titles keeps the size and the letter spacing each item's name is drawn
	// at, by the name and the metrics it was measured with, so that a frame
	// measures a name once (see view.titleFit).
	titles map[titleKey]title

	// pending holds state changes asked for by an action that ran between
	// frames, run as posted event handlers before the build that shows them,
	// so a collection is never changed in the loop that builds it and no signal
	// is written while the body runs.
	pending          []func()
	pendingScheduled bool

	// busy is the line shown while a long task runs.
	busy string

	// customAccentOpen says the settings' custom accent picker shows, and
	// customAccent is the color that picker edits. The signal lives with the
	// view, not the popover: changing the accent rebuilds the main window while
	// the picker stays open, and the picker must keep its drag and its field.
	customAccentOpen *ui.Signal[bool]
	customAccent     *ui.Signal[s.Color]
	// accentCancel stops the pending preview after the picker settles, and
	// accentDirty says there is a picked color not yet saved and shown.
	accentCancel func()
	accentDirty  bool

	// material says a vibrancy material shows behind this frame's window, so
	// the panes paint see-through and leave it visible.
	material bool

	// settingsPage is the page the settings sidebar shows; empty shows the
	// first one. settingsScroll keeps where each page is scrolled to, by page
	// id, as the page builds again whenever anything it shows changes.
	settingsPage   string
	settingsScroll map[string]*ui.ScrollState
	// dataBusy is set while an action on the settings' Data page runs, so its
	// buttons are disabled until the action finishes.
	dataBusy *ui.Signal[bool]

	// dragHoverTab is the page an item being dragged rests on, and
	// dragHoverSince when it came to rest there: the page shows itself after
	// dragTabHoverDelay.
	dragHoverTab   string
	dragHoverSince time.Time

	// navScroll is where the strip of chips is scrolled to. navRect is its box,
	// tabRects where each page's chip is in the window, and chipWidths how wide
	// each page's name made its chip: all three are computed (navStrip), never
	// read back from the elements. centerNav centers the chip of the page shown
	// in the next build.
	navScroll  *ui.ScrollState
	navRect    ui.Rect
	tabRects   map[string]ui.Rect
	chipWidths map[string]float32
	centerNav  bool
	hoverTab   string // the page chip the pointer rests on
	hoveredTab string // the page chip under the pointer, selected or not
	hoverSince time.Time

	// pointerX and pointerY are where the pointer last was, in the window: a
	// drag says which element it is over, not where in it, so where a drop
	// would land beside a chip, and where a folder's panel opens, are read from
	// here.
	pointerX float32
	pointerY float32

	// fileMark is the half of a cell, or the page chip, that files from another
	// app are over, by the key of that target, or "" when none is. It is a
	// signal so the indicator changes by binding rather than a build: rebuilding
	// the tree during a native drag would replace the drop targets MyGo holds,
	// losing the "left" calls that clear the mark and leaving stale lines.
	fileMark *ui.Signal[string]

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

	// itemTip is the item-name tooltip the pointer rests on, shown in a layer
	// of the view's own rather than MyGo's: a tooltip layer takes Escape to
	// dismiss itself, while Escape here belongs to the launcher (escapeMain).
	itemTip       *ui.Signal[itemTipState]
	itemTipCancel func()

	// headerTip is the top bar's self-drawn tooltip: the window icon's title
	// and the right-hand icons' labels, shown on hover. It is a view-owned
	// signal so the layer stays out of MyGo's tooltip layer and Escape keeps
	// working; headerTipHover is the element the pointer rests on, so a timer
	// armed before the pointer left does not show it.
	headerTip       *ui.Signal[headerTipState]
	headerTipCancel func()
	headerTipHover  string

	// active is the page the window shows: every page is mounted and each shows
	// while it is the one, so turning a page is a write and not a build.
	// prefs.ActiveTab is its mirror, for the store and for what the page is
	// saved as. chipOver is the chip a dragged item would go to, and
	// chipDragging the chip being carried.
	active       *ui.Signal[string]
	chipOver     *ui.Signal[string]
	chipDragging *ui.Signal[string]

	// keyboardNav is set while the keys choose items or pages: the pointer's
	// hover no longer paints or chooses until it moves again. It is a signal
	// so that the chosen cell's accent fill and neutral hover switch without
	// a build.
	keyboardNav *ui.Signal[bool]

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

	// touchHolds says a finger rests on the page, and touchIDs which fingers
	// are down now. A finger's scroll pans the grid where the wheel and the
	// touchpad turn pages, and MyGo gives both as precise scrolls, so the
	// fingers are what tells them apart (view_tabs.go).
	touchHolds bool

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
	// touch publishes the gesture for what shows it (noteTouch): a finger's move
	// comes as a scroll, so what a hold picked up and where it drags must show
	// without a build.
	touch *ui.Signal[touchNow]

	// iconTimer redraws the app icons after the accent picker settles;
	// aboutIcon is the tinted icon of the settings' About row, kept until the
	// accent or appearance changes.
	iconTimer    *time.Timer
	aboutIcon    ui.ImageSource
	aboutIconKey string

	// pages is what each page keeps of its own: where it scrolls, and how
	// many cells its grid row holds.
	pages map[string]*pageView
	// scrollState is where the scroll layout shows the joined pages, and
	// scrollPending is the page to bring into view after the next build.
	scrollState   *ui.ScrollState
	scrollPending string
	scrollY       float32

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
	folderOpen       *ui.Signal[bool]
	folderStateRev   *ui.Signal[int]
	folderIconRev    *ui.Signal[int]
	folderIcons      map[string]ui.ImageSource
	folderIconWanted map[string]bool
	folderIconQueue  []string
	folderIconBusy   bool

	// locate is the item a search result brought into view, highlighted for a
	// moment; locateCancel stops the timer that clears it.
	locate       *ui.Signal[string]
	locateCancel func()

	// keySel is the slot the keyboard chose, -1 while it chose none, and
	// keySelTab the page it belongs to, both as sel says. keySelX/Y is its
	// cell's center in the window, where a folder panel opened by Enter centers.
	keySel    int
	keySelTab string
	keySelX   float32
	keySelY   float32

	// launchAt throttles launches per item, so a double click runs once.
	launchAt map[string]time.Time

	// dialogs: editOpen says the item dialog shows, editNew that it creates one
	// rather than edits the one editGUID names. The drafts it edits are
	// signals, made once with the view: the dialog builds once per opening, and
	// a field, a caption or a row that appears with a draft reads the signal
	// rather than being made anew (view_dialogs.go).
	editOpen      *ui.Signal[bool]
	editNew       bool
	editGUID      string
	editNewTab    string // the page a new item from the add menu belongs to
	editName      *ui.Signal[string]
	editPath      *ui.Signal[string]
	editArgs      *ui.Signal[string]
	editWorkDir   *ui.Signal[string]
	editIcon      *ui.Signal[string]
	editIconIndex *ui.Signal[string]
	editAdmin     *ui.Signal[bool]

	// runtimeMinutes is the runtime dialog's draft, in minutes: its field, its
	// preview and the buttons that change it all read this one signal.
	runtimeOpen    *ui.Signal[bool]
	runtimeGUID    string
	runtimeMinutes *ui.Signal[string]

	renameOpen     *ui.Signal[bool]
	renameTitle    string
	renameName     *ui.Signal[string]
	renameGUID     string // an item, when set
	renameTabGUID  string // a tab, when set
	renameNewTab   bool   // creates a named page instead
	renameNewAfter string // the page a new named page is inserted after

	// titleOpen says the settings' window title dialog shows, titleDraft the
	// title being typed.
	titleOpen  *ui.Signal[bool]
	titleDraft *ui.Signal[string]

	confirmOpen   *ui.Signal[bool]
	confirmMsg    *ui.Signal[string]
	confirmAction func()

	// registeredShortcut is the accelerator the app has bound at the system,
	// and the rest is the settings' shortcut record: whether it listens for a
	// chord, the text input that takes it, and why the last change failed.
	registeredShortcut string
	shortcutRecording  *ui.Signal[bool]
	shortcutDraft      *ui.Signal[string]
	shortcutInput      ui.Element

	// migrateStatus says how the last CLaunch import went, shown in the
	// settings' migration row; empty while none ran.
	migrateStatus string

	// searchOpen says the search overlay shows, searchQuery what it holds: the
	// field, the results and the clear button all read the query's signal, so
	// typing filters without a build. searchChosen is the row the keys chose,
	// and searchRows the rows the list built, which the keys scroll into view
	// (chooseHit); searchScroll is where the list is scrolled to.
	searchOpen   *ui.Signal[bool]
	searchQuery  *ui.Signal[string]
	searchChosen *ui.Signal[int]
	searchInput  ui.Element
	searchScroll *ui.ScrollState
	searchRows   []ui.Element
	searchListH  float32
	searchSel    *ui.Signal[string]
}

func newView(app *App) *view {
	app.settings = loadPrefs()
	prefs := &app.settings
	v := &view{
		app:               app,
		prefs:             prefs,
		structRev:         ui.NewSignal(0),
		settingsRev:       ui.NewSignal(0),
		states:            map[string]ItemState{},
		pages:             map[string]*pageView{},
		scrollState:       ui.NewScrollState(),
		tabRects:          map[string]ui.Rect{},
		centerNav:         true,
		keySel:            -1,
		editOpen:          ui.NewSignal(false),
		runtimeOpen:       ui.NewSignal(false),
		renameOpen:        ui.NewSignal(false),
		titleOpen:         ui.NewSignal(false),
		confirmOpen:       ui.NewSignal(false),
		confirmMsg:        ui.NewSignal(""),
		searchOpen:        ui.NewSignal(false),
		searchQuery:       ui.NewSignal(""),
		searchChosen:      ui.NewSignal(0),
		customAccentOpen:  ui.NewSignal(false),
		customAccent:      ui.NewSignal(accentColor(prefs.Accent, false)),
		shortcutRecording: ui.NewSignal(false),
		shortcutDraft:     ui.NewSignal(""),
		searchScroll:      ui.NewScrollState(),
		folderOpen:        ui.NewSignal(false),
		folderStateRev:    ui.NewSignal(0),
		folderIconRev:     ui.NewSignal(0),
		sel:               ui.NewSignal(cellRef{}),
		hover:             ui.NewSignal(cellRef{}),
		keyboardNav:       ui.NewSignal(false),
		keyFocus:          ui.NewSignal(cellRef{}),
		dragMark:          ui.NewSignal(dropMark{}),
		dragSource:        ui.NewSignal(cellRef{}),
		itemTip:           ui.NewSignal(itemTipState{}),
		headerTip:         ui.NewSignal(headerTipState{}),
		active:            ui.NewSignal(""),
		touch:             ui.NewSignal(touchNow{}),
		chipOver:          ui.NewSignal(""),
		chipDragging:      ui.NewSignal(""),
		launchAt:          map[string]time.Time{},
		fileMark:          ui.NewSignal(""),
		settingsScroll:    map[string]*ui.ScrollState{},
		editName:          ui.NewSignal(""),
		editPath:          ui.NewSignal(""),
		editArgs:          ui.NewSignal(""),
		editWorkDir:       ui.NewSignal(""),
		editIcon:          ui.NewSignal(""),
		editIconIndex:     ui.NewSignal("0"),
		editAdmin:         ui.NewSignal(false),
		runtimeMinutes:    ui.NewSignal("0"),
		renameName:        ui.NewSignal(""),
		titleDraft:        ui.NewSignal(""),
		openAtLoginOn:     ui.NewSignal(false),
		locate:            ui.NewSignal(""),
		dataBusy:          ui.NewSignal(false),
	}
	// The page the window shows is the one the preferences kept, or the first
	// when they kept none that is still there.
	if !app.hasTab(v.prefs.ActiveTab) && len(app.store.Categories) > 0 {
		v.prefs.ActiveTab = app.store.Categories[0].GUID
	}
	v.active.Set(v.prefs.ActiveTab)
	if v.prefs.ScrollView {
		v.scrollPending = v.prefs.ActiveTab
	}
	// Without a window, as in tests, App.refresh redraws through the view.
	app.view = v
	// The tray-only mode needs the background setting: without a tray, a
	// window with no taskbar button and no minimize would have no way back.
	if v.prefs.TrayOnly && !app.settings.BackgroundOnClose {
		v.prefs.TrayOnly = false
		_ = app.writeSettings()
	}
	return v
}

// later runs fn as a posted event handler before the next build pass: actions
// that change the collection being built go through it, so a collection is
// never changed in the loop that builds it and signals are written outside the
// body. Posting runs them untracked, as a handler runs, and the refresh after
// them is batched into one build.
func (v *view) later(fn func()) {
	v.pending = append(v.pending, fn)
	v.schedulePending()
}

// schedulePending posts the run of what later queued, once until it runs.
func (v *view) schedulePending() {
	if v.pendingScheduled || v.ctx == nil {
		return
	}
	v.pendingScheduled = true
	v.ctx.Post(v.runPending)
}

// runPending runs what later queued, as an event handler outside the body.
// What changes structure asks for the build itself (through app.save or
// refresh); opening a dialog or choosing a cell only writes its signal.
func (v *view) runPending() {
	v.pendingScheduled = false
	for len(v.pending) > 0 {
		fns := v.pending
		v.pending = nil
		for _, fn := range fns {
			fn()
		}
	}
	if len(v.pending) > 0 {
		v.schedulePending()
	}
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

// refreshSettings asks for another build of the settings window's body, in
// that window's own Update so its bindings keep the settings window's context.
func (v *view) refreshSettings() {
	if v.settingsRev == nil {
		return
	}
	v.settingsRev.Update(func(n int) int { return n + 1 })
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
	// Resizing paints through bindings (the grid's columns, the dialogs' limits)
	// and this one effect keeps the geometry the handlers read; the body is not
	// rebuilt for it.
	ui.Effect(func() {
		size := c.Size().Get()
		v.bgWindowW, v.bgWindowH = size.Width, size.Height
		if v.navScroll != nil && !v.prefs.ScrollView {
			v.navStrip(size.Width)
		}
	})
	// The scroll layout's current page is the section at the top of the
	// joined scroll: keep the preference in step, writing no signal from the
	// effect (the view follows the scroll position for what it shows).
	ui.Effect(func() {
		if v.scrollState == nil {
			return
		}
		y := v.scrollState.Y()
		if !v.prefs.ScrollView || v.ctx == nil {
			return
		}
		v.scrollY = y
		if tab := v.scrollTabAtTop(); tab != nil && y >= 0 {
			v.prefs.ActiveTab = tab.GUID
		}
	})
	ui.Dynamic(func() { v.build() })
	// Anything queued before the view was made, as a toast read before the
	// window opened, is delivered as an event handler on the first turn.
	c.Post(func() {
		v.flushToasts()
		if len(v.pending) > 0 {
			v.schedulePending()
		}
	})
}

// build makes the body as the state is now. It runs once per structural change
// (see refresh), so what it reads it reads once: a plain field is the value at
// the build, and a value that changes as the user interacts must be bound to the
// element that shows it rather than read here.
//
// The reads that do subscribe are these, and each rebuilds the whole body when
// it changes, which is what its change means: structRev (the structure), the
// material, the locale (every text in the body is said in it) and the theme
// (the palette's colors are baked into the build). The window's size is not
// read here: resize follows through bindings and the size effect in view.
func (v *view) build() {
	c := ui.Current()
	v.ctx = c
	// The body follows the revision the actions set.
	v.structRev.Get()
	v.lang = c.Locale()
	v.states = v.app.state()
	// The folder panel anchors to the cell of the item it lists, which must be
	// built this frame: a page switch takes it away.
	v.folderAnchored = false
	v.showBusy()

	// A runtime display that counts up needs a frame now and then; the clock
	// goroutine redraws while this says so.
	v.app.tick.Store(v.anyRunning() && v.app.settings.AutoTime)

	v.keyboard()

	// Without a backdrop the material reports nothing, and the window keeps
	// its own background.
	v.material = c.Vibrancy().Get()
	// The window's theme is the appearance the preference asks for, in the
	// accent: MyGo's own controls — the fields, the buttons of a dialog, its
	// menus — are drawn from it, and the palette below is its.
	p := applyPalette(v.prefs.Accent, v.prefs.Theme)
	v.pal = p
	// The material paints behind the whole window: the top bar shows it as it
	// is, and the content below it lays the palette's tint over its own area.
	c.Root().Style(s.Background(v.surface(p.bg)))
	if v.prefs.CustomWindowFrame {
		c.Root().DrawOver(drawFrameBorder(p))
	} else {
		c.Root().DrawOver(nil)
	}

	page := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill))
	// The whole window takes the wheel and the pointer: the wheel turns pages,
	// and the pointer ends the keys' navigation (see view_tabs.go). A move
	// without a press comes only as OnPointerMove; a press and what it drags
	// come as OnPointer.
	page.OnScroll(func(ev ui.ScrollEvent) bool {
		return v.wheelScroll(ev)
	})
	page.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress, ui.PointerMove:
			v.pointerX, v.pointerY = ev.Window.X, ev.Window.Y
			v.pointerBack()
		case ui.PointerCancel:
			// The system took the gesture, as for a call: a finger it takes
			// with it is no longer followed, and what it dragged goes back.
			v.endTouch()
		}
	})
	page.OnPointerMove(func(x, y float32) {
		// The page is the window's whole content, so where the pointer is in it
		// is where it is in the window.
		v.pointerX, v.pointerY = x, y
		v.pointerBack()
	})
	page.OnTouch(v.onTouch)
	// The whole window takes files dragged from Explorer: those over a tab
	// chip go to that tab (see tabChip), the rest to the active one.
	page.OnFileDrop(func(files []string) {
		v.app.addPaths(files, v.tabGUID())
	})
	// An item dropped where no row, cell or page chip takes it lands at the
	// end of the page shown, rather than nowhere.
	page.OnDrop(func(dragged dragItem, at ui.Point) {
		tab := v.tab()
		if dragged.blank && v.prefs.ScrollView {
			// In the scroll layout a hole let go outside every cell lands at
			// the end of the section under the pointer.
			if sec := v.scrollSectionAt(at.X, at.Y); sec != nil {
				tab = sec
			}
		}
		end := 0
		if tab != nil {
			end = len(tab.Slots)
		}
		if dragged.blank {
			// A hole let go past every cell moves to the end of its page.
			v.dropDragged(dragged, tab, end, false)
		} else {
			at := end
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
			if v.prefs.ShowFab {
				v.addFab()
			}
		})
	})
	v.dialogs()
	v.search()
	v.touchPreview()

	// A page added or taken away moves the chips: the page shown centers the
	// strip again once it has its place. A page merely turned centered it then
	// (setActiveTab), since that is no build.
	if v.centerNav {
		v.centerStrip()
	}
	if v.scrollPending != "" && v.prefs.ScrollView {
		guid := v.scrollPending
		v.scrollPending = ""
		v.scrollSectionIntoView(guid)
	}

	// The chosen cell scrolled into view when it was chosen (choose); a build
	// leaves the page where the user scrolled it.

}

// centerStrip scrolls the strip so that the chip of the page shown sits in the
// middle of it: where every chip is follows from the names' widths and the
// strip's scroll (navStrip), so this needs nothing built.
func (v *view) centerStrip() {
	if v.prefs.ScrollView || v.navScroll == nil || v.navRect.W <= 0 {
		return
	}
	v.centerNav = false
	r, ok := v.tabRects[v.prefs.ActiveTab]
	if !ok {
		return // the chip is not laid out yet: the build that makes it centers
	}
	x := v.navScroll.X() + (r.X + r.W/2) - (v.navRect.X + v.navRect.W/2)
	x = max(0, min(x, v.navScroll.MaxX()))
	if x != v.navScroll.X() {
		v.navScroll.ScrollTo(x, v.navScroll.Y())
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

// showBusy reads the busy line that goroutines queued for this build. It is a
// plain field read in the body; the toasts go through flushToasts, posted by
// App.notify, since showing one writes a signal the body must not write.
func (v *view) showBusy() {
	v.busy = v.app.busyMessage()
}

// flushToasts shows the toasts goroutines queued for the main window, as a
// posted event handler.
func (v *view) flushToasts() {
	v.showToasts(toastMain)
}

// flushSettingsToasts shows the toasts queued for the settings window in that
// window's own context.
func (v *view) flushSettingsToasts() {
	v.showToasts(toastSettings)
}

func (v *view) showToasts(target toastTarget) {
	toasts := v.app.takeToasts(target)
	if len(toasts) == 0 {
		return
	}
	c := ui.Current()
	for _, msg := range toasts {
		c.Toast(msg)
	}
}

// busyLine is the strip at the foot of the window shown while a long task
// runs.
func (v *view) busyLine() {
	if v.busy == "" {
		return
	}
	p := v.pal
	ui.Row().Style(s.Height(30), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.BorderColor(p.hairline), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.Spinner().Style(s.Width(12), s.Height(12))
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
	b.Menu(func(menu *ui.Menu) { v.addMenu(menu) })
}

// tabGUID is the guid of the active tab, or "" when there is none.
func (v *view) tabGUID() string {
	if tab := v.tab(); tab != nil {
		return tab.GUID
	}
	return ""
}

// fileDropHalf makes half of an item a target for files dragged from another
// app, inserting them at at. A native drop says which element it is over, not
// where in it, so the halves say before or after; the line each half shows is
// fileDropLine, bound to fileMark.
func (v *view) fileDropHalf(half ui.Element, key string, tabGUID string, at int) {
	half.OnFileDrop(func(files []string) {
		v.setFileOver(key, false)
		v.later(func() { v.app.addPathsAt(files, tabGUID, at) })
	})
	half.OnFileDragOver(func(over bool) { v.setFileOver(key, over) })
}

// setFileOver records that files from another app are over key, or left it.
// Only one target can be under a native drag, so a new target replaces the
// old mark even if MyGo lost the old target's "left" call to a rebuild.
func (v *view) setFileOver(key string, over bool) {
	switch {
	case over:
		if v.fileMark.Peek() != key {
			v.fileMark.Set(key)
		}
	case v.fileMark.Peek() == key:
		v.fileMark.Set("")
	}
}

// fileOver reports whether files from another app are over key, for a cell
// that lights, as a blank, or a chip that outlines.
func (v *view) fileOver(key string) bool { return v.fileMark.Get() == key }

// fileOverCell reports whether files are over either half of the cell named
// name.
func (v *view) fileOverCell(name string) bool {
	key := v.fileMark.Get()
	return key == name+"<" || key == name+">" || key == name+"@"
}

// fileDropLine shows where files from another app would land, with the same
// bar an item drag draws: at the cell's left or right edge, bound to the file
// mark so crossing cells changes a binding and never rebuilds the grid under
// the drag.
func (v *view) fileDropLine(key string, after bool, p palette) {
	v.dropBar(after, p).Hidden(func() bool { return !v.fileOver(key) })
}

// The insertion line a drag shows is a single round accent bar centered between
// the two things it would land between: on the boundary between two cells, or in
// the middle of the gap between two page chips. Its thickness and height are the
// same everywhere, so dragging a tab or an item reads alike.
const (
	dropLineWidth  float32 = 2.5
	dropLineRadius float32 = 1.25
	dropLineHeight float32 = 20
)

// dropLineInset is how far past the edge it marks the bar reaches: half the gap
// between neighbors and half its own width, so it is centered in the gap and
// either neighbor shows it at the same place.
func dropLineInset(gap float32) float32 { return gap/2 + dropLineWidth/2 }

// dropTo turns the side a drop aims at into the index moveSlot takes: at is
// index when left of the slot, index+1 when right, in the slots as they are; a
// moved slot lands one place earlier once it leaves.
func dropTo(from, at int, copyItem bool) int {
	if copyItem || from >= at {
		return at
	}
	return at - 1
}

// body shows the pages of the window. Every page is mounted, and each shows
// while it is the one the window shows: turning a page is then a write to the
// signal the pages read, not a build, so a drag that starts on one page goes on
// over another, the item's cell staying mounted under it. A page that is not the
// one takes no room, paints nothing and takes no input, so what the window shows
// is one page — with a material behind it the pages cannot hide each other, and a
// page that painted would show through.
func (v *view) body() {
	if v.tab() == nil {
		v.emptyState()
		return
	}
	if v.prefs.ScrollView {
		v.scrollBody()
		return
	}
	ui.Box().Style(s.Grow(1)).Children(func() {
		ui.For(func() []CategoryNode { return v.app.store.Categories },
			func(tab CategoryNode) string { return tab.GUID },
			func(tab CategoryNode) { v.page(&tab) })
	})
}

// page shows one page's grid, or says how to fill it when it holds nothing.
func (v *view) page(tab *CategoryNode) {
	p := v.pal
	shown := func() bool { return v.shownTab() == tab.GUID }
	page := ui.Box().Key(tab.GUID).Style(
		s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill),
		s.Background(v.surface(p.bg)),
		// A page left during a drag stays unhidden so MyGo still has the
		// source cell of the drag preview; transparent and inert, it paints
		// nothing and takes no input.
		s.Opacity(func() float64 {
			if shown() {
				return 1
			}
			return 0
		}),
	).Hidden(func() bool {
		return !shown() && v.dragSource.Get().tab != tab.GUID
	}).IgnoreInput(func() bool { return !shown() })
	if v.backgroundShown() {
		page.Draw(v.drawBackground)
	}
	// A right click on the page's blank space opens the add menu, targeted at
	// this page; cells and blank cells keep their own menus.
	page.ContextMenu(func(m *ui.Menu) {
		v.addMenuFor(m, tab.GUID)
	})
	page.Children(func() {
		v.gridBody(tab)
	})
}

// pageView is what the window keeps for a page of its own.
type pageView struct {
	gridScroll *ui.ScrollState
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
	if ref.ok() && v.prefs.ScrollView {
		// In the scroll layout every page shows: the page chosen is the
		// current one, so keys, menus and page keys follow the chosen cell.
		if v.active.Peek() != ref.tab {
			v.setActive(ref.tab)
		}
	}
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
	if v.pages[ref.tab] == nil || ref.slot < 0 {
		return ui.Rect{}
	}
	tab := v.app.tab(ref.tab)
	if tab == nil {
		return ui.Rect{}
	}
	return v.cellRect(tab, ref.slot, v.icons())
}

// revealCell scrolls a page so that the chosen cell shows: the choice was made
// by the keys, which scrolled the grid themselves before it was a signal. The
// cell's place is computed, so the scroll moves without building anything.
func (v *view) revealCell(ref cellRef) {
	if v.ctx == nil {
		return
	}
	size := v.ctx.Size().Peek()
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	if v.prefs.ScrollView {
		tab := v.app.tab(ref.tab)
		if tab == nil || v.scrollState == nil {
			return
		}
		r := v.cellRect(tab, ref.slot, v.icons())
		top, bottom := headerHeight+scrollHeadHeight, size.Height-scrollGridMargin[2]
		y := v.scrollState.Y()
		switch {
		case r.Y < top:
			y -= top - r.Y
		case r.Y+r.H > bottom:
			y += r.Y + r.H - bottom
		}
		y = max(0, min(y, v.scrollState.MaxY()))
		if y != v.scrollState.Y() {
			v.scrollState.ScrollTo(0, y)
		}
		return
	}
	pv := v.pages[ref.tab]
	if pv == nil || ref.tab != v.tabGUID() {
		return
	}
	tab := v.tab()
	if tab == nil {
		return
	}
	r := v.cellRect(tab, ref.slot, v.icons())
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

// emptyState says how to fill a page without items: one sentence telling
// where the add menu is, under the page's icon.
func (v *view) emptyState() {
	p := v.pal
	m := v.msgs()
	ui.Column().Style(s.Grow(1), s.Padding(28), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Box().Style(s.Width(44), s.Height(44), s.Radius(12), s.Background(p.hover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(iconBox).Style(s.Width(20), s.Height(20), s.TextColor(p.faint))
		})
		ui.Text(m.NoFilesHint()).Style(s.FontSize(13), s.TextColor(p.muted))
	})
}

// msgs says the app's texts in the language the window shows.
func (v *view) msgs() locales.Messages { return locales.In(v.lang) }

// writePrefs writes the settings file through the app, recording its
// fingerprint without redrawing.
func (v *view) writePrefs() {
	_ = v.app.writeSettings()
}

// savePrefs writes the settings and redraws the window's structure.
func (v *view) savePrefs() {
	v.writePrefs()
	v.refresh()
}
