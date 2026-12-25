package godemirror

import (
	"image"
	"image/draw"
	"sync/atomic"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/lichdotdev/godemirror/internal/glyphs"
	"github.com/lichdotdev/godemirror/internal/lezer"
)

// highlightPoll is how soon a frame looks again for highlighting still being
// worked out: about one frame at 60Hz.
const highlightPoll = 16 * time.Millisecond

// View shows a document. Its zero value is not usable; build one with New or
// NewFromFonts.
type View struct {
	// Wrap breaks lines at the view's width instead of scrolling sideways.
	Wrap bool
	// Nested is a view laid out inside a parent that scrolls vertically, a
	// panel listing several: a vertical wheel the view cannot scroll down by
	// goes on to the parent, and turns sideways only while the pointer last
	// reported Shift held.
	Nested bool
	// Scaled is a view drawn under an op.Affine that scales it, as on a
	// zoomable canvas: its text is smoothed, where otherwise it loses or
	// doubles whole lines of pixels. It costs the GPU more for every new row,
	// so leave it off for a view drawn at its own size, which looks the same.
	Scaled bool
	// LineHeight is how tall a row is, the text centered in it; backgrounds,
	// the selection, the caret and the gutter fill it. Zero, and anything
	// under the font's own height, is the font's own. It is in Sp like the
	// size given to New, so a user's font scale keeps the proportion between
	// the two.
	LineHeight unit.Sp
	// Theme colors the view; it starts as DarkTheme. A change shows on the
	// next Layout, which composes the rows on screen again.
	Theme Theme
	// OnScroll, when set, is called at the end of a Layout in which the
	// user scrolled the view, with the wheel, the touchpad or a selection
	// dragged past an edge; never while the view paints. What the program
	// scrolls (SetScrollTop, SnapScrollTop, ScrollToLine, an Editor keeping
	// its cursor in view) and every frame of a glide does not call it, so a
	// caller that mirrors the scroll elsewhere hears no echo of its own:
	// ScrollTarget says where a glide lands, and ScrollTop, read after each
	// Layout, where the view is. A Split or a DiffView does not call it.
	OnScroll func()
	// ReduceMotion makes every scroll the program asks for land at once
	// instead of gliding there; Gio reports no platform preference for it.
	ReduceMotion bool

	// r may be shared with the other side of a Split; px, rowH, composedIn
	// and composedScaled are the size, the row height, the theme and the
	// Scaled this view's row images were composed at.
	r              *glyphs.Rasterizer
	size           unit.Sp
	px             float64
	rowH           int
	composedIn     Theme
	composedScaled bool
	doc            *document
	longest        int
	// content is what SetContent or UpdateContent last put on screen, and
	// pending the highlighting still being worked out for it or for its
	// successor.
	content Content
	pending *pending
	// lastParse receives the Lezer parse of the last content asked for,
	// once its highlighting is done, for the next one to reparse after;
	// highlightRuns counts the highlightings asked for.
	lastParse     chan *lezerParse
	highlightRuns atomic.Int64

	// wraps and starts are wrapLine and rowStarts for wrapCols columns;
	// wrapCols is 0 when unwrapped and -1 when they must be rebuilt.
	wraps  [][]int
	starts []int
	// laidOut is the gutter and the cells of the last frame, for Geometry.
	laidOut Geometry
	// tops is lineTops: where each line starts once blocks are counted in;
	// laid is the document tops and starts were placed for.
	tops []int
	laid *document
	// blocks are this frame's laid-out BlockWidgets by the line they open
	// under, and extra their height per line.
	blocks   map[int][]laidBlock
	extra    []int
	wrapCols int
	scroll   image.Point
	// target is a ScrollToLine waiting for the next Layout, and glide the
	// slide to where the program last scrolled the view.
	target *scrollTarget
	glide  glide

	// userScrolled is whether the user scrolled the view since OnScroll was
	// last called.
	userScrolled bool

	sel selection
	// selecting is what a press and a drag select: the view's own selection,
	// or an Editor's.
	selecting selector
	// others are the ranges of an Editor's selection beside its main one,
	// which is sel.
	others []selection
	press  press
	// drag scrolls the view while a selection is held beyond its edge.
	drag dragScroll
	// matcher is the search set with SetSearch, and matches what it found in
	// the document on screen, in document order.
	matcher *matcher
	matches []Match
	// hover is the document line under the pointer, -1 for none, and hot the
	// hover group it belongs to (LineDecoration.HoverGroup), 0 for none.
	hover int
	hot   int
	// mods are the modifiers the last pointer event had held: a Nested view
	// reads Shift before the wheel arrives to know whether to claim it.
	mods key.Modifiers
	// pointerAt is where the pointer last was over the view, and pointerIn
	// whether it still is.
	pointerAt image.Point
	pointerIn bool
	// cursor is the pointer's shape over the code.
	cursor pointer.Cursor
	// widgetAreas are where last frame's widgets were drawn, which a press
	// leaves to them rather than starting a selection.
	widgetAreas []image.Rectangle

	// labelWidth is the widest gutter label in cells.
	labelWidth int
	// signs is DiffOptions.Signs, set by a DiffView on its views.
	signs bool
	// pick is DiffOptions.PickLines, set the same way, and picking the line a
	// press on a number started from, counted from 1, 0 for none.
	pick    func()
	picking int

	frameNo uint64
	hatches map[hatchKey]*rowImage
	rows    map[rowKey]*rowImage
	gutter  map[gutterKey]*rowImage
	// editable is whether an Editor edits the view's document, which asks
	// for the text input when the view is pressed.
	editable bool
	// extraSpans, when set, are more spans to tint on a line, an Editor's
	// highlighted references.
	extraSpans func(line int) []Span
	// spans are the images of the text an Editor's popups show.
	spans map[textSpan]*rowImage
	// formatNumber, set by an Editor with FormatNumber, spells line's number.
	formatNumber func(line int) string
}

