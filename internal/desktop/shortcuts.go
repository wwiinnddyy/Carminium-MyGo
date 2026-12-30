package desktop

import (
	"errors"
	"strings"

	"github.com/egoist/mygo"
)

// NormalizeAccelerator converts the persisted DOM names to MyGo's key names.
func NormalizeAccelerator(combo string) string {
	i := strings.LastIndexByte(combo, '+') + 1
	key := combo[i:]
	switch key {
	case "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight":
		key = key[len("Arrow"):]
	case "MediaTrackNext":
		key = "MediaNextTrack"
	case "MediaTrackPrevious":
		key = "MediaPreviousTrack"
	default:
		return combo
	}
	return combo[:i] + key
}

type registeredShortcut struct {
	combo string
	bound string
	err   error
}

// ShortcutManager owns only this player's registrations. Registration,
// settings edits and MyGo shortcut callbacks all run on the UI thread.
type ShortcutManager struct {
	byAction map[string]*registeredShortcut
}

func NewShortcutManager() *ShortcutManager {
	return &ShortcutManager{byAction: make(map[string]*registeredShortcut)}
}

func (m *ShortcutManager) Register(action, label, combo string, run, changed func()) error {
	entry := &registeredShortcut{combo: combo, bound: combo}
	m.byAction[action] = entry
	err := mygo.GlobalShortcut.RegisterWith(NormalizeAccelerator(combo), mygo.GlobalShortcutOptions{
		ID: action, Description: label,
		// Wayland may reject or reassign a key after RegisterWith succeeds.
		OnKeys: func(keys string) {
			if m.byAction[action] != entry {
				return
			}
			entry.bound, entry.err = keys, nil
			if keys == "" {
				entry.err = errors.New("desktop: no shortcut assigned by the system")
			}
			changed()
		},
	}, run)
	if err != nil {
		entry.combo, entry.bound, entry.err = "", "", err
	}
	return err
}

// Binding returns the effective binding, or the registration error for the row.
func (m *ShortcutManager) Binding(action string) (string, error) {
	if m != nil {
		if entry := m.byAction[action]; entry != nil {
			return entry.bound, entry.err
		}
	}
	return "", nil
}

func (m *ShortcutManager) Close() {
	if m == nil {
		return
	}
	for action, entry := range m.byAction {
		delete(m.byAction, action)
		if entry.combo != "" {
			mygo.GlobalShortcut.Unregister(NormalizeAccelerator(entry.combo))
		}
	}
}
