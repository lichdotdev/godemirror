package godemirror

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// markedRows spells each row with word marks, the marked stretches in
// brackets after its "-" or "+".
func markedRows(t *testing.T, old, updated string) []string {
	t.Helper()
	h, d := newDiffHarness(t, DiffOptions{Signs: true, HighlightChanges: true})
	d.SetDocs("a.txt", old, updated)
	h.frame()
	var out []string
	for i := range d.unified.LineCount() {
		spans := d.unified.decoration(i).Spans
		if len(spans) == 0 {
			continue
		}
		runes := []rune(d.unified.LineText(i))
		var row strings.Builder
		row.WriteString(d.unified.sign(i))
		at := 0
		for _, s := range spans {
			fmt.Fprintf(&row, "%s[%s]", string(runes[at:s.From]), string(runes[s.From:s.To]))
			at = s.To
		}
		row.WriteString(string(runes[at:]))
		out = append(out, row.String())
	}
	return out
}

func TestWordMarksFindTheLineThatWasEdited(t *testing.T) {
	for _, tc := range []struct {
		name, old, new string
		want           []string
	}{
		{
			"three lines added before the edited one",
			"{\n\te.lsp.Hover(e.path, line, col)\n}",
			"{\n\tif e.tip.holds(line, col) {\n\t\treturn\n\t}\n\te.lsp.Hover(e.path, line, col, e.showHover)\n}",
			[]string{"+\te.lsp.Hover(e.path, line, col[, e.showHover])"},
		},
		{
			"three lines removed before the edited one",
			"{\n\tif e.tip.holds(line, col) {\n\t\treturn\n\t}\n\te.lsp.Hover(e.path, line, col, e.showHover)\n}",
			"{\n\te.lsp.Hover(e.path, line, col)\n}",
			[]string{"-\te.lsp.Hover(e.path, line, col[, e.showHover])"},
		},
		{
			"a line deleted before it",
			"log.Println()\nx = alpha(one)",
			"x = alpha(two)",
			[]string{"-x = alpha([one])", "+x = alpha([two])"},
		},
		{
			"a line added between two edited ones",
			"a = alpha(one)\nb = bravo(one)",
			"a = alpha(two)\nfmt.Println()\nb = bravo(two)",
			[]string{"-a = alpha([one])", "-b = bravo([one])", "+a = alpha([two])", "+b = bravo([two])"},
		},
		{
			"identical lines pair in order",
			"f(x, one)\nf(x, one)",
			"zzz\nf(x, two)\nf(x, two)",
			[]string{"-f(x, [one])", "-f(x, [one])", "+f(x, [two])", "+f(x, [two])"},
		},
		{
			"pairs never cross",
			"alpha(first, one)\nbravo(second, one)",
			"bravo(second, two)\nalpha(first, two)",
			[]string{"-bravo(second, [one])", "+bravo(second, [two])"},
		},
		{
			"no line alike enough",
			"return x",
			"panic(fmt.Sprintf(format, args))\nos.Exit(code)",
			nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := markedRows(t, tc.old, tc.new); !slices.Equal(got, tc.want) {
				t.Fatalf("marked %q, want %q", got, tc.want)
			}
		})
	}
}

// Past the cap a chunk's lines pair by position, so a line added above them
// shifts every pair off its edit.
func TestAChunkPastTheCapPairsByPosition(t *testing.T) {
	edited := func(n int, arg string) string {
		lines := make([]string, n)
		for i := range lines {
			lines[i] = fmt.Sprintf("v%d := f%d(a%d, %s)", i, i, i, arg)
		}
		return strings.Join(lines, "\n")
	}
	fits := 1
	for (fits+1)*(fits+2) <= maxMarkPairs {
		fits++
	}
	for _, tc := range []struct {
		name  string
		lines int
		added string
		want  int
	}{
		{"at the cap", fits, "new()\n", 2 * fits},
		{"past it", fits + 1, "new()\n", 0},
		{"past it, lines still level", fits + 1, "", 2 * (fits + 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := markedRows(t, edited(tc.lines, "one"), tc.added+edited(tc.lines, "two"))
			if len(got) != tc.want {
				t.Fatalf("%d rows marked, want %d", len(got), tc.want)
			}
		})
	}
}

