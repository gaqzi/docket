package server_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// colourOffence is a declaration that paints a colour the palette does not hold.
type colourOffence struct{ selector, property, value string }

type cssUse struct{ selector, property string }

// allowedTransparent is every deliberate transparent in the stylesheet, one entry a use; a new one is a choice made here.
var allowedTransparent = []cssUse{
	{`.card button, .card input, .card textarea`, "background"},
	{`.report-box [data-part="file"], .report-box [data-part="cancel"], .unsent-reports button`, "background"},
	{`.send button[disabled]`, "background"},
	{`.spinner`, "border-right-color"},
	{`[data-piece="tabs"] a`, "border-bottom"},
	{`.start-box button`, "background"},
	{`[data-part="session-mark"] > [data-part="successor"]`, "background"},
	{`.reload-bar button, .sync-line button`, "background"},
	{`body:has(> div > .bead-panel)`, "-webkit-tap-highlight-color"},
	{`.key-list [data-part="close"]`, "background"},
	{`.lost-thread-cover`, "background"},
	{`.guide-flow .lost-thread-cover`, "background"},
	{`.bead-panel [data-part="close"]`, "background"},
	{`.file-panel [data-part="close"]`, "background"},
	{`.report-list [data-part="close"]`, "background"},
	{`[data-piece="stack"] > [data-part="remove"], [data-piece="stack"] > [data-part="remove-question"] button`, "background"},
}

var (
	// cssLexeme cuts css into comments, quoted strings, block punctuation and the text between them.
	cssLexeme = regexp.MustCompile(`(?s)/\*.*?\*/|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[{};]|[^{};"'/]+|.`)
	cssString = regexp.MustCompile(`(?s)"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`)
	cssWord   = regexp.MustCompile(`[-\w]+`)
	darkQuery = regexp.MustCompile(`^@media\s*\(prefers-color-scheme:\s*dark\)$`)
)

// namedColours is CSS's list of named colours.
var namedColours = strings.Fields(`aliceblue antiquewhite aqua aquamarine azure beige bisque black
	blanchedalmond blue blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue
	cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki
	darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen darkslateblue
	darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue
	firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow
	grey honeydew hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon
	lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey lightpink
	lightsalmon lightseagreen lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime
	limegreen linen magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen
	mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose
	moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen
	paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple rebeccapurple red
	rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue slateblue
	slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white
	whitesmoke yellow yellowgreen`)

// isOffence reports whether the value of use holds a colour that only a palette block may,
// and returns allowed less the entry it spends on each transparent it lets by.
func isOffence(use cssUse, value string, allowed []cssUse) (bool, []cssUse) {
	value = cssString.ReplaceAllString(value, "")
	if colourLit.MatchString(value) {
		return true, allowed
	}
	for _, word := range cssWord.FindAllString(strings.ToLower(value), -1) {
		if slices.Contains(namedColours, word) {
			return true, allowed
		}
		if word == "transparent" {
			i := slices.Index(allowed, use)
			if i < 0 {
				return true, allowed
			}
			allowed = slices.Delete(allowed, i, i+1)
		}
	}
	return false, allowed
}

// colourOffences lists, in source order, the declarations in css that paint a colour outside the two palette blocks.
// It walks css itself, as ruleBlock drops the declarations around a nested rule and is cut by a brace in a string, and dayBlock takes every :root for the palette.
func colourOffences(css string) []colourOffence {
	type block struct {
		prelude string
		palette bool
	}
	var (
		found      []colourOffence
		open       []block
		text       string
		night, day bool
		allowed    = slices.Clone(allowedTransparent)
	)
	inMedia := func(b block) bool { return strings.HasPrefix(b.prelude, "@media") }
	check := func() {
		property, value, ok := strings.Cut(text, ":")
		if !ok || len(open) == 0 || open[len(open)-1].palette {
			return
		}
		var selectors []string
		for _, b := range open {
			if !strings.HasPrefix(b.prelude, "@") {
				selectors = append(selectors, b.prelude)
			}
		}
		use := cssUse{strings.Join(selectors, " "), strings.TrimSpace(property)}
		var offends bool
		offends, allowed = isOffence(use, value, allowed)
		if offends {
			found = append(found, colourOffence{use.selector, use.property, strings.TrimSpace(value)})
		}
	}
	for _, lexeme := range cssLexeme.FindAllString(css, -1) {
		switch {
		case lexeme == "{":
			b := block{prelude: strings.Join(strings.Fields(text), " ")}
			if b.prelude == ":root" && !night && len(open) == 1 && darkQuery.MatchString(open[0].prelude) {
				night, b.palette = true, true
			}
			if b.prelude == ":root" && !day && !slices.ContainsFunc(open, inMedia) {
				day, b.palette = true, true
			}
			open, text = append(open, b), ""
		case lexeme == ";":
			check()
			text = ""
		case lexeme == "}":
			check()
			open, text = open[:max(len(open)-1, 0)], ""
		case strings.HasPrefix(lexeme, "/*"):
			text += " "
		default:
			text += lexeme
		}
	}
	return found
}

