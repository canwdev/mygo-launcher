package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// launchCooldown keeps a double click from running an item twice.
const launchCooldown = time.Second

// itemMenu is an item's menu, opened by a right click on its cell.
func (v *view) itemMenu(item *AppItem, tabGUID string, slot int) []menuEntry {
	guid, name := item.GUID, item.Name
	msgs := v.msgs()
	// A shell folder or a URL has no file to show in Explorer, so its entry
	// opens it instead.
	open := menuEntry{icon: iconFolderOpen, label: msgs.RevealInFolder(), action: func() {
		v.later(func() { v.app.notifyErr(v.app.reveal(guid)) })
	}}
	if isShellTarget(item.Path) {
		open = menuEntry{icon: iconArrowUpRight, label: msgs.OpenMain(), action: func() {
			v.later(func() { v.runItem(guid) })
		}}
	}
	entries := []menuEntry{
		{icon: iconEdit, label: msgs.Edit(), action: func() {
			v.later(func() { v.openEdit(guid) })
		}},
		{icon: iconCopy, label: msgs.Duplicate(), action: func() {
			v.later(func() { v.duplicateItem(guid, tabGUID, slot) })
		}},
		{icon: iconSquarePlus, label: msgs.InsertEmpty(), action: func() {
			v.later(func() { v.insertEmptyAt(tabGUID, slot) })
		}},
		open,
		{},
		{icon: iconRename, label: msgs.Rename(), action: func() {
			v.later(func() { v.openItemRename(guid, name) })
		}},
		{icon: iconTrash, label: msgs.Remove(), action: func() {
			v.later(func() { v.ask(msgs.RemoveItemConfirm(name), func() { v.removeItem(guid) }) })
		}},
	}
	// The shell's own context menu, for files, folders and shell folders.
	// Packaged apps and URLs have none. Stored paths may be relative to the
	// data base, as launching resolves them.
	shellPath := item.Path
	if shellPath != "" && !isShellTarget(shellPath) {
		shellPath = absPath(shellPath)
	}
	shellActions := canUseShellActions(shellPath)
	if shellActions {
		entries = append(entries, menuEntry{}, menuEntry{icon: iconMenu, label: msgs.SystemMenu(), action: func() {
			// The native menu pumps its own messages; show it after this frame.
			v.app.dispatch(func() {
				v.app.notifyErr(showShellMenu(shellPath))
				v.app.refresh()
			})
		}})
	}
	// A special object's own entries, as emptying the Recycle Bin. They read
	// the shell, and this runs only while the menu opens.
	if sp := specialItemFor(item.Path); sp != nil && sp.Menu != nil {
		entries = append(entries, sp.Menu(v, item)...)
	}
	// The shell's properties page is the last entry, as in Explorer's menu.
	if shellActions {
		entries = append(entries, menuEntry{icon: iconProperties, label: msgs.Properties(), action: func() {
			v.app.dispatch(func() { v.app.notifyErr(showItemProperties(shellPath)) })
		}})
	}
	return entries
}

// runItem runs an item: executables are tracked, so their runtime accumulates
// until they exit and they can be stopped. A launch may wait on an elevation
// prompt, so it runs on a goroutine; what it changes comes back through the
// window.
func (v *view) runItem(guid string) {
	if at, ok := v.launchAt[guid]; ok && time.Since(at) < launchCooldown {
		return
	}
	item := v.app.item(guid)
	if item == nil {
		return
	}
	v.launchAt[guid] = time.Now()
	wasMissing := v.app.isMissing(guid)
	plan, err := v.app.planLaunch(guid)
	if err != nil {
		if err != errAlreadyRunning {
			v.app.notify(err.Error())
		}
		return
	}
	if wasMissing {
		v.refresh() // the item is back, so its dimming goes now
	}
	go v.app.runLaunch(plan)
}

// launchTabItems runs every item of a page, in slot order. Empty slots and
// items that are missing from the store are skipped; each launch keeps the
// same checks as a click, so missing paths and already-running programs are
// reported or ignored as usual.
func (v *view) launchTabItems(guid string) {
	tab := v.app.tab(guid)
	if tab == nil {
		return
	}
	for _, slot := range tab.Slots {
		if slot != nil {
			v.runItem(*slot)
		}
	}
}

