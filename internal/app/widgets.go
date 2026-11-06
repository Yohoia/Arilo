package app

import "github.com/egoist/mygo/ui"

// palette holds the colors of Paste's panel, measured in light and dark.
type palette struct {
	panel, card, cardText, muted ui.Color
	tab, tabHover, tip, tipText  ui.Color
	ring, badge, badgeText       ui.Color
	shadow                       ui.Color
}

var lightPal = palette{
	panel:     ui.Hex("#DCDCDC"),
	card:      ui.Hex("#FFFFFF"),
	cardText:  ui.Hex("#262626"),
	muted:     ui.Hex("#737373"),
	tab:       ui.RGBA(0, 0, 0, 0.10),
	tabHover:  ui.RGBA(0, 0, 0, 0.06),
	tip:       ui.Hex("#C6C7C6"),
	tipText:   ui.Hex("#242424"),
	ring:      ui.Hex("#366CF7"),
	badge:     ui.RGBA(0, 0, 0, 0.06),
	badgeText: ui.Hex("#737373"),
	shadow:    ui.RGBA(0, 0, 0, 0.12),
}

var darkPal = palette{
	panel:     ui.Hex("#2B2A2B"),
	card:      ui.Hex("#141414"),
	cardText:  ui.Hex("#F2F2F2"),
	muted:     ui.Hex("#9A9A9A"),
	tab:       ui.RGBA(255, 255, 255, 0.14),
	tabHover:  ui.RGBA(255, 255, 255, 0.08),
	tip:       ui.Hex("#626161"),
	tipText:   ui.Hex("#F2F2F2"),
	ring:      ui.Hex("#4F72DC"),
	badge:     ui.RGBA(255, 255, 255, 0.10),
	badgeText: ui.Hex("#A0A0A0"),
	shadow:    ui.RGBA(0, 0, 0, 0.35),
}

func pal(t *ui.Theme) palette {
	if t.Dark {
		return darkPal
	}
	return lightPal
}

// Colors of Paste's Settings window.
type settingsPalette struct{ sidebar, content, group, line, sel ui.Color }

func setPal(t *ui.Theme) settingsPalette {
	if t.Dark {
		return settingsPalette{ui.Hex("#2E2D2E"), ui.Hex("#242324"), ui.Hex("#333132"), ui.RGBA(255, 255, 255, 0.08), ui.Hex("#4F72DC")}
	}
	return settingsPalette{ui.Hex("#E2E0E1"), ui.Hex("#EBEAEB"), ui.Hex("#F5F4F5"), ui.RGBA(0, 0, 0, 0.07), ui.Hex("#5586F4")}
}

// iconButton is a borderless toolbar button showing an icon.
func iconButton(c *ui.Context, icon *ui.SVG, label string, size float32) ui.Element {
	pl := pal(c.Theme())
	b := ui.ButtonBase(c).Size(32, 28).Radius(7).Label(label).Tooltip(label).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(pl.tabHover)
	}
	b.Children(func() {
		ui.Row(c).Fill().Center().Children(func() {
			ui.Icon(c, icon).FontSize(size).TextColor(pl.cardText.Alpha(0.75))
		})
	})
	return b
}

func iconButtonPlain(c *ui.Context, icon *ui.SVG, label string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Size(26, 22).Radius(5).Border(1, t.Border).Background(t.Surface).Label(label).Tooltip(label)
	b.Children(func() {
		ui.Row(c).Fill().Center().Children(func() { ui.Icon(c, icon).FontSize(12) })
	})
	return b
}

// textButton is a toolbar button showing a word, as Paste's Cancel and
// Save.
func textButton(c *ui.Context, label string, col ui.Color, tip string) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Height(26).PaddingX(8).Radius(6).Label(label).Tooltip(tip).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(c.Theme().Text.Alpha(0.06))
	}
	b.Children(func() {
		ui.Row(c).FillHeight().Center().Children(func() {
			ui.Text(c, label).FontSize(14).FontWeight(500).TextColor(col)
		})
	})
	return b
}

// bigButton is the blue button at the bottom of each step.
func bigButton(c *ui.Context, label string) ui.Element {
	return ui.PrimaryButton(c.Key(label), label).Width(190).Height(36).FontSize(15)
}

// drawChecker fills r with the checkerboard images are shown on.
func drawChecker(pt *ui.Painter, r ui.Rect, dark bool) {
	a, b := ui.RGB(255, 255, 255), ui.RGB(235, 235, 235)
	if dark {
		a, b = ui.RGB(30, 30, 30), ui.RGB(44, 44, 44)
	}
	pt.Fill(r, a, 0)
	const s = 8
	for y := float32(0); y < r.H; y += s {
		for x := float32(0); x < r.W; x += s {
			if int(x/s+y/s)%2 == 1 {
				pt.Fill(ui.Rect{X: r.X + x, Y: r.Y + y, W: min(s, r.W-x), H: min(s, r.H-y)}, b, 0)
			}
		}
	}
}
