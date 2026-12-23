package richtext_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// bigTable is a header of 1000 columns, its delimiter and 2500 two-byte rows:
// 9002 bytes whose cost is far over the bound.
func bigTable() string {
	return strings.Repeat("|a", 1000) + "|\n" + strings.Repeat("|-", 1000) + "|\n" + strings.Repeat("a\n", 2500)
}

// pipedRun is one run of 20 lines of at most four pipes each: cost 5 x 20 = 100.
func pipedRun() string {
	return "a|a|a|a|a\n" + "-|-|-|-|-\n" + strings.Repeat("a|a|a|a|a\n", 18)
}

func TestMarkdown_FakeDelimiterAboveARealBigTableDoesNotHideIt(t *testing.T) {
	tests := []struct {
		name string
		fake string
	}{
		{"no-break space after the pipe", "-|\u00a0"},
		{"next line after the pipe", "-|\u0085"},
		{"vertical tab after the pipe", "-|\v"},
		{"em space before the pipe", "\u2003-|"},
		{"quote marker after four spaces", "    > -|"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := "x\n" + tt.fake + "\n" + bigTable()

			requirePlainAndQuick(t, src, 2*time.Second)
		})
	}
}

func TestMarkdown_SmallTableAndABlockLineAboveABigTableIsOneRun(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{"heading", "#"},
		{"thematic break", "***"},
		{"fence", "```"},
		{"list item", "- x"},
		{"quote", "> q"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := tableSource(2, 2) + tt.line + "\n" + bigTable()

			requirePlainAndQuick(t, src, 2*time.Second)
		})
	}
}

func TestMarkdown_RunWithNoPipeCostsOnePerLine(t *testing.T) {
	t.Run("4992 lines cost 4992 and are plain", func(t *testing.T) {
		src := "x\n:-\n" + strings.Repeat("a\n", 4990)

		requirePlainAndQuick(t, src, 2*time.Second)
	})

	t.Run("4000 lines cost 4000 and render normally", func(t *testing.T) {
		src := "x\n:-\n" + strings.Repeat("a\n", 3998)

		got := render(t, src)

		require.True(t, kinds(got)["table"], "expected a table block for a run of cost 4000, got %.200v", got)
	})
}

func TestMarkdown_RunCostsAreSummedOverTheText(t *testing.T) {
	t.Run("sixty runs of cost 100, 6000 in all, are plain", func(t *testing.T) {
		src := strings.Join(slicesOf(pipedRun(), 60), "\n")

		requirePlainAndQuick(t, src, 2*time.Second)
	})

	t.Run("forty runs of cost 100, 4000 in all, still render", func(t *testing.T) {
		src := strings.Join(slicesOf(pipedRun(), 40), "\n")

		got := render(t, src)

		require.True(t, kinds(got)["table"], "expected table blocks for cost 4000 in all, got %.200v", got)
	})
}