// shifted is a chunk of n edited lines, each pad bytes longer than it needs,
// under a new first line: only a search for alike lines finds its edits.
func shifted(name string, n, pad int) (old, updated string) {
	o, w := []string{}, []string{"new()"}
	for i := range n {
		line := fmt.Sprintf("%s%d := f%d(a%d%s, ", name, i, i, i, strings.Repeat("_", pad))
		o, w = append(o, line+"one)"), append(w, line+"two)")
	}
	return strings.Join(o, "\n"), strings.Join(w, "\n")
}

// The cap is the diff's, not each chunk's, so many chunks cannot add up to a
// stall.
func TestTheSearchCapIsSharedByTheChunksOfADiff(t *testing.T) {
	const lines = 70 // 70×71 pairs: one chunk fits the cap, two do not
	o1, w1 := shifted("a", lines, 0)
	o2, w2 := shifted("b", lines, 0)
	got := markedRows(t, o1+"\nkept\n"+o2, w1+"\nkept\n"+w2)
	if len(got) != 2*lines {
		t.Fatalf("%d rows marked, want the first chunk's %d", len(got), 2*lines)
	}
}

// A long line costs what several short ones do, since comparing it does.
func TestLongLinesReachTheCapSooner(t *testing.T) {
	for pad, want := range map[int]int{0: 40, 400: 0} {
		old, updated := shifted("v", 20, pad)
		if got := markedRows(t, old, updated); len(got) != want {
			t.Fatalf("lines padded by %d: %d rows marked, want %d", pad, len(got), want)
		}
	}
}

// The search's cheap scoring, bound included, says of every pair what
// comparing the two lines in full does.
func TestScoringAChunkAgreesWithComparingItsLines(t *testing.T) {
	vocabulary := []string{"a", "bb", "ccc", "line", "col", "é", "日本", "(", ")", ",", ".", ":=", " ", " ", " ", "\t"}
	rng := rand.New(rand.NewPCG(1, 2))
	line := func() string {
		var b strings.Builder
		for range rng.IntN(14) {
			b.WriteString(vocabulary[rng.IntN(len(vocabulary))])
		}
		return b.String()
	}
	alike := 0
	for range 200 {
		old, updated := []string{line(), line(), line(), line()}, []string{line(), line(), line(), line()}
		// near copies, which random lines seldom are of one another
		updated[0], updated[1] = old[2]+" bb", old[3]
		work := maxMarkWork
		score := newScorer(old, updated, &work)
		for i := range old {
			for j := range updated {
				_, _, want := compareLines(old[i], updated[j])
				if got := score.alike(i, j); got != want {
					t.Fatalf("%q and %q: scored %v, compared %v", old[i], updated[j], got, want)
				}
				if want > 0 {
					alike++
				}
			}
		}
	}
	if alike < 200 {
		t.Fatalf("only %d pairs alike: the lines do not exercise the scoring", alike)
	}
}

// Thirty by thirty long, similar lines is still searched.
func TestAThirtyLineChunkOfSimilarLinesPairsByLikeness(t *testing.T) {
	var old, updated []string
	for i := range 30 {
		line := fmt.Sprintf("\tresult%d, err := client.Fetch(ctx, request%d, options, ", i, i)
		old, updated = append(old, line+"nil)"), append(updated, line+"retry)")
	}
	got := markedRows(t, strings.Join(old, "\n"), "ctx := context.Background()\n"+strings.Join(updated, "\n"))
	if len(got) != 60 {
		t.Fatalf("%d rows marked, want 60", len(got))
	}
}

// Lines holding the same words in another order pass the cheap bound and are
// the slowest to diff. The search has a budget for that too, and past it the
// diff pairs by position.
func TestCostlyDiffsSpendTheSearch(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	reordered := func(lines int) string {
		out := make([]string, lines)
		for i := range out {
			words := strings.Fields("a b c d e f g h i j k l m n o p q r s t")
			rng.Shuffle(len(words), func(x, y int) { words[x], words[y] = words[y], words[x] })
			out[i] = strings.Join(words, ".")
		}
		return strings.Join(out, "\n")
	}
	const edit, edited = "x = alpha(one)", "new()\nx = alpha(two)"
	for lines, found := range map[int]bool{2: true, 60: false} {
		old, updated := reordered(lines), reordered(lines)
		got := markedRows(t, old+"\nkept\n"+edit, updated+"\nkept\n"+edited)
		if slices.Contains(got, "+x = alpha([two])") != found {
			t.Fatalf("%d reordered lines before it: the edit marked = %v, want %v", lines, !found, found)
		}
	}
}
