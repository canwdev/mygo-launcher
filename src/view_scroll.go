package main

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The scroll layout joins every page in one scroll: each page is a section
// header over its grid. These are its measurements; the grid columns are the
// same as the paged layout's (gridFit).
const scrollHeadHeight float32 = 28

var scrollGridMargin = [4]float32{8, 8, 8, 8}

// toggleScrollView flips the layout, as the window icon and the settings do.
func (v *view) toggleScrollView() {
	v.setScrollView(!v.prefs.ScrollView)
}

// setScrollView keeps the layout preference and rebuilds both windows. Turning
// the scroll layout on brings the current page into view; turning it off lets
// the paged layout center its chip again.
func (v *view) setScrollView(on bool) {
	v.prefs.ScrollView = on
	v.hoverIgnoredTab = ""
	v.wheelSum = 0
	if on {
		v.scrollPending = v.prefs.ActiveTab
		clear(v.tabRects)
	} else {
		v.scrollPending = ""
		v.centerNav = true
	}
	v.changedSettings()
}

// scrollBody shows every page as a section of one vertical scroll, each with
// a header and its grid below it.
func (v *view) scrollBody() {
	if v.scrollState == nil {
		v.scrollState = ui.NewScrollState()
	}
	scroll := ui.ScrollView().TrackScroll(v.scrollState).Style(s.Grow(1))
	// Blank space outside any section still belongs to the layout under the
	// pointer; a section's own menu takes the click when there is one.
	scroll.ContextMenu(func(m *ui.Menu) {
		v.addMenuFor(m, v.scrollAddTab())
	})
	scroll.Children(func() {
		content := ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, gridMargin[2], 0))
		if v.backgroundShown() {
			content.Draw(v.drawBackground)
		}
		content.ContextMenu(func(m *ui.Menu) {
			v.addMenuFor(m, v.scrollAddTab())
		})
		content.Children(func() {
			ui.For(func() []CategoryNode { return v.app.store.Categories },
				func(tab CategoryNode) string { return tab.GUID },
				func(tab CategoryNode) { v.scrollSection(&tab) })
		})
	})
}

// scrollSection is one page of the scroll layout: a header over its grid. The
// header jumps to the section's top and opens the page's menu on a right
// click; a drop on the section outside its cells appends to its end.
func (v *view) scrollSection(tab *CategoryNode) {
	p := v.pal
	m := v.icons()
	m.titleBox = titleRoom(m.gridFont)
	guid, name := tab.GUID, tab.Name
	beside := cellRef{tab: guid, slot: -1}
	sec := ui.Column().Style(s.Width(s.Fill))
	// A right click on the section's blank space opens the add menu for this
	// section; its header and cells keep their own menus.
	sec.ContextMenu(func(m *ui.Menu) {
		v.addMenuFor(m, guid)
	})
	sec.OnDrop(func(dragged dragItem, _ ui.Point) {
		v.dropDragged(dragged, v.app.tab(guid), len(tab.Slots), false)
	})
	sec.OnDragOver(func(_ dragItem, over bool) {
		if over {
			v.dragMark.Set(dropMark{section: guid})
		} else if v.dragMark.Peek().section == guid {
			v.dragMark.Set(dropMark{})
		}
	})
	sec.OnFileDrop(func(files []string) {
		v.app.addPaths(files, guid)
	})
	sec.Children(func() {
		head := ui.ButtonBase().Key("scroll-head-"+guid).Style(
			s.Width(s.Fill), s.Height(scrollHeadHeight), s.Padding(0, 16), s.Gap(8),
			s.Align(s.Center), s.Justify(s.Start),
			s.Opacity(func() float64 {
				if v.chipLifted(guid) {
					return 0.4
				}
				return 1
			}),
		).Label(name).FocusRing(false)
		head.OnClick(func() {
			v.hideHeaderTip("")
			v.setActiveTab(guid)
			v.scrollSectionIntoView(guid)
		})
		v.scrollHeadDrop(head, tab, beside)
		v.contextMenu(head, func() []menuEntry {
			return v.tabMenu(guid, name)
		})
		head.Children(func() {
			ui.Text(name).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true), s.TextColor(p.text), s.Shrink(1), s.MinWidth(0))
			ui.Text(strconv.Itoa(tabItemCount(tab))).Style(s.FontSize(11), s.TextColor(p.muted))
			// One bottom hairline under every section header.
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
				s.Height(1), s.Background(p.hairline),
			).IgnoreInput(true)
			v.scrollHeadLines(guid, beside, p)
		})
		if len(tab.Slots) > 0 {
			v.gridGrid(tab, m, scrollGridMargin)
		}
		// A dropped item or blank that lands on this section (its header or
		// the space outside its cells) appends to it: outline the whole
		// section so the target page is clear while something is carried.
		ui.Box().Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.Radius(8), s.Background(p.accent.Alpha(0.06)),
			s.BorderWidth(1.5), s.BorderColor(p.accent),
		).IgnoreInput(true).Hidden(func() bool { return !v.sectionDropTarget(guid) })
	})
}

