package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// itemTooltipDelay is how long the pointer rests on an item before its name
// shows, the same delay MyGo's own tooltips use.
const itemTooltipDelay = 600 * time.Millisecond

// itemTipState is the item tooltip showing, if any: the cell it hangs over and
// the name it says.
type itemTipState struct {
	key  cellRef
	name string
}

// armItemTip shows the item's name once the pointer has rested on its cell a
// moment. The pointer leaving or pressing the cell cancels it; the tooltip is
// the view's own layer without Escape, so Escape still puts the launcher away
// as it does without a tip.
func (v *view) armItemTip(key cellRef, name string) {
	v.cancelItemTip()
	if v.ctx == nil || v.overlayOpen() {
		return
	}
	v.itemTipCancel = v.ctx.After(itemTooltipDelay, func() {
		v.itemTipCancel = nil
		if v.hover.Peek() != key || !v.prefs.ScrollView && v.active.Peek() != key.tab || v.overlayOpen() {
			return
		}
		v.itemTip.Set(itemTipState{key: key, name: name})
	})
}

func (v *view) cancelItemTip() {
	if v.itemTipCancel != nil {
		v.itemTipCancel()
		v.itemTipCancel = nil
	}
}

// hideItemTip takes the tooltip away when it belongs to key, or to any cell
// when key is zero, and stops one waiting to show.
func (v *view) hideItemTip(key cellRef) {
	v.cancelItemTip()
	if cur := v.itemTip.Peek(); cur.key.ok() && (!key.ok() || cur.key == key) {
		v.itemTip.Set(itemTipState{})
	}
}

// itemTooltip adds the item-name tooltip a card shows while the pointer rests
// on it. It is attached over the card in a layer with no Escape handler, so the
// launcher's Escape shortcut still runs while the tip shows.
func (v *view) itemTooltip(anchor ui.Element, key cellRef, name string, p palette) {
	ui.Show(func() bool { return v.itemTip.Get().key == key }, func() {
		ui.AttachTo(anchor, ui.Placement{Side: ui.SideTop, Align: s.Center, Offset: 6}, func(tip ui.Element) {
			tip.Style(
				s.MaxWidth(320), s.Padding(4, 8), s.Radius(5),
				s.Background(p.sidebar), s.TextColor(p.text),
				s.FontSize(12),
				s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}),
			).Role(ui.RoleTooltip)
			ui.Text(name)
		})
	})
}

// headerTipState is the top bar's self-drawn tooltip: the element it hangs
// over and the words it says, the window title or a control's label.
type headerTipState struct {
	id   string
	text string
}

// armHeaderTip shows the tooltip once the pointer has rested on the header
// element a moment. It runs the window's own context, so a tooltip in either
// window waits with that window's clock.
func (v *view) armHeaderTip(ctx *ui.Context, id, text string) {
	v.cancelHeaderTip()
	if ctx == nil || v.overlayOpen() {
		return
	}
	v.headerTipCancel = ctx.After(itemTooltipDelay, func() {
		v.headerTipCancel = nil
		if v.headerTipHover != id || v.overlayOpen() {
			return
		}
		v.headerTip.Set(headerTipState{id: id, text: text})
	})
}

func (v *view) cancelHeaderTip() {
	if v.headerTipCancel != nil {
		v.headerTipCancel()
		v.headerTipCancel = nil
	}
}

// hideHeaderTip takes the tooltip away when it belongs to id, or to any
// element when id is empty, and stops one waiting to show.
func (v *view) hideHeaderTip(id string) {
	if id == "" || v.headerTipHover == id {
		v.headerTipHover = ""
	}
	v.cancelHeaderTip()
	if cur := v.headerTip.Peek(); cur.id != "" && (id == "" || cur.id == id) {
		v.headerTip.Set(headerTipState{})
	}
}

// attachHeaderTip makes anchor show the self-drawn tooltip text while the
// pointer rests on it, below it, in a layer with no Escape handler: Escape
// still puts the launcher away or closes the settings window. A press hides
// the tooltip before the control acts.
func (v *view) attachHeaderTip(anchor ui.Element, ctx *ui.Context, id, text string, p palette, hideOnPress bool) {
	anchor.OnHover(func(in bool) {
		if in {
			v.headerTipHover = id
			v.armHeaderTip(ctx, id, text)
			return
		}
		if v.headerTipHover == id {
			v.hideHeaderTip(id)
		}
	})
	if hideOnPress {
		// A control hides its tooltip as it is pressed; a title-bar drag
		// handle leaves the pointer's own hover to take it away.
		anchor.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				v.hideHeaderTip(id)
			}
		})
	}
	ui.Show(func() bool { return v.headerTip.Get().id == id }, func() {
		ui.AttachTo(anchor, ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}, func(tip ui.Element) {
			tip.Style(
				s.MaxWidth(320), s.Padding(4, 8), s.Radius(5),
				s.Background(p.sidebar), s.TextColor(p.text),
				s.FontSize(12),
				s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2)}),
			).Role(ui.RoleTooltip)
			ui.Text(func() string { return v.headerTip.Get().text })
		})
	})
}
