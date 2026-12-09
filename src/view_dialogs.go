package main

import (
	"path/filepath"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dialogs builds the window's dialogs; each shows while its flag is true.
func (v *view) dialogs() {
	v.itemDialog()
	v.runtimeDialog()
	v.renameDialog()
	v.confirmDialog()
}

// labeled stacks a small label over a field.
func (v *view) labeled(label string, fn func()) {
	ui.Column().Style(s.Gap(4)).Children(func() {
		// TODO(mygo 1.0): .TextColor(v.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(v.pal.muted))
		fn()
	})
}

// browseButton asks for something on a goroutine, since a system dialog blocks,
// and puts the answer in set.
func (v *view) browseButton(label string, pick func() string, set func(string)) {
	ui.Button(label).OnClick(func() {
		go func() {
			if picked := pick(); picked != "" {
				v.app.dispatch(func() {
					set(picked)
					v.refresh()
				})
			}
		}()
	})
}

// pickIconWithShell opens the shell's own icon picker for the icon field,
// which returns the file and the index in one go. The dialog blocks, so it
// runs on a goroutine; the answer comes back on the main thread, and without a
// window (tests) it runs at once.
func (v *view) pickIconWithShell() {
	start, index := "", 0
	if iconTakesIndex(v.editIcon) {
		start = absPath(v.editIcon)
		index = iconIndex(v.editIconIndex)
	}
	apply := func(path string, i int) {
		v.editIcon = v.app.storedPick(path)
		v.editIconIndex = strconv.Itoa(i)
		v.refresh()
	}
	if v.app.win == nil {
		if path, i, ok := showIconPicker(nil, start, index); ok {
			apply(path, i)
		}
		return
	}
	go func() {
		if path, i, ok := showIconPicker(v.app.win, start, index); ok {
			v.app.dispatch(func() { apply(path, i) })
		}
	}()
}

// itemDialog creates an item or edits one.
func (v *view) itemDialog() {
	if !v.editOpen.Peek() {
		return
	}
	p := v.pal
	m := v.msgs()
	title := m.EditItem()
	if v.editNew {
		title = m.CreateItem()
	}
	v.modal(v.editOpen, func() {
		// TODO(mygo 1.0): .Width(dialogWidth(480)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(dialogWidth(480)), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(title).Style(s.FontSize(17), s.FontWeight(700))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if !v.editNew {
					// The guid identifies the item in the data file; it is
					// not editable, so it is a caption rather than a field.
					// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(m.ItemID(v.editGUID)).Style(s.FontSize(10.5), s.TextColor(p.faint), s.SingleLine(true))
				}
			})

			// The fields scroll in a small window, so the buttons below stay
			// reachable.
			// TODO(mygo 1.0): .MaxHeight(dialogBodyMax()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.MaxHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.ScrollView().Style(s.MaxHeight(dialogBodyMax())).Children(func() {
				ui.Column().Style(s.Gap(6), s.Padding(0, 2, 6, 2)).Children(func() {
					v.itemDialogFields()
				})
			})

			// The actions that change the stored item, moved here from its
			// context menu, sit behind the icon button at the start of the
			// button row, so the dialog keeps a single row of buttons.
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				if !v.editNew {
					v.itemActionsButton()
				}
				ui.Box().Style(s.Grow(1))
				ui.Button(m.Cancel()).OnClick(func() { v.editOpen.Set(false); v.refresh() })
				ui.PrimaryButton(m.Save()).OnClick(v.saveItemDialog)
			})
		})
	})
}

// itemActionsButton is the icon button at the start of the dialog's button
// row: its menu holds the actions that change the stored item.
func (v *view) itemActionsButton() {
	m := v.msgs()
	item := v.app.item(v.editGUID)
	autoIcon := item != nil && (isAutoIcon(item.Icon) || !allowedIcon(item.Icon))
	b := iconButton(iconMenu, 16, v.pal.muted, m.MoreActions())
	b.Tooltip(m.MoreActions())
	b.PopoverMenuButton(func(menu *ui.Menu) {
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		menu.Item(m.UpdateIcon()).OnClick(func() {
			if autoIcon {
				v.updateIconFromDialog()
			}
		})
		menu.Item(m.ConvertToAbsolute()).OnClick(func() {
			v.convertFromDialog(true)
		})
		menu.Item(m.ConvertToRelative()).OnClick(func() {
			v.convertFromDialog(false)
		})
	})
}

