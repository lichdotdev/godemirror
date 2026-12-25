package godemirror

import (
	"cmp"
	"image"
	"image/color"

	"gioui.org/layout"
)

// signCells is what DiffOptions.Signs adds to the gutter: a gap after the
// number, and the sign.
const signCells = 2

// signWidth is the cells of the gutter the signs take.
func (v *View) signWidth() int {
	if v.signs {
		return signCells
	}
	return 0
}

// sign is what the gutter draws beside line's number.
func (v *View) sign(line int) string {
	if !v.signs {
		return ""
	}
	switch v.roleOf(line) {
	case roleAdded:
		return "+"
	case roleDeleted:
		return "-"
	}
	return ""
}

func (v *View) roleOf(line int) diffRole {
	if line >= 0 && line < len(v.content.Decorations) {
		return v.content.Decorations[line].role
	}
	return roleNone
}

// accent is the color line's change writes in, ok false when line is no
// change or its theme gives it no color.
func (v *View) accent(line int) (color.NRGBA, bool) {
	cc, _ := v.Theme.Diff.of(v.roleOf(line))
	c := cmp.Or(cc.Accent, cc.Strip)
	return c, c != (color.NRGBA{})
}

// markerColor is the color a conflict's marker line is written in.
func (v *View) markerColor(line int) (color.NRGBA, bool) {
	if v.roleOf(line) != roleConflictMarker {
		return color.NRGBA{}, false
	}
	c, ok := v.accent(line)
	return over(c, v.Theme.Background), ok
}

// paintSign draws line's sign one cell in from the gutter's right edge. Its
// key names the line, whose role picks the color: new content and a new theme
// drop the cache.
func (v *View) paintSign(gtx layout.Context, line, y int, g geometry, cw int) {
	sign := v.sign(line)
	if sign == "" {
		return
	}
	k := gutterKey{line, sign}
	img, ok := v.gutter[k]
	if !ok {
		c, has := v.accent(line)
		if !has {
			c = v.Theme.GutterForeground
		}
		style := TagStyle{Color: over(c, v.Theme.GutterBackground)}
		dst := v.rasterizeStyled([]rune(sign), func(int) TagStyle { return style })
		img = &rowImage{op: v.imageOp(dst), size: dst.Bounds().Size()}
		v.gutter[k] = img
	}
	img.used = v.frameNo
	at := image.Pt(g.gutterW-signCells*cw, y)
	v.paintImage(gtx, img, at, image.Rect(0, y, g.gutterW, y+img.size.Y))
}
