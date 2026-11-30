//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/HuskerMinion/techo5/echod/internal/feature/phone"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
)

// The Show's cue (turn_cue.go): a band of the accent color along the top of the screen, with a
// microphone hanging from it while the device listens, and the captions in a shaded strip at the
// foot of the page.

// cueBand is the light's height, in the Show 5's pixels; cueGlow how far its soft edge reaches below
// it; captionLines the most lines the captions take.
const (
	cueBand      = 12
	cueGlow      = 10
	captionLines = 4
)

// cueOver is what of a cue goes over the page the frame drew. The light goes over a page that is there
// to be looked at, a card or a strip on it included, since those are in the middle and along the foot;
// the captions only where no card or strip of words is up. Over the controls along a page's foot - the
// music strip, the Now Playing transport, the Tessera page's dots - the captions sit above them
// (footAt), so those still take their taps. A page of its own with buttons on it, and the pages a tap
// opened, get neither: they say what they are doing themselves, as they do under the other turn
// screens, and the captions would be over what they take taps on.
func cueOver(s scene) (light, words bool) {
	if s.cue == "" {
		return false, false
	}
	if s.redClockFace() {
		// A ring under the night clock is stopped by a tap anywhere; nothing goes over that.
		return !s.ring.any(), !s.ring.any()
	}
	if s.call.Phase != phone.Idle || s.ring.any() || s.pin.open || s.setupAsking || s.showVideoAsk || s.bt.Pairing ||
		s.showWifi || s.showSheet || s.showCamera || s.showDrawer || s.showAlert || s.showCalendar || s.showRadar ||
		s.showWeather || s.announceRecording {
		return false, false
	}
	words = !s.showAnnouncement && !s.showReminder && !s.showNotification && s.popup == nil && !s.showVolume
	return true, words
}

// turnCue draws a cue turn over whatever the frame turned out to be.
func (r *renderer) turnCue(s scene) {
	if s.loomBar {
		return
	}
	if phase := voice.LoomCue(); phase != 0 {
		light, _ := cueOver(s)
		if light && !s.muted {
			r.loomBottomCue(s, phase)
		}
		return
	}
	rainbow := rainbowHere(s)
	if rainbow {
		r.rainbowTurn(s)
		if s.failed == "" {
			return
		}
		// Rainbow's card is for a turn it has been showing: a failure's line is the plain captions',
		// over it.
	}
	light, words := cueOver(s)
	if light && cueLit(s.cue) && !rainbow {
		r.cueLight(s)
	}
	if line := failedLine(s.failed); line != "" {
		// A request that failed: why, in the captions' place and in the accent (turn_failed.go).
		if words {
			r.captions(s, line, amber)
		}
		return
	}
	if text := cueWords(s.cue, s.heard, s.reply); words && text != "" {
		r.captions(s, text, cream)
	}
}

// cueColor is the light's and the captions' color: the accent, and the night's red over the night
// clock, as the clock is.
func cueColor(s scene, day color.RGBA) color.RGBA {
	if s.redClockFace() {
		return nightRed
	}
	return day
}

// cueTop is where the band starts: the top edge, or under the console's top bar where LCARS drew it,
// around the home clock, where a band of the accent along the edge would be one more of its segments.
// Over the music, a dashboard or the photos there is no bar, and the band is along the edge.
func (r *renderer) cueTop() int {
	if r.lcarsDrawn {
		return r.s(lcarsEdge + lcarsBarH + 4)
	}
	return 0
}

