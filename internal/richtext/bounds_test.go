package richtext_test

import (
	"encoding/json/v2"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/richtext"
)

// render runs richtext.Markdown on its own goroutine so that a hang fails the
// test after five seconds.
func render(t *testing.T, src string) any {
	t.Helper()

	type result struct {
		raw []byte
		err error
	}
	done := make(chan result, 1)
	var wg sync.WaitGroup
	wg.Go(func() {
		raw, err := json.Marshal(richtext.Markdown(src))
		done <- result{raw: raw, err: err}
	})

	select {
	case res := <-done:
		wg.Wait()
		require.NoError(t, res.err, "expected the tree of %.60q to encode", src)
		var got any
		require.NoError(t, json.Unmarshal(res.raw, &got), "expected the tree of %.60q to decode", src)

		return got
	case <-time.After(5 * time.Second):
		require.FailNowf(t, "Markdown hangs", "expected Markdown of %.60q to return within 5s, it did not", src)
	}

	return nil
}

// jsonDepth is the nesting depth of arrays and objects in a decoded tree.
func jsonDepth(node any) int {
	deepest := 0
	switch n := node.(type) {
	case []any:
		for _, child := range n {
			deepest = max(deepest, jsonDepth(child))
		}

		return deepest + 1
	case map[string]any:
		for _, child := range n {
			deepest = max(deepest, jsonDepth(child))
		}

		return deepest + 1
	}

	return 0
}

// nesting is the most quote and list blocks on one path from the root.
func nesting(node any) int {
	deepest := 0
	switch n := node.(type) {
	case []any:
		for _, child := range n {
			deepest = max(deepest, nesting(child))
		}
	case map[string]any:
		for _, child := range n {
			deepest = max(deepest, nesting(child))
		}
		if n["kind"] == "quote" || n["kind"] == "list" {
			deepest++
		}
	}

	return deepest
}

func quoteDepth(node any) int {
	deepest := 0
	switch n := node.(type) {
	case []any:
		for _, child := range n {
			deepest = max(deepest, quoteDepth(child))
		}
	case map[string]any:
		for _, child := range n {
			deepest = max(deepest, quoteDepth(child))
		}
		if n["kind"] == "quote" {
			deepest++
		}
	}

	return deepest
}

// kinds lists every "kind" in the tree.
func kinds(node any) map[string]bool {
	found := map[string]bool{}
	switch n := node.(type) {
	case []any:
		for _, child := range n {
			for k := range kinds(child) {
				found[k] = true
			}
		}
	case map[string]any:
		if k, ok := n["kind"].(string); ok {
			found[k] = true
		}
		for _, child := range n {
			for k := range kinds(child) {
				found[k] = true
			}
		}
	}

	return found
}

// allText joins every text run, code token and code span in the tree.
func allText(node any) string {
	var b strings.Builder
	switch n := node.(type) {
	case []any:
		for _, child := range n {
			b.WriteString(allText(child))
		}
	case map[string]any:
		if s, ok := n["text"].(string); ok {
			b.WriteString(s)
		}
		for key, child := range n {
			if key != "text" {
				b.WriteString(allText(child))
			}
		}
	}

	return b.String()
}

func firstLink(node any) map[string]any {
	switch n := node.(type) {
	case []any:
		for _, child := range n {
			if l := firstLink(child); l != nil {
				return l
			}
		}
	case map[string]any:
		if n["kind"] == "link" {
			return n
		}
		for _, child := range n {
			if l := firstLink(child); l != nil {
				return l
			}
		}
	}

	return nil
}

// objectOf gives node as a JSON object.
func objectOf(t *testing.T, node any) map[string]any {
	t.Helper()

	object, ok := node.(map[string]any)
	require.True(t, ok, "expected a JSON object, got %.200v", node)

	return object
}

// listOf gives node as a JSON array.
func listOf(t *testing.T, node any) []any {
	t.Helper()

	array, ok := node.([]any)
	require.True(t, ok, "expected a JSON array, got %.200v", node)

	return array
}

// stringOf gives node as a JSON string.
func stringOf(t *testing.T, node any) string {
	t.Helper()

	s, ok := node.(string)
	require.True(t, ok, "expected a JSON string, got %.200v", node)

	return s
}

// onlyBlock gives the only block of the tree.
func onlyBlock(t *testing.T, got any) map[string]any {
	t.Helper()

	blocks := listOf(t, got)
	require.Len(t, blocks, 1, "expected one block, got %.200v", got)

	return objectOf(t, blocks[0])
}

// tokensOf gives the class and text of each token of the only code block.
func tokensOf(t *testing.T, got any) [][2]string {
	t.Helper()

	block := onlyBlock(t, got)
	require.Equal(t, "code", block["kind"], "expected a code block, got %.200v", block)
	var out [][2]string
	for _, tok := range listOf(t, block["tokens"]) {
		m := objectOf(t, tok)
		out = append(out, [2]string{stringOf(t, m["class"]), stringOf(t, m["text"])})
	}

	return out
}

func joined(tokens [][2]string) string {
	var b strings.Builder
	for _, tok := range tokens {
		b.WriteString(tok[1])
	}

	return b.String()
}

