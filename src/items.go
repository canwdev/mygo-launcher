package main

import (
	"github.com/google/uuid"
)

// tab returns the tab the window shows, falling back to the first one. It reads
// the page chosen without subscribing: what a build shows follows the signal
// only where it is bound (shownTab), and a build that read it would be built
// again for every page turned.
func (v *view) tab() *CategoryNode {
	if len(v.app.store.Categories) == 0 {
		return nil
	}
	if v.prefs.ScrollView {
		if tab := v.scrollTabAtTop(); tab != nil {
			return tab
		}
	}
	if tab := v.app.tab(v.active.Peek()); tab != nil {
		return tab
	}
	return &v.app.store.Categories[0]
}

// shownTab is the page the window shows: the one chosen while it is still there,
// and the first one when it went. It reads the choice, so what binds it — the
// pages, the chips — follows a page turned without being built again.
func (v *view) shownTab() string {
	if guid := v.active.Get(); v.app.hasTab(guid) {
		return guid
	}
	if len(v.app.store.Categories) > 0 {
		return v.app.store.Categories[0].GUID
	}
	return ""
}

// setActive makes guid the page the window shows, in the signal the pages and
// the chips read, and in the preference it is saved as. Every page is mounted,
// so this shows the page without building anything: a drag that crosses into
// another page goes on.
func (v *view) setActive(guid string) {
	v.prefs.ActiveTab = guid
	v.active.Set(guid)
}

// setActiveTab shows a page, centers the strip on its chip, and saves it as the
// one the window shows. Nothing is built for it: the pages are all there, and
// the one shown is a signal.
func (v *view) setActiveTab(guid string) {
	if v.prefs.ActiveTab == guid {
		return
	}
	v.setActive(guid)
	v.centerNav = true
	v.centerStrip()
	savePrefs(v.prefs)
	v.app.refreshVisibleSpecials()
}

// === Tabs ===

func (v *view) addTab() {
	v.addTabNamedAfter(v.msgs().NewTabName(), v.tabGUID())
}

// addTabNamed inserts a page with the given name after the current page, shows
// it and saves it.
func (v *view) addTabNamed(name string) {
	v.addTabNamedAfter(name, v.tabGUID())
}

// addTabNamedAfter puts a page with the given name directly after the page
// named by after, or at the end when that page is gone, shows it and saves it.
func (v *view) addTabNamedAfter(name, after string) {
	if name == "" {
		name = v.msgs().NewTabName()
	}
	cat := CategoryNode{GUID: uuid.NewString(), Name: name, Slots: []*string{}}
	cats := v.app.store.Categories
	at := len(cats)
	for i := range cats {
		if cats[i].GUID == after {
			at = i + 1
			break
		}
	}
	cats = append(cats, cat)
	copy(cats[at+1:], cats[at:])
	cats[at] = cat
	v.app.store.Categories = cats
	v.setActive(cat.GUID)
	v.centerNav = true
	v.savePrefs()
	v.app.save()
}

