package godemirror

import (
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/op"
)

// drawScaled draws a frame of the harness off screen, under a scale.
func (h *harness) drawScaled(scale float32) *image.RGBA {
	h.t.Helper()
	win, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		h.t.Skipf("no GPU to draw with: %v", err)
	}
	defer win.Release()
	var ops op.Ops
	op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(scale, scale))).Add(&ops)
	h.draw(&ops)
	if err := win.Frame(&ops); err != nil {
		h.t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: h.size})
	if err := win.Screenshot(img); err != nil {
		h.t.Fatal(err)
	}
	return img
}

// lineInk is how much of each of the first lines of v, all underscores, shows
// on img, where v was drawn from the corner at scale.
func lineInk(v *View, img *image.RGBA, lines int, scale float32) []int {
	cw, ch := v.r.CellW(), v.r.CellH()
	textX := v.Geometry().TextX
	x, blank := int(float32(textX+2*cw)*scale), int(float32(textX+6*cw)*scale)
	ink := make([]int, lines)
	for line := range ink {
		// half a row lower, so the band holds the whole underscore, at the
		// row's bottom, with its blurred edges
		top := int((float32(line) + 0.5) * float32(ch) * scale)
		bottom := int((float32(line) + 1.5) * float32(ch) * scale)
		for y := top; y < bottom; y++ {
			ink[line] += int(img.RGBAAt(x, y).G) - int(img.RGBAAt(blank, y).G)
		}
	}
	return ink
}

// The same line is drawn many times: each falls on other pixels under the
// scale, and none may come out much fainter for it. Scaled is turned on after
// a frame without it, so the rows that one kept must not be drawn again; highlighting, which
// would drop them too, is over by then.
func TestScaledKeepsThinStrokes(t *testing.T) {
	const lines = 10
	text := strings.TrimSuffix(strings.Repeat("____\n", lines), "\n")
	diff := func(split bool) func(*testing.T) (*harness, *View) {
		return func(t *testing.T) (*harness, *View) {
			h, d := newDiffHarness(t, DiffOptions{})
			d.Split = split
			d.SetDocs("x.txt", text, text)
			v := d.unified
			if split {
				v = d.split.Left
			}
			h.until("highlighted", func() bool { return v.pending == nil })
			d.Scaled = true
			return h, v
		}
	}
	for name, open := range map[string]func(*testing.T) (*harness, *View){
		"view": func(t *testing.T) (*harness, *View) {
			h := newHarness(t, text)
			h.until("highlighted", func() bool { return h.v.pending == nil })
			h.v.Scaled = true
			return h, h.v
		},
		"unified diff": diff(false),
		"split diff":   diff(true),
	} {
		t.Run(name, func(t *testing.T) {
			h, v := open(t)
			// several, as which one drops a stroke depends on the font's row height
			for _, scale := range []float32{0.57, 0.67, 0.84} {
				ink := lineInk(v, h.drawScaled(scale), lines, scale)
				if faintest, strongest := slices.Min(ink), slices.Max(ink); 2*faintest < strongest {
					t.Errorf("at scale %v the same line keeps from %d to %d of ink: %v", scale, faintest, strongest, ink)
				}
			}
		})
	}
}
