package server_test

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type declaration struct{ name, value string }

// palette is the epic's one list of colour variables: night, then day; the stylesheet holds day on :root and night in the dark media query.
var palette = []struct{ name, night, day string }{
	{"--board-ground", "#3f3f3f", "#eeeeee"},
	{"--card-ground", "#3f3f3f", "#f6f6f4"},
	{"--ink", "#dcdccc", "#111111"},
	{"--ink-muted", "#9f9f8f", "#6b6b66"},
	{"--rule", "#5f5f5f", "#d8d8d4"},
	{"--focused-ground", "#4f4f4f", "#fff1a6"},
	{"--focused-ink", "#f0dfaf", "#111111"},
	{"--focused-muted", "#c3bf9f", "#4a4a3a"},
	{"--focused-line", "#f0dfaf", "#111111"},
	{"--typing-card-line", "#6f6f6f", "#b8b8b2"},
	{"--typing-field-line", "#f0dfaf", "#111111"},
	{"--field-ground", "#3f3f3f", "#f6f6f4"},
	{"--picked-ground", "#8cd0d3", "#111111"},
	{"--picked-ink", "#2b2b2b", "#f6f6f4"},
	{"--answered-label", "#7f9f7f", "#6b6b66"},
	{"--parked-ink", "#9f9f8f", "#6b6b66"},
	{"--active-bar", "#f0dfaf", "#111111"},
	{"--inactive-bar", "#5f5f5f", "#d8d8d4"},
	{"--send-ground", "#dcdccc", "#111111"},
	{"--send-ink", "#3f3f3f", "#eeeeee"},
	{"--disabled-ink", "#9f9f8f", "#6b6b66"},
	{"--error-ink", "#cc9393", "#c0281c"},
	{"--code-ground", "#3f3f3f", "#3f3f3f"},
	{"--code-marked", "#2b2b2b", "#2b2b2b"},
	{"--code-ink", "#dcdccc", "#dcdccc"},
	{"--code-keyword", "#f0dfaf", "#f0dfaf"},
	{"--code-string", "#cc9393", "#cc9393"},
	{"--code-comment", "#7f9f7f", "#7f9f7f"},
	{"--code-number", "#8cd0d3", "#8cd0d3"},
	{"--code-function", "#efef8f", "#efef8f"},
	{"--code-type", "#7cb8bb", "#7cb8bb"},
	{"--code-builtin", "#93e0e3", "#93e0e3"},
	{"--code-constant", "#dca3a3", "#dca3a3"},
	{"--code-operator", "#f0efd0", "#f0efd0"},
}

var (
	nightBlock = regexp.MustCompile(`(?s)@media\s*\(prefers-color-scheme:\s*dark\)\s*\{\s*:root\s*\{([^}]*)\}\s*\}`)
	dayBlock   = regexp.MustCompile(`(?s):root\s*\{([^}]*)\}`)
	mediaBlock = regexp.MustCompile(`(?s)@media[^{]*\{(?:[^{}]*\{[^{}]*\}\s*)*\}`)
	lightQuery = regexp.MustCompile(`prefers-color-scheme:\s*light`)
	varLine    = regexp.MustCompile(`(--[a-z-]+)\s*:\s*([^;]+);`)
	colourLit  = regexp.MustCompile(`(?i)#[0-9a-f]{3,8}\b|rgba?\(|hsla?\(`)
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	ruleBlock  = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	colourDecl = regexp.MustCompile(`(?:^|[;\s])color\s*:\s*([^;]+);`)

	fieldSizingFallback = regexp.MustCompile(`@supports not \(field-sizing:\s*content\)\s*\{((?:[^{}]*\{[^{}]*\}\s*)*)\}`)
)

func (e *env) get(path string) (reply, http.Header) {
	e.t.Helper()
	res, err := e.srv.Client().Get(e.srv.URL + path)
	require.NoError(e.t, err, "expected GET %s to be answered", path)
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	require.NoError(e.t, err, "expected the body of %s to be read", path)
	return reply{status: res.StatusCode, body: string(b)}, res.Header
}