func (v *view) removeTab(guid string) {
	idx := -1
	for i := range v.app.store.Categories {
		if v.app.store.Categories[i].GUID == guid {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	v.app.store.Categories = append(v.app.store.Categories[:idx], v.app.store.Categories[idx+1:]...)
	if v.prefs.ActiveTab == guid {
		next := ""
		if len(v.app.store.Categories) > 0 {
			next = v.app.store.Categories[min(idx, len(v.app.store.Categories)-1)].GUID
		}
		v.setActive(next)
		v.savePrefs()
	}
	v.pruneOrphans()
	v.app.pruneIcons()
	v.app.save()
}

func (v *view) renameTab(guid, name string) {
	for i := range v.app.store.Categories {
		if v.app.store.Categories[i].GUID == guid {
			v.app.store.Categories[i].Name = name
			v.app.save()
			return
		}
	}
}

// duplicateTab copies a tab's arrangement of items; the items themselves are
// shared, as the pool is.
func (v *view) duplicateTab(guid string) {
	for i := range v.app.store.Categories {
		src := v.app.store.Categories[i]
		if src.GUID != guid {
			continue
		}
		copyTab := CategoryNode{
			GUID:  uuid.NewString(),
			Name:  src.Name,
			Slots: append([]*string{}, src.Slots...),
		}
		v.app.store.Categories = append(v.app.store.Categories, copyTab)
		v.setActive(copyTab.GUID)
		v.savePrefs()
		v.app.save()
		return
	}
}

func (v *view) moveTab(from, to int) {
	cats := v.app.store.Categories
	if from < 0 || from >= len(cats) || to < 0 || to >= len(cats) || from == to {
		return
	}
	tab := cats[from]
	cats = append(cats[:from], cats[from+1:]...)
	cats = append(cats[:to], append([]CategoryNode{tab}, cats[to:]...)...)
	v.app.store.Categories = cats
	v.app.save()
}

// === Items ===

// itemFields are the values of the item dialog.
type itemFields struct {
	Name       string
	Path       string
	Args       string
	WorkDir    string
	Icon       string
	RunAsAdmin bool
}

func (v *view) createItem(fields itemFields) {
	v.createItemIn(v.tabGUID(), fields)
}

// createItemIn adds the item to the named page, falling back to the current
// page when that page vanished while the dialog was open.
func (v *view) createItemIn(tabGUID string, fields itemFields) {
	tab := v.tab()
	if v.app.hasTab(tabGUID) {
		tab = v.app.tab(tabGUID)
	}
	if tab == nil {
		v.addTab()
		tab = v.tab()
		if tab == nil {
			return
		}
	}
	name := fields.Name
	if name == "" {
		name = defaultTitle(fields.Path)
	}
	if name == "" {
		return
	}
	guid := uuid.NewString()
	v.app.store.Apps[guid] = &AppItem{
		GUID:       guid,
		Name:       name,
		Path:       fields.Path,
		Args:       fields.Args,
		WorkingDir: fields.WorkDir,
		Icon:       fields.Icon,
		RunAsAdmin: fields.RunAsAdmin,
	}
	v.app.runtimeStats[guid] = 0
	v.app.setMissing(guid, !itemPresent(v.app.store.Apps[guid]))
	tab.Slots = append(tab.Slots, &guid)
	v.app.save()
	v.app.notify(v.msgs().ItemCreated())
}

func (v *view) updateItem(guid string, fields itemFields) {
	item := v.app.item(guid)
	if item == nil {
		return
	}
	if item.Path != fields.Path {
		item.Link = "" // the shortcut the item came from no longer describes it
	}
	oldIcon := item.Icon
	item.Name = fields.Name
	item.Path = fields.Path
	item.Args = fields.Args
	item.WorkingDir = fields.WorkDir
	item.Icon = fields.Icon
	item.RunAsAdmin = fields.RunAsAdmin
	v.app.setMissing(guid, !itemPresent(item))
	v.app.save()
	if oldIcon != item.Icon {
		v.app.clearDynamicIcon(guid)
		v.app.pruneIcons() // the icon it replaced, if nothing else uses it
	}
	v.app.notify(v.msgs().ItemUpdated())
}

func (v *view) removeItem(guid string) {
	v.app.clearDynamicIcon(guid)
	v.app.setMissing(guid, false)
	for i := range v.app.store.Categories {
		kept := v.app.store.Categories[i].Slots[:0]
		for _, slot := range v.app.store.Categories[i].Slots {
			if slot != nil && *slot == guid {
				continue
			}
			kept = append(kept, slot)
		}
		v.app.store.Categories[i].Slots = kept
	}
	v.pruneOrphans()
	v.app.pruneIcons()
	v.app.save()
}

// duplicateItem copies an item, with its own runtime, after slot.
func (v *view) duplicateItem(guid string, tabGUID string, slot int) {
	item := v.app.item(guid)
	tab := v.app.tab(tabGUID)
	if item == nil || tab == nil {
		return
	}
	copyItem := *item
	copyItem.GUID = uuid.NewString()
	copyItem.RuntimeMs = 0
	v.app.store.Apps[copyItem.GUID] = &copyItem
	v.app.runtimeStats[copyItem.GUID] = 0
	newGUID := copyItem.GUID
	at := clamp(slot+1, 0, len(tab.Slots))
	tab.Slots = append(tab.Slots[:at], append([]*string{&newGUID}, tab.Slots[at:]...)...)
	v.app.save()
}

// moveItemToTab moves an item (or copies it) to the end of another tab.
func (v *view) moveItemToTab(guid, tabGUID string, copyItem bool) {
	tab := v.app.tab(tabGUID)
	item := v.app.item(guid)
	if tab == nil || item == nil {
		return
	}
	if copyItem {
		v.duplicateItem(guid, tabGUID, len(tab.Slots)-1)
		return
	}
	for i := range v.app.store.Categories {
		kept := v.app.store.Categories[i].Slots[:0]
		for _, slot := range v.app.store.Categories[i].Slots {
			if slot != nil && *slot == guid {
				continue
			}
			kept = append(kept, slot)
		}
		v.app.store.Categories[i].Slots = kept
	}
	tab.Slots = append(tab.Slots, &guid)
	v.app.save()
}

// moveItemToTabAt moves an item (or copies it) into a tab at slot at, as a
// drop between its items does.
func (v *view) moveItemToTabAt(guid, tabGUID string, at int, copyItem bool) {
	tab := v.app.tab(tabGUID)
	item := v.app.item(guid)
	if tab == nil || item == nil {
		return
	}
	if copyItem {
		v.duplicateItem(guid, tabGUID, at-1)
		return
	}
	for i := range v.app.store.Categories {
		kept := v.app.store.Categories[i].Slots[:0]
		for _, slot := range v.app.store.Categories[i].Slots {
			if slot != nil && *slot == guid {
				continue
			}
			kept = append(kept, slot)
		}
		v.app.store.Categories[i].Slots = kept
	}
	at = clamp(at, 0, len(tab.Slots))
	tab.Slots = append(tab.Slots[:at], append([]*string{&guid}, tab.Slots[at:]...)...)
	v.app.save()
}

// moveBlankToTab moves a blank cell from one page to another at slot at. The
// scroll layout shows every page, so a hole can be carried across its sections.
func (v *view) moveBlankToTab(fromTab string, fromSlot int, toTab string, at int) {
	src, dst := v.app.tab(fromTab), v.app.tab(toTab)
	if src == nil || dst == nil || src == dst || fromSlot < 0 || fromSlot >= len(src.Slots) || src.Slots[fromSlot] != nil {
		return
	}
	src.Slots = append(src.Slots[:fromSlot], src.Slots[fromSlot+1:]...)
	at = clamp(at, 0, len(dst.Slots))
	dst.Slots = append(dst.Slots[:at], append([]*string{nil}, dst.Slots[at:]...)...)
	v.app.save()
}

// reorderSlots moves the value of slot from to slot to on the active page, or
// copies the item there.
func (v *view) reorderSlots(from, to int, copyItem bool) {
	v.reorderSlotsIn(v.tabGUID(), from, to, copyItem)
}

// reorderSlotsIn is reorderSlots on a named page: in the scroll layout every
// page is on screen, so a drag names its own.
func (v *view) reorderSlotsIn(tabGUID string, from, to int, copyItem bool) {
	tab := v.app.tab(tabGUID)
	if tab == nil {
		return
	}
	n := len(tab.Slots)
	if from < 0 || from >= n || to < 0 || to > n || from == to {
		return
	}
	src := tab.Slots[from]
	if copyItem {
		if src == nil {
			return // an empty cell copies nothing
		}
		item := v.app.item(*src)
		if item == nil {
			return
		}
		copyItem := *item
		copyItem.GUID = uuid.NewString()
		copyItem.RuntimeMs = 0
		v.app.store.Apps[copyItem.GUID] = &copyItem
		v.app.runtimeStats[copyItem.GUID] = 0
		guid := copyItem.GUID
		at := clamp(to, 0, len(tab.Slots))
		tab.Slots = append(tab.Slots[:at], append([]*string{&guid}, tab.Slots[at:]...)...)
		v.app.save()
		return
	}
	v.app.store.Categories[v.tabIndex(tab)].Slots = moveSlot(tab.Slots, from, to)
	v.app.save()
}

func (v *view) tabIndex(tab *CategoryNode) int {
	for i := range v.app.store.Categories {
		if &v.app.store.Categories[i] == tab {
			return i
		}
	}
	return -1
}

// moveSlot takes the value at from out, and puts it in before to.
func moveSlot(slots []*string, from, to int) []*string {
	moved := slots[from]
	rest := append(append([]*string{}, slots[:from]...), slots[from+1:]...)
	at := clamp(to, 0, len(rest))
	return append(rest[:at], append([]*string{moved}, rest[at:]...)...)
}

// insertEmptyAt puts an empty cell before slot index of the named page. It
// names the page rather than using the current one so that the scroll layout's
// sections, all of which show at once, each change their own slots.
func (v *view) insertEmptyAt(tabGUID string, index int) {
	tab := v.app.tab(tabGUID)
	if tab == nil {
		return
	}
	at := clamp(index, 0, len(tab.Slots))
	tab.Slots = append(tab.Slots[:at], append([]*string{nil}, tab.Slots[at:]...)...)
	v.app.save()
}

// deleteSlotAt removes an empty cell from the named page.
func (v *view) deleteSlotAt(tabGUID string, index int) {
	tab := v.app.tab(tabGUID)
	if tab == nil || index < 0 || index >= len(tab.Slots) || tab.Slots[index] != nil {
		return
	}
	tab.Slots = append(tab.Slots[:index], tab.Slots[index+1:]...)
	v.app.save()
}

// pruneOrphans drops items no tab refers to any more.
func (v *view) pruneOrphans() {
	referenced := map[string]bool{}
	for _, cat := range v.app.store.Categories {
		for _, slot := range cat.Slots {
			if slot != nil {
				referenced[*slot] = true
			}
		}
	}
	for guid := range v.app.store.Apps {
		if !referenced[guid] {
			delete(v.app.store.Apps, guid)
			delete(v.app.runtimeStats, guid)
		}
	}
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// dragItem is a value dragged from a row or a cell: the item and where it came
// from. A blank cell drags too, moving the hole it is: guid is empty then, and
// blank says so.
type dragItem struct {
	guid  string
	slot  int
	tab   string
	blank bool
}

// dropDragged puts a dropped item at slot at of tab: it reorders within the
// page it came from, or moves to another page, or copies either way. A blank
// moves the hole it is: on its own page, and in the scroll layout across the
// visible sections; a paged layout's chip still takes no hole.
func (v *view) dropDragged(dragged dragItem, tab *CategoryNode, at int, copyItem bool) {
	if tab == nil {
		return
	}
	if dragged.blank {
		if dragged.tab == tab.GUID {
			v.later(func() { v.reorderSlotsIn(tab.GUID, dragged.slot, dropTo(dragged.slot, at, false), false) })
		} else if v.prefs.ScrollView {
			fromTab, fromSlot, toTab, toAt := dragged.tab, dragged.slot, tab.GUID, at
			v.later(func() { v.moveBlankToTab(fromTab, fromSlot, toTab, toAt) })
		}
		return
	}
	if dragged.tab != tab.GUID {
		// Dragged from another page, which a drop between items brings here.
		v.later(func() { v.moveItemToTabAt(dragged.guid, tab.GUID, at, copyItem) })
		return
	}
	v.later(func() { v.reorderSlotsIn(tab.GUID, dragged.slot, dropTo(dragged.slot, at, copyItem), copyItem) })
}

// dragTab is a page dragged to another place in the strip: the page itself, as
// the chips are rows of their own and no longer know their place.
type dragTab struct {
	guid string
}

// tabIndexByGUID is where a page sits in the strip, -1 when it is not there.
func (v *view) tabIndexByGUID(guid string) int {
	for i := range v.app.store.Categories {
		if v.app.store.Categories[i].GUID == guid {
			return i
		}
	}
	return -1
}