// cueLight is the band: breathing while the device listens, with a microphone hanging from its
// middle so it cannot be taken for anything else; a soft stretch running along it while it thinks; and
// steady while it answers. A soft shadow under it keeps it apart from a bright photo, and the
// "microphone off" pill, when it is up, keeps its place in the middle.
func (r *renderer) cueLight(s scene) {
	c := cueColor(s, amber)
	top, h := r.cueTop(), r.s(cueBand)
	band := image.Rect(0, top, r.w, top+h)
	for i, n := 0, r.s(cueGlow); i < n; i++ {
		a := uint8(0x70 * (n - i) / n)
		draw.Draw(r.dst, image.Rect(0, band.Max.Y+i, r.w, band.Max.Y+i+1), image.NewUniform(color.RGBA{0, 0, 0, a}), image.Point{}, draw.Over)
	}
	since := float64(s.now.Sub(s.since).Milliseconds())
	switch s.cue {
	case "listening":
		// With the period of the listening title's bar (status): 1.6 s. The tab first, so the band
		// covers its top.
		r.cueMic(c, band)
		k := 0.6 + 0.4*math.Sin(2*math.Pi*since/1600)
		draw.Draw(r.dst, band, image.NewUniform(color.Black), image.Point{}, draw.Src)
		draw.Draw(r.dst, band, image.NewUniform(faded(c, uint8(255*k))), image.Point{}, draw.Over)
	case "thinking":
		// A third of the width crossing the screen every two seconds, over the band at a quarter, its
		// ends soft so that a frame's step along reads as movement rather than a jump.
		draw.Draw(r.dst, band, image.NewUniform(color.Black), image.Point{}, draw.Src)
		draw.Draw(r.dst, band, image.NewUniform(faded(c, 0x50)), image.Point{}, draw.Over)
		seg := r.w / 3
		x0 := int(float64(r.w+seg)*math.Mod(since/2000, 1)) - seg
		for x := max(x0, 0); x < min(x0+seg, r.w); x++ {
			a := math.Sin(math.Pi * float64(x-x0) / float64(seg))
			draw.Draw(r.dst, image.Rect(x, band.Min.Y, x+1, band.Max.Y), image.NewUniform(faded(c, uint8(255*a))), image.Point{}, draw.Over)
		}
	default:
		draw.Draw(r.dst, band, image.NewUniform(c), image.Point{}, draw.Src)
	}
	// The header's pill goes back over the band: it says more than the band does. Muted, it is in the
	// middle where the device draws no microphone tab; with only a lost link to say, it hangs below the
	// tab, since a turn started then is about to fail for want of what the pill names.
	switch {
	case s.redClockFace():
	case s.muted:
		r.header(s)
	case s.linkDown != linkUp:
		r.headerAt(s, band.Max.Y+r.s(36)+r.s(8))
	}
}

// cueMic is the tab hanging from the middle of the band while the device listens, with a microphone on
// it: the band alone could be anything lit along the top of a page. Drawn before the band, which
// covers its rounded top.
func (r *renderer) cueMic(c color.RGBA, band image.Rectangle) {
	w, rad := r.s(44), r.s(10)
	// In the middle, clear of the weather and the badges in the corners. The "microphone off" pill is
	// there too, but only while muted, when the device does not listen.
	x := (r.w - w) / 2
	tab := image.Rect(x, band.Min.Y, x+w, band.Max.Y+r.s(36))
	r.roundShadow(tab, float64(rad), r.sf(8), r.s(3), 0.5)
	r.roundFill(tab, float64(rad), c, c)
	r.mdiIconIn("microphone", image.Rect(tab.Min.X, band.Max.Y, tab.Max.X, tab.Max.Y), 28, color.RGBA{0x14, 0x0e, 0x0a, 0xff})
}

// captions lays text over the foot of the page on a shaded strip, light on dark whatever the theme,
// as words over a photo are; red over the night clock. Above the controls along the foot when the page
// has them (footAt). A longer answer is cut after captionLines lines,
// the last ending in an ellipsis, and a word too long for a line is cut the same way. ink is the words'
// color by day.
func (r *renderer) captions(s scene, text string, ink color.RGBA) {
	width := r.w - 2*r.margin
	lines := r.wrap(r.small, text, width)
	if len(lines) > captionLines {
		lines = lines[:captionLines]
		lines[captionLines-1] = r.clipTo(r.small, lines[captionLines-1]+"…", width)
	}
	for i, l := range lines {
		lines[i] = r.clipTo(r.small, l, width)
	}
	lineH := r.s(42)
	bottom := r.h
	if r.footAt > 0 {
		bottom = r.footAt
	}
	top := bottom - len(lines)*lineH - r.s(16)
	strip := image.Rect(0, top, r.w, bottom)
	under := shade
	if s.redClockFace() {
		// Darker at night: red words over the red clock's digits are hard to tell apart.
		under = color.RGBA{0, 0, 0, 0xe0}
	}
	draw.Draw(r.dst, strip, image.NewUniform(under), image.Point{}, draw.Over)
	r.setCaptionsAt(strip)
	onPhoto(func() {
		c := cueColor(s, ink)
		y := top + r.s(36)
		for _, l := range lines {
			r.text(r.small, l, r.margin, y, c)
			y += lineH
		}
	})
}

