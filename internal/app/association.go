package app

import (
	"context"
	"strconv"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/desktop"
	"carminium-mygo/internal/i18n"
)

func (a *App) associationSummary(st desktop.AssociationStatus) string {
	switch {
	case !st.CanRegister && st.SettingsURL == "":
		return a.T("settings.fileAssoc.statusUnsupported")
	case st.DefaultCount == len(st.Extensions):
		return a.T("settings.fileAssoc.statusAllDefault")
	case st.DefaultCount > 0:
		return i18n.Tf(a.lang.Get(), "settings.fileAssoc.statusPartial", map[string]string{
			"count": strconv.Itoa(st.DefaultCount), "total": strconv.Itoa(len(st.Extensions)),
		})
	case st.Registered:
		return a.T("settings.fileAssoc.statusRegistered")
	default:
		return a.T("settings.fileAssoc.statusNone")
	}
}

func (a *App) fileAssociationSettings(pal visualPalette) {
	settingsGroupHeader(a.T("settings.group.fileAssociation"), false, pal)
	loading := a.T("common.loading")
	status := ui.NewAsync(nil, func(context.Context, struct{}) (desktop.AssociationStatus, error) {
		return desktop.GetAssociationStatus()
	})
	if a.win != nil {
		ui.OnCleanup(a.win.OnFocus(func() { ui.Refresh(status) }))
	}
	busy := ui.NewSignal(false)
	ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(10), s.Background(pal.SurfaceContainerLow), s.Radius(shapeLarge)).Children(func() {
		settingsRowLabel(a.T("settings.fileAssoc.label"), a.T("settings.fileAssoc.sub"), pal)
		ui.Loading(func() {
			ui.Text(loading).Style(s.TextColor(pal.OnSurfaceVariant), s.FontSize(12))
		}, func() {
			ui.Dynamic(func() {
				if err := status.Err(); err != nil {
					ui.Text(err.Error()).Style(s.TextColor(pal.Error), s.FontSize(12))
					return
				}
				st := status.Get()
				ui.Text(a.associationSummary(st)).Style(s.FontWeight(s.Bold), s.TextColor(pal.Primary), s.FontSize(13))
				if st.CanRegister || st.SettingsURL != "" {
					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
						for _, ext := range st.Extensions {
							bg, fg, tip := pal.SurfaceContainerHighest, pal.OnSurfaceVariant, "settings.fileAssoc.extNone"
							if ext.Default {
								bg, fg, tip = pal.Primary, pal.OnPrimary, "settings.fileAssoc.extDefault"
							} else if ext.Registered {
								bg, fg, tip = pal.SecondaryContainer, pal.OnSecondaryContainer, "settings.fileAssoc.extRegistered"
							}
							ui.Text(ext.Label).Tooltip(a.T(tip)).Style(s.Background(bg), s.TextColor(fg), s.Radius(shapeSmall), s.Padding(4, 9), s.FontSize(12))
						}
					})
				}
				hint := a.T(st.HintKey)
				if st.CanRegister {
					hint += "\n" + i18n.Tf(a.lang.Get(), "settings.fileAssoc.pathHint", map[string]string{"path": st.Executable})
				}
				ui.Text(hint).Style(s.FontSize(12), s.LineHeight(1.4), s.TextColor(pal.OnSurfaceVariant))
				if !st.CanRegister && st.SettingsURL == "" {
					return
				}
				openOnly := st.SettingsURL != "" && (!st.CanRegister || st.Registered)
				label := a.T("settings.fileAssoc.btnSetDefault")
				if openOnly {
					label = a.T("settings.fileAssoc.btnOpenSettings")
				}
				open := func() {
					if err := mygo.Shell.OpenExternal(st.SettingsURL); err != nil {
						a.showToast(a.T("settings.fileAssoc.openFailed"))
					}
				}
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
					m3PillButtonPal(label, nil, buttonPrimary, pal, func() {
						if openOnly {
							open()
							return
						}
						busy.Set(true)
						name := a.displayName()
						go func() {
							err := desktop.RegisterAssociations(name)
							a.post(func() {
								busy.Set(false)
								ui.Refresh(status)
								if err != nil {
									a.showToast(i18n.Tf(a.lang.Peek(), "settings.fileAssoc.registerFailed", map[string]string{"error": err.Error()}))
								} else if st.SettingsURL != "" {
									a.showToast(a.T("settings.fileAssoc.registeredOpening"))
									open()
								} else {
									a.showToast(a.T("settings.fileAssoc.registered"))
								}
							})
						}()
					}).Disabled(busy)
				})
			})
		})
	})
}
