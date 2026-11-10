package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
)

func TestSettingsPages(t *testing.T) {
	p := testPanel(t)
	sw := &settingsWin{a: p.a, page: "general", rec: map[string]*recorder{}, icons: map[string]*ui.Bitmap{}}
	sw.s = p.a.core.set.Get()
	sw.keep = float64(sw.s.KeepHistory)
	tt := ui.NewTester(sw.view, 641, 638)
	out := os.Getenv("ARILO_SETTINGS_DIR")
	for _, pg := range []string{"general", "privacy", "shortcuts"} {
		for _, dark := range []bool{false, true} {
			sw.page = pg
			tt.SetDark(dark)
			tt.Frame()
			if !tt.HasText(sw.pageTitle()) {
				t.Errorf("%s: no title %q in %q", pg, sw.pageTitle(), tt.Texts())
			}
			if !tt.HasText("Arilo") || !tt.HasText(l10n.F("general.version-format", appVersion())) {
				t.Errorf("%s: sidebar branding or version missing in %q", pg, tt.Texts())
			}
			if out != "" {
				name := pg
				if dark {
					name += "-dark"
				}
				f, _ := os.Create(filepath.Join(out, name+".png"))
				png.Encode(f, tt.Image())
				f.Close()
			}
		}
	}
	// Recording a shortcut: click the field, press ⌥⌘P.
	sw.page = "shortcuts"
	tt.SetDark(false)
	tt.Frame()
	if err := tt.Click("⇧⌘V"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Super|ui.Alt, ui.KeyP)
	tt.Frame()
	if got := p.a.core.set.Get().Shortcuts.Activate; got != "Alt+Cmd+P" {
		t.Errorf("recorded %q, want Alt+Cmd+P", got)
	}
}
