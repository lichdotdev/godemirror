package godemirror

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// changedSpans marks what changed between a deleted line and the added line
// it pairs with, word by word: the words of old that are gone and the words
// of new that are new, in rune columns. Two lines with no word in common get
// none, since the whole line is the change, and neither do two of which either
// changed by half or more.
func changedSpans(old, new string) (oldSpans, newSpans []Span) {
	oldSpans, newSpans, _ = compareLines(old, new)
	return oldSpans, newSpans
}

// compareLines is changedSpans, with how alike the lines are: the share of
// their characters that did not change, or 0 for two that get no marks.
func compareLines(old, new string) (oldSpans, newSpans []Span, alike float64) {
	oldWords, newWords := words(old), words(new)
	shared := false
	oldCol, newCol := 0, 0
	oldChanged, newChanged := 0, 0
	for _, e := range diffLines(oldWords, newWords, maxDiffEdits) {
		n := len([]rune(e.text))
		switch e.op {
		case opEqual:
			shared = shared || strings.TrimSpace(e.text) != ""
			oldCol += n
			newCol += n
		case opDelete:
			oldSpans = widenSpan(oldSpans, oldCol, oldCol+n)
			oldChanged += visible(e.text)
			oldCol += n
		case opInsert:
			newSpans = widenSpan(newSpans, newCol, newCol+n)
			newChanged += visible(e.text)
			newCol += n
		}
	}
	oldLen, newLen := trimmedLen(old), trimmedLen(new)
	if !shared || 2*oldChanged >= oldLen || 2*newChanged >= newLen {
		return nil, nil, 0
	}
	return oldSpans, newSpans, 1 - float64(oldChanged+newChanged)/float64(oldLen+newLen)
}

// visible counts the characters of s that are not spaces.
func visible(s string) int {
	n := 0
	for _, r := range s {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

// trimmedLen is the length of line in characters, its indentation aside.
func trimmedLen(line string) int { return utf8.RuneCountInString(strings.TrimSpace(line)) }

// widenSpan adds [from, to) to spans, joining it to the last span it touches.
func widenSpan(spans []Span, from, to int) []Span {
	if n := len(spans); n > 0 && spans[n-1].To == from {
		spans[n-1].To = to
		return spans
	}
	return append(spans, Span{From: from, To: to})
}

// words cuts a line into runs of word characters, runs of spaces, and single
// other characters, which is what a change is measured in.
func words(line string) []string {
	var out []string
	runes := []rune(line)
	for i := 0; i < len(runes); {
		j := i + 1
		switch {
		case isWordRune(runes[i]):
			for j < len(runes) && isWordRune(runes[j]) {
				j++
			}
		case unicode.IsSpace(runes[i]):
			for j < len(runes) && unicode.IsSpace(runes[j]) {
				j++
			}
		}
		out = append(out, string(runes[i:j]))
		i = j
	}
	return out
}

// The search for alike lines compares each deleted line of a chunk with each
// added one, on the UI goroutine, so a diff has maxMarkPairs comparisons to
// spend: about 120ms of them between unrelated lines, the slowest to compare. A line counts once per markLineBytes, a longer one
// costing more to compare. A chunk that needs more than is left pairs its
// lines by position.
const (
	maxMarkPairs  = 10_000
	markLineBytes = 50
)

// markChanges sets the spans of the deleted and added rows of each chunk that
// are an edit of one another. A split layout still pairs rows by position.
func markChanges(rows []diffRow) {
	var dels, adds []int
	left := maxMarkPairs
	flush := func() {
		for _, p := range markPairs(rows, dels, adds, &left) {
			d, a := &rows[dels[p[0]]], &rows[adds[p[1]]]
			if a.conflict == notInConflict {
				d.spans, a.spans = changedSpans(d.text, a.text)
			}
		}
		dels, adds = dels[:0], adds[:0]
	}
	for i, r := range rows {
		switch {
		case r.kind == rowDeleted:
			dels = append(dels, i)
		case r.kind == rowAdded:
			adds = append(adds, i)
		default:
			flush()
		}
	}
	flush()
}

// markPairs are the deleted and added lines of a chunk to mark words between,
// as indexes into dels and adds. left is what remains of maxMarkPairs.
func markPairs(rows []diffRow, dels, adds []int, left *int) [][2]int {
	n, m := markWeight(rows, dels), markWeight(rows, adds)
	if m > 0 && n > *left/m {
		pairs := make([][2]int, min(len(dels), len(adds)))
		for i := range pairs {
			pairs[i] = [2]int{i, i}
		}
		return pairs
	}
	*left -= n * m
	return alikePairs(len(dels), len(adds), func(i, j int) float64 {
		if rows[adds[j]].conflict != notInConflict {
			return 0
		}
		_, _, alike := compareLines(rows[dels[i]].text, rows[adds[j]].text)
		return alike
	})
}

// markWeight is what the lines at rows[at] count towards maxMarkPairs.
func markWeight(rows []diffRow, at []int) int {
	weight := 0
	for _, i := range at {
		weight += 1 + len(rows[i].text)/markLineBytes
	}
	return weight
}

// alikePairs matches n old lines to m new ones in order, no two pairs
// crossing, so that the pairs' likeness adds up to the most; a pair of
// likeness 0 is never made. Between equal matchings the earliest lines pair.
func alikePairs(n, m int, likeness func(i, j int) float64) [][2]int {
	if n == 0 || m == 0 {
		return nil
	}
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
