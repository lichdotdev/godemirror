package godemirror

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
)

func signsOf(v *View) string {
	out := make([]string, v.LineCount())
	for i := range out {
		out[i] = v.sign(i)
	}
	return strings.Join(out, "|")
}

// drawnSigns are the lines whose sign the last frame drew.
func drawnSigns(v *View) []int {
	var out []int
	for k, img := range v.gutter {
		if (k.text == "+" || k.text == "-") && img.used == v.frameNo {
			out = append(out, k.line)
		}
	}
	slices.Sort(out)
	return out
}

func TestSignsMarkAddedAndDeletedRows(t *testing.T) {
	for _, gutter := range []UnifiedGutter{TwoColumnGutter, OneColumnGutter} {
		h, d := newDiffHarness(t, DiffOptions{Signs: true, UnifiedGutter: gutter})
		d.SetDocs("main.go", "a\nb\nc", "a\nB\nc")
		h.frame()
		if got := signsOf(d.unified); got != "|-|+|" {
			t.Fatalf("gutter %d: unified signs = %q", gutter, got)
		}
		if got := drawnSigns(d.unified); !slices.Equal(got, []int{1, 2}) {
			t.Fatalf("gutter %d: signs drawn on lines %v, want [1 2]", gutter, got)
		}
		d.Split = true
		h.frame()
		if l, r := signsOf(d.split.Left), signsOf(d.split.Right); l != "|-|" || r != "|+|" {
			t.Fatalf("split signs = %q | %q", l, r)
		}
		if l, r := drawnSigns(d.split.Left), drawnSigns(d.split.Right); !slices.Equal(l, []int{1}) || !slices.Equal(r, []int{1}) {
			t.Fatalf("split signs drawn on lines %v | %v, want [1] | [1]", l, r)
		}
	}
}

// Without the option the gutter is as it always was; with it, it makes room
// for a gap and the sign.
func TestSignsTakeTheirOwnColumnOnlyWhenAsked(t *testing.T) {
	widths := map[bool]int{}
	var cw int
	for _, on := range []bool{false, true} {
		h, d := newDiffHarness(t, DiffOptions{Signs: on})
		d.SetDocs("main.go", "a\nb\nc", "a\nB\nc")
		h.frame()
		cw = d.unified.r.CellW()
		widths[on] = d.unified.Geometry().GutterWidth
		if !on && (signsOf(d.unified) != "|||" || len(drawnSigns(d.unified)) != 0) {
			t.Fatalf("signs %q drawn without the option", signsOf(d.unified))
		}
	}
	if want := widths[false] + 2*cw; widths[true] != want {
		t.Fatalf("gutter is %dpx with signs, want %dpx", widths[true], want)
	}
}

func TestASignIsNotCopiedWithTheCode(t *testing.T) {
	h, d := newDiffHarness(t, DiffOptions{Signs: true})
	d.SetDocs("main.go", "a\nb\nc", "a\nB\nc")
	h.frame()
	selectRows(h, 1, 2, 0)
	if got := d.unified.SelectedText(); got != "b\nB" {
		t.Fatalf("selected %q, want %q", got, "b\nB")
	}
}

func TestASignIsOnAWrappedRowsFirstLineOnly(t *testing.T) {
	h, d := newDiffHarness(t, DiffOptions{Signs: true})
	d.Wrap = true
	d.SetDocs("main.go", "", strings.Repeat("word ", 600))
	h.frame()
	if got := drawnSigns(d.unified); !slices.Equal(got, []int{0}) {
		t.Fatalf("signs drawn on lines %v, want [0]", got)
	}
	h.send(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(200, 100), Scroll: f32.Pt(0, float32(d.unified.r.CellH()))})
	if got := drawnSigns(d.unified); len(got) != 0 {
		t.Fatalf("signs drawn on lines %v with the first visual row scrolled away", got)
	}
}

func TestARevertInTheGutterCoversTheSign(t *testing.T) {
	h, d := newDiffHarness(t, DiffOptions{
		Signs: true, UnifiedGutter: OneColumnGutter, RevertPlacement: RevertInGutter, Revert: func(Chunk) {},
	})
	d.SetDocs("main.go", "a\nb\nc", "a\nB\nc")
	h.frame()
	h.pointer(pointer.Move, f32.Pt(2, h.at(1, 0).Y), 0)
	if got := drawnSigns(d.unified); !slices.Equal(got, []int{2}) {
		t.Fatalf("signs drawn on lines %v, want [2]: line 1 is under the revert", got)
	}
}

