package app

import (
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"carminium-mygo/internal/desktop"
	"carminium-mygo/internal/i18n"
	"carminium-mygo/internal/settings"
)

type shortcutAction struct {
	id, local, global string
	repeat            bool
	run               func(*App)
}

var shortcutActions = [...]shortcutAction{
	{"play_pause", "Space", "Ctrl+Shift+Space", false, (*App).PlayPause},
	{"prev_track", "Ctrl+ArrowLeft", "Ctrl+Shift+ArrowLeft", false, (*App).Previous},
	{"next_track", "Ctrl+ArrowRight", "Ctrl+Shift+ArrowRight", false, (*App).Next},
	{"seek_back_5", "Shift+ArrowLeft", "", true, func(a *App) { a.shortcutSeek(-5 * time.Second) }},
	{"seek_fwd_5", "Shift+ArrowRight", "", true, func(a *App) { a.shortcutSeek(5 * time.Second) }},
	{"volume_up", "Ctrl+ArrowUp", "Ctrl+Shift+ArrowUp", true, (*App).VolumeUp},
	{"volume_down", "Ctrl+ArrowDown", "Ctrl+Shift+ArrowDown", true, (*App).VolumeDown},
	{"toggle_mute", "Ctrl+m", "", false, (*App).ToggleMute},
	{"toggle_like", "Ctrl+l", "", false, (*App).ToggleLiked},
	{"toggle_shuffle", "", "", false, (*App).ToggleShuffle},
	{"cycle_repeat", "", "", false, (*App).CycleRepeat},
}

func (a *App) shortcutSeek(delta time.Duration) {
	duration := time.Duration(a.durationSeconds.Peek() * float64(time.Second))
	if a.selected.Peek() == "" || duration <= 0 {
		return
	}
	a.Seek(max(0, min(duration-time.Millisecond, a.position.Peek()+delta)))
}

func (a *App) shortcutsBlocked() bool {
	return a.shortcutRecording.Peek() != "" || a.updates.page.Peek() >= 0 || a.cast.open.Peek() ||
		a.onboardingActive.Peek() || a.titleMenuOpen.Peek() || a.playlistsMenuOp.Peek() ||
		a.lyricsSourceOpen.Peek() || a.lyricsSettingsOp.Peek() || a.npActionsEditorOp.Peek() ||
		a.confirmOpen.Peek() || a.infoOpen.Peek() || a.promptOpen.Peek() || a.addLibOpen.Peek() ||
		a.editRemoteOpen.Peek() || a.syncOverlayOpen.Peek() || a.lyricsSearchOpen.Peek() ||
		a.artViewerOpen.Peek() || a.musicFilterOpen.Peek() || a.artistEditOpen.Peek() ||
		a.artistLinkOpen.Peek() || a.artistMoreOpen.Peek() || a.roamDislikeOpen.Peek()
}

func (action shortcutAction) binding(overrides map[string]string, global bool) string {
	if raw, ok := overrides[action.id]; ok {
		return raw
	}
	if global {
		return action.global
	}
	return action.local
}

// Imported settings and per-row resets can reintroduce a duplicate. Match
// the first action in catalog order and explain the conflict on later rows.
func shortcutOwner(overrides map[string]string, global bool, combo shortcutCombo, except string) string {
	for _, other := range shortcutActions {
		if other.id != except && parseShortcut(other.binding(overrides, global)) == combo {
			return other.id
		}
	}
	return ""
}

func (a *App) shortcutConflict(owner string) string {
	return i18n.Tf(a.lang.Peek(), "shortcut.conflict", map[string]string{"action": a.T("shortcut." + owner)})
}

func (a *App) shortcutChanged() { a.shortcutRev.Update(func(n int) int { return n + 1 }) }

func (a *App) registerGlobalShortcuts() {
	a.shortcuts.Close()
	a.shortcuts = nil
	if a.settings.ShortcutsGlobalEnabled {
		a.shortcuts = desktop.NewShortcutManager()
		for _, action := range shortcutActions {
			combo := parseShortcut(action.binding(a.settings.ShortcutsGlobal, true))
			if combo.invalidReason(true) != "" || shortcutOwner(a.settings.ShortcutsGlobal, true, combo, "") != action.id {
				continue
			}
			run := func() {
				// A registered accelerator can be intercepted by the OS before
				// the recorder sees its key event. Treat it as input, not playback.
				if recording := a.shortcutRecording.Peek(); recording != "" {
					scope, id, _ := strings.Cut(recording, ":")
					if msg := a.recordShortcut(scope == "global", id, combo); msg != "" {
						a.showToast(msg)
					}
					return
				}
				if !a.shortcutsBlocked() {
					action.run(a)
				}
			}
			if err := a.shortcuts.Register(action.id, a.T("shortcut."+action.id), combo.String(), run, a.shortcutChanged); err != nil {
				log.Printf("carminium: global shortcut %s (%s): %v", action.id, combo, err)
			}
		}
	}
	a.shortcutChanged()
}