// gutterKey names a gutter label's or a sign's image: its line and its text,
// which an Editor's FormatNumber may change while the line stays.
type gutterKey struct {
	line int
	text string
}

// rowKey names the cells a row image holds: span cells of line from col, cut
// to the line's end, for its visual row segment. The view's width never joins
// it, so resizing redraws only the rows whose cells change.
type rowKey struct{ line, segment, col, span int }

type rowImage struct {
	op   paint.ImageOp
	size image.Point
	used uint64
}

// New builds a view drawing family at size, as in "JetBrains Mono" or
// "monospace", and a character family lacks is drawn from whichever installed
// font covers it. Where fontconfig is installed, family is a fontconfig name
// resolved with fc-match. Elsewhere (Windows, macOS, a Linux without it) it is
// the family name a font file in the platform's font directories carries, and
// "monospace" is the platform's own: Cascadia Mono or Consolas on Windows,
// Menlo on macOS. New fails with ErrFontNotFound when no such font is
// installed, and with another error when a font file cannot be read.
func New(family string, size unit.Sp) (*View, error) {
	r, err := glyphs.New(family)
	if err != nil {
		return nil, err
	}
	return newView(r, size), nil
}

func newView(r *glyphs.Rasterizer, size unit.Sp) *View {
	v := &View{Theme: DarkTheme, r: r, size: size, hover: -1}
	v.selecting = viewSelector{v}
	v.cursor = pointer.CursorText
	v.SetContent(Content{})
	return v
}

func (v *View) dropRows() {
	v.rows = map[rowKey]*rowImage{}
	v.gutter = map[gutterKey]*rowImage{}
	v.hatches = map[hatchKey]*rowImage{}
	v.spans = map[textSpan]*rowImage{}
}

