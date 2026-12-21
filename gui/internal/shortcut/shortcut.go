// Package shortcut names and validates global keyboard shortcuts (modifiers
// plus a key) used with mygo.GlobalShortcut to open app pages from anywhere.
package shortcut

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Off disables the global shortcut.
const Off = "off"

// Default is Control+Option+H: memorable for History ("H") and free of
// conflicts with macOS system shortcuts, common apps, and the default
// Shift+Option push-to-talk chord.
const Default = "Ctrl+Alt+H"

// Mods is a set of modifier keys.
type Mods uint8

// Modifier keys in canonical label order (matching internal/hotkey).
const (
	Command Mods = 1 << iota
	Control
	Shift
	Option
)

// Choice is one preset shortcut offered on the General page.
type Choice struct{ ID, Label string }

// Choices are the preset shortcuts in the order the General page lists them.
// Their IDs are canonical accelerator strings accepted by mygo.GlobalShortcut.
var Choices = []Choice{
	{"Ctrl+Alt+H", "⌃ + ⌥ + H"},
	{"Ctrl+Shift+H", "⌃ + ⇧ + H"},
	{"Super+Ctrl+H", "⌘ + ⌃ + H"},
}

// labelMods lists modifiers in macOS display order (matching internal/hotkey).
var labelMods = []struct {
	mod    Mods
	symbol string
}{
	{Command, "⌘"},
	{Control, "⌃"},
	{Shift, "⇧"},
	{Option, "⌥"},
}

// wireMods lists modifiers in mygo/internal/accelerator canonical order.
var wireMods = []struct {
	mod  Mods
	name string
}{
	{Command, "Super"},
	{Control, "Ctrl"},
	{Option, "Alt"},
	{Shift, "Shift"},
}

type keySpec struct {
	wire     string
	label    string
	function bool
}

var keySpecs = map[string]keySpec{
	"space":    {wire: "Space", label: "空格"},
	"tab":      {wire: "Tab", label: "⇥"},
	"enter":    {wire: "Enter", label: "↵"},
	"return":   {wire: "Enter", label: "↵"},
	"up":       {wire: "Up", label: "↑"},
	"down":     {wire: "Down", label: "↓"},
	"left":     {wire: "Left", label: "←"},
	"right":    {wire: "Right", label: "→"},
	"home":     {wire: "Home", label: "Home"},
	"end":      {wire: "End", label: "End"},
	"pageup":   {wire: "PageUp", label: "PgUp"},
	"pagedown": {wire: "PageDown", label: "PgDn"},
	"-":        {wire: "-", label: "-"},
	"=":        {wire: "=", label: "="},
	"[":        {wire: "[", label: "["},
	"]":        {wire: "]", label: "]"},
	"\\":       {wire: "\\", label: "\\"},
	";":        {wire: ";", label: ";"},
	"'":        {wire: "'", label: "'"},
	",":        {wire: ",", label: ","},
	".":        {wire: ".", label: "."},
	"/":        {wire: "/", label: "/"},
	"`":        {wire: "`", label: "`"},
}

func parseKey(raw string) (keySpec, bool) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return keySpec{}, false
	}
	lower := strings.ToLower(p)
	if len(lower) == 1 {
		ch := lower[0]
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			up := strings.ToUpper(lower)
			return keySpec{wire: up, label: up}, true
		}
	}
	if spec, ok := keySpecs[lower]; ok {
		return spec, true
	}
	if len(lower) >= 2 && lower[0] == 'f' {
		var n int
		if _, err := fmt.Sscanf(lower[1:], "%d", &n); err == nil && n >= 1 && n <= 12 && fmt.Sprint(n) == lower[1:] {
			name := fmt.Sprintf("F%d", n)
			return keySpec{wire: name, label: name, function: true}, true
		}
	}
	return keySpec{}, false
}

// isReserved reports whether a shortcut would hijack an essential macOS
// system or app shortcut if registered globally.
func isReserved(m Mods, wireKey string) bool {
	if m == Command {
		switch wireKey {
		case "Q", "W", "H", "M", "Tab", "Space", ",":
			return true
		}
	}
	return false
}

func validCombo(m Mods, spec keySpec) bool {
	if !spec.function && m&(Command|Control|Option) == 0 {
		return false
	}
	return !isReserved(m, spec.wire)
}

// ID returns the canonical accelerator string for m and key, or "" when the
// combination is not allowed as a global shortcut.
func ID(m Mods, key string) string {
	spec, ok := parseKey(key)
	if !ok || !validCombo(m, spec) {
		return ""
	}
	parts := make([]string, 0, 5)
	for _, k := range wireMods {
		if m&k.mod != 0 {
			parts = append(parts, k.name)
		}
	}
	parts = append(parts, spec.wire)
	return strings.Join(parts, "+")
}