func TestColourOffences(t *testing.T) {
	tests := []struct {
		name, css string
		want      []colourOffence
	}{
		{"a named colour is an offence", `.a { color: red; }`, []colourOffence{{".a", "color", "red"}}},
		{"a named colour is found in any case", `.a { color: ReD; }`, []colourOffence{{".a", "color", "ReD"}}},
		{"rebeccapurple is a named colour", `.a { color: rebeccapurple; }`, []colourOffence{{".a", "color", "rebeccapurple"}}},
		{"a named colour in a shorthand", `.a { border: 1px solid navy; }`, []colourOffence{{".a", "border", "1px solid navy"}}},
		{"a named colour in a function", `.a { background: color-mix(in srgb, var(--ink) 75%, white); }`, []colourOffence{{".a", "background", "color-mix(in srgb, var(--ink) 75%, white)"}}},
		{"a named colour as a var() fallback", `.a { color: var(--ink, black); }`, []colourOffence{{".a", "color", "var(--ink, black)"}}},
		{"a last declaration with no semicolon", `.a { margin: 0; color: red }`, []colourOffence{{".a", "color", "red"}}},
		{"a rule inside @media", `@media (max-width: 800px) { .a { color: red; } }`, []colourOffence{{".a", "color", "red"}}},
		{"a rule inside @supports", `@supports not (field-sizing: content) { .a { color: red; } }`, []colourOffence{{".a", "color", "red"}}},
		{"declarations around a nested rule, and in it", `.a { color: red; & b { color: blue; } fill: green; }`, []colourOffence{{".a", "color", "red"}, {".a & b", "color", "blue"}, {".a", "fill", "green"}}},
		{"a hex literal is an offence", `.a { color: #fff; }`, []colourOffence{{".a", "color", "#fff"}}},
		{"an rgb literal is an offence", `.a { color: rgba(0, 0, 0, 0.5); }`, []colourOffence{{".a", "color", "rgba(0, 0, 0, 0.5)"}}},
		{"an hsl literal is an offence", `.a { color: hsl(0 0% 0%); }`, []colourOffence{{".a", "color", "hsl(0 0% 0%)"}}},
		{"transparent on a selector not listed", `.a { background: Transparent; }`, []colourOffence{{".a", "background", "Transparent"}}},
		{"a property not listed for a listed selector", `.spinner { border-left-color: transparent; }`, []colourOffence{{".spinner", "border-left-color", "transparent"}}},
		{"a listed property on a listed selector", `.spinner { border-right-color: transparent; }`, nil},
		{"a listed pair used again in a media query", `.spinner { border-right-color: transparent; } @media (max-width: 800px) { .spinner { border-right-color: transparent; } }`, []colourOffence{{".spinner", "border-right-color", "transparent"}}},
		{"a listed pair with two uses in one value", `.spinner { border-right-color: light-dark(transparent, transparent); }`, []colourOffence{{".spinner", "border-right-color", "light-dark(transparent, transparent)"}}},
		{"a listed selector list written over lines", ".reload-bar button,\n.sync-line  button {\n  background: transparent;\n}", nil},
		{"a named colour where transparent is listed", `.lost-thread-cover { background: color-mix(in srgb, red 75%, transparent); }`, []colourOffence{{".lost-thread-cover", "background", "color-mix(in srgb, red 75%, transparent)"}}},
		{"currentColor is allowed", `.a { border-color: currentColor; }`, nil},
		{"a property name is not a value", `.a { white-space: nowrap; }`, nil},
		{"a custom property's name is not a colour", `.a { --red: var(--ink); color: var(--red); }`, nil},
		{"a selector is not a value", `.red:not(#fff) { margin: 0; }`, nil},
		{"a comment is not a value", "/* red */ .a { margin: 0 /* transparent */; /* color: blue; */ }", nil},
		{"a quoted string is not a colour", `.a::after { content: "a \"red\" one"; font-family: 'Snow'; }`, nil},
		{"the day palette on :root is exempt", `:root { --ink: #111111; --ground: transparent; }`, nil},
		{"the night palette in the dark query is exempt", `@media (prefers-color-scheme: dark) { :root { --ink: #dcdccc; --ground: white; } }`, nil},
		{"a second :root outside every @media block is not exempt", `:root { --ink: #111; } :root { --gap: red; }`, []colourOffence{{":root", "--gap", "red"}}},
		{"a :root in another media query is not the day palette", `@media (max-width: 800px) { :root { --gap: red; } } :root { --ink: blue; }`, []colourOffence{{":root", "--gap", "red"}}},
		{"a second :root in the dark query is not exempt", `@media (prefers-color-scheme: dark) { :root { --ink: #dcdccc; } :root { --gap: red; } }`, []colourOffence{{":root", "--gap", "red"}}},
		{"a :root in a compound dark query is not the night palette", `@media (prefers-color-scheme: dark) and (max-width: 800px) { :root { --gap: red; } }`, []colourOffence{{":root", "--gap", "red"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := colourOffences(tt.css)

			require.Equal(t, tt.want, got, "expected the offences in "+tt.css)
		})
	}
}

func TestColourOffences_allows_a_listed_use_again_on_the_next_call(t *testing.T) {
	css := `.spinner { border-right-color: transparent; }`
	colourOffences(css)

	got := colourOffences(css)

	require.Nil(t, got, "expected the second call to allow the listed use")
}