// sectionDropTarget reports whether a scroll section is the drop target of
// what is being dragged: its own section mark, or a cell in it. The source cell
// itself does not light its section.
func (v *view) sectionDropTarget(guid string) bool {
	m := v.dragMark.Get()
	if m.section == guid {
		return true
	}
	if m.cell.tab != guid || m.cell.slot < 0 {
		return false
	}
	src := v.dragSource.Get()
	return !(src.tab == m.cell.tab && src.slot == m.cell.slot)
}

// scrollHeadDrop makes a section header reorder pages by dragging it onto
// another section header, before or after it by where the pointer is.
func (v *view) scrollHeadDrop(head ui.Element, tab *CategoryNode, beside cellRef) {
	guid := tab.GUID
	head.Drag(dragTab{guid: guid})
	head.OnDragging(func(dragging bool) {
		lifted := ""
		if dragging {
			lifted = guid
		} else if v.dragMark.Peek().cell == beside {
			v.dragMark.Set(dropMark{})
		}
		if v.chipDragging.Peek() != lifted {
			v.chipDragging.Set(lifted)
		}
	})
	head.OnDragMove(func(dragged dragTab, at ui.Point) {
		if dragged.guid == guid {
			return
		}
		top := v.scrollHeadTop(guid)
		v.dragMark.Set(dropMark{cell: beside, after: at.Y > top+scrollHeadHeight/2})
	})
	head.OnDragOver(func(_ dragTab, over bool) {
		if !over && v.dragMark.Peek().cell == beside {
			v.dragMark.Set(dropMark{})
		}
	})
	head.OnDrop(func(dragged dragTab, at ui.Point) {
		if dragged.guid == guid {
			return
		}
		from, to := v.tabIndexByGUID(dragged.guid), v.tabIndexByGUID(guid)
		if from < 0 || to < 0 || from == to {
			return
		}
		at_ := to
		if at.Y > v.scrollHeadTop(guid)+scrollHeadHeight/2 {
			at_++
		}
		if landed := dropTo(from, at_, false); landed != from {
			v.later(func() { v.moveTab(from, landed) })
		}
	})
}

// scrollHeadLines shows where a dragged page lands on a section header: a
// horizontal accent bar across the header's top or bottom edge.
func (v *view) scrollHeadLines(guid string, beside cellRef, p palette) {
	for _, after := range [2]bool{false, true} {
		e := ui.Box().Style(
			s.Position(s.Absolute), s.Left(16), s.Right(16), s.Height(dropLineWidth),
			s.Radius(dropLineRadius), s.Background(p.accent),
		)
		if after {
			e.Style(s.Bottom(-dropLineWidth / 2))
		} else {
			e.Style(s.Top(-dropLineWidth / 2))
		}
		e.IgnoreInput(true).Hidden(func() bool {
			if v.chipLifted(guid) {
				return true
			}
			m := v.dragMark.Get()
			return m.cell != beside || m.after != after
		})
	}
}

// scrollHeadTop is where a section's header sits in the window.
func (v *view) scrollHeadTop(guid string) float32 {
	tab := v.app.tab(guid)
	if tab == nil {
		return headerHeight
	}
	m := v.icons()
	cols, _ := v.gridGeometry(m)
	top := v.scrollSectionTop(guid, cols, m.cellHeight)
	scrollY := float32(0)
	if v.scrollState != nil {
		scrollY = v.scrollState.Y()
	}
	return headerHeight + top - scrollY
}

// scrollSectionHeight is how tall one section is in the scroll content: its
// header and its grid, with no gap between sections.
func scrollSectionHeight(tab *CategoryNode, cols int, cellHeight float32) float32 {
	h := scrollHeadHeight
	if n := len(tab.Slots); n > 0 {
		rows := (n + max(cols, 1) - 1) / max(cols, 1)
		h += scrollGridMargin[0] + float32(rows)*cellHeight + scrollGridMargin[2]
	}
	return h
}