func (v *view) stopItem(guid string) {
	if err := v.app.stop(guid); err != nil {
		v.app.notify(err.Error())
	}
}

// === Runtime ===

// baseline is an item's accumulated runtime, without what a running process is
// adding now.
// baseline is the time an item had before this session's run of it. The app
// keeps it, so it is read from the app rather than from the frame's snapshot of
// the items' states: a time recorded while a cell stands (a process that
// stopped, a dialog that saved) shows as the cell shows it, without the grid
// being built again.
func (v *view) baseline(guid string) int64 {
	if ms, ok := v.app.runtimeStats[guid]; ok {
		return ms
	}
	if item := v.app.item(guid); item != nil {
		return item.RuntimeMs
	}
	return 0
}

// liveMs is what this session adds to the runtime: the time the tracked process
// has been running, while auto timing is on.
func (v *view) liveMs(guid string) int64 {
	if !v.app.store.Settings.AutoTime {
		return 0
	}
	st, ok := v.states[guid]
	if !ok || !st.Running || st.StartAt <= 0 {
		return 0
	}
	live := st.RuntimeMs + (time.Now().UnixMilli() - st.StartAt)
	if live > st.RuntimeMs {
		return live - st.RuntimeMs
	}
	return 0
}

// runtimeText spells an item's runtime as a row shows it: "1h2m", and what is
// being added now as "(+ 3m)".
func (v *view) runtimeText(guid string) string {
	text := formatRuntime(v.baseline(guid))
	if ms := v.liveMs(guid); ms > 0 {
		text += " (+ " + formatRuntime(ms) + ")"
	}
	return text
}

// === Dialogs ===

// openRuntime opens the dialog that edits an item's runtime. Only a program
// that is timed has one; a folder's or a file's cell shows no timer to open it
// from.
func (v *view) openRuntime(guid string) {
	if !timeableItem(v.app.item(guid)) {
		return
	}
	v.runtimeGUID = guid
	v.runtimeMinutes.Set(strconv.FormatInt(v.baseline(guid)/60000, 10))
	v.runtimeOpen.Set(true)
}

func (v *view) openEdit(guid string) {
	item := v.app.item(guid)
	if item == nil {
		return
	}
	v.editOpen.Set(true)
	v.editNew, v.editGUID = false, guid
	v.editName.Set(item.Name)
	v.editPath.Set(item.Path)
	v.editArgs.Set(item.Args)
	v.editWorkDir.Set(item.WorkingDir)
	v.editIcon.Set(item.Icon)
	v.editIconIndex.Set("0")
	v.editAdmin.Set(item.RunAsAdmin)
}

// updateIconFromDialog regenerates the icon from the fields as they are in the
// dialog, not from the stored item, and puts the cached path in the icon field.
// A shortcut kept for the item is used while the path still names that item;
// editing the path drops the old shortcut from the source.
func (v *view) updateIconFromDialog() {
	path := strings.TrimSpace(v.editPath.Peek())
	link := ""
	if !v.editNew && v.editGUID != "" {
		if item := v.app.item(v.editGUID); item != nil &&
			path == strings.TrimSpace(item.Path) {
			link = item.Link
		}
	}
	icon, err := v.app.cachedIconFor(link, path, v.editArgs.Peek())
	if err != nil {
		v.app.notify(err.Error())
		return
	}
	v.editIcon.Set(icon)
	v.editIconIndex.Set("0")
}

// convertFromDialog stores the edited item's paths absolute or relative, and
// shows the stored forms in the dialog.
func (v *view) convertFromDialog(absolute bool) {
	if v.editGUID == "" {
		return
	}
	if err := v.app.convertItemPath(v.editGUID, absolute); err != nil {
		v.app.notify(err.Error())
		return
	}
	if item := v.app.item(v.editGUID); item != nil {
		v.editPath.Set(item.Path)
		v.editWorkDir.Set(item.WorkingDir)
		v.editIcon.Set(item.Icon)
	}
}

