package godemirror

import (
	"image/color"

	"github.com/lichdotdev/godemirror/tags"
)

// Theme is the view's palette. Selection may be translucent, as may the
// colors of a LineDecoration: they are mixed over Background in sRGB, the way
// a browser mixes CSS colors. The other colors are painted as they are and
// should be opaque, since Gio blends alpha in linear light.
type Theme struct {
	// Background fills the code area.
	Background color.NRGBA
	// Selection fills the selected cells.
	Selection color.NRGBA
	// Cursor draws an Editor's caret.
	Cursor color.NRGBA
	// Border divides the two sides of a Split.
	Border color.NRGBA
	// GutterBackground fills the gutter, and GutterForeground draws the line
	// numbers or Content.Labels in it.
	GutterBackground color.NRGBA
	GutterForeground color.NRGBA
	// Foreground is the code's color where Highlight gives it none, as the
	// color of CodeMirror's editor theme is.
	Foreground color.NRGBA
	// Highlight styles the code by its highlighting tags; nil draws it all in
	// Foreground.
	Highlight *HighlightStyle
	// SearchMatch tints every match of the search (SetSearch), and
	// SearchCurrent the one that is selected, the current match. Like
	// Selection they may be translucent: they are mixed over the line's
	// background in sRGB. Zero highlights nothing.
	SearchMatch, SearchCurrent color.NRGBA
	// Diff colors a DiffView's changes and the rows around them.
	Diff DiffColors
	// Diagnostics colors an Editor's diagnostics, their wavy underline and
	// their dot in the gutter, by severity.
	Diagnostics DiagnosticColors
	// Popup draws the boxes an Editor shows over its text: a diagnostic's
	// message, a hover, the completions.
	Popup PopupColors
	// Occurrence tints the references an Editor's References found in its
	// document, as CodeMirror's selectionMatch tints a selection's
	// matches. Like Selection it may be translucent.
	Occurrence color.NRGBA
}

// DiagnosticColors are the colors of a diagnostic of each severity.
type DiagnosticColors struct {
	Error, Warning, Info, Hint color.NRGBA
}

// PopupColors are how an Editor's popups are drawn: a box of Background
// edged with Border, text in Foreground, and what is secondary (a
// diagnostic's source, a completion's detail, a hover's documentation) in
// Muted. The chosen completion is filled with Selected and drawn in
// SelectedForeground.
type PopupColors struct {
	Background, Border, Foreground, Muted color.NRGBA
	Selected, SelectedForeground          color.NRGBA
}

// DiffColors are the colors of a diff. Like a LineDecoration's, each may be
// translucent and is mixed over the theme's background.
type DiffColors struct {
	Added, Deleted ChangeColors
	// Conflict draws the rows of a merge conflict (DiffOptions.Conflicts);
	// its Changed is not used. A zero Conflict draws them as Added.
	Conflict ChangeColors
	// Separator rules the row standing for lines a diff leaves out, when it
	// offers nothing to expand them with.
	Separator color.NRGBA
	// Filler hatches the row that, in a split diff, stands for a line only the
	// other side has.
	Filler color.NRGBA
	// AffordanceHover is the background of the default expand and revert
	// affordances under the pointer. Their text takes GutterForeground.
	AffordanceHover color.NRGBA
}

// ChangeColors are how an added or a deleted line is drawn: its Background,
// and HoverBackground while the pointer is over its chunk; its gutter cell's
// GutterBackground, and a Strip down that cell's left edge. Changed tints the
// words that changed within the line (DiffOptions.HighlightChanges), over its
// background. Accent is the change's own color as text: its sign
// (DiffOptions.Signs) and a conflict's marker lines. A zero Accent takes
// Strip.
type ChangeColors struct {
	Background, HoverBackground, GutterBackground, Strip, Changed, Accent color.NRGBA
}

// The emerald and red of the diff colors, at the percentages a CSS
// color-mix gives them as alpha. ChangeColors.Changed has no CSS to come
// from (the web diff these colors are from has no intra-line highlight): it
// is a step deeper than the hover tint, picked by eye on the demo.
var (
	emerald400 = color.NRGBA{R: 0x00, G: 0xd4, B: 0x92, A: 0xff}
	emerald700 = color.NRGBA{R: 0x00, G: 0x7a, B: 0x55, A: 0xff}
	red600     = color.NRGBA{R: 0xe7, G: 0x00, B: 0x0b, A: 0xff}
	emerald500 = color.NRGBA{R: 0x00, G: 0xbc, B: 0x7d, A: 0xff}
	red400     = color.NRGBA{R: 0xff, G: 0x64, B: 0x67, A: 0xff}
	red500     = color.NRGBA{R: 0xfb, G: 0x2c, B: 0x36, A: 0xff}
)