func (a *App) globallyBound(combo shortcutCombo) bool {
	if a.shortcuts != nil {
		for _, action := range shortcutActions {
			if bound, _ := a.shortcuts.Binding(action.id); bound != "" && parseShortcut(bound) == combo {
				return true
			}
		}
	}
	return false
}

func (a *App) bindInAppShortcuts() {
	ctx := ui.Current()
	active := ctx.WindowActive()
	ui.Watch(func() bool {
		return a.route.Get() == RouteSettings && a.settingsSection.Get() == "shortcuts" && active.Get()
	}, func(visible, _ bool) {
		if !visible && a.shortcutRecording.Peek() != "" {
			a.shortcutRecording.Set("")
		}
	})
	// Keep the shell mounted; MyGo releases the previous shortcuts when
	// this small dynamic scope is replaced after a settings edit.
	ui.Dynamic(func() {
		_ = a.shortcutRev.Get()
		for _, action := range shortcutActions {
			combo := parseShortcut(action.binding(a.settings.Shortcuts, false))
			k := shortcutNamedKeys[combo.key]
			if k == ui.KeyUnknown || combo.invalidReason(false) != "" || a.globallyBound(combo) || shortcutOwner(a.settings.Shortcuts, false, combo, "") != action.id {
				continue
			}
			ui.Shortcut(combo.mods, k, func() {
				if !a.shortcutsBlocked() && !ctx.FocusTakesText() && (action.repeat || !ctx.ShortcutRepeated()) {
					action.run(a)
				}
			})
		}
	})
}

// MyGo's ui.Shortcut handles named keys even with no focus. Physical-only
// keys (e.g. F13 and the keypad) instead bubble through the root OnKey.
func (a *App) handlePhysicalShortcut(ev ui.KeyEvent) bool {
	if ev.Key != ui.KeyUnknown && shortcutCodes[ev.Code] == "" && (ev.Physical == ui.KeyUnknown || ev.Key == ev.Physical) {
		return false
	}
	combo := shortcutFromEvent(ev)
	if combo.invalidReason(false) != "" || a.shortcutsBlocked() || a.uiCtx.FocusTakesText() || a.globallyBound(combo) {
		return false
	}
	for _, action := range shortcutActions {
		if parseShortcut(action.binding(a.settings.Shortcuts, false)) == combo {
			if !ev.Repeat || action.repeat {
				action.run(a)
			}
			return true
		}
	}
	return false
}

func (a *App) saveShortcuts(globalChanged bool) {
	a.shortcutRecording.Set("")
	if a.settingsPath != "" {
		if err := settings.Save(a.settingsPath, a.settings); err != nil {
			a.showToast(a.T("shortcut.saveFailed") + ": " + err.Error())
		}
	}
	if globalChanged {
		a.registerGlobalShortcuts()
	} else {
		a.shortcutChanged()
	}
}

// Persist only differences. An explicit empty value unbinds a default;
// removing a key restores it. Conflicts are scoped to one column.
func (a *App) recordShortcut(global bool, id string, combo shortcutCombo) string {
	overrides := &a.settings.Shortcuts
	if global {
		overrides = &a.settings.ShortcutsGlobal
	}
	if combo.key != "" {
		if reason := combo.invalidReason(global); reason != "" {
			return a.T(reason)
		}
		if owner := shortcutOwner(*overrides, global, combo, id); owner != "" {
			return a.shortcutConflict(owner)
		}
	}
	for _, action := range shortcutActions {
		if action.id != id {
			continue
		}
		value := combo.String()
		if value == action.binding(nil, global) {
			delete(*overrides, id)
		} else {
			if *overrides == nil {
				*overrides = make(map[string]string)
			}
			(*overrides)[id] = value
		}
		a.saveShortcuts(global)
		return ""
	}
	return a.T("shortcut.invalid")
}
