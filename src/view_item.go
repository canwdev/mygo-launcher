package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// runtimeField shows an item's accumulated time, with what a running process is
// adding. Clicking it edits the runtime. It returns the field, which the grid
// places in a cell's corner.
func (v *view) runtimeField(c *ui.Context, item *AppItem, st ItemState) ui.Element {
	p := v.pal
	guid := item.GUID
	color := p.muted
	// A running process locks the runtime only while its clock is moving.
	timed := st.Running && v.app.store.Settings.AutoTime

	m := v.msgs()
	hint := m.AutoTiming()
	if timed {
		hint = m.RuntimeRunningHint()
	}
	// An item with no time yet shows the clock alone: the placeholder would
	// only add dashes to a cell that has nothing to say.
	text := ""
	if v.baseline(guid) > 0 || v.liveMs(guid) > 0 {
		text = v.runtimeText(guid)
	}
	field := ui.Row(c).Gap(4).AlignItems(ui.Center).Padding(2, 5).Radius(5)
	field.Tooltip(hint)
	if !timed {
		field.Cursor(ui.CursorPointer)
	}
	if field.Hovered() && !timed && !v.keyboardNav {
		field.Background(p.hover)
	}
	field.OnClick(func() {
		if !timed {
			v.openRuntime(guid)
		}
	})
	field.Children(func() {
		ui.Icon(c, iconClock).Size(11, 11).TextColor(color)
		if text != "" {
			ui.Text(c, text).FontSize(11.5).FontFeatures("tnum").TextColor(color)
		}
	})
	return field
}

// titleMinSize is the smallest size an item's name shrinks to: a name still too
// long for two lines at that size is cut with an ellipsis.
const titleMinSize float32 = 9

// titleTwoLine is the size a name that needs two lines is drawn at, against the
// grid's font: a long name takes two lines, and smaller type there keeps the
// cells even and the words from running edge to edge.
const titleTwoLine float32 = 0.85

// titleRoom is the room a name keeps under its icon: two lines of the grid's
// font, whether the name wraps to them or not. A line is measured at four times
// the font, as the text system measures type smaller than its own with the
// default line, which is taller than the type's.
func titleRoom(c *ui.Context, font float32) float32 {
	probe := 4 * font
	_, h := c.MeasureText(0, ui.Span{Text: "M", Size: probe, Weight: 500})
	return 2 * h / probe * font
}

// titleTop is where an item's icon sits in its cell: as high as the height that
// centers a one-line name puts it, and no higher than the two lines of room
// under it allow, so that a name wrapping to a second line grows down under its
// icon instead of lifting it.
func titleTop(m iconMetrics) float32 {
	centered := (m.cellHeight - m.gridIcon - cellGap - m.titleBox/2) / 2
	return min(centered, m.cellHeight-m.gridIcon-cellGap-m.titleBox)
}

// titleKey names a measured name: the name, the font it is drawn at, and the
// width it must keep to.
type titleKey struct {
	name  string
	font  float32
	width float32
}