// dialogBodyMax is how tall a dialog's scrolling body may be: what the window
// leaves once the title, the buttons, the gaps and the modal's margins are in.
// It keeps only that room, so a small window shows as many fields as it can.
func dialogBodyMax() float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	size := c.Size().Get()
	return max(140, size.Height-170)
}

// dialogWidth is how wide a dialog's content may be: its preferred width, or
// less in a narrow window, so the fields and buttons stay inside the modal's
// margins and padding.
func dialogWidth(preferred float32) float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	size := c.Size().Get()
	return min(preferred, size.Width-c.Theme().Space(20))
}

// itemDialogFields builds the editable fields of the item dialog.
func (v *view) itemDialogFields() {
	p := v.pal
	m := v.msgs()

	v.labeled(m.Name(), func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.editName in a *ui.Signal and pass it
		ui.TextInput(bindStr(&v.editName)).Placeholder(m.NameHint()).OnSubmit(func() {
			v.saveItemDialog()
		}).Label(m.Name())
	})

	v.labeled(m.Path(), func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.editPath in a *ui.Signal and pass it
			ui.TextInput(bindStr(&v.editPath)).Label(m.Path()).Style(s.Grow(1))
			v.browseButton(m.Browse(), func() string {
				return v.app.pickFile(dirname(v.editPath))
			}, func(p string) { v.editPath = p })
		})
	})

	v.labeled(m.Args(), func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.editArgs in a *ui.Signal and pass it
		ui.TextInput(bindStr(&v.editArgs)).Placeholder(m.Optional()).Label(m.Args())
	})

	v.labeled(m.WorkingDirectory(), func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.editWorkDir in a *ui.Signal and pass it
			ui.TextInput(bindStr(&v.editWorkDir)).Label(m.WorkingDirectory()).Style(s.Grow(1))
			v.browseButton(m.Browse(), func() string {
				start := v.editWorkDir
				if start == "" {
					start = dirname(v.editPath)
				}
				return v.app.pickDirectory(start)
			}, func(p string) { v.editWorkDir = p })
		})
	})

	// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep v.editAdmin in a *ui.Signal and pass it
	ui.Checkbox(bindBool(&v.editAdmin), m.RunAsAdministrator())

	v.labeled(m.Icon(), func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.editIcon in a *ui.Signal and pass it
			ui.TextInput(bindStr(&v.editIcon)).Placeholder(m.IconAuto()).Label(m.Icon()).Style(s.Grow(1))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if iconTakesIndex(v.editIcon) {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(m.IconIndex()).Style(s.FontSize(11), s.TextColor(p.muted))
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.editIconIndex in a *ui.Signal and pass it
				ui.TextInput(bindStr(&v.editIconIndex)).Label(m.IconIndex()).Style(s.Width(44)).Tooltip(m.IconIndexHint())
			}
			iconButton(iconGrid, 16, p.muted, m.SystemIcon()).
				Tooltip(m.SystemIcon()).OnClick(func() {
				v.pickIconWithShell()
			})
			v.browseButton(m.Browse(), func() string {
				start := dirname(absPath(v.editIcon))
				if start == "" {
					start = dirname(v.editPath)
				}
				return v.app.pickIcon(start)
			}, func(p string) { v.editIcon = p; v.editIconIndex = "0" })
			ui.Button(m.Clear()).OnClick(func() {
				v.editIcon = ""
				v.editIconIndex = "0"
				v.refresh()
			})
		})
	})
}

// dirname is the folder a picker starts in: the one of a path, if any.
func dirname(p string) string {
	if p == "" {
		return ""
	}
	p = strings.TrimRight(p, `\/`)
	if p == "" {
		return ""
	}
	if !strings.ContainsAny(p, `\/`) && !(len(p) >= 2 && p[1] == ':') {
		return ""
	}
	return filepath.Dir(p)
}