// Layout draws the view into the whole of gtx.Constraints.Max, takes the
// pointer and key events addressed to it (scroll, select, copy), and lays out
// each LineWidget on screen and every BlockWidget exactly once.
//
// While a selection is dragged beyond the view's top or bottom edge, or, when
// unwrapped, its left or right, Layout scrolls the view by the time since its
// last frame (gtx.Now) and asks for the next frame, faster the farther the
// pointer is beyond the edge. It scrolls no more at the document's ends, on
// release, or once the pointer is back inside.
//
// An error means nothing was drawn this frame: either the fonts could not be
// scaled to the size gtx asks for, or the content last set could not be
// highlighted. In the second case the error is reported once; that content
// stays plain after SetContent, and is never swapped in after UpdateContent.
func (v *View) Layout(gtx layout.Context) (layout.Dimensions, error) {
	f, err := v.prepare(gtx)
	if err != nil {
		return layout.Dimensions{}, err
	}
	v.starts = rowStarts(v.wraps, nil)
	v.tops = lineTops(v.starts, f.ch, v.extra)
	v.laid = v.doc
	if from := v.scroll.Y; v.scrollToTarget(gtx, f) {
		to := v.scroll.Y
		v.scroll.Y = from
		v.glideTo(to)
	}
	v.handlePointer(gtx, f)
	v.handleKeys(gtx)
	v.stepGlide(gtx, f)
	dims := v.paint(gtx, f)
	v.reportScroll(v.OnScroll)
	return dims, nil
}

// reportScroll calls onScroll, when set, if the user scrolled the view since
// the last call.
func (v *View) reportScroll(onScroll func()) {
	if v.userScrolled {
		v.userScrolled = false
		if onScroll != nil {
			onScroll()
		}
	}
}

// frame is one frame's measurements, carried between the phases of a layout.
type frame struct {
	size   image.Point
	g      geometry
	cw, ch int
}

// prepare takes in what changed since the last frame (scale, highlighting,
// width), leaves wraps current and lays the blocks out. The rows' starts and
// tops are the caller's to set, since a split view pads each side to the
// other's wrapping and blocks.
func (v *View) prepare(gtx layout.Context) (frame, error) {
	px := float64(gtx.Sp(v.size))
	if err := v.r.SetSize(px); err != nil {
		return frame{}, err
	}
	v.r.SetLineHeight(gtx.Sp(v.LineHeight))
	if ch := v.r.CellH(); px != v.px || ch != v.rowH {
		v.px, v.rowH = px, ch
		v.dropRows()
		v.wrapCols = -1
	}
	if v.Theme != v.composedIn || v.Scaled != v.composedScaled {
		v.composedIn, v.composedScaled = v.Theme, v.Scaled
		v.dropRows()
	}
	if err := v.takeHighlight(gtx); err != nil {
		return frame{}, err
	}
	v.frameNo++
	f := frame{size: gtx.Constraints.Max, cw: v.r.CellW(), ch: v.r.CellH()}
	f.g = v.geometry(f.size, f.cw)
	v.laidOut = Geometry{GutterWidth: f.g.gutterW, TextX: f.g.textX, CellWidth: f.cw}
	v.wrapRows(f.g.cols)
	v.layoutBlocks(gtx, f)
	return f, nil
}

func (v *View) paint(gtx layout.Context, f frame) layout.Dimensions {
	defer clip.Rect(image.Rectangle{Max: f.size}).Push(gtx.Ops).Pop()
	// The view's own handler goes first, beneath everything drawn after it:
	// a line widget laid out on top must be what a press over it reaches.
	event.Op(gtx.Ops, v)
	cursor := clip.Rect(image.Rect(f.g.gutterW, 0, f.size.X, f.size.Y)).Push(gtx.Ops)
	v.cursor.Add(gtx.Ops)
	cursor.Pop()
	paint.Fill(gtx.Ops, v.Theme.Background)
	v.paintRows(gtx, f)
	v.evict()
	return layout.Dimensions{Size: f.size}
}

// geometry is where the gutter ends and how many cells of code fit beside it.
type geometry struct {
	gutterW int
	textX   int
	cols    int
}

func (v *View) geometry(size image.Point, cw int) geometry {
	return geometryOf(v.labelWidth+v.signWidth(), size.X, cw)
}

// geometryOf is the geometry of a view width pixels wide, with cw-wide cells
// and labels labelWidth cells wide.
func geometryOf(labelWidth, width, cw int) geometry {
	gutterW := (labelWidth + 2) * cw
	textX := gutterW + cw/2
	return geometry{gutterW: gutterW, textX: textX, cols: max((width-textX)/cw, 1)}
}

func (v *View) wrapRows(cols int) {
	want := 0
	if v.Wrap {
		want = cols
	}
	if want == v.wrapCols {
		return
	}
	v.wraps = make([][]int, len(v.doc.lines))
	for i, l := range v.doc.lines {
		v.wraps[i] = wrapLine(l, want)
	}
	v.wrapCols = want
}

