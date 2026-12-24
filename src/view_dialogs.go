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
	ui.Column().Style(s.Gap(2)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(v.pal.muted))
		fn()
	})
}

// browseButton asks for something on a goroutine, since a system dialog blocks,
// and puts the answer in the draft signal set writes: the field showing it
// follows the signal, so the dialog is not built again.
func (v *view) browseButton(label string, pick func() string, set func(string)) {
	ui.Button(label).OnClick(func() {
		go func() {
			if picked := pick(); picked != "" {
				v.app.dispatch(func() {
					set(picked)
				})
			}
		}()
	})
}

// browseIconButton asks for an icon file and keeps it in custom-icons at once:
// the dialog shows the relative stored path, not the file the user picked.
func (v *view) browseIconButton(label string) {
	ui.Button(label).OnClick(func() {
		go func() {
			start := dirname(absPath(v.editIcon.Peek()))
			if start == "" {
				start = dirname(v.editPath.Peek())
			}
			picked := pickIconFile(v.app, start)
			if picked == "" {
				return
			}
			v.importIconFile(picked)
		}()
	})
}

// importIconFile keeps a picked icon in custom-icons and puts its relative
// stored path into the draft.
func (v *view) importIconFile(picked string) {
	icon, err := v.app.customIcon(picked, 0)
	v.app.dispatch(func() {
		if err != nil {
			v.app.notify(err.Error())
			return
		}
		v.editIcon.Set(icon)
		v.editIconIndex.Set("0")
	})
}

// pickIconWithShell opens the shell's own icon picker for the icon field,
// which returns the file and the index in one go. The dialog blocks, so it
// runs on a goroutine; the answer comes back on the main thread, and without a
// window (tests) it runs at once.
func (v *view) pickIconWithShell() {
	start, index := "", 0
	if iconTakesIndex(v.editIcon.Peek()) {
		start = absPath(v.editIcon.Peek())
		index = iconIndex(v.editIconIndex.Peek())
	}
	apply := func(path string, i int) {
		v.editIcon.Set(v.app.storedPick(path))
		v.editIconIndex.Set(strconv.Itoa(i))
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

// itemDialog creates an item or edits one. Its layer is made when the signal
// opens it, so opening and closing it is a signal write and not a rebuild.
func (v *view) itemDialog() {
	v.modalTight(v.editOpen, func() {
		p := v.pal
		m := v.msgs()
		title := m.EditItem()
		if v.editNew {
			title = m.CreateItem()
		}
		ui.Column().Style(s.Width(dialogWidth(480)), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(title).Style(s.FontSize(17), s.FontWeight(700))
				if !v.editNew {
					// The guid identifies the item in the data file; it is not
					// editable, but can be selected and copied from the caption.
					ui.Box().Style(s.Grow(1))
					ui.Text(m.ItemID(v.editGUID)).Style(s.FontSize(10.5), s.TextColor(p.faint), s.SingleLine(true)).Selectable()
				}
			})

			// The fields scroll in a small window, so the buttons below stay
			// reachable.
			ui.ScrollView().Style(s.MaxHeight(dialogBodyMax())).Children(func() {
				ui.Column().Style(s.Gap(4), s.Padding(0, 2, 4, 2)).Children(func() {
					v.itemDialogFields()
				})
			})

			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				if !v.editNew {
					v.itemActionsButton()
				}
				ui.Box().Style(s.Grow(1))
				ui.Button(m.Cancel()).OnClick(func() { v.editOpen.Set(false) })
				ui.PrimaryButton(m.Save()).OnClick(v.saveItemDialog)
			})
		})
	})
}

// itemActionsButton is the "…" button at the start of the dialog's button
// row: its menu holds the actions that change the stored item's paths.
func (v *view) itemActionsButton() {
	m := v.msgs()
	b := iconButton(iconMenu, 16, v.pal.muted, m.MoreActions())
	b.Tooltip(m.MoreActions())
	b.PopoverMenuButton(func(menu *ui.Menu) {
		menu.Item(m.ConvertToAbsolute()).OnClick(func() {
			v.convertFromDialog(true)
		})
		menu.Item(m.ConvertToRelative()).OnClick(func() {
			v.convertFromDialog(false)
		})
	})
}

// iconActionsButton is the "…" button at the end of the icon row: its menu
// holds Clear and Update icon for the draft. Update icon works whatever icon
// the draft holds, since it regenerates the icon from the path.
func (v *view) iconActionsButton() {
	m := v.msgs()
	b := iconButton(iconMenu, 16, v.pal.muted, m.IconActions())
	b.Tooltip(m.IconActions())
	b.PopoverMenuButton(func(menu *ui.Menu) {
		menu.Item(m.Clear()).OnClick(func() {
			v.editIcon.Set("")
			v.editIconIndex.Set("0")
		})
		menu.Item(m.UpdateIcon()).OnClick(v.updateIconFromDialog)
	})
}

// dialogBodyMax is how tall a dialog's scrolling body may be: what the window
// leaves once the title, the buttons, the gaps and the modal's margins are in.
// It keeps only that room, so a small window shows as many fields as it can.
func dialogBodyMax() float32 {
	c := ui.Current()
	// A dialog is built in its own layer, outside the body's tracking: the
	// build's read of the size is what rebuilds it on a resize, so this one
	// only takes the value.
	size := c.Size().Peek()
	return max(140, size.Height-154)
}

// dialogWidth is how wide a dialog's content may be: its preferred width, or
// less in a narrow window, so the fields and buttons stay inside the modal's
// margins and padding.
func dialogWidth(preferred float32) float32 {
	c := ui.Current()
	size := c.Size().Peek()
	// The theme's spacing is wanted here, not followed: a theme change builds
	// the body again anyway.
	space := ui.Untrack(func() float32 { return c.Theme().Space(20) })
	return min(preferred, size.Width-space)
}

