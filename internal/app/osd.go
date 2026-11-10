package app

import (
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
	"arilo/internal/macos"
)

// osd is the bezel that tells of an action as it happens, as the system's
// volume and brightness do: "已复制", "已暂停", "已恢复". It floats over
// every app, takes no click and no keyboard, and fades on its own.
type osd struct {
	win   *mygo.Window
	icon  *ui.SVG
	label string
	gen   atomic.Int64 // the show a pending fade belongs to
}

const osdSize = 180

var (
	icCheck     = svg(`<path d="m5 12.5 4.5 4.5L19 7.5"/>`)
	icPauseLine = svg(`<path d="M9 5v14M15 5v14"/>`)
	icPlay      = svg(`<path d="M7 5v14l12-7z"/>`)
)

// flash shows the bezel with an icon and a word for a moment.
func (a *arilo) flash(icon *ui.SVG, label string) {
	if !a.running {
		return
	}
	if a.osd == nil {
		a.osd = &osd{}
	}
	o := a.osd
	if o.win == nil {
		o.win = mygo.NewWindow(mygo.WindowOptions{
			Title: "Arilo", Width: osdSize, Height: osdSize,
			Panel: true, Hidden: true, Frameless: true, Transparent: true, Vibrancy: mygo.VibrancyHUD,
			CornerRadius: 18, DisableResize: true, DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true,
			Content: ui.View(o.view),
		})
		macos.MakeFloatingPalette(o.win.NativeHandle())
		o.win.SetIgnoreMouseEvents(true)
	}
	o.icon, o.label = icon, label
	// Two thirds of the way down the display the pointer is on, as the
	// system's bezels sit.
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).Bounds
	o.win.SetBounds(mygo.Rectangle{X: d.X + (d.Width-osdSize)/2, Y: d.Y + d.Height*2/3 - osdSize/2, Width: osdSize, Height: osdSize})
	o.win.SetOpacity(1)
	o.win.Invalidate()
	o.win.ShowInactive()
	gen := o.gen.Add(1)
	go func() {
		time.Sleep(900 * time.Millisecond)
		for i := 10; i >= 0; i-- {
			if o.gen.Load() != gen {
				return // shown again meanwhile
			}
			o.win.SetOpacity(float64(i) / 10)
			time.Sleep(22 * time.Millisecond)
		}
		if o.gen.Load() == gen {
			o.win.Hide()
		}
	}()
}

func (o *osd) view(c *ui.Context) {
	t := c.Theme()
	if !c.Vibrancy() {
		c.Root().Background(t.Background.Alpha(0.92))
	}
	fg := t.Text.Alpha(0.8)
	ui.Column(c).Fill().Center().Gap(14).Children(func() {
		if o.icon != nil {
			ui.Icon(c, o.icon).FontSize(64).TextColor(fg)
		}
		ui.Text(c, o.label).FontSize(16).FontWeight(600).TextColor(fg)
	})
}

func (a *arilo) flashCopied()  { a.flash(icCheck, l10n.T("general.copied")) }
func (a *arilo) flashPaused()  { a.flash(icPauseLine, l10n.T("general.paste-paused")) }
func (a *arilo) flashResumed() { a.flash(icPlay, l10n.T("general.paste-resumed")) }
