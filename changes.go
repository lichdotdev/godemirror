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
	alike = likeness(oldChanged, newChanged, trimmedLen(old), trimmedLen(new))
	if !shared || alike == 0 {
		return nil, nil, 0
	}
	return oldSpans, newSpans, alike
}

// likeness is how alike two lines of these lengths are with this much of
// each changed: the share that did not, or 0 for two that get no marks, half
// or more of either having changed.
func likeness(oldChanged, newChanged, oldLen, newLen int) float64 {
	if 2*oldChanged >= oldLen || 2*newChanged >= newLen {
		return 0
	}
	return 1 - float64(oldChanged+newChanged)/float64(oldLen+newLen)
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

// markChanges sets the spans of the deleted and added rows of each chunk that
// are an edit of one another. A split layout still pairs rows by position.
func markChanges(rows []diffRow) {
	var dels, adds []int
	left := markBudget{pairs: maxMarkPairs, work: maxMarkWork}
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
