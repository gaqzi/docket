package server_test

import (
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

// codeInks are the palette's colours for the text of a coloured file.
var codeInks = []string{
	"--code-ink", "--code-keyword", "--code-string", "--code-comment", "--code-number",
	"--code-function", "--code-type", "--code-builtin", "--code-constant", "--code-operator",
}

// luminance is the WCAG relative luminance of the variable's #rrggbb colour.
func luminance(t *testing.T, palette []declaration, name string) float64 {
	t.Helper()

	i := slices.IndexFunc(palette, func(d declaration) bool { return d.name == name })
	require.GreaterOrEqual(t, i, 0, "expected the palette block to declare %s", name)
	value := palette[i].value
	require.Len(t, value, 7, "expected %s to be a #rrggbb colour, got %q", name, value)
	rgb, err := strconv.ParseUint(value[1:], 16, 32)
	require.NoError(t, err, "expected %s to be a #rrggbb colour, got %q", name, value)
	linear := func(shift int) float64 {
		c := float64(rgb>>shift&0xff) / 255
		if c <= 0.04045 {
			return c / 12.92
		}

		return math.Pow((c+0.055)/1.055, 2.4)
	}

	return 0.2126*linear(16) + 0.7152*linear(8) + 0.0722*linear(0)
}

// contrast is the WCAG contrast ratio of two variables' colours.
func contrast(t *testing.T, palette []declaration, a, b string) float64 {
	t.Helper()

	first, second := luminance(t, palette, a), luminance(t, palette, b)

	return (math.Max(first, second) + 0.05) / (math.Min(first, second) + 0.05)
}

// inksLoweredOnMarked lists the code inks with less contrast on the marked
// line's ground than on the code ground.
func inksLoweredOnMarked(t *testing.T, palette []declaration) []string {
	t.Helper()

	var out []string
	for _, ink := range codeInks {
		if contrast(t, palette, ink, "--code-marked") < contrast(t, palette, ink, "--code-ground") {
			out = append(out, ink)
		}
	}

	return out
}

func TestServer_the_marked_line_of_a_coloured_file_lowers_no_code_inks_contrast(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")
	tests := []struct {
		name    string
		palette []declaration
	}{
		{"the day scheme", declarationsIn(dayBlock, mediaBlock.ReplaceAllString(css.body, ""))},
		{"the night scheme", declarationsIn(nightBlock, css.body)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inksLoweredOnMarked(t, tt.palette)

			require.Equal(t, []string(nil), got, "expected no code ink with less contrast on --code-marked than on --code-ground")
		})
	}
}

func TestServer_the_stylesheet_paints_a_coloured_file_from_the_code_variables(t *testing.T) {
	e := fresh(t)
	css, _ := e.get("/style.css")
	tests := []struct {
		name, selector, property, want string
	}{
		{"the block has the code ground", ".file-text-coloured", "background", "var(--code-ground)"},
		{"the block's text has the code ink", ".file-text-coloured", "color", "var(--code-ink)"},
		{"the marked line has the marked ground", `.file-text-coloured [data-marked="true"]`, "background", "var(--code-marked)"},
		{"the marked line is outlined", `.file-text-coloured [data-marked="true"]`, "outline", "1px solid var(--code-keyword)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := declaredFor(css.body, tt.selector, tt.property)

			require.Equal(t, []string{tt.want}, got, "expected the "+tt.property+" of "+tt.selector)
		})
	}
}
