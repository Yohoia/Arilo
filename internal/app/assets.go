package app

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

//go:embed assets
var assetFS embed.FS

func asset(name string) []byte {
	b, err := assetFS.ReadFile("assets/" + name)
	if err != nil {
		panic(err)
	}
	return b
}

func bitmap(name string) *ui.Bitmap {
	b, err := ui.DecodeBitmap(asset("img/" + name))
	if err != nil {
		panic(fmt.Sprintf("%s: %v", name, err))
	}
	return b
}

// Images shown in onboarding and settings, at 2×.
var (
	imgUnknownApp    = bitmap("icon.unknown-app@2x.png")
	imgCopyToApp     = bitmap("copy-to-app@2x.png")
	imgCopyToAppDark = bitmap("copy-to-app-dark@2x.png")
	imgCopyToClip    = bitmap("copy-to-clipboard@2x.png")
	imgCopyToClipDk  = bitmap("copy-to-clipboard-dark@2x.png")
	imgAXAccess      = bitmap("enable-accessibility-access@2x.png")
	imgAXAccessDark  = bitmap("enable-accessibility-access-dark@2x.png")
)

// statusFrames are the menu bar icon: frame 0 at rest, 1–16 the flip it
// makes when a copy is recorded, and the paused icon last. The frames
// are 22 points with a margin; MyGo draws tray icons 18 points tall, so
// the margin is cropped to keep the glyph at its size.
var statusFrames, statusPaused = func() ([][]byte, []byte) {
	frames := make([][]byte, 17)
	for i := range frames {
		frames[i] = cropTemplate(asset(fmt.Sprintf("img/StatusItem-%d@2x.png", i)), 4)
	}
	return frames, cropTemplate(asset("img/StatusItem-paused@2x.png"), 6)
}()

// cropTemplate squares a template image and cuts margin pixels off each
// side.
func cropTemplate(data []byte, margin int) []byte {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		log.Print("status icon: ", err)
		return data
	}
	b := src.Bounds()
	side := max(b.Dx(), b.Dy())
	sq := image.NewNRGBA(image.Rect(0, 0, side, side))
	draw.Draw(sq, b.Add(image.Pt((side-b.Dx())/2, (side-b.Dy())/2)), src, b.Min, draw.Src)
	out := sq.SubImage(image.Rect(margin, margin, side-margin, side-margin))
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return data
	}
	return buf.Bytes()
}

var (
	soundCopy  = mustSound("sound/copy.wav")
	soundPaste = mustSound("sound/paste.wav")
)

func mustSound(name string) *audio.Sound {
	s, err := audio.DecodeSound(asset(name))
	if err != nil {
		log.Printf("sound %s: %v", name, err)
		return nil
	}
	return s
}

func playSound(name string) {
	var s *audio.Sound
	switch name {
	case "Copy":
		s = soundCopy
	case "Paste":
		s = soundPaste
	}
	if s != nil {
		s.Play().SetVolume(0.6)
	}
}

func svg(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

// Line icons in the manner of SF Symbols, for the toolbar and cards.
var (
	icSearch     = svg(`<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>`)
	icClock      = svg(`<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>`)
	icPlus       = svg(`<path d="M12 5v14M5 12h14"/>`)
	icMore       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.8"/><circle cx="12" cy="12" r="1.8"/><circle cx="19" cy="12" r="1.8"/></svg>`))
	icPause      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><rect x="6" y="5" width="4" height="14" rx="1"/><rect x="14" y="5" width="4" height="14" rx="1"/></svg>`))
	icClose      = svg(`<path d="M7 7l10 10M17 7 7 17"/>`)
	icWarning    = svg(`<path d="M12 4 2.5 20h19z"/><path d="M12 10v4M12 17.2v.1"/>`)
	icDoc        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 60"><path d="M4 2h28l14 14v40a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2z" fill="#fff" stroke="#c9c9cc" stroke-width="1.5"/><path d="M32 2v12a2 2 0 0 0 2 2h12" fill="#f2f2f4" stroke="#c9c9cc" stroke-width="1.5"/></svg>`))
	icDocs       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 60 64"><g transform="translate(10 0)"><path d="M4 2h26l14 14v38a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2z" fill="#f4f4f6" stroke="#c9c9cc" stroke-width="1.5"/></g><g transform="translate(2 6)"><path d="M4 2h26l14 14v38a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2z" fill="#fff" stroke="#c9c9cc" stroke-width="1.5"/><path d="M30 2v12a2 2 0 0 0 2 2h12" fill="#f2f2f4" stroke="#c9c9cc" stroke-width="1.5"/></g></svg>`))
	icRotateL    = svg(`<path d="M3 4v6h6"/><path d="M3.5 13.5A8.5 8.5 0 1 0 6 6l-3 4"/>`)
	icRotateR    = svg(`<path d="M21 4v6h-6"/><path d="M20.5 13.5A8.5 8.5 0 1 1 18 6l3 4"/>`)
	icText       = svg(`<path d="M5 6V4h14v2M12 4v16M9 20h6"/>`)
	icZoom       = svg(`<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4M8 11h6M11 8v6"/>`)
	icFinder     = svg(`<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
	icCopy       = svg(`<rect x="8" y="8" width="13" height="13" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/>`)
	icArrowUp    = svg(`<path d="M12 19V5M6 11l6-6 6 6"/>`)
	icArrowDown  = svg(`<path d="M12 5v14M6 13l6 6 6-6"/>`)
	icLinkGlyph  = svg(`<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>`)
	icImageGlyph = svg(`<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="2"/><path d="m21 17-5-5-9 8"/>`)
)
