package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
)

// accel is a key with modifiers, as the settings keep a shortcut in MyGo's
// accelerator syntax ("Shift+Cmd+V").
type accel struct {
	Mods ui.Modifiers
	Key  ui.Key
}

// keyNames name the keys a shortcut can take, as accelerators spell them,
// and as macOS shows them.
var keyNames = func() map[ui.Key][2]string {
	m := map[ui.Key][2]string{
		ui.KeySpace: {"Space", "空格键"}, ui.KeyEnter: {"Enter", "↩"}, ui.KeyTab: {"Tab", "⇥"},
		ui.KeyBackspace: {"Backspace", "⌫"}, ui.KeyDelete: {"Delete", "⌦"}, ui.KeyEscape: {"Escape", "⎋"},
		ui.KeyLeft: {"Left", "←"}, ui.KeyRight: {"Right", "→"}, ui.KeyUp: {"Up", "↑"}, ui.KeyDown: {"Down", "↓"},
		ui.KeyHome: {"Home", "↖"}, ui.KeyEnd: {"End", "↘"}, ui.KeyPageUp: {"PageUp", "⇞"}, ui.KeyPageDown: {"PageDown", "⇟"},
		ui.KeyMinus: {"-", "-"}, ui.KeyEqual: {"=", "="}, ui.KeyComma: {",", ","}, ui.KeyPeriod: {".", "."},
		ui.KeySlash: {"/", "/"}, ui.KeySemicolon: {";", ";"}, ui.KeyQuote: {"'", "'"},
		ui.KeyBracketLeft: {"[", "["}, ui.KeyBracketRight: {"]", "]"}, ui.KeyBackslash: {`\`, `\`}, ui.KeyBackquote: {"`", "`"},
	}
	for i := 0; i < 10; i++ {
		d := string(rune('0' + i))
		m[ui.Key0+ui.Key(i)] = [2]string{d, d}
	}
	for i := 0; i < 26; i++ {
		l := string(rune('A' + i))
		m[ui.KeyA+ui.Key(i)] = [2]string{l, l}
	}
	for i := 0; i < 12; i++ {
		f := "F" + string(rune('1'+i%9))
		if i >= 9 {
			f = "F1" + string(rune('0'+i-9))
		}
		m[ui.KeyF1+ui.Key(i)] = [2]string{f, f}
	}
	return m
}()

// modNames are in the order macOS shows them: ⌃⌥⇧⌘.
var modNames = []struct {
	mod         ui.Modifiers
	name, glyph string
}{
	{ui.Ctrl, "Ctrl", "⌃"}, {ui.Alt, "Alt", "⌥"}, {ui.Shift, "Shift", "⇧"}, {ui.Super, "Cmd", "⌘"},
}

// parseAccel reads an accelerator; ok is false for "" and what it cannot
// read.
func parseAccel(s string) (accel, bool) {
	if s == "" {
		return accel{}, false
	}
	var a accel
	parts := strings.Split(s, "+")
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(p) {
		case "cmd", "command", "cmdorctrl", "commandorcontrol", "super", "meta":
			a.Mods |= ui.Super
		case "shift":
			a.Mods |= ui.Shift
		case "alt", "option":
			a.Mods |= ui.Alt
		case "ctrl", "control":
			a.Mods |= ui.Ctrl
		default:
			return accel{}, false
		}
	}
	last := parts[len(parts)-1]
	for k, n := range keyNames {
		if strings.EqualFold(n[0], last) {
			a.Key = k
			return a, true
		}
	}
	return accel{}, false
}

// String spells the shortcut as an accelerator.
func (a accel) String() string {
	var b strings.Builder
	for _, m := range modNames {
		if a.Mods&m.mod != 0 {
			b.WriteString(m.name + "+")
		}
	}
	return b.String() + keyNames[a.Key][0]
}

// Glyphs shows the shortcut as macOS's menus do: ⇧⌘V.
func (a accel) Glyphs() string {
	return modGlyphs(a.Mods) + keyNames[a.Key][1]
}

func modGlyphs(m ui.Modifiers) string {
	var b strings.Builder
	for _, n := range modNames {
		if m&n.mod != 0 {
			b.WriteString(n.glyph)
		}
	}
	return b.String()
}

// shortcutGlyphs shows a setting's accelerator, or "无" when it is off.
func shortcutGlyphs(s string) string {
	if a, ok := parseAccel(s); ok {
		return a.Glyphs()
	}
	return l10n.T("shortcut-recorder.none")
}

// shortcutPressed reports a press of the setting's shortcut in a view.
func shortcutPressed(c *ui.Context, s string) bool {
	a, ok := parseAccel(s)
	return ok && c.Shortcut(a.Mods, a.Key)
}

// modName reads the modifier of a setting ("Cmd", "Alt"…) as ui's.
func modName(s string) ui.Modifiers {
	for _, m := range modNames {
		if strings.EqualFold(m.name, s) {
			return m.mod
		}
	}
	return 0
}

// recorder is the state of a field that records a shortcut.
type recorder struct {
	h          ui.Handle
	recording  bool
	wasFocused bool // the field had the focus while recording
	err        string
	// What a key recorded, which the next build reports: input comes
	// between builds.
	got     string
	gotSome bool
}

// shortcutField shows a shortcut and, clicked, records the next key
// pressed with a modifier; Escape cancels and Backspace clears it. It
// reports a new accelerator, "" for cleared, and whether it changed.
func shortcutField(c *ui.Context, r *recorder, value string) (string, bool) {
	t := c.Theme()
	out, changed := r.got, r.gotSome
	r.got, r.gotSome = "", false
	field := ui.ButtonBase(c).Bind(&r.h).Width(150).Height(24).Radius(6).PaddingX(8).
		Border(1, t.Border).Background(t.Surface).Cursor(ui.CursorPointer).
		HandleInput(func(ev ui.InputEvent) bool {
			if !r.recording || ev.Kind != ui.InputKeyDown {
				return false
			}
			switch {
			case ev.Key == ui.KeyEscape && ev.Mods == 0:
				r.recording, r.err = false, ""
			case (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && ev.Mods == 0:
				r.recording, r.err = false, ""
				r.got, r.gotSome = "", true
			default:
				if _, named := keyNames[ev.Key]; !named {
					return true
				}
				mods := ev.Mods &^ ui.Shift
				if mods == 0 {
					r.err = l10n.T("shortcut.error.modifier")
					return true
				}
				if mods == ui.Alt {
					r.err = l10n.T("shortcut-recorder.error.option-key")
					return true
				}
				r.recording, r.err = false, ""
				r.got, r.gotSome = accel{Mods: ev.Mods, Key: ev.Key}.String(), true
			}
			return true
		})
	if r.recording {
		field.Border(2, t.Accent)
	}
	field.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(4).Children(func() {
			label, col := shortcutGlyphs(value), t.Text
			if r.recording {
				label, col = l10n.T("shortcut-recorder.recording"), t.TextMuted
			}
			ui.Text(c, label).FontSize(13).TextColor(col).Grow(1).TextAlign(ui.Center).SingleLine()
		})
	})
	if field.Clicked() {
		r.recording, r.err, r.wasFocused = !r.recording, "", false
		if r.recording {
			r.h.Focus()
		}
	}
	// Recording stops when the focus goes elsewhere: not before the focus
	// the click asked for has come.
	if r.recording {
		focused := r.h.Focused(c)
		if r.wasFocused && !focused {
			r.recording = false
		}
		r.wasFocused = focused
	}
	return out, changed
}