// visibleRow is one visual row on screen: a segment of a document line, at y.
type visibleRow struct{ line, segment, y int }

func (v *View) paintRows(gtx layout.Context, f frame) {
	size, g, cw, ch := f.size, f.g, f.cw, f.ch
	rows, blocks := v.visible(f)
	code := image.Rect(g.gutterW, 0, size.X, size.Y)
	v.paintLineBackgrounds(gtx, rows, code, ch)
	v.paintSpans(gtx, f, rows, code)
	v.paintSelection(gtx, f, rows, code)
	page := pageCols(g.cols)
	firstCol, x := 0, g.textX
	if !v.Wrap {
		firstCol = v.scroll.X / cw / (page / 2) * (page / 2)
		x -= v.scroll.X - firstCol*cw
	}
	for _, r := range rows {
		img := v.row(r.line, r.segment, firstCol, page)
		v.paintImage(gtx, img, image.Pt(x+v.hang(r.line, r.segment)*cw, r.y), code)
	}
	v.paintWidgets(gtx, f, rows, code)
	v.paintBlocks(gtx, blocks, code)
	// The gutter is painted over the code, so a row scrolled sideways slides
	// under it instead of showing through.
	paint.FillShape(gtx.Ops, v.Theme.GutterBackground, clip.Rect(image.Rect(0, 0, g.gutterW, size.Y)).Op())
	v.paintGutterDecorations(gtx, rows, g.gutterW, ch)
	covered := v.coveredLabels(rows)
	for _, r := range rows {
		if r.segment > 0 || covered[r.line] {
			continue
		}
		v.paintGutterLabel(gtx, r.line, r.y, g, cw)
		v.paintSign(gtx, r.line, r.y, g, cw)
	}
	v.paintGutterWidgets(gtx, f, rows)
	if v.pick != nil {
		defer clip.Rect(image.Rect(0, 0, g.gutterW, size.Y)).Push(gtx.Ops).Pop()
		pointer.CursorPointer.Add(gtx.Ops)
	}
}

// pageStep is the granularity of an unwrapped page, in columns: a view
// resized by a few cells keeps its page, and its rows, until it crosses one.
const pageStep = 64

// pageCols is how many columns an unwrapped row image holds: at least two
// screens, so scrolling sideways redraws a row only when it crosses half a
// page, rounded up to pageStep.
func pageCols(cols int) int {
	return (2*cols + pageStep - 1) / pageStep * pageStep
}

