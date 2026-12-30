package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShortcutOverridesAndConflicts(t *testing.T) {
	a := New(t.TempDir())
	a.settingsPath = ""
	a.settings.Shortcuts = map[string]string{"volume_up": "shift+control+UP"}
	combo := parseShortcut("Ctrl+Shift+ArrowUp")
	if msg := a.recordShortcut(false, "toggle_mute", combo); msg == "" {
		t.Fatal("allowed an alias of another assignment")
	}
	if _, ok := a.settings.Shortcuts["toggle_mute"]; ok {
		t.Fatal("conflict changed existing binding")
	}
	if msg := a.recordShortcut(false, "volume_up", shortcutCombo{}); msg != "" {
		t.Fatal(msg)
	}
	if raw, ok := a.settings.Shortcuts["volume_up"]; !ok || raw != "" {
		t.Fatal("cleared shortcut would revert to its default on reload")
	}
	if msg := a.recordShortcut(false, "toggle_mute", combo); msg != "" {
		t.Fatalf("same key in other column must not conflict: %s", msg)
	}
	if msg := a.recordShortcut(false, "volume_up", parseShortcut("Control+up")); msg != "" {
		t.Fatal(msg)
	}
	if _, ok := a.settings.Shortcuts["volume_up"]; ok {
		t.Fatal("recording the default left a stale override")
	}
}

func TestShortcutRecorderPhysicalKeys(t *testing.T) {
	for _, tc := range []struct {
		event         ui.KeyEvent
		want          string
		globalProblem string
	}{
		{ui.KeyEvent{Key: ui.KeyZ, Physical: ui.KeyY, Mods: ui.Super | ui.Alt}, "Alt+Meta+y", ""},
		{ui.KeyEvent{Key: ui.KeyQuote, Mods: ui.Ctrl | ui.Shift}, "Ctrl+Shift+'", ""},
		{ui.KeyEvent{Code: ui.CodeF24}, "F24", ""},
		{ui.KeyEvent{Code: ui.CodeNumpad4, Key: ui.Key4, Mods: ui.Ctrl}, "Ctrl+Numpad4", "shortcut.global.unsupported"},
		{ui.KeyEvent{Key: ui.KeySpace}, "Space", "shortcut.needsModifier"},
		{ui.KeyEvent{Key: ui.KeyF}, "f", "shortcut.needsModifier"},
		{ui.KeyEvent{Code: ui.CodeAudioVolumeMute}, "VolumeMute", ""},
	} {
		c := shortcutFromEvent(tc.event)
		if c.String() != tc.want || parseShortcut(tc.want) != c || c.invalidReason(true) != tc.globalProblem {
			t.Errorf("%+v: combo %q, global issue %q", tc.event, c, c.invalidReason(true))
		}
	}
	if parseShortcut("Ctrl+Shift").invalidReason(true) == "" || parseShortcut("Ctrl+m+n").invalidReason(true) == "" {
		t.Fatal("modifier-only or ambiguous global binding accepted")
	}
	if parseShortcut("Delete").invalidReason(false) == "" || parseShortcut("Ctrl+Delete").invalidReason(false) != "" {
		t.Fatal("only plain Delete is reserved for the editor")
	}
}