// declarationsIn lists the variables declared in the first block re matches, or none.
func declarationsIn(re *regexp.Regexp, css string) []declaration {
	var out []declaration
	m := re.FindStringSubmatch(css)
	if m == nil {
		return out
	}
	for _, m := range varLine.FindAllStringSubmatch(m[1], -1) {
		out = append(out, declaration{m[1], strings.ToLower(strings.TrimSpace(m[2]))})
	}
	return out
}

// nightPalette is the declarations of the palette with their night values.
func nightPalette() []declaration {
	out := []declaration{}
	for _, p := range palette {
		out = append(out, declaration{p.name, p.night})
	}
	return out
}

// dayPalette is the declarations of the palette with their day values.
func dayPalette() []declaration {
	out := []declaration{}
	for _, p := range palette {
		out = append(out, declaration{p.name, p.day})
	}
	return out
}

func TestServer_the_style_guide_shell_starts_elm_with_the_style_guide_view_and_links_the_stylesheet(t *testing.T) {
	e := fresh(t)

	got, header := e.get("/_internal/style-guide/")

	require.Equal(t, []any{200, "text/html; charset=utf-8", true, true}, []any{
		got.status,
		header.Get("Content-Type"),
		strings.Contains(got.body, `view: "style-guide"`),
		strings.Contains(got.body, `<link rel="stylesheet" href="/style.css">`),
	}, "expected status, content type, the style-guide view flag and the stylesheet link")
}

func TestServer_the_board_shell_passes_the_board_view_and_links_the_stylesheet(t *testing.T) {
	e := fresh(t)

	got := e.do("GET", "/", "", "")

	require.Equal(t, []bool{true, true}, []bool{
		strings.Contains(got.body, `view: "board"`),
		strings.Contains(got.body, `<link rel="stylesheet" href="/style.css">`),
	}, "expected the board view flag and the stylesheet link")
}

// The browser tests open a phone alone, so only the text of the query shows that
// a computer is not taken for one.
func TestServer_the_board_shell_tells_the_page_it_is_on_a_phone_unless_it_has_a_mouse(t *testing.T) {
	e := fresh(t)

	got := e.do("GET", "/", "", "")

	require.Contains(t, got.body,
		`touch: matchMedia("not ((hover: hover) and (pointer: fine))").matches}`,
		"expected the touch flag read from the stylesheet's touch query")
}

func TestServer_both_shells_carry_the_viewport_tag(t *testing.T) {
	e := fresh(t)
	tests := []struct {
		name, path string
	}{
		{"the board shell", "/"},
		{"the style-guide shell", "/_internal/style-guide/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := e.do("GET", tt.path, "", "")

			require.Equal(t, []any{200, true}, []any{
				got.status,
				strings.Contains(got.body, `<meta name="viewport" content="width=device-width, initial-scale=1">`),
			}, "expected status and the viewport tag of "+tt.path)
		})
	}
}

func TestServer_answers_a_path_below_the_style_guide_with_404(t *testing.T) {
	e := fresh(t)

	got := e.do("GET", "/_internal/style-guide/x", "", "")

	require.Equal(t, 404, got.status, "expected the guide's route matches only its own path")
}

func TestServer_refuses_the_style_guide_with_a_foreign_host_with_403(t *testing.T) {
	e := fresh(t)

	got := e.exec(request{method: "GET", path: "/_internal/style-guide/", host: "attacker.example"})

	require.Equal(t, 403, got.status, "expected the guide refused on a foreign host")
}

func TestServer_serves_the_stylesheet_as_text_css(t *testing.T) {
	e := fresh(t)

	got, header := e.get("/style.css")

	require.Equal(t, []any{200, "text/css; charset=utf-8"}, []any{got.status, header.Get("Content-Type")}, "expected status and content type of the stylesheet")
}

func TestServer_the_stylesheet_declares_every_palette_variable_with_its_night_values_in_the_dark_media_query(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")
	want := nightPalette()

	got := declarationsIn(nightBlock, css.body)

	require.Equal(t, want, got, "expected the 34 variables in the epic's order with their night values")
}