// The yellow and the orange of the search colors, after CodeMirror's: a
// yellowish tint for the matches and a stronger one for the selected match.
// The percentages have no CSS to come from; they were picked by eye on the
// demo (-search), so that code reads on both themes.
var (
	amber400  = color.NRGBA{R: 0xfb, G: 0xbf, B: 0x24, A: 0xff}
	orange500 = color.NRGBA{R: 0xf9, G: 0x73, B: 0x16, A: 0xff}
)

func percent(c color.NRGBA, p int) color.NRGBA {
	c.A = uint8(255 * p / 100)
	return c
}

// The blue and the amber of the diagnostics, and the zinc of the popups,
// from the same oklch palette as the rest.
var (
	amber500 = rgb(0xfe9a00)
	amber700 = rgb(0xbb4d00)
	blue400  = rgb(0x51a2ff)
	blue600  = rgb(0x155dfc)
	amber600 = rgb(0xe17100)
	zinc800  = rgb(0x27272a)
	zinc900  = rgb(0x18181b)
)

// DarkTheme is the palette a new View starts with: zinc greys under an oklch
// syntax palette, converted to sRGB. A theme of your own starts as a copy of
// DarkTheme or LightTheme with the fields you want changed.
var DarkTheme = Theme{
	Background:       rgb(0x09090b),
	Border:           over(color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 26}, rgb(0x09090b)),
	Selection:        color.NRGBA{R: 0x3b, G: 0x82, B: 0xf6, A: 90},
	Cursor:           rgb(0xfafafa),
	SearchMatch:      percent(amber400, 30),
	SearchCurrent:    percent(orange500, 60),
	GutterBackground: rgb(0x09090b),
	GutterForeground: rgb(0x9f9fa9),
	Foreground:       rgb(0xfafafa),
	Highlight: zincHighlight(zincColors{
		keyword: rgb(0xc396f5), str: rgb(0x82cb92), comment: rgb(0x9f9fa9), literal: rgb(0xeca760),
		typeName: rgb(0x71d0d5), property: rgb(0x82b1ed), definition: rgb(0x82b1ed),
		punctuation: rgb(0x9f9fa9), invalid: rgb(0xff6467),
	}),
	Diff: DiffColors{
		Added: ChangeColors{
			Background: percent(emerald400, 14), HoverBackground: percent(emerald500, 20),
			GutterBackground: percent(emerald500, 18), Strip: emerald500,
			Changed: percent(emerald400, 30), Accent: emerald400,
		},
		Deleted: ChangeColors{
			Background: percent(red400, 12), HoverBackground: percent(red500, 17),
			GutterBackground: percent(red500, 15), Strip: red500,
			Changed: percent(red400, 30), Accent: red400,
		},
		Conflict: ChangeColors{
			Background: percent(amber400, 12), HoverBackground: percent(amber500, 18),
			GutterBackground: percent(amber500, 16), Strip: amber500, Accent: amber400,
		},
		Separator:       percent(rgb(0xffffff), 10),
		Filler:          percent(rgb(0xffffff), 7),
		AffordanceHover: zinc800,
	},
	Diagnostics: DiagnosticColors{Error: red400, Warning: amber400, Info: blue400, Hint: rgb(0x9f9fa9)},
	Occurrence:  percent(blue400, 22),
	Popup: PopupColors{
		Background: zinc900, Border: over(percent(rgb(0xffffff), 10), zinc900),
		Foreground: rgb(0xfafafa), Muted: rgb(0x9f9fa9),
		Selected: zinc800, SelectedForeground: rgb(0xfafafa),
	},
}