// requirePlainParagraph checks that got is one paragraph of the source lines
// as text runs apart by breaks, and holds nothing else.
func requirePlainParagraph(t *testing.T, got any, src string) {
	t.Helper()

	blocks := listOf(t, got)
	count := len(blocks)
	require.Equal(t, 1, count, "expected one paragraph for plain text, got %d blocks", count)
	block := objectOf(t, blocks[0])
	require.Equal(t, "paragraph", block["kind"], "expected a paragraph")
	var want []any
	for i, line := range strings.Split(strings.TrimSuffix(src, "\n"), "\n") {
		if i > 0 {
			want = append(want, map[string]any{"kind": "break"})
		}
		want = append(want, map[string]any{"kind": "text", "text": line})
	}
	inlines := listOf(t, block["inlines"])
	count = len(inlines)
	require.Equal(t, len(want), count, "expected the lines of the source as text runs apart by breaks: %d inlines, got %d", len(want), count)
	for i := range want {
		require.True(t, reflect.DeepEqual(want[i], inlines[i]), "expected inline %d to be %.200v, got %.200v", i, want[i], inlines[i])
	}
}

func TestMarkdown_LinkKindFollowsTheSchemeAlone(t *testing.T) {
	tests := []struct {
		target string
		want   string
	}{
		{"docs/100%.md", "path"},
		{"a%zz", "path"},
		{"docs/a.md", "path"},
		{"#frag", "other"},
		{"//host", "other"},
		{"http://x", "web"},
		{"HTTPS://x", "web"},
		{"HtTp://x", "web"},
		{"mailto:a@b", "other"},
		{"javascript:alert(1)", "other"},
		{"data:x", "other"},
		{`C:\x`, "other"},
		{"a:b", "other"},
	}
	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			got := render(t, "[x]("+tt.target+")")

			link := firstLink(got)
			require.NotNil(t, link, "expected a link for target %q, got %v", tt.target, got)
			require.Equal(t, tt.want, link["link"], "expected this link kind for target %q", tt.target)
		})
	}
}

func TestMarkdown_HighlighterReturnsPromptlyForLexersThatLoopOrPanic(t *testing.T) {
	tests := []struct {
		name string
		src  string
		code string
	}{
		{"jsonata hang", "```jsonata\n$ ~> |Account.Order|{\"x\": 1}|\n```", "$ ~> |Account.Order|{\"x\": 1}|"},
		{"jungle hang", "```jungle\n{\n```", "{"},
		{"file-name lexer hang", "```a.jsonata\n$ ~> |Account.Order|{\"x\": 1}|\n```", "$ ~> |Account.Order|{\"x\": 1}|"},
		{"yang panic", "```yang\n/* matches /etc/*.conf */\nleaf x { type string; }\n```", "/* matches /etc/*.conf */\nleaf x { type string; }"},
		{"spade body", "```spade\nfoo bar\n```", "foo bar"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := render(t, tt.src)

			require.Equal(t, tt.code, joined(tokensOf(t, got)), "expected the token texts to join to the code")
		})
	}
}

func TestMarkdown_CodeLongerThanTheLimitIsNotHighlighted(t *testing.T) {
	over := strings.Repeat("func ", 1638) + "abc"
	atLimit := strings.Repeat("func ", 1638) + "ab"

	tests := []struct {
		name string
		code string
		want [][2]string
	}{
		{"8193 bytes is one plain token", over, [][2]string{{"", over}}},
		{"10000 bytes is one plain token", strings.Repeat("func ", 2000), [][2]string{{"", strings.Repeat("func ", 2000)}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := render(t, "```go\n"+tt.code+"\n```")

			tokens := tokensOf(t, got)
			require.True(t, reflect.DeepEqual(tt.want, tokens), "expected one plain token of %d bytes, got %d tokens of %d bytes", len(tt.code), len(tokens), len(joined(tokens)))
		})
	}

	t.Run("8192 bytes is still highlighted", func(t *testing.T) {
		got := render(t, "```go\n"+atLimit+"\n```")

		tokens := tokensOf(t, got)
		require.Equal(t, "kd", tokens[0][0], "expected the first token to be class kd")
		same := atLimit == joined(tokens)
		require.True(t, same, "expected the token texts to join to the code of %d bytes, got %d bytes in %d tokens", len(atLimit), len(joined(tokens)), len(tokens))
	})
}

func TestMarkdown_ShortGoCodeKeepsItsHighlight(t *testing.T) {
	got := render(t, "```go\nfunc main() {}\n```")

	tokens := tokensOf(t, got)
	require.Equal(t, [2]string{"kd", "func"}, tokens[0], "expected the first token to be {kd func}")
	require.Equal(t, "func main() {}", joined(tokens), "expected the tokens to join to the code with no added newline")
}