// scrollSectionTop is where a page's section starts in the scroll content,
// computed from the pages' heights rather than read from the elements.
func (v *view) scrollSectionTop(guid string, cols int, cellHeight float32) float32 {
	var y float32
	for i := range v.app.store.Categories {
		tab := &v.app.store.Categories[i]
		if tab.GUID == guid {
			return y
		}
		y += scrollSectionHeight(tab, cols, cellHeight)
	}
	return 0
}

// scrollTabAtTop is the page whose section covers the top of the scroll
// content: the current page in the scroll layout, written back to
// prefs.ActiveTab as the view scrolls.
func (v *view) scrollTabAtTop() *CategoryNode {
	if len(v.app.store.Categories) == 0 {
		return nil
	}
	m := v.icons()
	cols, _ := v.gridGeometry(m)
	y := v.scrollY
	var current *CategoryNode
	var top float32
	for i := range v.app.store.Categories {
		tab := &v.app.store.Categories[i]
		if current != nil && top > y+scrollGridMargin[0] {
			break
		}
		current = tab
		top += scrollSectionHeight(tab, cols, m.cellHeight)
	}
	if current == nil {
		current = &v.app.store.Categories[0]
	}
	return current
}

// scrollSectionIntoView scrolls the joined pages so a page's section starts at
// the top. The state scrolls the container on its next layout.
func (v *view) scrollSectionIntoView(guid string) {
	if v.scrollState == nil {
		return
	}
	m := v.icons()
	cols, _ := v.gridGeometry(m)
	v.scrollState.ScrollTo(0, v.scrollSectionTop(guid, cols, m.cellHeight))
}

// scrollAddTab is the page an add menu on the scroll layout's blank space
// belongs to: the section under the pointer, or the last section below all of
// them, falling back to the current page.
func (v *view) scrollAddTab() string {
	if tab := v.scrollSectionAt(v.pointerX, v.pointerY); tab != nil {
		return tab.GUID
	}
	if len(v.app.store.Categories) > 0 && v.scrollState != nil && v.ctx != nil {
		m := v.icons()
		cols, _ := v.gridGeometry(m)
		y := v.pointerY - headerHeight + v.scrollState.Y()
		var top float32
		for i := range v.app.store.Categories {
			top += scrollSectionHeight(&v.app.store.Categories[i], cols, m.cellHeight)
		}
		if y >= top {
			return v.app.store.Categories[len(v.app.store.Categories)-1].GUID
		}
	}
	return v.tabGUID()
}

// scrollSectionAt returns the page whose section covers a point of the window.
func (v *view) scrollSectionAt(x, y float32) *CategoryNode {
	if v.scrollState == nil {
		return nil
	}
	m := v.icons()
	cols, _ := v.gridGeometry(m)
	contentY := y - headerHeight + v.scrollState.Y()
	var top float32
	for i := range v.app.store.Categories {
		tab := &v.app.store.Categories[i]
		h := scrollSectionHeight(tab, cols, m.cellHeight)
		if contentY >= top && contentY < top+h {
			return tab
		}
		top += h
	}
	return nil
}

// scrollSlotAt returns the page and slot at a point of the scroll layout, if
// it is on a cell.
func (v *view) scrollSlotAt(x, y float32) (*CategoryNode, int, bool) {
	if v.scrollState == nil {
		return nil, 0, false
	}
	m := v.icons()
	cols, track := v.gridGeometry(m)
	contentY := y - headerHeight + v.scrollState.Y()
	x0 := x - gridMargin[3]
	if x0 < 0 {
		return nil, 0, false
	}
	col := int(x0 / track)
	if col >= cols {
		return nil, 0, false
	}
	var top float32
	for i := range v.app.store.Categories {
		tab := &v.app.store.Categories[i]
		h := scrollSectionHeight(tab, cols, m.cellHeight)
		if contentY >= top && contentY < top+h {
			gy := contentY - top - scrollHeadHeight - scrollGridMargin[0]
			if gy < 0 || len(tab.Slots) == 0 {
				return nil, 0, false
			}
			slot := int(gy/m.cellHeight)*cols + col
			if slot < 0 || slot >= len(tab.Slots) {
				return nil, 0, false
			}
			return tab, slot, true
		}
		top += h
	}
	return nil, 0, false
}