// itemDialogFields builds the editable fields of the item dialog.
func (v *view) itemDialogFields() {
	p := v.pal
	m := v.msgs()

	v.labeled(m.Name(), func() {
		ui.TextInput(v.editName).Placeholder(m.NameHint()).OnSubmit(func() {
			v.saveItemDialog()
		}).Label(m.Name())
	})

	v.labeled(m.PathOrCommand(), func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			ui.TextInput(v.editPath).Label(m.PathOrCommand()).Style(s.Grow(1))
			v.browseButton(m.Browse(), func() string {
				return v.app.pickFile(dirname(v.editPath.Peek()))
			}, func(p string) { v.editPath.Set(p) })
		})
	})

	v.labeled(m.Args(), func() {
		ui.TextInput(v.editArgs).Placeholder(m.Optional()).Label(m.Args())
	})

	v.labeled(m.WorkingDirectory(), func() {
		ui.Row().Style(s.Gap(6)).Children(func() {
			ui.TextInput(v.editWorkDir).Label(m.WorkingDirectory()).Style(s.Grow(1))
			v.browseButton(m.Browse(), func() string {
				start := v.editWorkDir.Peek()
				if start == "" {
					start = dirname(v.editPath.Peek())
				}
				return v.app.pickDirectory(start)
			}, func(p string) { v.editWorkDir.Set(p) })
		})
	})

	ui.Checkbox(v.editAdmin, m.RunAsAdministrator())

	v.labeled(m.Icon(), func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.TextInput(v.editIcon).Placeholder(m.IconAuto()).Label(m.Icon()).Style(s.Grow(1))
			// The index says which icon a program or a DLL holds, so it shows
			// only while the draft names one: the row follows the draft signal,
			// not a rebuild, so typing a .dll shows the field as it is typed.
			ui.Show(func() bool { return iconTakesIndex(v.editIcon.Get()) }, func() {
				ui.Text(m.IconIndex()).Style(s.FontSize(11), s.TextColor(p.muted))
				ui.TextInput(v.editIconIndex).Label(m.IconIndex()).Style(s.Width(44)).Tooltip(m.IconIndexHint())
			})
			iconButton(iconGrid, 16, p.muted, m.SystemIcon()).
				Tooltip(m.SystemIcon()).OnClick(func() {
				v.pickIconWithShell()
			})
			v.browseIconButton(m.Browse())
			v.iconActionsButton()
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
	v.modal(v.runtimeOpen, func() {
		p := v.pal
		guid := v.runtimeGUID
		if v.app.item(guid) == nil {
			return
		}
		current := v.baseline(guid)
		m := v.msgs()
		ui.Column().Style(s.Width(dialogWidth(460)), s.Gap(10)).Children(func() {
			ui.Text(m.EditRuntime()).Style(s.FontSize(17), s.FontWeight(700))

			v.labeled(m.RuntimeMinutes(), func() {
				ui.TextInput(v.runtimeMinutes).OnSubmit(func() {
					v.saveRuntime()
				}).Label(m.RuntimeMinutes())
			})
			// The preview follows the draft as the buttons change it: it is
			// bound to the signal rather than read at a build, so the dialog
			// keeps its place while the minutes move.
			ui.Text(func() string {
				return m.RuntimeCurrent(formatRuntime(current), formatRuntime(minutesOf(v.runtimeMinutes.Get())*60000))
			}).Style(s.FontSize(11), s.TextColor(p.muted))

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
				ui.Button(m.Cancel()).OnClick(func() { v.runtimeOpen.Set(false) })
				ui.PrimaryButton(m.Save()).OnClick(v.saveRuntime)
			})
		})
	})
}

// minutesOf reads a runtime draft as the milliseconds it stands for: the
// minutes it says, never below zero, and none at all for what is not a number.
func minutesOf(text string) int64 {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0
	}
	return int64(max(0, n)) * 60000
}

// adjustRuntime moves the minutes waiting to be saved by delta, never below
// zero. The dialog stays open, so the buttons can be pressed repeatedly, and
// nothing is written until Save. The draft is a signal, so the field and the
// preview follow it without the dialog being built again.
func (v *view) adjustRuntime(delta int) {
	minutes := int(minutesOf(v.runtimeMinutes.Peek()) / 60000)
	v.runtimeMinutes.Set(strconv.Itoa(max(0, minutes+delta)))
}

func (v *view) saveRuntime() {
	text := strings.TrimSpace(v.runtimeMinutes.Peek())
	if _, err := strconv.Atoi(text); err != nil {
		v.app.notify(v.msgs().RuntimeInvalid())
		return
	}
	if err := v.app.setRuntimeMs(v.runtimeGUID, minutesOf(text)); err != nil {
		v.app.notify(err.Error())
		return
	}
	v.runtimeOpen.Set(false)
}

// renameDialog renames an item or a tab.
func (v *view) renameDialog() {
	v.modal(v.renameOpen, func() {
		m := v.msgs()
		title := v.renameTitle
		ui.Column().Style(s.Width(dialogWidth(380)), s.Gap(12)).Children(func() {
			ui.Text(title).Style(s.FontSize(17), s.FontWeight(700))
			ui.TextInput(v.renameName).OnSubmit(func() {
				v.applyRename()
			}).AutoFocus().Label(title)

			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(m.Cancel()).OnClick(func() { v.renameOpen.Set(false) })
				ui.PrimaryButton(m.Ok()).OnClick(v.applyRename)
			})
		})
	})
}

// confirmDialog asks before something that cannot be undone.
func (v *view) confirmDialog() {
	m := v.msgs()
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
