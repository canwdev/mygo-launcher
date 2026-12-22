package main

import (
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// searchHit is an item the search found, with the tab it is in.
type searchHit struct {
	guid    string
	name    string
	path    string
	tabGUID string
	tabName string
}

// The list of results keeps a screenful of rows and scrolls for the rest, so
// that the keys reach every hit: a row is searchRowHeight tall with a gap of
// one, and the list stops at searchListRows of them.
const (
	searchRowHeight = 40
	searchRowPitch  = searchRowHeight + 1
	searchListRows  = 8
)

func (v *view) openSearch() {
	v.searchOpen.Set(true)
	v.searchQuery.Set("")
	v.searchChosen.Set(0)
	v.searchScroll.ScrollTo(0, 0)
}

// searchHits lists every item of every tab, ranked for the query: a name that
// matches exactly first, then a path that does, then those starting with it, and
// finally those merely containing it.
func (v *view) searchHits() []searchHit {
	return v.searchHitsFor(v.searchQuery.Peek())
}

func (v *view) searchHitsFor(text string) []searchHit {
	q := strings.ToLower(strings.TrimSpace(text))
	if q == "" {
		return nil
	}
	var hits []searchHit
	for _, cat := range v.app.store.Categories {
		for _, slot := range cat.Slots {
			if slot == nil {
				continue
			}
			item := v.app.item(*slot)
			if item == nil {
				continue
			}
			name, path := strings.ToLower(item.Name), strings.ToLower(item.Path)
			if !strings.Contains(name, q) && !strings.Contains(path, q) {
				continue
			}
			hits = append(hits, searchHit{
				guid: item.GUID, name: item.Name, path: item.Path,
				tabGUID: cat.GUID, tabName: cat.Name,
			})
		}
	}
	rank := func(h searchHit) int {
		name, path := strings.ToLower(h.name), strings.ToLower(h.path)
		switch {
		case name == q:
			return 0
		case path == q:
			return 1
		case strings.HasPrefix(name, q):
			return 2
		case strings.HasPrefix(path, q):
			return 3
		default:
			return 4
		}
	}
	sort.SliceStable(hits, func(a, b int) bool { return rank(hits[a]) < rank(hits[b]) })
	return hits
}

// search is the search overlay: type to filter, Up and Down to choose, Enter to
// run the item, and the crosshair to jump to it in its tab.
func (v *view) search() {
	v.modal(v.searchOpen, func() {
		p := v.pal
		m := v.msgs()
		ui.Column().Style(s.Width(dialogWidth(560)), s.Gap(8)).Children(func() {
			// The field's text is the query the results follow: the field keeps
			// its own focus and caret, only what it found is built anew.
			query := v.searchQuery
			// The field follows MyGo Music's search field: a rounded fill with
			// the icon inside it, an accent edge and glow while it is focused,
			// and the input filling the field so a click anywhere on it types.
			field := ui.Row().Style(
				s.Height(38), s.Radius(10), s.Align(s.Stretch),
				s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.accent.Alpha(0.6)),
				s.Shadow(s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.accent.Alpha(0.25)}),
			)
			field.Children(func() {
				ui.TextInputBase(query).
					Placeholder(m.SearchPrograms()).
					OnTextKey(func(k ui.TextKey) bool {
						hits := v.searchHitsFor(query.Peek())
						switch k.Key {
						case ui.KeyDown:
							if len(hits) > 0 {
								v.chooseHit(min(v.searchChosen.Peek()+1, len(hits)-1), len(hits)-1)
							}
							return true
						case ui.KeyUp:
							v.chooseHit(max(v.searchChosen.Peek()-1, 0), len(hits)-1)
							return true
						case ui.KeyEnter:
							v.launchHit(hits, min(v.searchChosen.Peek(), len(hits)-1))
							return true
						}
						return false
					}).Ref(&v.searchInput).AutoFocus().
					// The end padding leaves room for the clear button, which
					// shows with the query: it is a constant, not a function,
					// as a style resolved outside a binding is read once.
					Style(s.FontSize(14), s.Grow(1), s.MinWidth(0), s.PaddingStart(34), s.PaddingEnd(30), s.Background(s.Transparent))

				ui.Icon(iconSearch).Style(s.Width(14), s.Height(14), s.TextColor(p.muted), s.Position(s.Absolute), s.Left(11), s.Top(12)).IgnoreInput(true)
				ui.Show(func() bool { return query.Get() != "" }, func() {
					x := ui.ButtonBase().Style(
						s.Width(22), s.Height(22), s.Align(s.Center), s.Justify(s.Center),
						s.Position(s.Absolute), s.Right(5), s.Top(8),
					).KeepFocus().FocusRing(false).Label(m.Clear())
					x.OnClick(func() {
						v.searchQuery.Set("")
						v.searchChosen.Set(0)
						v.searchScroll.ScrollTo(0, 0)
					})
					x.Children(func() {
						ui.Box().Style(
							s.Width(14), s.Height(14), s.Radius(7), s.Align(s.Center), s.Justify(s.Center),
							s.Background(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.Text)),
						).Children(func() {
							ui.Icon(iconX).Style(s.Width(8), s.Height(8), s.TextColor(p.bg))
						})
					})
				})
			})

			// An empty query only shows the field: the list appears with what
			// it found, or says there is nothing.
			ui.Dynamic(func() {
				hits := v.searchHitsFor(query.Get())
				// The rows of the last list go with it: the keys walk what
				// shows now.
				v.searchRows = v.searchRows[:0]
				if len(hits) == 0 && strings.TrimSpace(query.Get()) == "" {
					return
				}
				if len(hits) == 0 {
					ui.Text(m.NoResults()).Style(s.FontSize(12), s.TextColor(p.muted), s.Padding(12))
					return
				}
				// Every hit is a row of one scrolling list, not the first few
				// of a column: the keys walk the whole list and scroll it to
				// the row they choose (chooseHit). The choice itself is capped
				// in the rows, not written, so a shorter list shows the last
				// row chosen rather than none.
				//
				// The list shows whole rows: a row cut in half at its foot
				// reads as a result that failed to load.
				rows := min(searchListRows, len(hits))
				if room := int(searchListMax()+1) / searchRowPitch; rows > room {
					rows = room
				}
				height := float32(max(rows, 1))*searchRowPitch - 1
				// Kept for the keys, which scroll the list to the row they
				// choose, and for what says how much of it shows.
				v.searchListH = height
				ui.ScrollView().TrackScroll(v.searchScroll).
					Style(s.Height(height), s.NoShrink(true)).Children(func() {
					ui.Column().Style(s.Gap(1)).Children(func() {
						for i := range hits {
							v.searchRows = append(v.searchRows, v.searchRow(hits[i], i, len(hits)-1))
						}
					})
				})
			})
		})
	})
}

