package main

import "github.com/egoist/mygo/ui"

// 1.0's widgets take a signal, where 0.x took a pointer to a field. The
// launcher keeps its state in plain fields, so these wrap one: the widget edits
// the signal, and the signal writes back to the field. A change that the view
// itself must draw again asks for another build (view.refresh), which is how the
// view has always worked.

// bindStr hands a widget a field's text.
func bindStr(p *string) *ui.Signal[string] {
	sig := ui.NewSignal(*p)
	ui.Watch(sig.Get, func(v, _ string) {
		if v != *p {
			*p = v
		}
	})
	return sig
}

// bindBool hands a widget a field's switch.
func bindBool(p *bool) *ui.Signal[bool] {
	sig := ui.NewSignal(*p)
	ui.Watch(sig.Get, func(v, _ bool) {
		if v != *p {
			*p = v
		}
	})
	return sig
}

// bindInt hands a widget a field's number.
func bindInt(p *int) *ui.Signal[int] {
	sig := ui.NewSignal(*p)
	ui.Watch(sig.Get, func(v, _ int) {
		if v != *p {
			*p = v
		}
	})
	return sig
}

// bindFloat hands a widget a field's number.
func bindFloat(p *float64) *ui.Signal[float64] {
	sig := ui.NewSignal(*p)
	ui.Watch(sig.Get, func(v, _ float64) {
		if v != *p {
			*p = v
		}
	})
	return sig
}

// bindChoice hands a widget the text of a field, and builds the view again when
// the user picks another: the view draws what the choice picked.
func (v *view) bindChoice(p *string) *ui.Signal[string] {
	sig := ui.NewSignal(*p)
	ui.Watch(sig.Get, func(x, _ string) {
		if x != *p {
			*p = x
			v.refresh()
		}
	})
	return sig
}

// switchTo is a switch on a field: the user turns it, the field follows, and
// onChange runs after it.
func switchTo(p *bool, label string, onChange func()) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Switch(sig, label).OnChange(func() {
		*p = sig.Peek()
		onChange()
	})
}

// switchFunc is a switch on a value that functions read and write.
func switchFunc(get func() bool, label string, onChange func(bool)) ui.Element {
	sig := ui.NewSignal(get())
	return ui.Switch(sig, label).OnChange(func() { onChange(sig.Peek()) })
}

// sliderTo is a slider on a field, which follows it as the user moves it.
func sliderTo(p *float64, lo, hi float64, label string, onChange func(float64)) ui.Element {
	sig := ui.NewSignal(*p)
	return ui.Slider(sig, lo, hi).Label(label).OnChange(func() {
		*p = sig.Peek()
		onChange(*p)
	})
}
