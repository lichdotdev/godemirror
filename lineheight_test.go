package godemirror

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

const tallRow = 30

// ownRow is the height of a row of the harness's font with no LineHeight.
func (h *harness) ownRow() int { return h.v.r.CellH() }

// samePixels reports whether a, from its row ay, and b, from its row by, hold
// the same pixels for rows rows.
func samePixels(a *image.RGBA, ay int, b *image.RGBA, by, rows int) bool {
	for y := range rows {
		for x := range a.Bounds().Dx() {
			if a.RGBAAt(x, ay+y) != b.RGBAAt(x, by+y) {
				return false
			}
		}
	}
	return true
}

func TestATallerRowLeavesNoGapInTheSelection(t *testing.T) {
	h := newHarness(t, strings.Repeat("          x\n", 6))
	h.v.LineHeight = tallRow
	h.v.Select(Pos{}, Pos{Line: 1, Col: 11})
	img := h.drawScaled(1)
	x := int(h.at(0, 2).X)
	selected, plain := img.RGBAAt(x, 0), img.RGBAAt(x, 4*tallRow)
	if selected == plain {
		t.Fatal("nothing is selected at the top of the first row")
	}
	for y := range 2 * tallRow {
		if got := img.RGBAAt(x, y); got != selected {
			t.Fatalf("y=%d is %v, want the selection %v: a gap in two rows of %dpx", y, got, selected, tallRow)
		}
	}
	if got := img.RGBAAt(x, 2*tallRow); got != plain {
		t.Fatalf("y=%d is %v, want the background %v under the second row", 2*tallRow, got, plain)
	}
}

func TestTheTextIsCenteredInATallerRow(t *testing.T) {
	const added = 10
	h := newHarness(t, "Alg_j|")
	own := h.ownRow()
	plain := h.drawScaled(1)
	h.v.LineHeight = unit.Sp(own + added)
	tall := h.drawScaled(1)
	if !samePixels(tall, added/2, plain, 0, own) {
		t.Fatalf("the row is not the font's own, %dpx lower", added/2)
	}
}

func TestALineHeightUnderTheFontsOwnIsTheFontsOwn(t *testing.T) {
	h := newHarness(t, "package main\n\tfunc f() {}\n")
	own := h.ownRow()
	zero := h.drawScaled(1)
	for _, height := range []unit.Sp{-1, 1, unit.Sp(own)} {
		h.v.LineHeight = height
		if got := h.drawScaled(1); !samePixels(got, 0, zero, 0, h.size.Y) {
			t.Fatalf("LineHeight %v draws otherwise than zero", height)
		}
	}
}

func TestAClickInTheAddedRoomLandsOnItsRow(t *testing.T) {
	h := newHarness(t, strings.Repeat("abcdef\n", 10))
	h.v.LineHeight = tallRow
	h.frame()
	left, right := h.at(0, 0), h.at(0, 3)
	left.Y, right.Y = tallRow+1, 2*tallRow-1
	h.pointer(pointer.Press, left, 0)
	h.pointer(pointer.Move, right, 0)
	h.pointer(pointer.Release, right, 0)
	from, to, ok := h.v.Selection()
	if want := (Pos{Line: 1}); !ok || from != want || to != (Pos{Line: 1, Col: 3}) {
		t.Fatalf("selection = %v to %v (%v), want line 1, columns 0 to 3", from, to, ok)
	}
}

func TestDiffHeightIsWhatATallerRowPaints(t *testing.T) {
	for _, split := range []bool{false, true} {
		d, err := NewDiffView("monospace", 12, DiffOptions{})
		if err != nil {
			t.Fatal(err)
		}
		d.Split, d.LineHeight = split, tallRow
		d.SetDocs("a.txt", "", "a\nb\nc")
		h := &harness{t: t, diff: d, size: image.Pt(400, 200)}
		var ops op.Ops
		height, err := d.Height(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}, h.size.X)
		if err != nil {
			t.Fatal(err)
		}
		if height != 3*tallRow {
			t.Fatalf("split=%v: Height = %d, want %d", split, height, 3*tallRow)
		}
		img := h.drawScaled(1)
		x := h.size.X - 1
		added, plain := img.RGBAAt(x, 0), img.RGBAAt(x, h.size.Y-1)
		if img.RGBAAt(x, height-1) != added || img.RGBAAt(x, height) != plain || added == plain {
			t.Fatalf("split=%v: the added rows do not end at Height %d", split, height)
		}
	}
}

func TestChangingTheLineHeightRedrawsTheRowsAndFollowsTheScale(t *testing.T) {
	h := newHarness(t, "package main")
	h.v.LineHeight = tallRow
	h.frame()
	if got := h.drawnRow(0).size.Y; got != tallRow {
		t.Fatalf("row image is %dpx high after the change, want %d", got, tallRow)
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}, Constraints: layout.Exact(h.size)}
	if _, err := h.v.Layout(gtx); err != nil {
		t.Fatal(err)
	}
	if got := h.drawnRow(0).size.Y; got != 2*tallRow {
		t.Fatalf("row image is %dpx high at twice the scale, want %d", got, 2*tallRow)
	}
}

func TestAnEditorAndASplitTakeTheLineHeight(t *testing.T) {
	ed, _ := focusedEditor(t, EditorStateConfig{Doc: "a\nb"}, SingleSelection(0, 0))
	ed.ed.LineHeight = tallRow
	ed.frame()
	if got, ok := ed.ed.CoordsAtPos(2, 1); !ok || got.Min.Y != tallRow || got.Dy() != tallRow {
		t.Fatalf("CoordsAtPos of line 2 = %v (%v), want a %dpx row at %d", got, ok, tallRow, tallRow)
	}
	s, err := NewSplit("monospace", 12)
	if err != nil {
		t.Fatal(err)
	}
	s.LineHeight = tallRow
	s.Left.SetContent(Content{Text: "a\nb"})
	s.Right.SetContent(Content{Text: "a\nb"})
	h := &harness{t: t, v: s.Left, split: s, size: image.Pt(800, 200)}
	h.frame()
	for _, v := range []*View{s.Left, s.Right} {
		if top, bottom := v.LineBlock(1); top != tallRow || bottom != 2*tallRow {
			t.Fatalf("LineBlock(1) = %d, %d, want %d, %d", top, bottom, tallRow, 2*tallRow)
		}
	}
}

func TestADiagnosticUnderlineStaysUnderTheTextOfATallerRow(t *testing.T) {
	h, _ := focusedEditor(t, EditorStateConfig{Doc: "abcdef\n\n\n"}, SingleSelection(8, 8))
	own := h.ownRow()
	h.ed.LineHeight = unit.Sp(3 * own)
	h.ed.SetDiagnostics([]Diagnostic{{From: 0, To: 6, Severity: SeverityError, Message: "no"}})
	img := h.drawScaled(1)
	wave := h.ed.Theme.Diagnostics.Error
	x0 := int(h.at(0, 0).X)
	textBottom := 2 * own
	under := image.Rect(x0, textBottom-4, x0+6*h.v.r.CellW(), textBottom)
	foot := image.Rect(x0, 3*own-4, under.Max.X, 3*own)
	if !inkedIn(img, under, wave) || inkedIn(img, foot, wave) {
		t.Fatal("the underline is not under the text")
	}
}
