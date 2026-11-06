package capture

import (
	"bytes"
	"fmt"
	"image"
	"math"
)

// IconColor returns the color a card's header takes for an app: the most
// common vivid hue of its icon, as Paste does, or a neutral gray for an
// icon without one.
func IconColor(icon []byte) string {
	img, _, err := image.Decode(bytes.NewReader(icon))
	if err != nil {
		return "#8E8E93"
	}
	var hues [hueBins]acc
	var all acc
	bnd := img.Bounds()
	step := max(1, bnd.Dx()/48) // sample about 48×48 pixels
	for y := bnd.Min.Y; y < bnd.Max.Y; y += step {
		for x := bnd.Min.X; x < bnd.Max.X; x += step {
			r16, g16, b16, a16 := img.At(x, y).RGBA()
			if a16 < 0xC000 {
				continue
			}
			// Un-premultiply.
			r, g, b := float64(r16)/float64(a16), float64(g16)/float64(a16), float64(b16)/float64(a16)
			all.r, all.g, all.b, all.w = all.r+r, all.g+g, all.b+b, all.w+1
			h, s, v := hsv(r, g, b)
			if s < 0.28 || v < 0.18 {
				continue
			}
			w := s * v
			i := int(h/360*hueBins) % hueBins
			hues[i].r += r * w
			hues[i].g += g * w
			hues[i].b += b * w
			hues[i].w += w
		}
	}
	best := -1
	for i := range hues {
		// A hue counts with its neighbors, so a gradient is one color.
		if best < 0 || weight(hues[:], i) > weight(hues[:], best) {
			best = i
		}
	}
	if best >= 0 && hues[best].w > all.w*0.04 {
		h := hues[best]
		return hexRGB(h.r/h.w, h.g/h.w, h.b/h.w)
	}
	if all.w == 0 {
		return "#8E8E93"
	}
	return hexRGB(all.r/all.w, all.g/all.w, all.b/all.w)
}

const hueBins = 24

// acc accumulates the colors of a hue, weighted by their vividness.
type acc struct{ r, g, b, w float64 }

// weight is how much of the icon a hue covers, with half its neighbors.
func weight(h []acc, i int) float64 {
	n := len(h)
	return h[i].w + 0.5*h[(i+n-1)%n].w + 0.5*h[(i+1)%n].w
}

func hsv(r, g, b float64) (h, s, v float64) {
	mx := math.Max(r, math.Max(g, b))
	mn := math.Min(r, math.Min(g, b))
	v = mx
	d := mx - mn
	if mx > 0 {
		s = d / mx
	}
	if d == 0 {
		return 0, s, v
	}
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, v
}

func hexRGB(r, g, b float64) string {
	c := func(v float64) int { return int(math.Max(0, math.Min(1, v))*255 + 0.5) }
	return fmt.Sprintf("#%02X%02X%02X", c(r), c(g), c(b))
}

// IsLight reports a color on which dark text reads better than white.
func IsLight(hex string) bool {
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return false
	}
	lin := func(c int) float64 {
		v := float64(c) / 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	l := 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
	return l > 0.42
}