func TestServer_the_stylesheet_declares_every_palette_variable_with_its_day_values_on_root(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")
	want := dayPalette()

	got := declarationsIn(dayBlock, mediaBlock.ReplaceAllString(css.body, ""))

	require.Equal(t, want, got, "expected the 34 variables in the epic's order with their day values on a :root outside every @media block")
}

func TestServer_the_stylesheet_has_no_light_colour_scheme_query(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")

	got := lightQuery.FindAllString(css.body, -1)

	require.Equal(t, []string(nil), got, "expected no light query: day values live on :root, not in a prefers-color-scheme: light query")
}

func TestServer_the_stylesheet_holds_no_colour_literal_outside_the_palette_blocks(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")
	rest := dayBlock.ReplaceAllString(nightBlock.ReplaceAllString(css.body, ""), "")

	got := colourLit.FindAllString(rest, -1)

	require.Equal(t, []any{200, []string(nil)}, []any{css.status, got}, "expected a served stylesheet with no colour literal outside the two palette blocks")
}

// outsideReferences lists what in css could fetch something from outside.
func outsideReferences(css string) []string {
	var found []string
	for _, banned := range []string{"url(", "@import", "@font-face", "http"} {
		if strings.Contains(css, banned) {
			found = append(found, banned)
		}
	}
	return found
}

func TestServer_the_stylesheet_is_offline_and_uses_the_system_font(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")

	found := outsideReferences(css.body)

	require.Equal(t, []any{[]string(nil), true}, []any{found, strings.Contains(css.body, "font-family: system-ui, sans-serif")}, "expected no outside reference and the system font stack")
}

// parkedInkSelectors lists the selectors, across all rules, that set color to var(--parked-ink).
func parkedInkSelectors(css string) []string {
	var out []string
	for _, rule := range ruleBlock.FindAllStringSubmatch(css, -1) {
		m := colourDecl.FindStringSubmatch(rule[2])
		if m == nil || strings.TrimSpace(m[1]) != "var(--parked-ink)" {
			continue
		}
		for sel := range strings.SplitSeq(rule[1], ",") {
			out = append(out, strings.Join(strings.Fields(sel), " "))
		}
	}
	return out
}

// parkedInkCoverage holds each selector painted with the parked ink, and, for
// one inside a parked card, "parked " and what follows the card's state.
func parkedInkCoverage(css string) map[string]bool {
	parked := regexp.MustCompile(`\[data-state="parked"\][^,]*`)
	covered := map[string]bool{}
	for _, sel := range parkedInkSelectors(css) {
		covered[sel] = true
		if loc := parked.FindString(sel); loc != "" {
			covered["parked "+strings.TrimSpace(loc[len(`[data-state="parked"]`):])] = true
		}
	}
	return covered
}

func TestServer_the_stylesheet_paints_a_parked_cards_question_why_position_and_suggested_label_with_the_parked_ink(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")

	covered := parkedInkCoverage(css.body)

	got := []bool{covered[".question-parked"], covered["parked .why"], covered["parked .position"], covered[`parked .why[data-part="suggestion"] > strong:first-child`]}

	require.Equal(t, []bool{true, true, true, true}, got, "expected parked-ink on the struck question, on .why, on .position and on the suggested label inside a parked card")
}

// declaredFor returns the value each rule sets for property on selector,
// whichever rule in a selector list names it.
func declaredFor(css, selector, property string) []string {
	var out []string
	css = cssComment.ReplaceAllString(css, "")
	decl := regexp.MustCompile(`(?:^|[;\s])` + regexp.QuoteMeta(property) + `\s*:\s*([^;]+);`)
	for _, rule := range ruleBlock.FindAllStringSubmatch(css, -1) {
		m := decl.FindStringSubmatch(rule[2])
		if m == nil {
			continue
		}
		for sel := range strings.SplitSeq(rule[1], ",") {
			if strings.Join(strings.Fields(sel), " ") == selector {
				out = append(out, strings.TrimSpace(m[1]))
			}
		}
	}
	return out
}

