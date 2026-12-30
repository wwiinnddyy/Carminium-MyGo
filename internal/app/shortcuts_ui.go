package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) settingsShortcuts(pal visualPalette) {
	_ = a.shortcutRev.Get()
	enabled := ui.NewSignal(a.settings.ShortcutsGlobalEnabled)
	settingsGroupHeader(a.T("settings.section.shortcuts"), true, pal)
	m3SegList([]func(s.Attr){
		settingsToggleRow(a.T("shortcut.globalEnable.label"), a.T("shortcut.globalEnable.sub"), enabled, pal, func(v bool) {
			a.settings.ShortcutsGlobalEnabled = v
			a.saveShortcuts(true)
		}),
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Padding(20, 12, 10, 12), s.Align(s.Center)).Children(func() {
		ui.Text(a.T("shortcut.group.playback")).Style(s.Grow(1), s.FontWeight(s.Bold), s.FontSize(14), s.TextColor(pal.Primary))
		for _, col := range []string{"shortcut.col.inApp", "shortcut.col.global"} {
			ui.Box().Style(shortcutColumn(), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(a.T(col)).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(pal.OnSurfaceVariant))
			})
		}
		ui.Box().Style(s.Width(32), s.NoShrink(true))
	})
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		for i, action := range shortcutActions {
			ui.Row().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Align(s.Center),
				s.Background(pal.SurfaceContainerLow), segRadius(i, len(shortcutActions))).Children(func() {
				label := a.T("shortcut." + action.id)
				ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(pal.OnSurface), s.Grow(1), s.MinWidth(0))
				a.shortcutCell(action, false, pal)
				a.shortcutCell(action, true, pal)
				m3IconButtonStyled(iconRefresh, 17, 32, a.T("shortcut.reset")+" · "+label, s.Transparent, pal.OnSurfaceVariant, pal.Hover, func() {
					delete(a.settings.Shortcuts, action.id)
					delete(a.settings.ShortcutsGlobal, action.id)
					a.saveShortcuts(true)
				})
			})
		}
	})
	ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Padding(12, 10), s.Align(s.Center)).Children(func() {
		ui.Text(a.T("shortcut.editTip")).Style(s.Grow(1), s.FontSize(12), s.TextColor(pal.OnSurfaceVariant))
		m3PillButtonPal(a.T("shortcut.resetAll"), iconRefresh, buttonOutlined, pal, func() {
			clear(a.settings.Shortcuts)
			clear(a.settings.ShortcutsGlobal)
			a.saveShortcuts(true)
		})
	})
	a.gamepadSettings(pal)
}

func shortcutColumn() s.Attr {
	return s.Of(s.Width(s.Percent(29)), s.MaxWidth(235), s.MinWidth(0), s.NoShrink(true))
}

func (a *App) shortcutCell(action shortcutAction, global bool, pal visualPalette) {
	scope, overrides := "inApp", a.settings.Shortcuts
	if global {
		scope, overrides = "global", a.settings.ShortcutsGlobal
	}
	id := scope + ":" + action.id
	disabled := global && !a.settings.ShortcutsGlobalEnabled
	raw := action.binding(overrides, global)
	combo := parseShortcut(raw)
	tip := a.T("shortcut.editTip")
	label := combo.display()
	problem := ""
	if raw == "" {
		label = a.T("shortcut.unbound")
	} else if reason := combo.invalidReason(global); reason != "" {
		label, tip = raw, a.T(reason)
		problem = tip
	} else if owner := shortcutOwner(overrides, global, combo, ""); owner != action.id {
		problem = a.shortcutConflict(owner)
	}
	if disabled {
		tip = a.T("shortcut.global.disabledTip")
	} else if global {
		if bound, err := a.shortcuts.Binding(action.id); err != nil {
			problem = a.T("shortcut.global.failed")
			tip = a.T("shortcut.global.failedTip") + ": " + err.Error()
		} else if bound != "" && parseShortcut(bound) != combo {
			label = bound
		}
	}
	preview := ui.NewSignal("")
	conflict := ui.NewSignal("")
	recording := func() bool { return a.shortcutRecording.Get() == id }
	active := func() bool { return a.shortcutRecording.Peek() == id }
	stop := func() {
		if active() {
			a.shortcutRecording.Set("")
		}
	}
	ui.OnCleanup(stop)
	ui.Column().Style(shortcutColumn(), s.Gap(4)).Children(func() {
		btn := ui.ButtonBase().Label(a.T("shortcut."+action.id) + " · " + a.T("shortcut.col."+scope)).Tooltip(tip).Disabled(disabled)
		btn.OnClick(func() {
			if active() {
				stop()
				return
			}
			btn.Focus()
			preview.Set("")
			conflict.Set("")
			a.shortcutRecording.Set(id)
		}).OnFocus(func(in bool) {
			if !in {
				stop()
			}
		}).OnKey(func(ev ui.KeyEvent) bool {
			if !active() {
				return false
			}
			if ev.Repeat {
				return true
			}
			switch {
			case ev.Key == ui.KeyEscape:
				stop()
			case ev.Mods == 0 && (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete):
				a.recordShortcut(global, action.id, shortcutCombo{})
			default:
				pressed := shortcutFromEvent(ev)
				preview.Set(pressed.display())
				if pressed.key != "" {
					conflict.Set(a.recordShortcut(global, action.id, pressed))
				} else if ev.Code < ui.CodeControlLeft || ev.Code > ui.CodeSuperRight {
					conflict.Set(a.T("shortcut.invalid"))
				}
			}
			return true
		}).OnKeyUp(func(ev ui.KeyEvent) bool {
			if !active() {
				return false
			}
			if conflict.Peek() == "" {
				preview.Set(shortcutCombo{mods: ev.Mods}.display())
			}
			return true
		}).Style(s.Width(s.Fill), s.MinHeight(34), s.Padding(6, 5), s.Radius(shapeSmall), s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(s.CursorPointer), s.BorderWidth(1), s.Disabled(s.Opacity(0.5)), s.Focused(s.BorderColor(pal.Primary)), ui.Animate(trControlFast),
			s.Dynamic(func() s.Attr {
				bg, fg, border := pal.SurfaceContainerHighest, pal.OnSurface, pal.OutlineVariant
				if recording() {
					bg, fg, border = pal.PrimaryContainer, pal.OnPrimaryContainer, pal.Primary
					if conflict.Get() != "" {
						border = pal.Error
					}
				} else if problem != "" {
					border = pal.Error
				}
				return s.Of(s.Background(bg), s.TextColor(fg), s.BorderColor(border))
			})).Children(func() {
			ui.Text(func() string {
				if !recording() {
					return label
				}
				if v := preview.Get(); v != "" {
					return v + " …"
				}
				return a.T("shortcut.pressKeys")
			}).Style(s.FontSize(12.5), s.FontWeight(s.Medium))
		})
		message := func() string {
			if recording() {
				return conflict.Get()
			}
			return problem
		}
		ui.Show(func() bool { return message() != "" }, func() {
			ui.Text(message).Style(s.FontSize(12), s.TextColor(pal.Error))
		})
	})
}
