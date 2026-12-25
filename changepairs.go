package godemirror

import "slices"

// The search for alike lines compares each deleted line of a chunk with each
// added one, on the UI goroutine, so what it may spend on a diff is capped, to
// keep its cost within about 10ms. A chunk that needs more than is left pairs
// its lines by position.
const (
	// maxMarkPairs is the pairs of lines looked at, a line counting once per
	// markLineBytes, since a longer one costs more to compare.
	maxMarkPairs  = 6_000
	markLineBytes = 80
	// maxMarkWork caps the word diffs of the pairs the cheap bound lets
	// through, each counting the square of its edits, as its cost grows:
	// lines of the same words in another order are cheap to pass and costly
	// to diff.
	maxMarkWork = 500_000
)

// markBudget is what a diff has left of maxMarkPairs and maxMarkWork.
type markBudget struct{ pairs, work int }

// markPairs are the deleted and added lines of a chunk to mark words between,
// as indexes into dels and adds.
func markPairs(rows []diffRow, dels, adds []int, left *markBudget) [][2]int {
	if len(dels) == 0 || len(adds) == 0 {
		return nil
	}
	n, m := markWeight(rows, dels), markWeight(rows, adds)
	if left.work < 0 || n > left.pairs/m {
		return positionPairs(len(dels), len(adds))
	}
	left.pairs -= n * m
	score := newScorer(textsAt(rows, dels), textsAt(rows, adds), &left.work)
	pairs := alikePairs(len(dels), len(adds), func(i, j int) float64 {
		if rows[adds[j]].conflict != notInConflict {
			return 0
		}
		return score.alike(i, j)
	})
	if left.work < 0 {
		// Some pairs went unscored, so the matching says nothing.
		return positionPairs(len(dels), len(adds))
	}
	return pairs
}

// positionPairs pairs n old lines with m new ones by position.
func positionPairs(n, m int) [][2]int {
	pairs := make([][2]int, min(n, m))
	for i := range pairs {
		pairs[i] = [2]int{i, i}
	}
	return pairs
}

// markWeight is what the lines at rows[at] count towards maxMarkPairs.
func markWeight(rows []diffRow, at []int) int {
	weight := 0
	for _, i := range at {
		weight += 1 + len(rows[i].text)/markLineBytes
	}
	return weight
}

func textsAt(rows []diffRow, at []int) []string {
	texts := make([]string, len(at))
	for k, i := range at {
		texts[k] = rows[i].text
	}
	return texts
}

// scorer is compareLines' likeness for every pair of a chunk, without its
// spans: each line is cut into words once, and a pair that cannot pass is
// dropped before the two are diffed.
type scorer struct {
	old, new []cutLine
	// size is the visible characters of each word, by its id.
	size []int
	// deleted and inserted are the diff's marks, reused from pair to pair.
	deleted, inserted []bool
	// work is what is left of maxMarkWork; below zero nothing is diffed.
	work *int
}

// cutLine is a line's words as ids: all of them in order, and the visible
// ones sorted.
type cutLine struct {
	words, bag      []int
	visible, length int
}

func newScorer(old, updated []string, work *int) *scorer {
	s := &scorer{work: work}
	ids := map[string]int{}
	cut := func(lines []string) []cutLine {
		out := make([]cutLine, len(lines))
		for i, line := range lines {
			l := cutLine{length: trimmedLen(line)}
			for _, word := range words(line) {
				id, ok := ids[word]
				if !ok {
					id = len(s.size)
					ids[word] = id
					s.size = append(s.size, visible(word))
				}
				l.words = append(l.words, id)
				if s.size[id] > 0 {
					l.bag = append(l.bag, id)
					l.visible += s.size[id]
				}
			}
			slices.Sort(l.bag)
			out[i] = l
		}
		return out
	}
	s.old, s.new = cut(old), cut(updated)
	return s
}

// alike is the likeness of old line i and new line j, or 0 with no work left.
func (s *scorer) alike(i, j int) float64 {
	if *s.work < 0 {
		return 0
	}
	a, b := &s.old[i], &s.new[j]
	// No diff keeps more than the words both lines hold, in any order.
	common := s.common(a.bag, b.bag)
	if common == 0 || likeness(a.visible-common, b.visible-common, a.length, b.length) == 0 {
		return 0
	}
	s.deleted = blank(s.deleted, len(a.words))
	s.inserted = blank(s.inserted, len(b.words))
	m := myers{a: a.words, b: b.words, maxD: (maxDiffEdits + 1) / 2, deleted: s.deleted, inserted: s.inserted}
	m.compare(0, len(a.words), 0, len(b.words))
	oldChanged, deleted := s.marked(a.words, m.deleted)
	newChanged, inserted := s.marked(b.words, m.inserted)
	*s.work -= (deleted + inserted) * (deleted + inserted)
	if oldChanged == a.visible {
		return 0 // no word kept
	}
	return likeness(oldChanged, newChanged, a.length, b.length)
}

// common is the visible characters of the words two sorted bags share.
func (s *scorer) common(a, b []int) int {
	total := 0
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i] < b[j]:
			i++
		case a[i] > b[j]:
			j++
		default:
			total += s.size[a[i]]
			i++
			j++
		}
	}
	return total
}

// marked is the words marks flags, and their visible characters.
func (s *scorer) marked(words []int, marks []bool) (chars, count int) {
	for k, id := range words {
		if marks[k] {
			chars += s.size[id]
			count++
		}
	}
	return chars, count
}

// blank is marks resized to n, all false.
func blank(marks []bool, n int) []bool {
	marks = slices.Grow(marks[:0], n)[:n]
	clear(marks)
	return marks
}

// alikePairs matches n old lines to m new ones in order, no two pairs
// crossing, so that the pairs' likeness adds up to the most; a pair of
// likeness 0 is never made. Between equal matchings the earliest lines pair.
func alikePairs(n, m int, likeness func(i, j int) float64) [][2]int {
	// best[i][j] is the most the lines from i and from j on add up to.
	alike, best := make([][]float64, n), make([][]float64, n+1)
	best[n] = make([]float64, m+1)
	for i := n - 1; i >= 0; i-- {
		alike[i], best[i] = make([]float64, m), make([]float64, m+1)
		for j := m - 1; j >= 0; j-- {
			alike[i][j] = likeness(i, j)
			best[i][j] = max(best[i+1][j], best[i][j+1])
			if a := alike[i][j]; a > 0 {
				best[i][j] = max(best[i][j], a+best[i+1][j+1])
			}
		}
	}
	var pairs [][2]int
	for i, j := 0, 0; i < n && j < m; {
		switch a := alike[i][j]; {
		case a > 0 && best[i][j] == a+best[i+1][j+1]:
			pairs = append(pairs, [2]int{i, j})
			i, j = i+1, j+1
		case best[i][j] == best[i+1][j]:
			i++
		default:
			j++
		}
	}
	return pairs
}
