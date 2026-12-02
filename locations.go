package godemirror

import (
	"cmp"
	"context"
	"fmt"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// LocationKind is what the locations a location list opened by the editor
// itself are.
type LocationKind int

const (
	DefinitionLocations LocationKind = iota
	TypeDefinitionLocations
	ImplementationLocations
	ReferenceLocations
)

// locationNouns name each kind's locations in a list's default header.
var locationNouns = [...]struct{ one, many, prep string }{
	DefinitionLocations:     {"definition", "definitions", "of"},
	TypeDefinitionLocations: {"type definition", "type definitions", "of"},
	ImplementationLocations: {"implementation", "implementations", "of"},
	ReferenceLocations:      {"reference", "references", "to"},
}

func defaultLocationsTitle(kind LocationKind, count int, name string) string {
	w := locationNouns[kind]
	noun := w.many
	if count == 1 {
		noun = w.one
	}
	if name == "" {
		return fmt.Sprintf("%d %s", count, noun)
	}
	return fmt.Sprintf("%d %s %s %s", count, noun, w.prep, name)
}

const (
	// locationRows is how many locations the list shows at once, as the
	// completion menu does, and locationMaxCode how many cells of a row's
	// code it shows; the list is always that wide, so that it keeps its width
	// as the code read from other documents comes.
	locationRows    = completionRows
	locationMaxCode = 60
	// locationColumnGap is the room, in cells, between a row's line and
	// its code.
	locationColumnGap = 2
)

// locationRow is a row of the location list: path names its file, empty
// when the row above names it, and code is its line, trimmed.
type locationRow struct {
	loc        Location
	path, code string
}

// locationList is the list of locations under a word.
type locationList struct {
	open  bool
	title string
	// at is where in the document the list points.
	at       int
	rows     []locationRow
	sel, top int
	// lines reads the code of the rows in other documents, by row.
	lines *call[[]string]
	// rowH is the height of a row as last drawn.
	rowH int
}

// ShowLocations opens the location list under the word at the cursor,
// headed by title, as Definition's several answers do, for locations the
// app found itself: a row opened in the editor's document moves the cursor
// there, one in another goes to OnDefinition. Up and Down choose, Enter or a
// click opens, Escape closes. No locations close the list. It runs on the
// goroutine that lays the editor out, and the list shows from the next
// frame.
// LocationsOpen reports whether the location list is open.
func (e *Editor) LocationsOpen() bool { return e.locations.open }

func (e *Editor) ShowLocations(title string, locs []Location) {
	e.showLocations(title, e.state.sel.Main().Head(), locs)
}

// openLocations lists locs of kind found from the word at at.
func (e *Editor) openLocations(kind LocationKind, at int, locs []Location) {
	name := ""
	if w, ok := e.state.wordAt(at); ok {
		name = e.state.doc[w.from:w.to]
	}
	title := e.LocationsTitle
	if title == nil {
		title = defaultLocationsTitle
	}
	e.showLocations(title(kind, len(locs), name), at, locs)
}

func (e *Editor) showLocations(title string, at int, locs []Location) {
	e.closeLocations()
	if len(locs) == 0 {
		return
	}
	e.closeCompletion()
	e.actions.open = false
	if w, ok := e.state.wordAt(at); ok {
		at = w.from
	}
	l := &e.locations
	*l = locationList{open: true, title: title, at: at}
	for i, loc := range e.byFile(locs) {
		r := locationRow{loc: loc}
		if i == 0 || e.fileOf(loc) != e.fileOf(l.rows[i-1].loc) {
			r.path = e.locationPath(loc)
		}
		if e.isHere(loc) {
			r.code = e.lineText(loc.Start.Line)
		}
		l.rows = append(l.rows, r)
	}
	l.lines = e.readLines(l.rows)
}

// mapLocations moves the rows in the document, and where the list points,
// through t's changes, and reads their code again.
func (e *Editor) mapLocations(t Transaction) {
	l := &e.locations
	if !l.open {
		return
	}
	l.at = t.Changes.MapPos(l.at, 1)
	for i := range l.rows {
		r := &l.rows[i]
		if e.isHere(r.loc) {
			r.loc.Start, r.loc.End = mapLineColumn(t, r.loc.Start, 1), mapLineColumn(t, r.loc.End, -1)
			r.code = e.lineText(r.loc.Start.Line)
		}
	}
}

// mapLineColumn is p, a place in t's start state, after t's changes, on
// the side assoc of an insertion there.
func mapLineColumn(t Transaction, p LineColumn, assoc int) LineColumn {
	s := t.StartState
	line := s.Line(min(max(p.Line+1, 1), s.Lines()))
	pos := t.Changes.MapPos(line.From+min(max(p.Column, 0), len(line.Text)), assoc)
	l := t.State.LineAt(pos)
	return LineColumn{Line: l.Number - 1, Column: pos - l.From}
}

func (e *Editor) closeLocations() {
	e.locations.lines.stop()
	e.locations = locationList{}
}

// fileOf is the URI of the document loc is in, empty for the editor's.
func (e *Editor) fileOf(loc Location) string {
	if e.isHere(loc) {
		return ""
	}
	return loc.URI
}

// byFile is locs with those of a file together, the files in the order
// they first come, each in its own order.
func (e *Editor) byFile(locs []Location) []Location {
	first := map[string]int{}
	for i, l := range locs {
		if _, ok := first[e.fileOf(l)]; !ok {
			first[e.fileOf(l)] = i
		}
	}
	out := slices.Clone(locs)
	slices.SortStableFunc(out, func(a, b Location) int {
		return cmp.Or(cmp.Compare(first[e.fileOf(a)], first[e.fileOf(b)]),
			cmp.Compare(a.Start.Line, b.Start.Line), cmp.Compare(a.Start.Column, b.Start.Column))
	})
	return out
}

// locationPath is how the list names loc's file: relative to LocationRoot
// when it is under it, else its URI's path, or the URI when it has none.
func (e *Editor) locationPath(loc Location) string {
	uri := loc.URI
	if e.isHere(loc) {
		uri = e.URI
	}
	path := uri
	if u, err := url.Parse(uri); err == nil && u.Path != "" {
		path = filepath.FromSlash(u.Path)
	}
	if e.LocationRoot == "" {
		return path
	}
	if rel, err := filepath.Rel(e.LocationRoot, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return rel
	}
	return path
}

// lineText is line (from 0) of the document, trimmed; empty past its end.
func (e *Editor) lineText(line int) string {
	if line < 0 || line >= e.state.Lines() {
		return ""
	}
	return strings.TrimSpace(e.state.Line(line + 1).Text)
}

// readLines reads the code of the rows in other documents, with ReadLine
// or from disk, off the UI goroutine; nil when every row is here.
func (e *Editor) readLines(rows []locationRow) *call[[]string] {
	uris, lines := make([]string, len(rows)), make([]int, len(rows))
	elsewhere := false
	for i, r := range rows {
		uris[i], lines[i] = e.fileOf(r.loc), r.loc.Start.Line
		elsewhere = elsewhere || uris[i] != ""
	}
	if !elsewhere {
		return nil
	}
	read := e.ReadLine
	if read == nil {
		read = fileLineReader()
	}
	return startCall(func(ctx context.Context) []string {
		out := make([]string, len(uris))
		for i, uri := range uris {
			if uri != "" && ctx.Err() == nil {
				out[i] = strings.TrimSpace(read(ctx, uri, lines[i]))
			}
		}
		return out
	})
}

// fileLineReader reads lines of file: URIs from disk, each file once. A
// file it cannot read shows no code: the row still opens it.
func fileLineReader() func(ctx context.Context, uri string, line int) string {
	files := map[string][]string{}
	return func(_ context.Context, uri string, line int) string {
		lines, ok := files[uri]
		if !ok {
			lines = readFileLines(uri)
			files[uri] = lines
		}
		if line < 0 || line >= len(lines) {
			return ""
		}
		return lines[line]
	}
}

func readFileLines(uri string) []string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return nil
	}
	text, err := os.ReadFile(filepath.FromSlash(u.Path))
	if err != nil {
		return nil
	}
	return strings.Split(string(text), "\n")
}

