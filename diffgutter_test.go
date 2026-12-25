package godemirror

import (
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
)

// collapsedDiff is a diff whose first row is a separator over hidden lines.
func collapsedDiff(t *testing.T, opts DiffOptions, split bool) (*harness, *DiffView) {
	t.Helper()
	opts.Collapse, opts.UnifiedGutter = &Collapse{Margin: 1, MinSize: 2}, OneColumnGutter
	h, d := newDiffHarness(t, opts)
	d.Split = split
	if split {
		h.v = d.split.Left
	}
	lines := "a\nb\nc\nd\ne\nf\ng\n"
	d.SetDocs("main.go", lines, strings.Replace(lines, "f", "F", 1))
	h.frame()
	return h, d
}

func TestTheExpanderStartsOnTheCodesColumn(t *testing.T) {
	h, _ := collapsedDiff(t, DiffOptions{}, false)
	before := h.v.LineCount()
	h.click(h.at(0, 0), 0)
	h.frame()
	waitForHighlight(h)
	if h.v.LineCount() <= before {
		t.Fatalf("a press on the code's column did not expand: %d rows", h.v.LineCount())
	}
}

func TestASplitsExpanderStandsOnTheLeftAlone(t *testing.T) {
	h, d := collapsedDiff(t, DiffOptions{}, true)
	for name, v := range map[string]*View{"left": d.split.Left, "right": d.split.Right} {
		if role := v.decoration(0).role; role != roleNone {
			t.Errorf("%s separator draws its rule, role %d", name, role)
		}
	}
	if len(d.split.Right.content.Widgets) != 0 {
		t.Errorf("the right side carries %d widgets", len(d.split.Right.content.Widgets))
	}
	before := h.v.LineCount()
	h.click(h.at(0, 0), 0)
	h.frame()
	waitForHighlight(h)
	if h.v.LineCount() <= before {
		t.Fatalf("the left side's expander did not expand: %d rows", h.v.LineCount())
	}
}

func TestAnExpandIconStandsInTheGutter(t *testing.T) {
	var drawn []image.Point
	h, _ := collapsedDiff(t, DiffOptions{ExpandIcon: func(Gap, func()) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			drawn = append(drawn, gtx.Constraints.Max)
			return layout.Dimensions{Size: image.Pt(4, 4)}
		}
	}}, false)
	gutter := h.v.geometry(h.size, h.v.r.CellW()).gutterW
	if len(drawn) == 0 || drawn[len(drawn)-1].X != gutter {
		t.Fatalf("laid out within %v, want the gutter's %d", drawn, gutter)
	}
}

// onNumber is the middle of the number column of the given row.
func onNumber(h *harness, line int) f32.Point {
	p := h.at(line, 0)
	p.X = float32(h.v.r.CellW()) * 1.5
	return p
}

func TestAPressOnANumberPicksItsLineAndADragPicksMore(t *testing.T) {
	picked := 0
	var d *DiffView
	var got []DiffRange
	h, d := collapsedDiff(t, DiffOptions{PickLines: func() {
		picked++
		r, _ := d.SelectedRange()
		got = append(got, r)
	}}, false)
	// Rows: separator, e, -f, +F, g.
	h.click(onNumber(h, 1), 0)
	h.pointer(pointer.Press, onNumber(h, 1), 0)
	h.pointer(pointer.Move, onNumber(h, 3), 0)
	h.pointer(pointer.Release, onNumber(h, 3), 0)
	want := []DiffRange{{OldFrom: 5, OldTo: 5, NewFrom: 5, NewTo: 5}, {OldFrom: 5, OldTo: 6, NewFrom: 5, NewTo: 6}}
	if picked != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("picked %d times %+v, want %+v", picked, got, want)
	}
	h.click(onNumber(h, 0), 0)
	if picked != 2 {
		t.Error("a separator, which has no number, was picked")
	}
}

func TestTheNumberUnderThePointerReadsPlus(t *testing.T) {
	for _, pick := range []func(){nil, func() {}} {
		h, _ := collapsedDiff(t, DiffOptions{PickLines: pick}, false)
		h.pointer(pointer.Move, h.at(1, 3), 0)
		want := h.v.label(1)
		if pick != nil {
			want = pickSign
		}
		if got := h.v.gutterText(1); got != want {
			t.Errorf("row under the pointer reads %q, want %q", got, want)
		}
		if got := h.v.gutterText(2); got != h.v.label(2) {
			t.Errorf("another row reads %q", got)
		}
	}
}

// An empty last line has no text and no newline for the selection to span.
func TestAnEmptyLastLineIsPicked(t *testing.T) {
	for _, split := range []bool{false, true} {
		var d *DiffView
		var got []DiffRange
		h, view := newDiffHarness(t, DiffOptions{UnifiedGutter: OneColumnGutter, PickLines: func() {
			if r, ok := d.SelectedRange(); ok {
				got = append(got, r)
			}
		}})
		d = view
		d.Split = split
		if split {
			h.v = d.split.Right
		}
		d.SetDocs("a.txt", "a\n", "a\n\n")
		h.frame()
		waitForHighlight(h)
		p := onNumber(h, 1)
		if split {
			p.X += float32(h.size.X / 2)
		}
		h.click(p, 0)
		h.pointer(pointer.Press, p.Sub(f32.Pt(0, float32(h.v.r.CellH()))), 0)
		h.pointer(pointer.Move, p, 0)
		h.pointer(pointer.Release, p, 0)
		want := []DiffRange{{NewFrom: 2, NewTo: 2}, {OldFrom: 1, OldTo: 1, NewFrom: 1, NewTo: 2}}
		if split {
			want[1].OldFrom, want[1].OldTo = 0, 0
		}
		if !slices.Equal(got, want) {
			t.Errorf("split %v: picked %+v, want %+v", split, got, want)
		}
	}
}

func TestADiffThatChangesUnderAPressPicksNothing(t *testing.T) {
	picked := 0
	h, d := collapsedDiff(t, DiffOptions{PickLines: func() { picked++ }}, false)
	h.pointer(pointer.Press, onNumber(h, 1), 0)
	d.SetDocs("main.go", "x\n", "y\n")
	h.frame()
	waitForHighlight(h)
	h.pointer(pointer.Release, onNumber(h, 1), 0)
	if picked != 0 {
		t.Errorf("picked %d times with nothing selected", picked)
	}
}
