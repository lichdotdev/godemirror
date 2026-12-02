package godemirror

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
)

const writerDoc = "func (s *Server) Writer() {}\nw := s.Writer()"

// definitionsEditor is an editor with the cursor on Writer in its second
// line, whose Definition answers locs.
func definitionsEditor(t *testing.T, locs ...Location) (*harness, *[]Location) {
	t.Helper()
	h, _ := focusedEditor(t, EditorStateConfig{Doc: writerDoc}, SingleSelection(36, 36))
	h.ed.Definition = func(context.Context, EditorState, int) []Location { return locs }
	elsewhere := &[]Location{}
	h.ed.OnDefinition = func(l Location) { *elsewhere = append(*elsewhere, l) }
	return h, elsewhere
}

func (h *harness) listed() []string {
	var out []string
	for _, r := range h.ed.locations.rows {
		out = append(out, fmt.Sprintf("%s:%d %s", r.path, r.loc.Start.Line+1, r.code))
	}
	return out
}

func TestSeveralDefinitionsOpenAListUnderTheWord(t *testing.T) {
	h, elsewhere := definitionsEditor(t,
		Location{Start: LineColumn{0, 17}},
		Location{URI: "file:///src/grpc.go", Start: LineColumn{87, 17}},
	)
	h.press(key.NameF12, 0)
	h.until("listed", func() bool { return h.ed.locations.open })
	if got := h.ed.locations.title; got != "2 definitions of Writer" {
		t.Fatalf("title %q", got)
	}
	box := h.ed.popups.boxes[locationsPopup]
	word := h.ed.posBox(36)
	if box.Empty() || box.Min.Y < word.Max.Y || box.Min.X > word.Min.X {
		t.Fatalf("list at %v, want it under Writer at %v", box, word)
	}
	if _, hd := h.mainRange(); hd != 36 || len(*elsewhere) != 0 {
		t.Fatal("several definitions jumped instead of listing")
	}
	h.press(key.NameDownArrow, 0)
	h.press(key.NameReturn, 0)
	if len(*elsewhere) != 1 || (*elsewhere)[0].URI != "file:///src/grpc.go" || h.ed.locations.open {
		t.Fatalf("Enter on the second row reported %+v, open %v", *elsewhere, h.ed.locations.open)
	}
}

func TestOpeningARowHereMovesTheCursor(t *testing.T) {
	h, events := focusedEditor(t, EditorStateConfig{Doc: writerDoc}, SingleSelection(36, 36))
	h.ed.URI = "file:///src/http.go"
	h.ed.ShowLocations("Writers", []Location{
		{URI: "file:///src/grpc.go", Start: LineColumn{87, 0}},
		{URI: "file:///src/http.go", Start: LineColumn{0, 17}},
	})
	h.frame()
	h.press(key.NameUpArrow, 0)
	h.press(key.NameEnter, 0)
	if _, hd := h.mainRange(); hd != 17 {
		t.Fatalf("cursor at %d, want 17: a row in the editor's own URI moves the cursor", hd)
	}
	if (*events)[len(*events)-1] != "select" {
		t.Fatalf("user events %q, want select last", *events)
	}
}

func TestOneDefinitionStillJumps(t *testing.T) {
	h, _ := definitionsEditor(t, Location{Start: LineColumn{0, 17}})
	h.press(key.NameF12, 0)
	h.until("moved", func() bool { _, hd := h.mainRange(); return hd == 17 })
	if h.ed.locations.open {
		t.Fatal("one definition opened the list")
	}
}