func TestHeightCountsTheSignColumn(t *testing.T) {
	for _, split := range []bool{false, true} {
		h, d := newDiffHarness(t, DiffOptions{Signs: true})
		d.Wrap, d.Split = true, split
		d.SetDocs("main.go", "", strings.Repeat(strings.Repeat("word ", 30)+"\n", 10))
		for width := 300; width <= 330; width++ {
			height, err := d.Height(layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}, width)
			if err != nil {
				t.Fatal(err)
			}
			if got := laidOutHeight(h, d, width); got != height {
				t.Fatalf("split=%v width %d: Height = %d, Layout takes %d", split, width, height, got)
			}
		}
	}
}

const conflicted = "a\n<<<<<<< fix/lsp\nours\n=======\ntheirs\n>>>>>>> main\nz"

// rolesOf spells how each row is drawn: the change colors it takes.
func rolesOf(v *View, theme Theme) string {
	var out strings.Builder
	for i := range v.LineCount() {
		bg := v.decoration(i).Background
		_, marker := v.markerColor(i)
		switch {
		case marker:
			out.WriteByte('M')
		case bg == theme.Diff.Conflict.Background:
			out.WriteByte('C')
		case bg == theme.Diff.Added.Background:
			out.WriteByte('+')
		case bg == theme.Diff.Deleted.Background:
			out.WriteByte('-')
		default:
			out.WriteByte('.')
		}
	}
	return out.String()
}

func TestAConflictBlockTakesItsOwnColors(t *testing.T) {
	for _, tc := range []struct {
		name, old, new, want string
	}{
		{"ours unchanged, the rest added", "a\nours\nz", conflicted, ".MCMCM."},
		{"diff3", "", "<<<<<<< a\nx\n||||||| base\ny\n=======\nz\n>>>>>>> b", "MCMCMCM"},
		{"crlf", "", "<<<<<<< a\r\nx\r\n=======\r\ny\r\n>>>>>>> b\r\n", "MCMCM"},
		{"a markdown title", "", "Title\n=======\ntext", "+++"},
		{"unclosed", "", "<<<<<<< a\nx\n=======\ny", "++++"},
		{"no middle", "", "<<<<<<< a\nx\n>>>>>>> b", "+++"},
		{"closed backwards", "", ">>>>>>> b\nx\n=======\ny\n<<<<<<< a", "+++++"},
		{"longer markers", "", "<<<<<<<< a\n========\n>>>>>>>> b", "+++"},
		{"reopened", "", "<<<<<<< a\n<<<<<<< a\n=======\n>>>>>>> b", "+MMM"},
		{"a title inside theirs", "", "<<<<<<< a\n=======\nTitle\n=======\n>>>>>>> b", "MMCCM"},
		{"a deleted row inside", "a\nx\nold\nb", "<<<<<<< a\nx\n=======\n>>>>>>> b", "-MC--MM"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, d := newDiffHarness(t, DiffOptions{Conflicts: true})
			d.SetDocs("a.txt", tc.old, tc.new)
			h.frame()
			if got := rolesOf(d.unified, DarkTheme); got != tc.want {
				t.Fatalf("rows drawn %q, want %q", got, tc.want)
			}
		})
	}
}

func TestConflictsAreNeverGuessed(t *testing.T) {
	h, d := newDiffHarness(t, DiffOptions{Signs: true})
	d.SetDocs("a.txt", "a\nours\nz", conflicted)
	h.frame()
	if got := rolesOf(d.unified, DarkTheme); got != ".+.+++." {
		t.Fatalf("rows drawn %q without DiffOptions.Conflicts", got)
	}
}

func TestAConflictHasNoSignAndMarkersInTheAccent(t *testing.T) {
	h, d := newDiffHarness(t, DiffOptions{Conflicts: true, Signs: true})
	d.SetDocs("a.txt", "a\nold\nz", conflicted)
	h.frame()
	for i := range d.unified.LineCount() {
		if deleted := d.unified.LineText(i) == "old"; deleted != (d.unified.sign(i) == "-") || d.unified.sign(i) == "+" {
			t.Fatalf("row %d %q has sign %q", i, d.unified.LineText(i), d.unified.sign(i))
		}
	}
	for _, theme := range []Theme{LightTheme, DarkTheme, OneDark} {
		d.SetTheme(theme)
		h.frame()
		marker := slices.IndexFunc(d.unified.doc.source, func(l []rune) bool { return string(l) == "=======" })
		if got, ok := d.unified.markerColor(marker); !ok || got != theme.Diff.Conflict.Accent || got == theme.Diff.Added.Accent {
			t.Fatalf("marker color = %v, %v; want %v", got, ok, theme.Diff.Conflict.Accent)
		}
	}
}

