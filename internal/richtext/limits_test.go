package richtext_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"docket/internal/richtext"
)

// requirePlainAndQuick renders src and checks that it is one plain paragraph
// with no table in it, and that it took less than limit.
func requirePlainAndQuick(t *testing.T, src string, limit time.Duration) {
	t.Helper()

	start := time.Now()
	got := render(t, src)
	elapsed := time.Since(start)

	if elapsed > limit {
		t.Fatalf("expected the text to render in under %v, took %v", limit, elapsed)
	}
	if kinds(got)["table"] {
		t.Fatalf("expected no table block in %.60q, got one", src)
	}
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

		if !kinds(got)["table"] {
			t.Fatalf("expected a table block for one table of cost 16 x 16 = 256")
		}
	})

	t.Run("sixteen such tables, cost 4096, still render as tables", func(t *testing.T) {
		got := render(t, strings.Join(slicesOf(small, 16), "\n"))

		if !kinds(got)["table"] {
			t.Fatalf("expected table blocks for cost 4096 in all")
		}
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

		if !kinds(got)["table"] {
			t.Fatalf("expected a table block for cost 4096 in a quote, got %.200v", got)
		}
	})
}

func TestMarkdown_BlankLineOfSpacesAndTabsEndsTheTableRows(t *testing.T) {
	src := tableSource(2, 2) + "  \t\n" + strings.Repeat("x\n", 3000)

	got := render(t, src)

	if !kinds(got)["table"] {
		t.Fatalf("expected a table block counting only its own rows, got %.200v", got)
	}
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
			if !reflect.DeepEqual(want, tokens) {
				t.Fatalf("expected one plain token for info word %q, got %v", tt.info, tokens)
			}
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

			if text := joined(tokensOf(t, got)); text != tt.code {
				t.Fatalf("expected the token texts to join to %q, got %q", tt.code, text)
			}
		})
	}
}

func TestMarkdown_InfoWordOfNearlyTheWholeTextIsPlainAndQuick(t *testing.T) {
	src := "```" + strings.Repeat("a", 19980) + "\ncode\n```"
	start := time.Now()

	got := render(t, src)

	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("expected the long info word to render in under 500ms, took %v", elapsed)
	}
	want := [][2]string{{"", "code"}}
	if tokens := tokensOf(t, got); !reflect.DeepEqual(want, tokens) {
		t.Fatalf("expected one plain token of the code, got %v", tokens)
	}
}

func TestMarkdown_WorstCaseCodeIsQuickForEveryListedLexer(t *testing.T) {
	body := strings.Repeat(":\n{\"{{x}}\"'}\n", 600)

	for _, info := range []string{"go", "json", "bash", "python"} {
		t.Run(info, func(t *testing.T) {
			start := time.Now()

			render(t, "```"+info+"\n"+body+"```")

			if elapsed := time.Since(start); elapsed > time.Second {
				t.Fatalf("expected 7800 bytes of worst-case %s to render in under 1s, took %v", info, elapsed)
			}
		})
	}
}

func TestMarkdown_ColonsInYamlAreQuickAndPlain(t *testing.T) {
	colons := strings.Repeat(":", 8186)
	start := time.Now()

	got := render(t, "```yaml\n"+colons+"\n```")

	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("expected 8186 colons in yaml to render in under 500ms, took %v", elapsed)
	}
	want := [][2]string{{"", colons}}
	if tokens := tokensOf(t, got); !reflect.DeepEqual(want, tokens) {
		t.Fatalf("expected one plain token of the colons, got %d tokens", len(tokens))
	}
}

func TestMarkdown_SameTextGivesTheSameTreeEveryTime(t *testing.T) {
	fence := "```go\n" + strings.Repeat("func main() {}\n", 540) + "```\n"
	src := strings.Repeat(fence, 5)
	first, err := json.Marshal(richtext.Markdown(src))
	if err != nil {
		t.Fatalf("encode the tree: %v", err)
	}

	for range 3 {
		again, err := json.Marshal(richtext.Markdown(src))
		if err != nil {
			t.Fatalf("encode the tree: %v", err)
		}

		if string(first) != string(again) {
			t.Fatalf("expected the same JSON on every call for the same text")
		}
	}
}