// takeLocationLines takes the code read for the rows once it comes.
func (e *Editor) takeLocationLines(gtx layout.Context) {
	l := &e.locations
	if l.lines == nil {
		return
	}
	got, ok := l.lines.poll(gtx)
	if !ok {
		return
	}
	l.lines = nil
	for i, code := range got {
		if code != "" {
			l.rows[i].code = code
		}
	}
}

// locationKey runs a key on the open list, and reports whether it took it.
func (e *Editor) locationKey(ev key.Event) bool {
	l := &e.locations
	if !l.open || ev.Modifiers != 0 {
		return false
	}
	n := len(l.rows)
	switch ev.Name {
	case key.NameUpArrow:
		e.chooseLocation((l.sel - 1 + n) % n)
	case key.NameDownArrow:
		e.chooseLocation((l.sel + 1) % n)
	case key.NamePageUp:
		e.chooseLocation(max(l.sel-locationRows, 0))
	case key.NamePageDown:
		e.chooseLocation(min(l.sel+locationRows, n-1))
	case key.NameReturn, key.NameEnter:
		e.openLocation(l.sel)
	case key.NameEscape:
		e.closeLocations()
		e.occurrences = nil
	default:
		return false
	}
	return true
}

// chooseLocation chooses row i, scrolling the list to show it.
func (e *Editor) chooseLocation(i int) {
	l := &e.locations
	l.sel = i
	l.top = max(min(l.top, i), i-locationRows+1)
}

