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
		if v.hover.Peek() != key || v.active.Peek() != key.tab || v.overlayOpen() {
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
