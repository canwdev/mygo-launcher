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
	v.searchOpen = true
	v.searchQuery = ""
	v.searchChosen = 0
	v.searchList.ScrollTo(0, s.Start)
	v.refresh()
}

// searchHits lists every item of every tab, ranked for the query: a name that
// matches exactly first, then a path that does, then those starting with it, and
// finally those merely containing it.
func (v *view) searchHits() []searchHit {
	q := strings.ToLower(strings.TrimSpace(v.searchQuery))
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
	c := ui.Current()
	if !v.searchOpen {
		return
	}
	p := v.pal
	m := v.msgs()
	hits := v.searchHits()
	if v.searchChosen >= len(hits) {
		v.searchChosen = max(0, len(hits)-1)
	}

	v.modal(&v.searchOpen, func() {
		ui.Column().Style(s.Width(dialogWidth(560)), s.Gap(8)).Children(func() {
			// The field follows MyGo Music's search field: a rounded fill with
			// the icon inside it, an accent edge and glow while it is focused,
			// and the input filling the field so a click anywhere on it types.
			field := ui.Row().Style(s.Height(38), s.Radius(10), s.Align(s.Stretch))
			// TODO(mygo 1.0): c.Focused(h) is gone: el.Focused() in a binding, or .OnFocus(fn), on the ui.Element itself
			if c.Focused(v.searchInput) {
				// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				field.Background(p.bg).Border(1, p.accent.Alpha(0.6)).
					Shadow(0, 0, 0, 3, p.accent.Alpha(0.25))
			} else {
				// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				field.Background(p.hover).Border(1, p.hairline)
			}
			field.Children(func() {
				end := float32(10)
				if v.searchQuery != "" {
					end = 30
				}
				// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep v.searchQuery in a *ui.Signal and pass it
				// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
				ui.TextInputBase(&v.searchQuery).
					Placeholder(m.SearchPrograms()).
					OnTextKey(func(k ui.TextKey) bool {
						switch k.Key {
						case ui.KeyDown:
							if len(hits) > 0 {
								v.searchChosen = min(v.searchChosen+1, len(hits)-1)
								v.searchList.ScrollIntoView(v.searchChosen)
							}
							return true
						case ui.KeyUp:
							v.searchChosen = max(v.searchChosen-1, 0)
							if len(hits) > 0 {
								v.searchList.ScrollIntoView(v.searchChosen)
							}
							return true
						case ui.KeyEnter:
							v.launchHit(hits, v.searchChosen)
							return true
						}
						return false
					}).Bind(&v.searchInput).AutoFocus().
					Style(s.FontSize(14), s.Grow(1), s.MinWidth(0), s.PaddingStart(34), s.PaddingEnd(end)).Label(m.SearchPrograms())

				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconSearch).Style(s.Width(14), s.Height(14), s.TextColor(p.muted), s.Position(s.Absolute), s.Left(11), s.Top(12)).IgnoreInput(true)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if v.searchQuery != "" {
					x := ui.ButtonBase().Style(s.Width(22), s.Height(22), s.Align(s.Center), s.Justify(s.Center), s.Position(s.Absolute), s.Right(5), s.Top(8)).
						KeepFocus().FocusRing(false).Label(m.Clear())
					fill := p.faint
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if x.Hovered() {
						fill = p.muted
					}
					x.Children(func() {
						// TODO(mygo 1.0): .Background(fill) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(14), s.Height(14), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.Background(fill)).Children(func() {
							// TODO(mygo 1.0): .TextColor(p.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Icon(iconX).Style(s.Width(8), s.Height(8), s.TextColor(p.bg))
						})
					})
					// TODO(mygo 1.0): this handler changes v.searchQuery, v.searchChosen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					x.OnClick(func() {
						v.searchQuery = ""
						v.searchChosen = 0
						v.searchList.ScrollTo(0, s.Start)
						v.refresh()
					})
				}
			})

			// An empty query only shows the field: the list appears with what
			// it found, or says there is nothing.
			if strings.TrimSpace(v.searchQuery) == "" {
				return
			}
			v.searchList.Selected = &v.searchChosen
			v.searchList.Key = func(i int) any { return hits[i].guid }
			v.searchList.Label = func(i int) string { return hits[i].name }
			// The list is as tall as its rows, up to a screenful: a List's
			// viewport must be told, or the rows below it overlap.
			height := float32(72)
			if len(hits) > 0 {
				height = float32(min(320, len(hits)*40))
			}
			// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
			ui.List(&v.searchList, len(hits), func(i int) {
				v.searchRow(hits[i], i)
			}).Style(s.Height(height)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(m.NoResults()).Style(s.FontSize(12), s.TextColor(p.muted), s.Padding(12))
			})
		})
	})
}

// searchRow is one result: the item runs when its row is clicked, and the
// crosshair on the right brings it into view in its tab.
func (v *view) searchRow(hit searchHit, index int) {
	p := v.pal
	chosen := index == v.searchChosen
	row := ui.Row().Style(s.Height(40), s.Padding(0, 10), s.Gap(10), s.Radius(8), s.Align(s.Center))
	if chosen {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(p.accent)
	}
	textColor, muted := p.text, p.muted
	if chosen {
		textColor, muted = p.onAccent, p.onAccent.Alpha(0.75)
	}
	row.OnClick(func() {
		v.launchHit(v.searchHits(), index)
	})
	row.Children(func() {
		if item := v.app.item(hit.guid); item != nil {
			v.itemIcon(item, 18, false, v.app.isMissing(item.GUID))
		}
		// TODO(mygo 1.0): .TextColor(textColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(hit.name).Style(s.SingleLine(true), s.FontSize(14), s.TextColor(textColor), s.Grow(1))
		where := hit.path
		if where == "" {
			where = hit.tabName
		}
		// TODO(mygo 1.0): .TextColor(muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(where).Style(s.SingleLine(true), s.FontSize(11), s.TextColor(muted), s.MaxWidth(s.Percent(35)))
		m := v.msgs()
		locate := iconButton(iconCross, 13, textColor, m.LocateInTab())
		locate.Tooltip(m.LocateIn(hit.tabName))
		locate.OnClick(func() { v.locateItem(hit.guid, hit.tabGUID) })
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		locate.Hidden(!chosen && !row.Hovered())
	})
}

// launchHit runs a search result and closes the overlay.
func (v *view) launchHit(hits []searchHit, index int) {
	if index < 0 || index >= len(hits) {
		return
	}
	hit := hits[index]
	v.searchOpen = false
	v.runItem(hit.guid)
	v.refresh()
}

// locateItem shows an item in its tab, scrolled into view and highlighted for a
// moment.
func (v *view) locateItem(guid, tabGUID string) {
	v.searchOpen = false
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
			pv.gridScroll.ScrollTo(0, max(y, 0), ui.Animation{})
			return
		}
	}
}