// openLocation closes the list and goes to row i.
func (e *Editor) openLocation(i int) {
	loc := e.locations.rows[i].loc
	e.closeLocations()
	e.goToLocation(loc)
}

// pressLocations opens the row at at, a point in the list.
func (e *Editor) pressLocations(at image.Point) {
	l := &e.locations
	if !l.open || l.rowH == 0 {
		return
	}
	row := (at.Y-e.popups.boxes[locationsPopup].Min.Y-1)/l.rowH - 1
	if i := l.top + row; row >= 0 && i < len(l.rows) {
		e.openLocation(i)
	}
}

// locationColumns are the cells a row's path and line take, the code
// starting after them.
type locationColumns struct{ path, line int }

// paintLocations draws the list under the word it points at: its header,
// then a row a location.
func (e *Editor) paintLocations(gtx layout.Context) {
	l := &e.locations
	if !l.open {
		return
	}
	f := e.f
	var cols locationColumns
	for _, r := range l.rows {
		cols.path = max(cols.path, len(textCells(r.path)))
		cols.line = max(cols.line, len(lineLabel(r.loc)))
	}
	if cols.path > 0 {
		cols.path++
	}
	cells := max(len(textCells(l.title)), cols.path+cols.line+locationColumnGap+locationMaxCode)
	l.rowH = f.ch + 2*gtx.Dp(completionRowPad)
	shown := min(locationRows, len(l.rows))
	size := image.Pt(min(cells*f.cw+2*gtx.Dp(popupPadX), f.size.X-f.g.gutterW), (shown+1)*l.rowH+2)
	box := e.placePopup(gtx, e.posBox(l.at), size, false)
	e.paintPopupBox(gtx, box)
	header := e.locationRowBox(box, 0)
	e.view.paintTextSpans(gtx, []textSpan{{text: l.title, color: e.Theme.Popup.Muted, bold: true}}, e.locationTextAt(gtx, header), header)
	for row := range shown {
		i := l.top + row
		e.paintLocationRow(gtx, e.locationRowBox(box, row+1), cols, l.rows[i], i == l.sel)
	}
	e.popupHandler(gtx, locationsPopup, box)
}

func (e *Editor) locationRowBox(box image.Rectangle, row int) image.Rectangle {
	h := e.locations.rowH
	return image.Rect(box.Min.X+1, box.Min.Y+1+row*h, box.Max.X-1, box.Min.Y+1+(row+1)*h)
}

// locationTextAt is where the text of the row in r starts.
func (e *Editor) locationTextAt(gtx layout.Context, r image.Rectangle) image.Point {
	return image.Pt(r.Min.X-1+gtx.Dp(popupPadX), r.Min.Y+(r.Dy()-e.f.ch)/2)
}

func (e *Editor) paintLocationRow(gtx layout.Context, r image.Rectangle, cols locationColumns, row locationRow, chosen bool) {
	p, cw := e.Theme.Popup, e.f.cw
	fg, muted := p.Foreground, p.Muted
	if chosen {
		paint.FillShape(gtx.Ops, p.Selected, clip.UniformRRect(r, gtx.Dp(popupRadius)).Op(gtx.Ops))
		fg = p.SelectedForeground
		muted = over(percent(fg, cmMutedOpacity), p.Selected)
	}
	at := e.locationTextAt(gtx, r)
	e.view.paintTextSpans(gtx, []textSpan{{text: row.path, color: fg}}, at, r)
	at.X += cols.path * cw
	e.view.paintTextSpans(gtx, []textSpan{{text: lineLabel(row.loc), color: muted}}, at, r)
	at.X += (cols.line + locationColumnGap) * cw
	e.view.paintTextSpans(gtx, []textSpan{{text: truncate(row.code, locationMaxCode), color: fg}}, at, r)
}

// lineLabel is how a row shows its line: ":41" for line 41, counted from 1.
func lineLabel(loc Location) string {
	return ":" + strconv.Itoa(loc.Start.Line+1)
}