func TestServer_the_stylesheet_paints_the_suggested_label_the_quoted_answer_and_the_focused_and_typing_cards_from_their_variables(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")
	tests := []struct {
		selector, property, want string
	}{
		{`.why[data-part="suggestion"] > strong:first-child`, "color", "var(--ink)"},
		{`.card[data-place="focused"] .why[data-part="suggestion"] > strong:first-child`, "color", "var(--focused-ink)"},
		{`[data-part="follows-answer"]`, "color", "var(--ink)"},
		{`.card[data-state="parked"] [data-part="follows-answer"]`, "color", "var(--parked-ink)"},
		{`.card[data-place="focused"] [data-part="follows-answer"]`, "color", "var(--focused-ink)"},
		{`.card[data-place="focused"]`, "background", "var(--focused-ground)"},
		{`.card[data-place="focused"]`, "color", "var(--focused-ink)"},
		{`.card[data-place="focused"]`, "outline", "2px solid var(--focused-line)"},
		{`.card[data-place="focused"] .why`, "color", "var(--focused-muted)"},
		{`.card[data-place="focused"] .position`, "color", "var(--focused-muted)"},
		{`.card[data-place="typing"]`, "background", "var(--card-ground)"},
		{`.card[data-place="typing"]`, "outline", "1px solid var(--typing-card-line)"},
		{`.card[data-place="typing"] input`, "outline", "2px solid var(--typing-field-line)"},
	}

	for _, tt := range tests {
		t.Run(tt.selector+" "+tt.property, func(t *testing.T) {
			got := declaredFor(css.body, tt.selector, tt.property)

			require.Equal(t, []string{tt.want}, got, "expected "+tt.selector+" sets "+tt.property)
		})
	}
}

// selectorsNaming lists the selectors, across all rules, that contain part.
func selectorsNaming(css, part string) []string {
	var out []string
	css = cssComment.ReplaceAllString(css, "")
	for _, rule := range ruleBlock.FindAllStringSubmatch(css, -1) {
		for sel := range strings.SplitSeq(rule[1], ",") {
			if strings.Contains(sel, part) {
				out = append(out, strings.Join(strings.Fields(sel), " "))
			}
		}
	}
	return out
}

func TestServer_the_stylesheet_paints_nothing_on_a_start_here_card(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")

	got := selectorsNaming(css.body, "start here")

	require.Equal(t, []any{200, []string(nil)}, []any{css.status, got}, "expected a served stylesheet with no rule for a start here card, which looks as any open card but for its tag")
}

func TestServer_the_stylesheet_wraps_a_quoted_ask_and_keeps_its_line_breaks(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")
	tests := []struct {
		selector, property, want string
	}{
		{`[data-part="follows-question"]`, "white-space", "pre-wrap"},
		{`[data-part="follows-question"]`, "overflow-wrap", "anywhere"},
		{`[data-part="follows-answer"]`, "white-space", "pre-wrap"},
		{`[data-part="follows-answer"]`, "overflow-wrap", "anywhere"},
	}

	for _, tt := range tests {
		t.Run(tt.selector+" "+tt.property, func(t *testing.T) {
			got := declaredFor(css.body, tt.selector, tt.property)

			require.Equal(t, []string{tt.want}, got, "expected "+tt.selector+" sets "+tt.property)
		})
	}
}

func TestServer_the_stylesheet_draws_a_quoted_answer_in_regular_weight(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")

	got := declaredFor(css.body, `[data-part="follows-answer"]`, "font-weight")

	require.Empty(t, got, "expected no font-weight on the quoted answer")
}

// The browser tests run one that supports field-sizing, so only the text of the
// fallback can be checked; flex 1 1 auto is what gives the field flex-grow 1.
func TestServer_the_stylesheet_sizes_the_answer_field_where_field_sizing_is_missing(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")
	fallback := fieldSizingFallback.FindString(css.body)
	fallback = fieldSizingFallback.ReplaceAllString(fallback, "$1")
	tests := []struct {
		property, want string
	}{
		{"width", "100%"},
		{"flex", "1 1 auto"},
		{"min-height", "calc(4 * 1.4em)"},
	}

	for _, tt := range tests {
		t.Run(tt.property, func(t *testing.T) {
			got := declaredFor(fallback, ".card textarea", tt.property)

			require.Equal(t, []string{tt.want}, got, "expected the fallback's .card textarea sets "+tt.property)
		})
	}
}
