package app

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Keep DOM key names on disk; MyGo's named keys and physical-only codes
// arrive through different keyboard paths.
var shortcutKeyNames = [...]string{
	ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyEscape: "Escape", ui.KeyTab: "Tab",
	ui.KeyBackspace: "Backspace", ui.KeyDelete: "Delete", ui.KeyInsert: "Insert",
	ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
	ui.KeyUp: "ArrowUp", ui.KeyDown: "ArrowDown", ui.KeyLeft: "ArrowLeft", ui.KeyRight: "ArrowRight",
	ui.KeyContextMenu: "ContextMenu", ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyBracketLeft: "[",
	ui.KeyBracketRight: "]", ui.KeyBackslash: `\`, ui.KeySemicolon: ";", ui.KeyQuote: "'",
	ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/", ui.KeyBackquote: "`",
}

var shortcutCodes = map[ui.KeyCode]string{
	ui.CodePrintScreen: "PrintScreen", ui.CodeNumpadEnter: "Enter", ui.CodeIntlBackslash: `\`,
	ui.CodeNumpadMultiply: "NumpadMultiply", ui.CodeNumpadDivide: "NumpadDivide", ui.CodeNumpadAdd: "NumpadAdd",
	ui.CodeNumpadSubtract: "NumpadSubtract", ui.CodeNumpadDecimal: "NumpadDecimal", ui.CodeNumpad0: "Numpad0",
	ui.CodeAudioVolumeUp: "VolumeUp", ui.CodeAudioVolumeDown: "VolumeDown", ui.CodeAudioVolumeMute: "VolumeMute",
}

func shortcutKeyName(k ui.Key) string {
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return string(rune('a' + k - ui.KeyA))
	case k >= ui.Key0 && k <= ui.Key9:
		return string(rune('0' + k - ui.Key0))
	case k >= ui.KeyF1 && k <= ui.KeyF12:
		return "F" + strconv.Itoa(int(k-ui.KeyF1)+1)
	case int(k) < len(shortcutKeyNames):
		return shortcutKeyNames[k]
	}
	return ""
}

var shortcutNamedKeys = func() map[string]ui.Key {
	names := make(map[string]ui.Key)
	for k := ui.KeyEnter; k <= ui.KeyZ; k++ {
		if name := shortcutKeyName(k); name != "" {
			names[name] = k
		}
	}
	return names
}()

var shortcutAliases = func() map[string]string {
	aliases := map[string]string{
		"spacebar": "Space", "esc": "Escape", "return": "Enter", "del": "Delete", "ins": "Insert",
		"left": "ArrowLeft", "right": "ArrowRight", "up": "ArrowUp", "down": "ArrowDown",
		"medianext": "MediaTrackNext", "medianexttrack": "MediaTrackNext", "mediaprev": "MediaTrackPrevious",
		"mediaprevious": "MediaTrackPrevious", "mediaprevioustrack": "MediaTrackPrevious",
		"mediatracknext": "MediaTrackNext", "mediatrackprevious": "MediaTrackPrevious",
		"mediaplaypause": "MediaPlayPause", "mediastop": "MediaStop",
	}
	for k := ui.CodeF13; k <= ui.CodeF24; k++ {
		shortcutCodes[k] = "F" + strconv.Itoa(int(k-ui.CodeF13)+13)
	}
	for k := ui.CodeNumpad1; k <= ui.CodeNumpad9; k++ {
		shortcutCodes[k] = "Numpad" + strconv.Itoa(int(k-ui.CodeNumpad1)+1)
	}
	for name := range shortcutNamedKeys {
		aliases[strings.ToLower(name)] = name
	}
	for _, name := range shortcutCodes {
		aliases[strings.ToLower(name)] = name
	}
	return aliases
}()

type shortcutCombo struct {
	mods ui.Modifiers
	key  string
}

func parseShortcut(raw string) shortcutCombo {
	var combo shortcutCombo
	for tok := range strings.SplitSeq(raw, "+") {
		tok = strings.ToLower(strings.TrimSpace(tok))
		switch tok {
		case "ctrl", "control", "cmdorctrl", "commandorcontrol":
			combo.mods |= ui.Ctrl
		case "alt", "option":
			combo.mods |= ui.Alt
		case "shift":
			combo.mods |= ui.Shift
		case "meta", "super", "win", "cmd", "command":
			combo.mods |= ui.Super
		default:
			if combo.key != "" || shortcutAliases[tok] == "" {
				return shortcutCombo{}
			}
			combo.key = shortcutAliases[tok]
		}
	}
	return combo
}

func (c shortcutCombo) String() string {
	if c.mods == 0 {
		return c.key
	}
	var parts [5]string
	p := parts[:0]
	if c.mods&ui.Ctrl != 0 {
		p = append(p, "Ctrl")
	}
	if c.mods&ui.Alt != 0 {
		p = append(p, "Alt")
	}
	if c.mods&ui.Shift != 0 {
		p = append(p, "Shift")
	}
	if c.mods&ui.Super != 0 {
		p = append(p, "Meta")
	}
	if c.key != "" {
		p = append(p, c.key)
	}
	return strings.Join(p, "+")
}

func (c shortcutCombo) display() string {
	switch c.key {
	case "ArrowLeft":
		c.key = "←"
	case "ArrowRight":
		c.key = "→"
	case "ArrowUp":
		c.key = "↑"
	case "ArrowDown":
		c.key = "↓"
	case "Escape":
		c.key = "Esc"
	case "PageUp":
		c.key = "Page Up"
	case "PageDown":
		c.key = "Page Down"
	case "MediaTrackNext":
		c.key = "Media Next"
	case "MediaTrackPrevious":
		c.key = "Media Prev"
	case "MediaPlayPause":
		c.key = "Play / Pause"
	case "MediaStop":
		c.key = "Media Stop"
	case "VolumeUp":
		c.key = "Volume Up"
	case "VolumeDown":
		c.key = "Volume Down"
	case "VolumeMute":
		c.key = "Volume Mute"
	case "PrintScreen":
		c.key = "Print Screen"
	case "ContextMenu":
		c.key = "Menu"
	}
	return strings.ReplaceAll(c.String(), "+", " + ")
}

func shortcutFromEvent(ev ui.KeyEvent) shortcutCombo {
	key := shortcutCodes[ev.Code]
	if key == "" {
		k := ev.Physical
		if k == ui.KeyUnknown {
			k = ev.Key
		}
		key = shortcutKeyName(k)
	}
	return shortcutCombo{ev.Mods, key}
}

func (c shortcutCombo) invalidReason(global bool) string {
	if c.key == "" {
		return "shortcut.invalid"
	}
	if global {
		if strings.HasPrefix(c.key, "Numpad") || c.key == "ContextMenu" || c.key == "PrintScreen" {
			return "shortcut.global.unsupported"
		}
		if c.mods == 0 && !strings.HasPrefix(c.key, "F") && !strings.HasPrefix(c.key, "Media") && !strings.HasPrefix(c.key, "Volume") {
			return "shortcut.needsModifier"
		}
	} else if c.mods == 0 {
		switch c.key {
		case "Tab", "Backspace", "Delete", "Escape", "ContextMenu":
			return "shortcut.reserved"
		}
	}
	return ""
}