// paintImage draws img at at, clipped to the area it may show in.
func (v *View) paintImage(gtx layout.Context, img *rowImage, at image.Point, area image.Rectangle) {
	if img.size.X == 0 {
		return
	}
	defer clip.Rect(area).Push(gtx.Ops).Pop()
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer clip.Rect(image.Rectangle{Max: img.size}).Push(gtx.Ops).Pop()
	img.op.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func (v *View) paintGutterLabel(gtx layout.Context, line, y int, g geometry, cw int) {
	k := gutterKey{line, v.gutterText(line)}
	img, ok := v.gutter[k]
	if !ok {
		img = v.compose(textCells(k.text), nil)
		v.gutter[k] = img
	}
	img.used = v.frameNo
	at := image.Pt(g.gutterW-(1+v.signWidth())*cw-img.size.X, y)
	v.paintImage(gtx, img, at, image.Rect(0, y, g.gutterW, y+img.size.Y))
}

// row returns the image of one visual row: a wrapped segment of line, or, for
// an unwrapped view, cols cells from firstCol.
func (v *View) row(line, segment, firstCol, cols int) *rowImage {
	if segment >= len(v.wraps[line]) {
		return &rowImage{}
	}
	l, cellTags := v.doc.lines[line], v.doc.tags[line]
	from, to := firstCol, firstCol+cols
	if v.Wrap {
		from, to = v.wraps[line][segment], len(l)
		if next := segment + 1; next < len(v.wraps[line]) {
			to = v.wraps[line][next]
		}
	}
	from, to = min(from, len(l)), min(to, len(l))
	k := rowKey{line: line, segment: segment, col: from, span: to - from}
	if img, ok := v.rows[k]; ok {
		img.used = v.frameNo
		return img
	}
	img := v.composeRow(line, l[from:to], cellTags[from:to])
	img.used = v.frameNo
	v.rows[k] = img
	return img
}

// composeRow is compose for the cells of line, which a conflict's marker
// writes in one color. The line decides it, and new content drops the rows.
func (v *View) composeRow(line int, cells []rune, cellTags []*lezer.TagSet) *rowImage {
	c, ok := v.markerColor(line)
	if !ok || len(cells) == 0 {
		return v.compose(cells, cellTags)
	}
	dst := v.rasterizeStyled(cells, func(int) TagStyle { return TagStyle{Color: c} })
	return &rowImage{op: v.imageOp(dst), size: dst.Bounds().Size()}
}

// compose rasterizes cells into a transparent row image, styled by their
// tags; nil tags draws them in the gutter's color. A wide character is
// drawn from its first cell across both, and from the cell before the image
// when the image starts at its second half.
func (v *View) compose(cells []rune, cellTags []*lezer.TagSet) *rowImage {
	if len(cells) == 0 {
		return &rowImage{}
	}
	dst := v.rasterize(cells, cellTags)
	return &rowImage{op: v.imageOp(dst), size: dst.Bounds().Size()}
}

func (v *View) imageOp(src image.Image) paint.ImageOp {
	o := paint.NewImageOp(src)
	if !v.Scaled {
		// the default, linear, has Gio make mipmaps of every image
		o.Filter = paint.FilterNearest
	}
	return o
}

func (v *View) rasterize(cells []rune, cellTags []*lezer.TagSet) *image.RGBA {
	return v.rasterizeStyled(cells, func(i int) TagStyle {
		if cellTags == nil {
			return TagStyle{Color: v.Theme.GutterForeground}
		}
		return v.Theme.Highlight.style(cellTags[i], v.Theme.Foreground)
	})
}

// rasterizeStyled draws cells into a transparent image a row high, cell i
// in styleOf(i).
func (v *View) rasterizeStyled(cells []rune, styleOf func(i int) TagStyle) *image.RGBA {
	cw, ch := v.r.CellW(), v.r.CellH()
	dst := image.NewRGBA(image.Rect(0, 0, len(cells)*cw, ch))
	for i, c := range cells {
		x := i * cw
		style := styleOf(i)
		v.decorate(dst, x, style)
		if isTail(c) {
			if i > 0 {
				continue
			}
			c, x = charAt(c), -cw
		}
		if c == ' ' {
			continue
		}
		m := v.r.Mask(glyphs.Key{R: c, Bold: style.Bold, Italic: style.Italic})
		if m.Img == nil {
			continue
		}
		at := m.Img.Bounds().Add(m.Off).Add(image.Pt(x, 0))
		draw.DrawMask(dst, at, image.NewUniform(style.Color), image.Point{}, m.Img, image.Point{}, draw.Over)
	}
	return dst
}

// decorate draws style's underline and line-through across the cell at x,
// spaces included, as CSS text-decoration runs under a span's spaces.
func (v *View) decorate(dst *image.RGBA, x int, style TagStyle) {
	var rules []glyphs.Rule
	if style.Underline {
		rules = append(rules, v.r.Underline())
	}
	if style.Strikethrough {
		rules = append(rules, v.r.Strikethrough())
	}
	for _, r := range rules {
		line := image.Rect(x, r.Y, x+v.r.CellW(), r.Y+r.Thickness)
		draw.Draw(dst, line, image.NewUniform(style.Color), image.Point{}, draw.Over)
	}
}

// evict drops the row images the last frame did not draw, so memory follows
// the viewport rather than everything ever scrolled past.
func (v *View) evict() {
	for k, img := range v.rows {
		if img.used != v.frameNo {
			delete(v.rows, k)
		}
	}
	for k, img := range v.gutter {
		if img.used != v.frameNo {
			delete(v.gutter, k)
		}
	}
	for k, img := range v.hatches {
		if img.used != v.frameNo {
			delete(v.hatches, k)
		}
	}
	// Popups are painted after the rows, past this eviction: a span the
	// last frame drew is kept.
	for k, img := range v.spans {
		if img.used+1 < v.frameNo {
			delete(v.spans, k)
		}
	}
}
