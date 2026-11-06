package app

import (
	"log"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"arilo/internal/l10n"
	"arilo/internal/macos"
	"arilo/internal/settings"
	"arilo/internal/store"
)

// A tip is a card before the history that offers to turn something on, as
// Paste's notification cards do. Closing one hides it for good.
type tip struct {
	id            string
	title, detail string
}

const tipW = 200

var allTips = []tip{
	{id: "open-at-login", title: "notifications.open-at-login.title", detail: "notifications.open-at-login.description"},
	{id: "direct-paste", title: "notifications.enable-direct-paste.title", detail: "notifications.enable-direct-paste.description"},
}

// enableTip does what a tip offers.
func (p *panel) enableTip(id string) {
	switch id {
	case "open-at-login":
		if err := mygo.App.SetOpenAtLogin(true); err != nil {
			log.Print("open at login: ", err)
		}
		p.refreshTips()
	case "direct-paste":
		p.a.askAccessibility()
	}
}

// refreshTips decides which tips apply, as the panel shows: asking the
// system on every frame would be slow.
func (p *panel) refreshTips() {
	s := p.a.core.set.Get()
	p.tipIDs = p.tipIDs[:0]
	for _, t := range allTips {
		if slices.Contains(s.DismissedTips, t.id) {
			continue
		}
		switch t.id {
		case "open-at-login":
			if mygo.App.OpenAtLogin() {
				continue
			}
		case "direct-paste":
			if s.PasteTarget != settings.ToActiveApp || macos.IsTrusted() {
				continue
			}
		}
		p.tipIDs = append(p.tipIDs, t.id)
	}
}

// tips are those shown now: in the history, not while searching.
func (p *panel) tips() []tip {
	if p.list != store.History || p.query != "" {
		return nil
	}
	var out []tip
	for _, t := range allTips {
		if slices.Contains(p.tipIDs, t.id) {
			out = append(out, t)
		}
	}
	return out
}

func (p *panel) dismissTip(id string) {
	p.tipIDs = slices.DeleteFunc(p.tipIDs, func(s string) bool { return s == id })
	if err := p.a.core.set.Update(func(s *settings.Settings) {
		if !slices.Contains(s.DismissedTips, id) {
			s.DismissedTips = append(s.DismissedTips, id)
		}
	}); err != nil {
		log.Print("settings: ", err)
	}
}

func (p *panel) tipCard(c *ui.Context, t tip) {
	pl := pal(c.Theme())
	ui.Column(c.Key("tip-"+t.id)).Size(tipW, cardH).Shrink(0).Radius(12).Background(pl.tip).Padding(14).Gap(6).Children(func() {
		ui.Row(c).Children(func() {
			ui.Spacer(c)
			x := ui.ButtonBase(c).Size(20, 20).Radius(10).Background(pl.tipText.Alpha(0.12)).Label(l10n.T("general.action.remove"))
			x.Children(func() {
				ui.Row(c).Fill().Center().Children(func() { ui.Icon(c, icClose).FontSize(10).TextColor(pl.tipText.Alpha(0.7)) })
			})
			if x.Clicked() {
				p.dismissTip(t.id)
			}
		})
		ui.Image(c, imgAppIconSmall).Size(44, 44)
		ui.Text(c, stripIcons(l10n.T(t.title))).FontSize(15).Bold().TextColor(pl.tipText).Margin(4, 0, 0, 0)
		ui.Text(c, stripIcons(l10n.T(t.detail))).FontSize(12).TextColor(pl.tipText.Alpha(0.75)).MaxLines(3)
		ui.Spacer(c)
		ui.Row(c).Children(func() {
			b := ui.ButtonBase(c).Height(26).PaddingX(14).Radius(13).Background(pl.tipText.Alpha(0.12)).Label(l10n.T("notifications.open-at-login.primary-button-title"))
			b.Children(func() {
				ui.Row(c).FillHeight().Center().Children(func() {
					ui.Text(c, l10n.T("notifications.open-at-login.primary-button-title")).FontSize(13).FontWeight(500).TextColor(pl.tipText)
				})
			})
			if b.Clicked() {
				p.enableTip(t.id)
			}
		})
	})
}

// stripIcons removes the {icon:…} marks of Paste's strings.
func stripIcons(s string) string {
	for {
		i := strings.Index(s, "{icon:")
		if i < 0 {
			return strings.TrimSpace(s)
		}
		j := strings.Index(s[i:], "}")
		if j < 0 {
			return s
		}
		s = s[:i] + s[i+j+1:]
	}
}