func TestAThemeWithNoConflictColorsDrawsItAsAdded(t *testing.T) {
	theme := DarkTheme
	theme.Diff.Conflict = ChangeColors{}
	h, d := newDiffHarness(t, DiffOptions{Conflicts: true})
	d.SetTheme(theme)
	d.SetDocs("a.txt", "", conflicted)
	h.frame()
	if got := d.unified.decoration(2).Background; got != theme.Diff.Added.Background {
		t.Fatalf("background = %v, want Added's", got)
	}
	if got, ok := d.unified.markerColor(1); !ok || got != theme.Diff.Added.Accent {
		t.Fatalf("marker color = %v, %v; want Added's accent", got, ok)
	}
}

func TestASplitMarksAConflictOnTheNewSideOnly(t *testing.T) {
	h, d := newDiffHarness(t, DiffOptions{Conflicts: true})
	d.Split = true
	d.SetDocs("a.txt", "a\nours\nz", conflicted)
	h.frame()
	if l, r := rolesOf(d.split.Left, DarkTheme), rolesOf(d.split.Right, DarkTheme); strings.ContainsAny(l, "CM") || r != ".MCMCM." {
		t.Fatalf("split rows drawn %q | %q", l, r)
	}
}

// An unchanged side long enough to collapse stays part of its block when the
// whole file is known.
func TestAConflictAGapCutsIsStillMarkedWithBothDocs(t *testing.T) {
	ours := strings.Join(fileLines(20), "\n")
	h, d := newDiffHarness(t, DiffOptions{Conflicts: true, Collapse: defaultCollapse})
	d.SetDocs("a.txt", ours, "<<<<<<< a\n"+ours+"\n=======\nx\n>>>>>>> b")
	h.frame()
	if got := rolesOf(d.unified, DarkTheme); got != "MCCC.CCCMCM" {
		t.Fatalf("rows drawn %q", got)
	}
}

const cutConflictPatch = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,1 +1,2 @@
+<<<<<<< a
 one
@@ -3,1 +4,4 @@
 three
+=======
+x
+>>>>>>> b
`

func TestAPatchMarksAConflictOnceItsGapIsFilled(t *testing.T) {
	var asked []Gap
	h, d := newDiffHarness(t, DiffOptions{Conflicts: true, Expand: func(g Gap) { asked = append(asked, g) }})
	d.SetPatch(parsePatch(t, cutConflictPatch)[0])
	h.frame()
	if got := rolesOf(d.unified, DarkTheme); strings.ContainsAny(got, "CM") {
		t.Fatalf("rows drawn %q with the block cut by a gap", got)
	}
	h.click(h.at(2, 3), 0)
	h.frame()
	d.FillGap(asked[0], []string{"two"})
	waitForHighlight(h)
	if got := rolesOf(d.unified, DarkTheme); got != "MCCCMCM" {
		t.Fatalf("rows drawn %q after filling the gap", got)
	}
}

func TestAConflictGetsNoWordMarks(t *testing.T) {
	h, d := newDiffHarness(t, DiffOptions{Conflicts: true, HighlightChanges: true})
	d.SetDocs("a.txt", "x\ncall(alpha, beta)", "<<<<<<< a\ncall(alpha, gamma)\n=======\n>>>>>>> b")
	h.frame()
	for i := range d.unified.LineCount() {
		if got := d.unified.decoration(i).Spans; got != nil {
			t.Fatalf("row %d has word marks %v", i, got)
		}
	}
}

func TestWordsAreMarkedOnlyWhenLessThanHalfChanged(t *testing.T) {
	for _, tc := range []struct {
		name, old, new string
		marked         bool
	}{
		{"an argument added", "e.lsp.Hover(e.path, line, col)", "e.lsp.Hover(e.path, line, col, e.showHover)", true},
		{"half or more on one side", "x = one", "x = three", false},
		{"under half", "abcdef = one", "abcdef = two", true},
		{"half", "a bb", "a cc", false},
		{"one side mostly rewritten", "return x", "return fmt.Errorf(format, args)", false},
		{"indentation does not count", "\t\t\t\t\t\ta bb", "\t\t\t\t\t\ta cc", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old, new := changedSpans(tc.old, tc.new)
			if marked := old != nil || new != nil; marked != tc.marked {
				t.Fatalf("spans %v | %v, want marked = %v", old, new, tc.marked)
			}
		})
	}
}