// loomBottomCue leaves the existing page and touch targets intact. A thin violet
// edge light mirrors the original Show interaction without the microphone tab.
const loomBacklightFloor = 115

func loomBacklight(level int, enabled bool) int {
	if enabled {
		return max(level, loomBacklightFloor)
	}
	return level
}

func loomGain(level, physical int) float64 {
	if physical <= 0 {
		return 0
	}
	return math.Pow(float64(min(level, physical))/float64(physical), 1.0/2.2)
}

func (r *renderer) loomProtectedFrame(s scene) {
	physical := loomBacklight(s.loomLevel, true)
	if physical > s.loomLevel {
		gain := loomGain(s.loomLevel, physical)
		var lut [256]uint8
		for i := range lut {
			lut[i] = uint8(math.Round(float64(i) * gain))
		}
		for i := 0; i+3 < len(r.dst.Pix); i += 4 {
			r.dst.Pix[i], r.dst.Pix[i+1], r.dst.Pix[i+2] = lut[r.dst.Pix[i]], lut[r.dst.Pix[i+1]], lut[r.dst.Pix[i+2]]
		}
	}
	if !s.muted && !s.ring.any() && s.call.Phase == phone.Idle && !s.pin.open && !s.updateActive {
		r.loomBottomCue(s, s.loomPhase)
	}
	if s.loomPhase != 0 && !s.ring.any() && s.call.Phase == phone.Idle {
		r.loomHangupButton()
	}
}

func (r *renderer) loomHangupButtonRect() image.Rectangle {
	return image.Rect(r.w-r.s(180), r.h-r.s(68), r.w-r.s(16), r.h-r.s(16))
}

func (r *renderer) loomHangupButton() {
	b := r.loomHangupButtonRect()
	r.roundRect(b, b.Dy()/2, color.RGBA{0x9b, 0x6a, 0xe6, 0xff})
	inner := b.Inset(max(1, r.s(2)))
	r.roundRect(inner, inner.Dy()/2, color.RGBA{0x25, 0x18, 0x36, 0xff})
	icon := image.Rect(inner.Min.X+r.s(8), inner.Min.Y, inner.Min.X+r.s(42), inner.Max.Y)
	r.mdiIconIn("phone-hangup", icon, 24, color.RGBA{0xf5, 0xee, 0xff, 0xff})
	r.text(r.tiny, "Hang up", icon.Max.X+r.s(3), inner.Min.Y+inner.Dy()/2+r.s(7), color.RGBA{0xf5, 0xee, 0xff, 0xff})
}

func (r *renderer) loomBottomCue(s scene, phase int32) {
	h := max(3, r.s(9))
	band := image.Rect(0, r.h-h, r.w, r.h)
	violet := color.RGBA{91, 40, 189, 255}
	bright := color.RGBA{225, 181, 255, 255}
	t := float64(s.now.UnixMilli()%100000) / 1000
	gain := 1.0
	if s.loomBar {
		gain = loomGain(loomBacklightFloor, loomBacklight(s.loomLevel, true))
	}
	direction, strength := voice.LoomDirection()
	for x := 0; x < r.w; x++ {
		f := float64(x) / float64(max(1, r.w-1))
		k := loomCueLight(f, t, phase, direction, strength)
		for y := band.Min.Y; y < band.Max.Y; y++ {
			depth := float64(y-band.Min.Y+1) / float64(h)
			c := mix(violet, bright, k*(0.62+0.38*depth))
			c.R, c.G, c.B = uint8(float64(c.R)*gain), uint8(float64(c.G)*gain), uint8(float64(c.B)*gain)
			r.dst.SetRGBA(x, y, c)
		}
	}
}

// A neutral low-intensity base remains visible. Listening uses the estimated
// speaker side with a soft halo and tight luminous core, not a random sweep.
func loomCueLight(f, t float64, phase int32, direction, strength float64) float64 {
	switch phase {
	case 1:
		return 0.16 + 0.58*math.Pow((1+math.Sin(2*math.Pi*(f-t*0.8)))/2, 4)
	case 2:
		base := 0.19 + 0.05*math.Sin(t*2*math.Pi/2)
		d := f - max(0.04, min(0.96, direction))
		return min(1.0, base+strength*(0.40*math.Exp(-d*d/0.022)+0.50*math.Exp(-d*d/0.0025)))
	case 3:
		return 0.43 + 0.42*math.Pow((1+math.Sin(2*math.Pi*(f-t*1.1)))/2, 2)
	}
	return 0.15
}