// searchListMax is how tall the list of results may be: the rows it keeps, or
// what a small window leaves under the field and the dialog's margins.
func searchListMax() float32 {
	return max(120, ui.Current().Size().Peek().Height-190)
}

// chooseHit makes a result row the chosen one and brings it into view: the
// rows below what the list shows are reached by the keys alone, so the list
// scrolls to the row they land on. The rows are the ones the list built last,
// which is this frame's.
func (v *view) chooseHit(index, last int) {
	index = max(0, min(index, last))
	v.searchChosen.Set(index)
	if index < len(v.searchRows) {
		v.searchRows[index].ScrollIntoView(ui.ScrollIntoViewOptions{})
	}
}

// searchRow is one result: the item runs when its row is clicked, and the
// crosshair on the right brings it into view in its tab. Whether it is the
// chosen row is a binding over the choice's signal, so an arrow key changes
// paint and nothing else: the rows, the field and its caret stay as they are.
// The pointer chooses the row it rests on, as it chooses a cell of the grid,
// so one row wears the accent whichever of the two put it there, and a hover
// never lights a second one. last caps the choice at the rows there are, for a
// shorter list.
func (v *view) searchRow(hit searchHit, index, last int) ui.Element {
	p := v.pal
	chosen := func() bool { return min(v.searchChosen.Get(), last) == index }
	row := ui.Row().Style(
		s.Height(searchRowHeight), s.Padding(0, 10), s.Gap(10), s.Radius(8), s.Align(s.Center),
		s.Background(func() s.Color {
			if chosen() {
				return p.accent
			}
			return s.Color{}
		}),
	)
	row.OnHover(func(in bool) {
		// Only what the pointer comes onto chooses: a row it already rests on
		// does not take the choice back from the keys.
		if in && !chosen() {
			v.searchChosen.Set(index)
		}
	})
	text := func() s.Color {
		if chosen() {
			return p.onAccent
		}
		return p.text
	}
	muted := func() s.Color {
		if chosen() {
			return p.onAccent.Alpha(0.75)
		}
		return p.muted
	}
	row.OnClick(func() {
		v.launchHit(v.searchHits(), index)
	})
	row.Children(func() {
		if item := v.app.item(hit.guid); item != nil {
			v.itemIcon(item, 18, false, v.app.isMissing(item.GUID))
		}
		ui.Text(hit.name).Style(s.SingleLine(true), s.FontSize(14), s.TextColor(text), s.Grow(1))
		where := hit.path
		if where == "" {
			where = hit.tabName
		}
		ui.Text(where).Style(s.SingleLine(true), s.FontSize(11), s.TextColor(muted), s.MaxWidth(s.Percent(35)))
		m := v.msgs()
		locate := iconButton(iconCross, 13, p.onAccent, m.LocateInTab())
		locate.Tooltip(m.LocateIn(hit.tabName))
		locate.OnClick(func() { v.locateItem(hit.guid, hit.tabGUID) })
		// The crosshair shows on the row the pointer rests on, and on the one
		// chosen. It is a plain opacity, not ui.LiveOpacity: a state's
		// attributes must be constants (LiveOpacity inside s.Hover panics),
		// and nothing here is animated.
		locate.Style(s.Opacity(func() float64 {
			if chosen() {
				return 1
			}
			return 0
		}))
		locate.Style(s.Hover(s.Opacity(1)))
	})
	return row
}

