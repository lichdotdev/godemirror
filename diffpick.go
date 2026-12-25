package godemirror

import "image"

// pickSign stands in the number's place on the row a press would pick.
const pickSign = "+"

func (v *View) pickable(line int) bool {
	return v.pick != nil && line >= 0 && v.label(line) != ""
}

// gutterText is what line's gutter cell reads this frame.
func (v *View) gutterText(line int) string {
	if v.pointerIn && line == v.hover && v.pickable(line) {
		return pickSign
	}
	return v.label(line)
}

// pickPress starts picking lines when at is on a row's number.
func (v *View) pickPress(f frame, at image.Point) bool {
	line := v.lineUnder(f, at)
	if at.X >= f.g.gutterW || v.onWidget(at) || !v.pickable(line) {
		return false
	}
	v.picking = line + 1
	v.SelectLines(line, line)
	return true
}