func (v *view) openCreate() {
	v.openCreateIn(v.tabGUID())
}

// openCreateIn opens the item dialog for a new item on the named page, so the
// add menu can create on the page the user right-clicked rather than wherever
// the current scroll position later says.
func (v *view) openCreateIn(tabGUID string) {
	if !v.app.hasTab(tabGUID) {
		v.addTab()
		tabGUID = v.tabGUID()
	}
	v.editNewTab = tabGUID
	v.editOpen.Set(true)
	v.editNew, v.editGUID = true, ""
	v.editName.Set("")
	v.editPath.Set("")
	v.editArgs.Set("")
	v.editWorkDir.Set("")
	v.editIcon.Set("")
	v.editAdmin.Set(false)
	v.editIconIndex.Set("0")
}

func (v *view) saveItemDialog() {
	icon, err := v.app.customIcon(v.editIcon.Peek(), iconIndex(v.editIconIndex.Peek()))
	if err != nil {
		v.app.notify(err.Error())
		return // the dialog stays open, to choose another icon
	}
	fields := itemFields{
		Name:       strings.TrimSpace(v.editName.Peek()),
		Path:       strings.TrimSpace(v.editPath.Peek()),
		Args:       strings.TrimSpace(v.editArgs.Peek()),
		WorkDir:    strings.TrimSpace(v.editWorkDir.Peek()),
		Icon:       icon,
		RunAsAdmin: v.editAdmin.Peek(),
	}
	if v.editNew {
		v.createItemIn(v.editNewTab, fields)
	} else {
		v.updateItem(v.editGUID, fields)
	}
	v.editOpen.Set(false)
}

func (v *view) openItemRename(guid, name string) {
	v.renameOpen.Set(true)
	v.renameTitle = v.msgs().Rename()
	v.renameName.Set(name)
	v.renameGUID = guid
	v.renameTabGUID = ""
	v.renameNewTab = false
	v.renameNewAfter = ""
}

// applyRename saves the name the rename dialog holds.
func (v *view) applyRename() {
	name := strings.TrimSpace(v.renameName.Peek())
	if name == "" {
		if !v.renameNewTab {
			return
		}
		name = v.msgs().NewTabName()
	}
	switch {
	case v.renameNewTab:
		v.addTabNamedAfter(name, v.renameNewAfter)
		v.renameNewTab = false
		v.renameNewAfter = ""
	case v.renameGUID != "":
		v.updateItem(v.renameGUID, v.itemFields(v.renameGUID, name))
	case v.renameTabGUID != "":
		v.renameTab(v.renameTabGUID, name)
	}
	v.renameOpen.Set(false)
}

// iconIndex reads the icon index field: the first icon when it is not a
// number. A negative index is a resource ID, as the shell's picker returns
// for icons a file holds only by ID.
func iconIndex(text string) int {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0
	}
	return n
}

// itemFields reads an item's values, with name replacing its own.
func (v *view) itemFields(guid, name string) itemFields {
	item := v.app.item(guid)
	if item == nil {
		return itemFields{Name: name}
	}
	return itemFields{
		Name:       name,
		Path:       item.Path,
		Args:       item.Args,
		WorkDir:    item.WorkingDir,
		Icon:       item.Icon,
		RunAsAdmin: item.RunAsAdmin,
	}
}

// === Store-wide actions ===

// beginDataAction takes the settings' Data page busy flag, or reports false
// when another action there is still running.
func (v *view) beginDataAction() bool {
	if v.dataBusy == nil {
		return true
	}
	if v.dataBusy.Peek() {
		return false
	}
	v.dataBusy.Set(true)
	return true
}

// endDataAction lets the settings' Data page buttons be pressed again.
func (v *view) endDataAction() {
	if v.dataBusy != nil {
		v.dataBusy.Set(false)
	}
}