func TestMarkdown_NestingIsCappedAtSixteenLevels(t *testing.T) {
	tests := []struct {
		name string
		src  string
		max  int
	}{
		{"quotes", strings.Repeat(">", 2000) + "a", 16},
		{"spaced quotes", strings.Repeat("> ", 2000) + "a", 16},
		{"lists", strings.Repeat("- ", 2000) + "a", 16},
		{"quotes of lists", strings.Repeat("> - ", 2000) + "a", 32},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := render(t, tt.src)

			require.LessOrEqual(t, nesting(got), tt.max, "expected at most this many nested quotes and lists")
			require.Less(t, jsonDepth(got), 200, "expected the JSON to nest less than 200 deep")
			require.Contains(t, allText(got), "a", "expected the text a to survive somewhere in the tree")
		})
	}

	t.Run("sixteen quotes still render as sixteen quotes", func(t *testing.T) {
		got := render(t, strings.Repeat("> ", 16)+"a")

		require.Equal(t, 16, quoteDepth(got), "expected 16 nested quotes")
	})

	t.Run("seventeen quotes render as sixteen with the rest as plain text", func(t *testing.T) {
		got := render(t, strings.Repeat("> ", 17)+"a")

		require.Equal(t, 16, quoteDepth(got), "expected 16 nested quotes")
		require.Contains(t, allText(got), "a", "expected the text a to survive")
	})
}

func TestMarkdown_InlineNestingIsCappedAtSixteenLevels(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{"emphasis", strings.Repeat("*a ", 1000) + "z" + strings.Repeat(" a*", 1000)},
		{"strong", strings.Repeat("**a ", 1000) + "z" + strings.Repeat(" a**", 1000)},
		{"strikethrough", strings.Repeat("~~a ", 1000) + "z" + strings.Repeat(" a~~", 1000)},
		{"link labels", strings.Repeat("[", 1000) + "z" + strings.Repeat("](x)", 1000)},
		{"links in emphasis", strings.Repeat("*[a ", 1000) + "z" + strings.Repeat(" a](x)*", 1000)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := render(t, tt.src)

			require.Less(t, jsonDepth(got), 200, "expected the JSON to nest less than 200 deep")
			require.Contains(t, allText(got), "z", "expected the text z to survive somewhere in the tree")
		})
	}
}

func tableSource(columns, rows int) string {
	header := strings.Repeat("|a", columns) + "|\n"
	delimiter := strings.Repeat("|-", columns) + "|\n"

	return header + delimiter + strings.Repeat("|a|\n", rows)
}

func TestMarkdown_TableOverTheCellLimitIsPlainText(t *testing.T) {
	t.Run("cost 4095 renders as a table", func(t *testing.T) {
		got := render(t, tableSource(61, 63))

		require.True(t, kinds(got)["table"], "expected a table block for 63 x 65 = 4095")
	})

	t.Run("cost 4096 renders as a table", func(t *testing.T) {
		got := render(t, tableSource(62, 62))

		require.True(t, kinds(got)["table"], "expected a table block for 64 x 64 = 4096")
	})

	t.Run("cost 4097 renders as plain text", func(t *testing.T) {
		src := tableSource(15, 239)

		got := render(t, src)

		requirePlainParagraph(t, got, src)
	})

	t.Run("a bomb of two thousand columns and five thousand rows is plain text and quick", func(t *testing.T) {
		src := strings.Repeat("|a", 2000) + "|\n" + strings.Repeat("|-", 2000) + "|\n" + strings.Repeat("a\n", 5000)
		start := time.Now()

		got := render(t, src)

		require.LessOrEqual(t, time.Since(start), 2*time.Second, "expected the bomb to render in under 2s")
		require.False(t, kinds(got)["table"], "expected no table block in the bomb's tree")
		requirePlainParagraph(t, got, src)
	})

	t.Run("a small fenced code block of pipes is not a table", func(t *testing.T) {
		src := "```\n" + strings.Repeat("|a|a|a|a|\n", 100) + "```"

		got := render(t, src)

		require.Equal(t, "code", onlyBlock(t, got)["kind"], "expected one code block, got %.200v", got)
	})
}

func TestMarkdown_TextOverTheInputLimitIsPlainText(t *testing.T) {
	t.Run("200000 bytes of open links are one paragraph with no links", func(t *testing.T) {
		src := strings.Repeat("[a](", 50000)
		start := time.Now()

		got := render(t, src)

		require.LessOrEqual(t, time.Since(start), 2*time.Second, "expected the text to render in under 2s")
		require.False(t, kinds(got)["link"], "expected no link inline in the plain text")
		requirePlainParagraph(t, got, src)
	})

	t.Run("20002 bytes over many lines keep their line breaks", func(t *testing.T) {
		src := strings.Repeat("x\n", 10001)

		got := render(t, src)

		requirePlainParagraph(t, got, src)
	})

	t.Run("exactly 20000 bytes is still parsed", func(t *testing.T) {
		src := "**x**\n\n" + strings.Repeat("y", 19993)

		got := render(t, src)

		require.True(t, kinds(got)["strong"], "expected a strong inline in 20000 bytes of text, got %.200v", got)
	})

	t.Run("empty text is an empty non-nil slice", func(t *testing.T) {
		blocks := richtext.Markdown("")

		require.Equal(t, []richtext.Block{}, blocks, "expected an empty non-nil slice")
	})
}