// launchHit runs a search result and closes the overlay.
func (v *view) launchHit(hits []searchHit, index int) {
	if index < 0 || index >= len(hits) {
		return
	}
	hit := hits[index]
	v.searchOpen.Set(false)
	v.runItem(hit.guid)
}

// locateItem shows an item in its tab, scrolled into view and highlighted for a
// moment. The highlight is a signal the cell binds, and the scroll a pending
// ScrollTo: locating changes no structure.
func (v *view) locateItem(guid, tabGUID string) {
	v.searchOpen.Set(false)
	v.setActiveTab(tabGUID)
	v.locate.Set(guid)
	if v.locateCancel != nil {
		v.locateCancel()
	}
	if c := v.ctx; c != nil {
		v.locateCancel = c.After(1500*time.Millisecond, func() {
			if v.locate.Peek() == guid {
				v.locate.Set("")
			}
		})
	}
	// The located cell becomes the keyboard's choice and focus, so Enter runs
	// it and the arrows go on from it in either layout.
	if tab := v.app.tab(tabGUID); tab != nil {
		for i, slot := range tab.Slots {
			if slot == nil || *slot != guid {
				continue
			}
			ref := cellRef{tab: tab.GUID, slot: i}
			v.keyboardNav.Set(true)
			v.choose(ref, false)
			v.keyFocus.Set(ref)
			break
		}
	}
	v.later(func() { v.scrollTo(guid, tabGUID) })
}

// scrollTo brings an item's row, or cell, into the middle of the view.
func (v *view) scrollTo(guid, tabGUID string) {
	tab := v.app.tab(tabGUID)
	if tab == nil {
		tab = v.tab()
	}
	if tab == nil {
		return
	}
	m := v.icons()
	cols, _ := v.gridGeometry(m)
	for i, slot := range tab.Slots {
		if slot == nil || *slot != guid {
			continue
		}
		row := i / max(cols, 1)
		if v.prefs.ScrollView {
			if v.scrollState == nil {
				return
			}
			top := v.scrollSectionTop(tab.GUID, cols, m.cellHeight)
			y := top + scrollHeadHeight + scrollGridMargin[0] + float32(row)*m.cellHeight
			v.scrollState.ScrollTo(0, max(y-scrollHeadHeight, 0))
			return
		}
		pv := v.pageState(tab)
		y := gridMargin[0] + float32(row)*m.cellHeight
		pv.gridScroll.ScrollTo(0, max(y, 0))
		return
	}
}
