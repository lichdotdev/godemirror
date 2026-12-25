package godemirror

import "testing"

// SelectedLines reports the lines SelectLines was given, an empty last one too,
// until the selection is another.
func TestSelectLinesTakesAnEmptyLastLine(t *testing.T) {
	h := newHarness(t, "a\nb\n\n")
	last := h.v.LineCount() - 1
	for _, from := range []int{last - 1, last} {
		h.v.SelectLines(from, last)
		if f, to, ok := h.v.SelectedLines(); !ok || f != from || to != last {
			t.Errorf("SelectLines(%d, %d) reads back %d, %d, %v", from, last, f, to, ok)
		}
	}
	h.click(h.at(last, 0), 0)
	if _, _, ok := h.v.SelectedLines(); ok {
		t.Error("a click on the empty last line reads as a selection")
	}
}