// batchUpdateIcons draws every auto icon again, and takes in the icons still
// outside the app's folders: the paths are read on the main thread, the icons
// on a goroutine, and the result is applied back on the main thread.
func (v *view) batchUpdateIcons() {
	if !v.beginDataAction() {
		return
	}
	type job struct {
		guid             string
		link, path, args string
		customPath       string
		icon             bool // the item's own icon, outside the app's folders
	}
	var jobs []job
	for guid, item := range v.app.store.Apps {
		if item == nil {
			continue
		}
		switch {
		case item.Icon != "" && !allowedIcon(item.Icon):
			jobs = append(jobs, job{guid: guid, customPath: absPath(item.Icon), icon: true})
		case isAutoIcon(item.Icon):
			if item.Link == "" && item.Path == "" {
				continue
			}
			jobs = append(jobs, job{guid: guid, link: item.Link, path: item.Path, args: item.Args})
		}
	}
	v.app.setBusy(v.msgs().UpdatingIcons())
	go func() {
		type result struct{ guid, icon string }
		results := make([]result, 0, len(jobs))
		for _, j := range jobs {
			icon := ""
			if j.icon {
				icon, _ = v.app.customIcon(j.customPath, 0)
			} else {
				icon, _ = v.app.cachedIconFor(j.link, j.path, j.args)
			}
			if icon != "" {
				results = append(results, result{j.guid, icon})
			}
		}
		v.app.dispatch(func() {
			v.endDataAction()
			v.app.setBusy("")
			for _, r := range results {
				item := v.app.item(r.guid)
				if item == nil {
					continue
				}
				if old := item.Icon; old != "" {
					if isAutoIcon(old) || isCustomIcon(old) {
						_ = os.Remove(absPath(old))
					}
					delete(v.app.icons, old)
				}
				item.Icon = r.icon
			}
			v.app.saveSettings()
			v.app.notifySettings(v.msgs().UpdatedIcons(len(results)))
		})
	}()
}

// checkAvailability checks every item's file or folder, on a goroutine since a
// network path may be slow, and dims the items that are gone. Items the check
// no longer covers, as shell targets, lose their dimming.
func (v *view) checkAvailability() {
	if !v.beginDataAction() {
		return
	}
	type check struct{ guid, path string }
	var checks []check
	missing := map[string]bool{}
	for guid, item := range v.app.store.Apps {
		if item == nil {
			continue
		}
		switch {
		case isShellTarget(item.Path):
			// The shell resolves it; there is no file to check.
		case item.Path == "":
			if item.WorkingDir == "" {
				missing[guid] = true
				continue
			}
			checks = append(checks, check{guid, absPath(item.WorkingDir)})
		default:
			checks = append(checks, check{guid, resolveLaunchPath(item.Path)})
		}
	}
	run := func() {
		for _, c := range checks {
			if !fileExists(c.path) {
				missing[c.guid] = true
			}
		}
		v.app.dispatch(func() {
			v.endDataAction()
			v.app.setBusy("")
			v.app.missing = missing
			v.app.refresh()
			v.app.notifySettings(v.msgs().AvailabilityChecked(len(missing)))
		})
	}
	if v.app.win == nil {
		run() // tests: there is no message loop to wait for
		return
	}
	v.app.setBusy(v.msgs().CheckAvailability())
	go run()
}

func (v *view) convertPaths(absolute bool) {
	if !v.beginDataAction() {
		return
	}
	defer v.endDataAction()
	m := v.msgs()
	v.app.setBusy(m.ConvertingPaths())
	v.app.convertPaths(absolute)
	v.app.setBusy("")
	if absolute {
		v.app.notifySettings(m.ConvertedToAbsolute())
	} else {
		v.app.notifySettings(m.ConvertedToRelative())
	}
}

// refreshData applies an edit made by hand and says so, as "Refresh" does.
func (v *view) refreshData() {
	if !v.beginDataAction() {
		return
	}
	defer v.endDataAction()
	if msg := v.app.storeFileEventMessage(); msg != "" {
		v.app.notifySettings(msg)
	}
	v.app.refresh()
	v.app.notifySettings(v.msgs().DataRefreshed())
}
