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

func (v *view) openSearch() {
	v.searchOpen.Set(true)
	v.searchQuery.Set("")
	v.searchChosen.Set(0)
	// The overlay's layer is made while the view builds, so opening it asks
	// for a build.
	v.refresh()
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
	if !v.searchOpen.Peek() {
		return
	}
	p := v.pal
	m := v.msgs()

	v.modal(v.searchOpen, func() {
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
								v.searchChosen.Set(min(v.searchChosen.Peek()+1, len(hits)-1))
							}
							return true
						case ui.KeyUp:
							v.searchChosen.Set(max(v.searchChosen.Peek()-1, 0))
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
				if len(hits) == 0 && strings.TrimSpace(query.Get()) == "" {
					return
				}
				if len(hits) == 0 {
					ui.Text(m.NoResults()).Style(s.FontSize(12), s.TextColor(p.muted), s.Padding(12))
					return
				}
				// The list is as tall as its rows, up to a screenful. The
				// choice is capped here, not written: a shorter list shows the
				// last row chosen rather than none, and the rows read the
				// signal so the arrows change a binding, not the list.
				maxRows := min(len(hits), 8)
				last := max(0, len(hits)-1)
				ui.Column().Style(s.Gap(1)).Children(func() {
					for i := 0; i < maxRows; i++ {
						v.searchRow(hits[i], i, last)
					}
				})
			})
		})
	})
}

// searchRow is one result: the item runs when its row is clicked, and the
// crosshair on the right brings it into view in its tab. Whether it is the
// chosen row is a binding over the choice's signal, so an arrow key changes
// paint and nothing else: the rows, the field and its caret stay as they are.
// last caps the choice at the rows there are, for a shorter list.
func (v *view) searchRow(hit searchHit, index, last int) {
	p := v.pal
	chosen := func() bool { return min(v.searchChosen.Get(), last) == index }
	row := ui.Row().Style(
		s.Height(40), s.Padding(0, 10), s.Gap(10), s.Radius(8), s.Align(s.Center),
		s.Background(func() s.Color {
			if chosen() {
				return p.accent
			}
			return s.Color{}
		}),
		s.Hover(s.Background(p.hover)),
	)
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
		locate := iconButton(iconCross, 13, p.text, m.LocateInTab())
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
}

// launchHit runs a search result and closes the overlay.
func (v *view) launchHit(hits []searchHit, index int) {
	if index < 0 || index >= len(hits) {
		return
	}
	hit := hits[index]
	v.searchOpen.Set(false)
	v.runItem(hit.guid)
	v.refresh()
}

// locateItem shows an item in its tab, scrolled into view and highlighted for a
// moment.
func (v *view) locateItem(guid, tabGUID string) {
	v.searchOpen.Set(false)
	v.setActiveTab(tabGUID)
	v.locate = guid
	v.locateTill = time.Now().Add(1500 * time.Millisecond)
	v.later(func() { v.scrollTo(guid) })
	v.app.refresh()
	go func() {
		time.Sleep(1500 * time.Millisecond)
		v.app.dispatch(func() {
			if time.Now().After(v.locateTill) {
				v.locate = ""
			}
			v.refresh()
		})
	}()
}

// scrollTo brings an item's row, or cell, into the middle of the view.
func (v *view) scrollTo(guid string) {
	tab := v.tab()
	if tab == nil {
		return
	}
	m := v.icons()
	pv := v.pageState(tab)
	for i, slot := range tab.Slots {
		if slot != nil && *slot == guid {
			row := i / max(pv.gridCols, 1)
			y := gridMargin[0] + float32(row)*m.cellHeight
			pv.gridScroll.ScrollTo(0, max(y, 0))
			return
		}
	}
}