func TestReferencesListGroupedByFileAndStayHighlighted(t *testing.T) {
	h, _ := focusedEditor(t, EditorStateConfig{Doc: writerDoc}, SingleSelection(36, 36))
	h.ed.LocationRoot = "/src"
	h.ed.ReadLine = func(_ context.Context, uri string, line int) string { return fmt.Sprintf("  code %d  ", line+1) }
	h.ed.References = func(context.Context, EditorState, int) []Location {
		return []Location{
			{URI: "file:///src/b.go", Start: LineColumn{9, 0}},
			{Start: LineColumn{1, 7}, End: LineColumn{1, 13}},
			{URI: "file:///src/b.go", Start: LineColumn{2, 0}},
			{URI: "file:///elsewhere/c.go", Start: LineColumn{0, 0}},
		}
	}
	h.press(key.NameF12, key.ModShift)
	h.until("read", func() bool { return h.ed.locations.lines == nil && h.ed.locations.open })
	if got := h.ed.locations.title; got != "4 references to Writer" {
		t.Fatalf("title %q", got)
	}
	want := []string{"b.go:3 code 3", ":10 code 10", ":2 w := s.Writer()", "/elsewhere/c.go:1 code 1"}
	if got := h.listed(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if spans := h.ed.occurrenceSpans(1); len(spans) != 1 || spans[0].From != 7 {
		t.Fatalf("line 2 highlights %+v", spans)
	}
	h.press(key.NameEscape, 0)
	if h.ed.locations.open || !h.ed.popups.boxes[locationsPopup].Empty() {
		t.Fatal("Escape left the list open")
	}
}

func TestAFileRowReadsItsLineFromDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	if err := os.WriteFile(path, []byte("package a\n\tfunc Writer() {}\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, _ := focusedEditor(t, EditorStateConfig{Doc: writerDoc}, SingleSelection(36, 36))
	h.ed.LocationRoot = dir
	h.ed.ShowLocations("x", []Location{{URI: "file://" + filepath.ToSlash(path), Start: LineColumn{1, 1}}, {URI: "file:///nowhere/b.go"}})
	h.until("read", func() bool { return h.ed.locations.lines == nil })
	if got := h.listed(); got[0] != "a.go:2 func Writer() {}" || got[1] != "/nowhere/b.go:1 " {
		t.Fatalf("rows %q", got)
	}
}

func TestReadLineRunsOffTheUIGoroutine(t *testing.T) {
	release := make(chan struct{})
	h, _ := focusedEditor(t, EditorStateConfig{Doc: writerDoc}, SingleSelection(36, 36))
	h.ed.ReadLine = func(context.Context, string, int) string { <-release; return "late" }
	h.ed.ShowLocations("x", []Location{{URI: "mem://a"}, {URI: "mem://b"}})
	h.frame()
	if !h.ed.locations.open || h.ed.locations.rows[0].code != "" {
		t.Fatal("the list waited for ReadLine")
	}
	close(release)
	h.until("read", func() bool { return h.ed.locations.rows[1].code == "late" })
}

func TestTheListKeysPagesWheelAndClick(t *testing.T) {
	var locs []Location
	for i := range 30 {
		locs = append(locs, Location{URI: "mem://f", Start: LineColumn{i, 0}})
	}
	h, elsewhere := definitionsEditor(t)
	h.size.Y = 400
	h.ed.ShowLocations("x", locs)
	h.frame()
	l := &h.ed.locations
	h.press(key.NamePageDown, 0)
	h.press(key.NamePageDown, 0)
	h.press(key.NamePageUp, 0)
	if l.sel != locationRows || l.top != locationRows {
		t.Fatalf("sel %d top %d after two pages down and one up", l.sel, l.top)
	}
	h.press(key.NameUpArrow, 0)
	h.press(key.NameUpArrow, 0)
	if l.sel != locationRows-2 || l.top != locationRows-2 {
		t.Fatalf("sel %d top %d after two rows up", l.sel, l.top)
	}
	box := h.ed.popups.boxes[locationsPopup]
	h.send(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: centre(box), Scroll: f32.Pt(0, float32(3*l.rowH))})
	if l.top != locationRows+1 || h.v.ScrollTop() != 0 {
		t.Fatalf("top %d after the wheel scrolled three rows", l.top)
	}
	header := f32.Pt(float32(box.Min.X+5), float32(box.Min.Y+2))
	h.click(header, 0)
	if !l.open {
		t.Fatal("a click on the header closed the list")
	}
	h.click(f32.Pt(float32(box.Min.X+5), float32(box.Min.Y+1+l.rowH*5/2)), 0)
	if len(*elsewhere) != 1 || (*elsewhere)[0].Start.Line != locationRows+2 {
		t.Fatalf("clicking the second shown row reported %+v", *elsewhere)
	}
}

func TestAClickInTheCodeClosesTheList(t *testing.T) {
	h, _ := definitionsEditor(t)
	h.ed.ShowLocations("x", []Location{{URI: "mem://a"}})
	h.frame()
	h.click(h.at(0, 0), 0)
	if h.ed.locations.open {
		t.Fatal("the list stayed open")
	}
}

func TestLocationsTitleReplacesTheHeader(t *testing.T) {
	h, _ := definitionsEditor(t, Location{URI: "mem://a"}, Location{URI: "mem://b"})
	h.ed.LocationsTitle = func(k LocationKind, n int, name string) string {
		return fmt.Sprintf("%d×%s/%d", n, name, k)
	}
	h.press(key.NameF12, 0)
	h.until("listed", func() bool { return h.ed.locations.open })
	if got, want := h.ed.locations.title, fmt.Sprintf("2×Writer/%d", DefinitionLocations); got != want {
		t.Fatalf("title %q, want %q", got, want)
	}
}

func TestDefaultLocationsTitles(t *testing.T) {
	for _, c := range []struct {
		kind LocationKind
		n    int
		name string
		want string
	}{
		{DefinitionLocations, 3, "Writer", "3 definitions of Writer"},
		{TypeDefinitionLocations, 2, "w", "2 type definitions of w"},
		{ImplementationLocations, 4, "Writer", "4 implementations of Writer"},
		{ReferenceLocations, 1, "x", "1 reference to x"},
		{ReferenceLocations, 7, "", "7 references"},
	} {
		if got := defaultLocationsTitle(c.kind, c.n, c.name); got != c.want {
			t.Errorf("%v %d %q: %q, want %q", c.kind, c.n, c.name, got, c.want)
		}
	}
}

func TestTheListFollowsEditsToTheDocument(t *testing.T) {
	h, _ := focusedEditor(t, EditorStateConfig{Doc: writerDoc}, SingleSelection(36, 36))
	h.ed.ShowLocations("x", []Location{{Start: LineColumn{0, 17}, End: LineColumn{0, 23}}, {URI: "mem://a", Start: LineColumn{4, 0}}})
	h.frame()
	at := h.ed.locations.at
	dispatch(t, h.ed, TransactionSpec{Changes: []ChangeSpec{ins(0, "// top\n"), ins(5, "  ")}})
	h.frame()
	l := &h.ed.locations
	if !l.open || l.at != at+9 {
		t.Fatalf("open %v at %d after an edit, want open at %d", l.open, l.at, at+9)
	}
	here, there := l.rows[0], l.rows[1]
	if here.loc.Start != (LineColumn{1, 19}) || here.loc.End != (LineColumn{1, 25}) || here.code != "func   (s *Server) Writer() {}" {
		t.Fatalf("row here %+v, want it moved a line down and two columns right", here)
	}
	if there.loc.Start != (LineColumn{4, 0}) {
		t.Fatalf("row elsewhere moved to %+v", there.loc.Start)
	}
	h.press(key.NameReturn, 0)
	if _, hd := h.mainRange(); hd != 7+19 {
		t.Fatalf("cursor at %d, want on Writer at %d", hd, 7+19)
	}
}

func TestTheListKeepsItsWidthAsCodeArrives(t *testing.T) {
	release := make(chan struct{})
	h, _ := focusedEditor(t, EditorStateConfig{Doc: writerDoc}, SingleSelection(36, 36))
	h.size.X = 1200
	h.ed.ReadLine = func(context.Context, string, int) string { <-release; return strings.Repeat("x", 50) }
	h.ed.ShowLocations("x", []Location{{URI: "mem://a"}})
	h.frame()
	before := h.ed.popups.boxes[locationsPopup].Dx()
	close(release)
	h.until("read", func() bool { return h.ed.locations.lines == nil })
	h.frame()
	if after := h.ed.popups.boxes[locationsPopup].Dx(); after != before {
		t.Fatalf("width %d before the code came, %d after", before, after)
	}
}

func TestAnOpenListTakesItsKeysBeforeOnKey(t *testing.T) {
	h, elsewhere := definitionsEditor(t)
	var taken []key.Name
	h.ed.OnKey = func(_ layout.Context, ev event.Event) bool {
		if k, ok := ev.(key.Event); ok && k.State == key.Press {
			taken = append(taken, k.Name)
		}
		return true
	}
	h.ed.ShowLocations("Writers", []Location{
		{URI: "file:///src/http.go", Start: LineColumn{40, 0}},
		{URI: "file:///src/grpc.go", Start: LineColumn{87, 0}},
	})
	h.frame()
	if !h.ed.LocationsOpen() {
		t.Fatal("ShowLocations left the list closed")
	}
	h.press(key.NameDownArrow, 0)
	h.press(key.NameReturn, 0)
	if len(*elsewhere) != 1 || (*elsewhere)[0].URI != "file:///src/grpc.go" || h.ed.LocationsOpen() {
		t.Fatalf("Down and Enter on the list opened %+v; OnKey took %v", *elsewhere, taken)
	}
	h.press(key.NameDownArrow, 0)
	if len(taken) != 1 || taken[0] != key.NameDownArrow {
		t.Fatalf("OnKey took %v, want only the Down pressed once the list closed", taken)
	}
}