// LightTheme is DarkTheme's light counterpart, from the same oklch palette.
// Its selection is DarkTheme's blue.
var LightTheme = Theme{
	Background:       rgb(0xebebed),
	Border:           rgb(0xdadadd),
	Selection:        color.NRGBA{R: 0x3b, G: 0x82, B: 0xf6, A: 90},
	Cursor:           rgb(0x18181b),
	SearchMatch:      percent(amber400, 55),
	SearchCurrent:    percent(orange500, 60),
	GutterBackground: rgb(0xebebed),
	GutterForeground: rgb(0x64636e),
	Foreground:       rgb(0x18181b),
	Highlight: zincHighlight(zincColors{
		keyword: rgb(0x6c329f), str: rgb(0x206b38), comment: rgb(0x64636e), literal: rgb(0x9d5300),
		typeName: rgb(0x006e74), property: rgb(0x17559b), definition: rgb(0x17559b),
		punctuation: rgb(0x64636e), invalid: rgb(0xe7000b),
	}),
	Diff: DiffColors{
		Added: ChangeColors{
			Background: percent(emerald500, 12), HoverBackground: percent(emerald500, 20),
			GutterBackground: percent(emerald500, 18), Strip: emerald500,
			Changed: percent(emerald500, 25), Accent: emerald700,
		},
		Deleted: ChangeColors{
			Background: percent(red500, 10), HoverBackground: percent(red500, 17),
			GutterBackground: percent(red500, 15), Strip: red500,
			Changed: percent(red500, 22), Accent: red600,
		},
		Conflict: ChangeColors{
			Background: percent(amber400, 20), HoverBackground: percent(amber400, 32),
			GutterBackground: percent(amber400, 28), Strip: amber600, Accent: amber700,
		},
		Separator:       rgb(0xdadadd),
		Filler:          percent(rgb(0x18181b), 7),
		AffordanceHover: rgb(0xdedee0),
	},
	Diagnostics: DiagnosticColors{Error: rgb(0xe7000b), Warning: amber600, Info: blue600, Hint: rgb(0x64636e)},
	Occurrence:  percent(blue600, 15),
	Popup: PopupColors{
		Background: rgb(0xfafafa), Border: rgb(0xdadadd),
		Foreground: zinc900, Muted: rgb(0x64636e),
		Selected: rgb(0xdedee0), SelectedForeground: zinc900,
	},
}

// zincColors are the syntax colors of DarkTheme and LightTheme, one per role
// a syntax palette usually tells apart.
type zincColors struct {
	keyword, str, comment, literal, typeName, property, definition, punctuation, invalid color.NRGBA
}

// zincHighlight lays c over the tags in the groups of CodeMirror's
// classHighlighter, with processing instructions under the comment color so
// a preprocessor directive reads as it does in most editors. A builtin value
// takes the type color, as standard(typeName) and standard(className) do by
// falling back, and a parameter's declaration is italic.
func zincHighlight(c zincColors) *HighlightStyle {
	return NewHighlightStyle(
		TagStyle{Tags: []*tags.Tag{tags.Keyword}, Color: c.keyword},
		TagStyle{Tags: []*tags.Tag{tags.String, tags.Regexp, tags.Escape, tags.Special(tags.String)}, Color: c.str},
		TagStyle{Tags: []*tags.Tag{tags.Comment, tags.ProcessingInstruction}, Color: c.comment, Italic: true},
		TagStyle{Tags: []*tags.Tag{tags.Literal, tags.Number, tags.Bool, tags.Null, tags.Atom}, Color: c.literal},
		TagStyle{Tags: []*tags.Tag{tags.TypeName, tags.ClassName, tags.Namespace, tags.Standard(tags.VariableName)}, Color: c.typeName},
		TagStyle{Tags: []*tags.Tag{tags.PropertyName, tags.TagName}, Color: c.property},
		TagStyle{Tags: []*tags.Tag{tags.Function(tags.VariableName)}, Color: c.definition},
		TagStyle{Tags: []*tags.Tag{tags.Definition(tags.Local(tags.VariableName))}, Italic: true},
		TagStyle{Tags: []*tags.Tag{tags.Punctuation, tags.Operator, tags.OperatorKeyword}, Color: c.punctuation},
		TagStyle{Tags: []*tags.Tag{tags.Invalid}, Color: c.invalid},
		TagStyle{Tags: []*tags.Tag{tags.Strong, tags.Heading}, Bold: true},
		TagStyle{Tags: []*tags.Tag{tags.Emphasis}, Italic: true},
		TagStyle{Tags: []*tags.Tag{tags.Link}, Underline: true},
		TagStyle{Tags: []*tags.Tag{tags.Strikethrough}, Strikethrough: true},
	)
}

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}
