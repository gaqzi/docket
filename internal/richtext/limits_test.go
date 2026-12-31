package richtext_test

import (
	"encoding/json/v2"
	"math"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/richtext"
)

// requirePlainAndQuick renders src and checks that it is one plain paragraph
// with no table in it, and that it took less than limit.
func requirePlainAndQuick(t *testing.T, src string, limit time.Duration) {
	t.Helper()

	start := time.Now()
	got := render(t, src)
	elapsed := time.Since(start)

	require.LessOrEqual(t, elapsed, limit, "expected the text to render in under %v", limit)
	require.False(t, kinds(got)["table"], "expected no table block in %.60q", src)
	requirePlainParagraph(t, got, src)
}

// quoted prefixes every line of src with a quote marker.
func quoted(src string) string {
	lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
	for i := range lines {
		lines[i] = "> " + lines[i]
	}

	return strings.Join(lines, "\n") + "\n"
}

func TestMarkdown_TableRowsRunToTheNextLineGoldmarkReadsAsBlank(t *testing.T) {
	header := strings.Repeat("|a", 1000) + "|\n" + strings.Repeat("|-", 1000) + "|\n"
	tests := []struct {
		name string
		src  string
	}{
		{"form feed lines are rows", header + strings.Repeat("\f\n", 4999)},
		{"vertical tab lines are rows", header + strings.Repeat("\v\n", 4999)},
		{"no-break space lines are rows", header + strings.Repeat("\u00a0\n", 3000)},
		{"indented quote marker lines are rows", header + strings.Repeat("    >\n", 2000)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requirePlainAndQuick(t, tt.src, 2*time.Second)
		})
	}
}

func TestMarkdown_TableCellsAreCountedPerText(t *testing.T) {
	small := tableSource(14, 14)

	t.Run("one table of cost 256 renders as a table", func(t *testing.T) {
		got := render(t, small)

		require.True(t, kinds(got)["table"], "expected a table block for one table of cost 16 x 16 = 256")
	})

	t.Run("sixteen such tables, cost 4096, still render as tables", func(t *testing.T) {
		got := render(t, strings.Join(slicesOf(small, 16), "\n"))

		require.True(t, kinds(got)["table"], "expected table blocks for cost 4096 in all")
	})

	t.Run("seventeen such tables, cost 4352, are one plain paragraph", func(t *testing.T) {
		requirePlainAndQuick(t, strings.Join(slicesOf(small, 17), "\n"), 2*time.Second)
	})

	t.Run("twenty such tables, cost 5120, are one plain paragraph", func(t *testing.T) {
		requirePlainAndQuick(t, strings.Join(slicesOf(small, 20), "\n"), 2*time.Second)
	})

	t.Run("tables apart by a line of spaces and a tab are counted together", func(t *testing.T) {
		requirePlainAndQuick(t, strings.Join(slicesOf(small, 20), "  \t\n"), 2*time.Second)
	})
}

// slicesOf gives n copies of s.
func slicesOf(s string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}

	return out
}

func TestMarkdown_TableInAQuoteIsCountedByItsCells(t *testing.T) {
	t.Run("cost 4097 in a quote is plain text", func(t *testing.T) {
		requirePlainAndQuick(t, quoted(tableSource(15, 239)), 2*time.Second)
	})

	t.Run("cost 4096 in a quote still renders as a table", func(t *testing.T) {
		got := render(t, quoted(tableSource(62, 62)))

		require.True(t, kinds(got)["table"], "expected a table block for cost 4096 in a quote, got %.200v", got)
	})
}

func TestMarkdown_BlankLineOfSpacesAndTabsEndsTheTableRows(t *testing.T) {
	src := tableSource(2, 2) + "  \t\n" + strings.Repeat("x\n", 3000)

	got := render(t, src)

	require.True(t, kinds(got)["table"], "expected a table block counting only its own rows, got %.200v", got)
}

func TestMarkdown_OnlyListedLexersHighlight(t *testing.T) {
	code := "func main() {}"
	tests := []struct {
		name string
		info string
	}{
		{"upper case name", "Go"},
		{"file name", "main.go"},
		{"file pattern", "*.go"},
		{"file name of a hanging lexer", "a.jsonata"},
		{"sls", "sls"},
		{"salt", "salt"},
		{"ansible", "ansible"},
		{"yaml with jinja", "yaml+jinja"},
		{"erb", "erb"},
		{"phtml", "phtml"},
		{"svelte", "svelte"},
		{"go html template", "go-html-template"},
		{"http", "http"},
		{"yaml, quadratic", "yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := render(t, "```"+tt.info+"\n"+code+"\n```")

			tokens := tokensOf(t, got)
			want := [][2]string{{"", code}}
			require.Equal(t, want, tokens, "expected one plain token for info word %q", tt.info)
		})
	}
}

