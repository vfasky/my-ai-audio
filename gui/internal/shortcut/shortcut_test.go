package shortcut

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNormalizeDefaultsAndKeepsValidShortcuts(t *testing.T) {
	for in, want := range map[string]string{
		"":                   Default,
		"off":                Off,
		"OFF":                Off,
		"Ctrl+Alt+H":         "Ctrl+Alt+H",
		"option+control+h":   "Ctrl+Alt+H",
		"shift+command+r":    "Super+Shift+R",
		"cmd+ctrl+option+l":  "Super+Ctrl+Alt+L",
		"f8":                 "F8",
		"alt+space":          "Alt+Space",
		"h":                  Default, // bare letter disallowed
		"shift+h":            Default, // shift-only letter disallowed
		"Super+Q":            Default, // reserved macOS Quit
		"Super+H":            Default, // reserved macOS Hide
		"Super+Space":        Default, // reserved Spotlight
		"Ctrl+Escape":        Default, // Escape reserved
		"Ctrl+Ctrl+H":        Default, // duplicate modifier
		"bogus+H":            Default,
		"Ctrl+":              Default,
		"Ctrl+Alt+Unknown":   Default,
		"Super+Shift+Option": Default, // missing key
	} {
		if got := Normalize(in); got != want {
			t.Fatalf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
	if Enabled(Off) || !Enabled("") || Label("") != "⌃ + ⌥ + H" {
		t.Fatal("default shortcut state")
	}
}

func TestPresetsAreCanonicalAndLabelled(t *testing.T) {
	for _, c := range Choices {
		if Normalize(c.ID) != c.ID || !IsPreset(c.ID) || IsCustom(c.ID) || Label(c.ID) != c.Label {
			t.Fatalf("preset %+v: norm=%q label=%q", c, Normalize(c.ID), Label(c.ID))
		}
	}
}

func TestCustomLabelsAndFromUI(t *testing.T) {
	if !IsCustom("Super+Shift+R") || IsCustom(Off) || IsCustom(Default) {
		t.Fatal("custom classification")
	}
	if got := Label("Super+Alt+Shift+Space"); got != "⌘ + ⇧ + ⌥ + 空格" {
		t.Fatalf("label = %q", got)
	}
	if got := Label("F8"); got != "F8" {
		t.Fatalf("F8 label = %q", got)
	}
	if got, ok := FromUI(ui.Super|ui.Shift, ui.KeyR); !ok || got != "Super+Shift+R" {
		t.Fatalf("FromUI valid = %q %v", got, ok)
	}
	if got, ok := FromUI(0, ui.KeyF8); !ok || got != "F8" {
		t.Fatalf("FromUI F8 = %q %v", got, ok)
	}
	if _, ok := FromUI(ui.Shift, ui.KeyR); ok {
		t.Fatal("Shift+R should be rejected")
	}
	if _, ok := FromUI(ui.Super, ui.KeyQ); ok {
		t.Fatal("Super+Q should be rejected")
	}
	if _, ok := FromUI(ui.Ctrl, ui.KeyEscape); ok {
		t.Fatal("Ctrl+Escape should be rejected")
	}
}