// Parse reads an accelerator string such as "Ctrl+Alt+H" or "command+shift+r".
// It returns the modifier set, canonical key name, and whether it is valid.
func Parse(id string) (Mods, string, bool) {
	s := strings.TrimSpace(id)
	if s == "" || strings.EqualFold(s, Off) {
		return 0, "", false
	}
	parts := strings.Split(s, "+")
	var m Mods
	for i, raw := range parts {
		p := strings.TrimSpace(raw)
		if p == "" {
			return 0, "", false
		}
		last := i == len(parts)-1
		if !last {
			var bit Mods
			switch strings.ToLower(p) {
			case "command", "cmd", "super", "meta", "cmdorctrl", "commandorcontrol":
				bit = Command
			case "control", "ctrl":
				bit = Control
			case "option", "alt":
				bit = Option
			case "shift":
				bit = Shift
			default:
				return 0, "", false
			}
			if m&bit != 0 {
				return 0, "", false
			}
			m |= bit
			continue
		}
		spec, ok := parseKey(p)
		if !ok || !validCombo(m, spec) {
			return 0, "", false
		}
		return m, spec.wire, true
	}
	return 0, "", false
}

// Normalize maps an unset or invalid value to Default and writes a valid
// shortcut in canonical accelerator form.
func Normalize(id string) string {
	if strings.EqualFold(strings.TrimSpace(id), Off) {
		return Off
	}
	if m, key, ok := Parse(id); ok {
		return ID(m, key)
	}
	return Default
}

// Enabled reports whether id names an active shortcut rather than Off.
func Enabled(id string) bool { return Normalize(id) != Off }

// IsPreset reports whether id is one of Choices.
func IsPreset(id string) bool {
	id = Normalize(id)
	for _, c := range Choices {
		if c.ID == id {
			return true
		}
	}
	return false
}

// IsCustom reports whether id is an active shortcut outside Choices.
func IsCustom(id string) bool {
	id = Normalize(id)
	return id != Off && !IsPreset(id)
}

// Label formats id for the macOS interface, e.g. "⌃ + ⌥ + H" or "关闭".
func Label(id string) string {
	id = Normalize(id)
	if id == Off {
		return "关闭"
	}
	m, key, ok := Parse(id)
	if !ok {
		return "关闭"
	}
	spec, _ := parseKey(key)
	parts := make([]string, 0, 5)
	for _, k := range labelMods {
		if m&k.mod != 0 {
			parts = append(parts, k.symbol)
		}
	}
	parts = append(parts, spec.label)
	return strings.Join(parts, " + ")
}

var uiKeyNames = map[ui.Key]string{
	ui.KeyA: "A", ui.KeyB: "B", ui.KeyC: "C", ui.KeyD: "D", ui.KeyE: "E",
	ui.KeyF: "F", ui.KeyG: "G", ui.KeyH: "H", ui.KeyI: "I", ui.KeyJ: "J",
	ui.KeyK: "K", ui.KeyL: "L", ui.KeyM: "M", ui.KeyN: "N", ui.KeyO: "O",
	ui.KeyP: "P", ui.KeyQ: "Q", ui.KeyR: "R", ui.KeyS: "S", ui.KeyT: "T",
	ui.KeyU: "U", ui.KeyV: "V", ui.KeyW: "W", ui.KeyX: "X", ui.KeyY: "Y",
	ui.KeyZ: "Z",
	ui.Key0: "0", ui.Key1: "1", ui.Key2: "2", ui.Key3: "3", ui.Key4: "4",
	ui.Key5: "5", ui.Key6: "6", ui.Key7: "7", ui.Key8: "8", ui.Key9: "9",
	ui.KeyF1: "F1", ui.KeyF2: "F2", ui.KeyF3: "F3", ui.KeyF4: "F4",
	ui.KeyF5: "F5", ui.KeyF6: "F6", ui.KeyF7: "F7", ui.KeyF8: "F8",
	ui.KeyF9: "F9", ui.KeyF10: "F10", ui.KeyF11: "F11", ui.KeyF12: "F12",
	ui.KeySpace: "Space", ui.KeyTab: "Tab", ui.KeyEnter: "Enter",
	ui.KeyUp: "Up", ui.KeyDown: "Down", ui.KeyLeft: "Left", ui.KeyRight: "Right",
	ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
	ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]",
	ui.KeyBackslash: "\\", ui.KeySemicolon: ";", ui.KeyQuote: "'",
	ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/", ui.KeyBackquote: "`",
}

// FromUI converts a key event from mygo/ui into a canonical shortcut ID.
// It returns ("", false) when the key is unsupported or fails validation.
func FromUI(mods ui.Modifiers, key ui.Key) (string, bool) {
	name, ok := uiKeyNames[key]
	if !ok {
		return "", false
	}
	var m Mods
	if mods&ui.Super != 0 {
		m |= Command
	}
	if mods&ui.Ctrl != 0 {
		m |= Control
	}
	if mods&ui.Alt != 0 {
		m |= Option
	}
	if mods&ui.Shift != 0 {
		m |= Shift
	}
	id := ID(m, name)
	return id, id != ""
}