// runtimeDialog edits an item's accumulated runtime: exactly, in minutes, or an
// hour at a time with the buttons under the field.
func (v *view) runtimeDialog() {
	if !v.runtimeOpen.Peek() {
		return
	}
	p := v.pal
	guid := v.runtimeGUID
	item := v.app.item(guid)
	if item == nil {
		v.runtimeOpen.Set(false)
		return
	}
	current := v.baseline(guid)
	m := v.msgs()

	minutes := 0
	if n, err := strconv.Atoi(strings.TrimSpace(v.runtimeMinutes)); err == nil {
		minutes = max(0, n)
	}
	preview := formatRuntime(int64(minutes) * 60000)

	v.modal(v.runtimeOpen, func() {
		// TODO(mygo 1.0): .Width(dialogWidth(460)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(dialogWidth(460)), s.Gap(10)).Children(func() {
			ui.Text(m.EditRuntime()).Style(s.FontSize(17), s.FontWeight(700))

			v.labeled(m.RuntimeMinutes(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.runtimeMinutes in a *ui.Signal and pass it
				ui.TextInput(bindStr(&v.runtimeMinutes)).OnSubmit(func() {
					v.saveRuntime()
				}).Label(m.RuntimeMinutes())
			})
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(m.RuntimeCurrent(formatRuntime(current), preview)).
				Style(s.FontSize(11), s.TextColor(p.muted))

			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Button("-1h").Tooltip(m.SubtractHour()).
					OnClick(func() { v.adjustRuntime(-60) })
				ui.Button("-30m").Tooltip(m.SubtractHalfHour()).
					OnClick(func() { v.adjustRuntime(-30) })
				ui.Button("+30m").Tooltip(m.AddHalfHour()).
					OnClick(func() { v.adjustRuntime(30) })
				ui.Button("+1h").Tooltip(m.AddHour()).
					OnClick(func() { v.adjustRuntime(60) })
			})

			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(m.Cancel()).OnClick(func() { v.runtimeOpen.Set(false); v.refresh() })
				ui.PrimaryButton(m.Save()).OnClick(v.saveRuntime)
			})
		})
	})
}

// adjustRuntime moves the minutes waiting to be saved by delta, never below
// zero. The dialog stays open, so the buttons can be pressed repeatedly, and
// nothing is written until Save.
func (v *view) adjustRuntime(delta int) {
	minutes := 0
	if n, err := strconv.Atoi(strings.TrimSpace(v.runtimeMinutes)); err == nil {
		minutes = max(0, n)
	}
	v.runtimeMinutes = strconv.Itoa(max(0, minutes+delta))
	v.refresh()
}

func (v *view) saveRuntime() {
	minutes, err := strconv.Atoi(strings.TrimSpace(v.runtimeMinutes))
	if err != nil {
		v.app.notify(v.msgs().RuntimeInvalid())
		return
	}
	if err := v.app.setRuntimeMs(v.runtimeGUID, int64(max(0, minutes))*60000); err != nil {
		v.app.notify(err.Error())
		return
	}
	v.runtimeOpen.Set(false)
}

// renameDialog renames an item or a tab.
func (v *view) renameDialog() {
	if !v.renameOpen.Peek() {
		return
	}
	v.modal(v.renameOpen, func() {
		// TODO(mygo 1.0): .Width(dialogWidth(380)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(dialogWidth(380)), s.Gap(12)).Children(func() {
			ui.Text(v.renameTitle).Style(s.FontSize(17), s.FontWeight(700))
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v.renameName in a *ui.Signal and pass it
			ui.TextInput(bindStr(&v.renameName)).OnSubmit(func() {
				v.applyRename()
			}).AutoFocus().Label(v.renameTitle)

			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(v.msgs().Cancel()).OnClick(func() { v.renameOpen.Set(false); v.refresh() })
				ui.PrimaryButton(v.msgs().Ok()).OnClick(v.applyRename)
			})
		})
	})
}

// confirmDialog asks before something that cannot be undone.
func (v *view) confirmDialog() {
	if !v.confirmOpen.Peek() {
		return
	}
	m := v.msgs()
	// TODO(mygo 1.0): ui.AlertDialog takes a signal in 1.0, not a pointer: keep v.confirmOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.AlertDialog returns nothing in 1.0: each button is a ui.AlertButton{Label, Destructive, OnClick} that runs what it does; Escape closes the alert, running none
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	ui.AlertDialog(v.confirmOpen, m.Confirm(), v.confirmMsg,
		ui.AlertButton{Label: m.Cancel()},
		ui.AlertButton{Label: m.Ok(), OnClick: func() {
			action := v.confirmAction
			v.confirmAction = nil
			if action != nil {
				v.later(action)
			}
		}})

}