func TestMarkdown_ListedLexersKeepWorkingOnTheirCode(t *testing.T) {
	tests := []struct {
		info string
		code string
	}{
		{"json", `{"a": [1, 2, {"b": null}]}`},
		{"bash", "if true; then echo \"$HOME\"; fi"},
		{"python", "def f(x):\n    return x + 1"},
	}
	for _, tt := range tests {
		t.Run(tt.info, func(t *testing.T) {
			got := render(t, "```"+tt.info+"\n"+tt.code+"\n```")

			require.Equal(t, tt.code, joined(tokensOf(t, got)), "expected the token texts to join to the code")
		})
	}
}

func TestMarkdown_InfoWordOfNearlyTheWholeTextIsPlainAndQuick(t *testing.T) {
	src := "```" + strings.Repeat("a", 19980) + "\ncode\n```"
	start := time.Now()

	got := render(t, src)

	require.LessOrEqual(t, time.Since(start), 500*time.Millisecond, "expected the long info word to render in under 500ms")
	want := [][2]string{{"", "code"}}
	require.Equal(t, want, tokensOf(t, got), "expected one plain token of the code")
}

// processorTime is the processor time, user and system, that the test process
// has used.
func processorTime(t *testing.T) time.Duration {
	t.Helper()

	var usage syscall.Rusage
	require.NoError(t, syscall.Getrusage(syscall.RUSAGE_SELF, &usage), "expected the processor time of the process")

	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}

// lowestProcessorTime renders src up to 20 times, stopping once a render takes
// at most bound, and gives the least processor time one of them took. It puts
// no bound on the clock: only go test's own timeout ends a render that hangs.
func lowestProcessorTime(t *testing.T, src string, bound time.Duration) time.Duration {
	t.Helper()

	lowest := time.Duration(math.MaxInt64)
	for renders := 0; renders < 20 && lowest > bound; renders++ {
		start := processorTime(t)
		richtext.Markdown(src)
		lowest = min(lowest, processorTime(t)-start)
	}

	return lowest
}

// The bound is on processor time, which waiting for a busy machine does not
// add to. A render still takes more of it on a slower core, so one over the
// bound is measured again and the lowest counts, which for a lexer that is too
// slow is over the bound too. The time is the whole process's, so this test
// must not run in parallel.
func TestMarkdown_WorstCaseCodeIsQuickForEveryListedLexer(t *testing.T) {
	body := strings.Repeat(":\n{\"{{x}}\"'}\n", 600)

	for _, info := range []string{"go", "json", "bash", "python"} {
		t.Run(info, func(t *testing.T) {
			lowest := lowestProcessorTime(t, "```"+info+"\n"+body+"```", time.Second)

			require.LessOrEqual(t, lowest, time.Second, "expected 7800 bytes of worst-case %s to render in under 1s of processor time", info)
		})
	}
}

func TestMarkdown_ColonsInYamlAreQuickAndPlain(t *testing.T) {
	colons := strings.Repeat(":", 8186)
	start := time.Now()

	got := render(t, "```yaml\n"+colons+"\n```")

	require.LessOrEqual(t, time.Since(start), 500*time.Millisecond, "expected 8186 colons in yaml to render in under 500ms")
	want := [][2]string{{"", colons}}
	tokens := tokensOf(t, got)
	require.True(t, reflect.DeepEqual(want, tokens), "expected one plain token of the %d colons, got %d tokens of %d bytes", len(colons), len(tokens), len(joined(tokens)))
}

// encoded is the JSON of the tree Markdown gives for src.
func encoded(t *testing.T, src string) string {
	t.Helper()

	raw, err := json.Marshal(richtext.Markdown(src))
	require.NoError(t, err, "expected the tree to encode")

	return string(raw)
}

func TestMarkdown_SameTextGivesTheSameTreeEveryTime(t *testing.T) {
	fence := "```go\n" + strings.Repeat("func main() {}\n", 540) + "```\n"
	src := strings.Repeat(fence, 5)
	first := encoded(t, src)

	again := []string{encoded(t, src), encoded(t, src), encoded(t, src)}

	require.True(t, slices.Equal([]string{first, first, first}, again), "expected the same JSON of %d bytes on every call for the same text, got %d, %d and %d bytes", len(first), len(again[0]), len(again[1]), len(again[2]))
}
