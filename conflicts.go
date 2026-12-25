package godemirror

import (
	"iter"
	"slices"
	"strings"
)

// The lines git writes into a file it could not merge, at its default marker
// length (the conflict-marker-size attribute). The middle one carries no
// label; the others may.
const (
	oursMarker   = "<<<<<<<"
	baseMarker   = "|||||||"
	middleMarker = "======="
	theirsMarker = ">>>>>>>"
)

type conflictLine uint8

const (
	notInConflict conflictLine = iota
	inConflict
	onMarker
)

func isMarker(line, marker string) bool {
	rest, ok := strings.CutPrefix(line, marker)
	return ok && (rest == "" || rest[0] == ' ')
}

// conflictsIn finds the whole conflict blocks in numbered lines, by line
// number. A jump in the numbers is lines not seen, which ends any open block.
func conflictsIn(lines iter.Seq2[int, string]) map[int]conflictLine {
	found := map[int]conflictLine{}
	var ours, base, middle, prev int
	for n, text := range lines {
		if n != prev+1 {
			ours = 0
		}
		prev = n
		text = strings.TrimSuffix(text, "\r")
		switch {
		case isMarker(text, oursMarker):
			ours, base, middle = n, 0, 0
		case ours == 0:
		case base == 0 && middle == 0 && isMarker(text, baseMarker):
			base = n
		case middle == 0 && text == middleMarker:
			middle = n
		case isMarker(text, theirsMarker):
			if middle != 0 {
				for i := ours; i <= n; i++ {
					found[i] = inConflict
				}
				found[ours], found[middle], found[n] = onMarker, onMarker, onMarker
				if base != 0 {
					found[base] = onMarker
				}
			}
			ours = 0
		}
	}
	return found
}

// markConflicts flags the rows of the modified file's conflict blocks. The
// whole file is read when the diff has it, so a block a gap cuts still counts.
func markConflicts(rows []diffRow, newLines []string) {
	lines := func(yield func(int, string) bool) {
		for _, r := range rows {
			if r.newLine != 0 && !yield(r.newLine, r.text) {
				return
			}
		}
	}
	if newLines != nil {
		lines = func(yield func(int, string) bool) {
			for i, text := range slices.All(newLines) {
				if !yield(i+1, text) {
					return
				}
			}
		}
	}
	found := conflictsIn(lines)
	for i := range rows {
		rows[i].conflict = found[rows[i].newLine]
	}
}