// titleFit is the size an item's name is drawn at. A name that keeps one line at
// a smaller size takes it, down to titleMinSize: a name a little smaller reads
// better than one wrapped in two lines. A name too long for one line even then
// keeps two, at titleTwoLine of the grid's font, and smaller where it needs more
// room than two lines, down to titleMinSize, where the ellipsis cuts what is
// left. A name measured once is kept, as every frame builds the page anew.
func (v *view) titleFit(c *ui.Context, name string, m iconMetrics) float32 {
	width := m.titleWidth()
	if width <= 0 || name == "" {
		return m.gridFont
	}
	key := titleKey{name: name, font: m.gridFont, width: width}
	if size, ok := v.titleSizes[key]; ok {
		return size
	}
	line := titleLine(c, m.gridFont)
	smallest := max(titleMinSize, m.gridFont*0.7)
	// largest is the largest size at or below the grid's font where the name
	// keeps within lines lines, and 0 where none of them, down to the smallest,
	// holds it.
	largest := func(lines int) float32 {
		room := float32(lines)*line + 0.5
		for size := m.gridFont; size >= smallest; size -= 0.5 {
			if _, h := c.MeasureText(width, ui.Span{Text: name, Size: size, Weight: 500}); h <= room {
				return size
			}
		}
		return 0
	}
	size := smallest
	if one := largest(1); one > 0 {
		size = one
	} else if two := largest(2); two > 0 {
		// Two lines: a size down from the grid's font, so that a long name is
		// smaller than the names around it and its lines stay clear of the
		// cell's edges.
		size = max(min(two, halfStep(m.gridFont*titleTwoLine)), smallest)
	}
	if v.titleSizes == nil {
		v.titleSizes = map[titleKey]float32{}
	} else if len(v.titleSizes) >= 4096 {
		clear(v.titleSizes) // names renamed away must not pile up
	}
	v.titleSizes[key] = size
	return size
}

// titleLine is the height the text system counts a line of type at, whatever
// the size of the type: a name's height against it counts the lines it wraps
// into, which is how a name is told apart from one that takes two.
func titleLine(c *ui.Context, size float32) float32 {
	_, h := c.MeasureText(0, ui.Span{Text: "M", Size: size, Weight: 500})
	return max(h, size)
}

// halfStep rounds a size down to half a DIP, the steps sizes are chosen in.
func halfStep(size float32) float32 { return float32(int(size*2)) / 2 }

// itemTitle draws an item's name under its icon: the room of two lines whether
// the name takes them or not, and the size that keeps it within them.
func (v *view) itemTitle(c *ui.Context, name string, m iconMetrics, color ui.Color) {
	ui.Box(c).Height(m.titleBox).AlignItems(ui.Center).Children(func() {
		ui.Text(c, name).FontSize(v.titleFit(c, name, m)).FontWeight(500).MaxLines(2).
			TextAlign(ui.Center).MaxWidth(m.titleWidth()).TextColor(color)
	})
}

// itemIcon shows an item's cached icon, or its initial when it has none. With
// badge, the administrator shield sits in its bottom-left corner; with gray,
// the icon is drawn without its colors. It returns the icon's box, which the
// grid places in its cell.
func (v *view) itemIcon(c *ui.Context, item *AppItem, size float32, badge, gray bool) ui.Element {
	p := v.pal
	box := ui.Box(c).Size(size, size)
	box.Children(func() {
		if src := v.app.iconImage(item); src != nil {
			img := ui.Image(c, src).Size(size, size).Fit(ui.Contain)
			if gray {
				img.Grayscale()
			}
		} else {
			fallback := ui.Box(c).Size(size, size).Radius(size / 4).Background(p.hover).Center()
			fallback.Children(func() {
				ui.Text(c, initial(item.Name)).FontSize(size * 0.42).FontWeight(600).TextColor(p.muted)
			})
		}
		if badge {
			v.adminBadge(c, size)
		}
	})
	return box
}

// adminBadge marks an elevated item over the bottom-left corner of its icon,
// as Windows marks its shortcuts.
func (v *view) adminBadge(c *ui.Context, iconSize float32) {
	d := max(13, iconSize*0.3)
	badge := ui.Box(c).Absolute().Left(0).Bottom(0).Size(d, d).Radius(999).
		Center().Background(v.pal.bg).Role(ui.RoleImage).
		Label(v.msgs().RunAsAdministrator())
	badge.Children(func() {
		ui.Icon(c, iconShield).Size(d*0.72, d*0.72).TextColor(c.Theme().Warning)
	})
}

func initial(name string) string {
	for _, r := range name {
		return strings.ToUpper(string(r))
	}
	return "?"
}

// isLocated reports whether a search result brought this item into view a
// moment ago.
func (v *view) isLocated(guid string) bool {
	return guid != "" && guid == v.locate && time.Now().Before(v.locateTill)
}
