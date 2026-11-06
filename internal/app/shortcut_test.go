package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAccel(t *testing.T) {
	for s, glyphs := range map[string]string{
		"Shift+Cmd+V": "⇧⌘V", "Cmd+Left": "⌘←", "Ctrl+Alt+Space": "⌃⌥空格键", "Cmd+,": "⌘,", "Cmd+F10": "⌘F10",
	} {
		a, ok := parseAccel(s)
		if !ok {
			t.Errorf("%q does not parse", s)
			continue
		}
		if a.Glyphs() != glyphs {
			t.Errorf("%q shows %q, want %q", s, a.Glyphs(), glyphs)
		}
		if b, _ := parseAccel(a.String()); b != a {
			t.Errorf("%q round-trips as %q", s, a.String())
		}
	}
	if a, _ := parseAccel("Cmd+Shift+C"); a.Mods != ui.Super|ui.Shift || a.Key != ui.KeyC {
		t.Errorf("Cmd+Shift+C: %+v", a)
	}
	for _, bad := range []string{"", "Hyper+V", "Cmd+NoSuchKey"} {
		if _, ok := parseAccel(bad); ok {
			t.Errorf("%q parses", bad)
		}
	}
}
