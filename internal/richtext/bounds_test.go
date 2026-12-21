package richtext_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"docket/internal/richtext"
)

// render runs richtext.Markdown on its own goroutine so that a hang fails the
// test after five seconds and a panic fails it with the panic's value.
func render(t *testing.T, src string) any {
	t.Helper()

	type result struct {
		raw      []byte
		panicked any
	}
	done := make(chan result, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- result{panicked: p}
			}
		}()
		raw, err := json.Marshal(richtext.Markdown(src))
		if err != nil {
			done <- result{panicked: err}
			return
		}
		done <- result{raw: raw}
	}()

	select {
	case res := <-done:
		if res.panicked != nil {
			t.Fatalf("expected Markdown of %.60q to return, it panicked or failed: %v", src, res.panicked)
		}
		var got any
		if err := json.Unmarshal(res.raw, &got); err != nil {
			t.Fatalf("decode the tree of %.60q: %v", src, err)
		}

		return got
	case <-time.After(5 * time.Second):
		t.Fatalf("expected Markdown of %.60q to return within 5s, it did not", src)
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

// tokensOf gives the class and text of each token of the only code block.
func tokensOf(t *testing.T, got any) [][2]string {
	t.Helper()

	blocks, _ := got.([]any)
	if len(blocks) != 1 {
		t.Fatalf("expected one block, got %v", got)
	}
	block, _ := blocks[0].(map[string]any)
	if block["kind"] != "code" {
		t.Fatalf("expected a code block, got %v", block)
	}
	var out [][2]string
	for _, tok := range block["tokens"].([]any) {
		m := tok.(map[string]any)
		out = append(out, [2]string{m["class"].(string), m["text"].(string)})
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

	blocks, _ := got.([]any)
	if len(blocks) != 1 {
		t.Fatalf("expected one paragraph for plain text, got %d blocks", len(blocks))
	}
	block, _ := blocks[0].(map[string]any)
	if block["kind"] != "paragraph" {
		t.Fatalf("expected a paragraph, got kind %v", block["kind"])
	}
	lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
	var want []any
	for i, line := range lines {
		if i > 0 {
			want = append(want, map[string]any{"kind": "break"})
		}
		want = append(want, map[string]any{"kind": "text", "text": line})
	}
	gotInlines, _ := block["inlines"].([]any)
	if len(gotInlines) != len(want) {
		t.Fatalf("expected %d inlines (lines apart by breaks), got %d", len(want), len(gotInlines))
	}
	for i := range want {
		wantJSON, _ := json.Marshal(want[i])
		gotJSON, _ := json.Marshal(gotInlines[i])
		if string(wantJSON) != string(gotJSON) {
			t.Fatalf("expected inline %d to be %s, got %.200s", i, wantJSON, gotJSON)
		}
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
			if link == nil {
				t.Fatalf("expected a link for target %q, got %v", tt.target, got)
			}
			if link["link"] != tt.want {
				t.Fatalf("expected link kind %q for target %q, got %v", tt.want, tt.target, link["link"])
			}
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

			if text := joined(tokensOf(t, got)); text != tt.code {
				t.Fatalf("expected the token texts to join to %q, got %q", tt.code, text)
			}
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
			if fmt.Sprint(tokens) != fmt.Sprint(tt.want) {
				t.Fatalf("expected one plain token of %d bytes, got %d tokens", len(tt.code), len(tokens))
			}
		})
	}

	t.Run("8192 bytes is still highlighted", func(t *testing.T) {
		got := render(t, "```go\n"+atLimit+"\n```")

		tokens := tokensOf(t, got)
		if tokens[0][0] != "kd" {
			t.Fatalf("expected the first token to be class kd, got %q", tokens[0][0])
		}
		if joined(tokens) != atLimit {
			t.Fatalf("expected the token texts to join to the code")
		}
	})
}

func TestMarkdown_ShortGoCodeKeepsItsHighlight(t *testing.T) {
	got := render(t, "```go\nfunc main() {}\n```")

	tokens := tokensOf(t, got)
	if tokens[0] != [2]string{"kd", "func"} {
		t.Fatalf("expected the first token to be {kd func}, got %v", tokens[0])
	}
	if joined(tokens) != "func main() {}" {
		t.Fatalf("expected the tokens to join to the code with no added newline, got %q", joined(tokens))
	}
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

			if depth := nesting(got); depth > tt.max {
				t.Fatalf("expected at most %d nested quotes and lists, got %d", tt.max, depth)
			}
			if depth := jsonDepth(got); depth >= 200 {
				t.Fatalf("expected the JSON to nest less than 200 deep, got %d", depth)
			}
			if !strings.Contains(allText(got), "a") {
				t.Fatalf("expected the text a to survive somewhere in the tree")
			}
		})
	}

	t.Run("sixteen quotes still render as sixteen quotes", func(t *testing.T) {
		got := render(t, strings.Repeat("> ", 16)+"a")

		if depth := quoteDepth(got); depth != 16 {
			t.Fatalf("expected 16 nested quotes, got %d", depth)
		}
	})

	t.Run("seventeen quotes render as sixteen with the rest as plain text", func(t *testing.T) {
		got := render(t, strings.Repeat("> ", 17)+"a")

		if depth := quoteDepth(got); depth != 16 {
			t.Fatalf("expected 16 nested quotes, got %d", depth)
		}
		if !strings.Contains(allText(got), "a") {
			t.Fatalf("expected the text a to survive")
		}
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

			if depth := jsonDepth(got); depth >= 200 {
				t.Fatalf("expected the JSON to nest less than 200 deep, got %d", depth)
			}
			if !strings.Contains(allText(got), "z") {
				t.Fatalf("expected the text z to survive somewhere in the tree")
			}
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

		if !kinds(got)["table"] {
			t.Fatalf("expected a table block for 63 x 65 = 4095")
		}
	})

	t.Run("cost 4096 renders as a table", func(t *testing.T) {
		got := render(t, tableSource(62, 62))

		if !kinds(got)["table"] {
			t.Fatalf("expected a table block for 64 x 64 = 4096")
		}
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

		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("expected the bomb to render in under 2s, took %v", elapsed)
		}
		if kinds(got)["table"] {
			t.Fatalf("expected no table block in the bomb's tree")
		}
		requirePlainParagraph(t, got, src)
	})

	t.Run("a small fenced code block of pipes is not a table", func(t *testing.T) {
		src := "```\n" + strings.Repeat("|a|a|a|a|\n", 100) + "```"

		got := render(t, src)

		blocks := got.([]any)
		if len(blocks) != 1 || blocks[0].(map[string]any)["kind"] != "code" {
			t.Fatalf("expected one code block, got %.200v", got)
		}
	})
}

func TestMarkdown_TextOverTheInputLimitIsPlainText(t *testing.T) {
	t.Run("200000 bytes of open links are one paragraph with no links", func(t *testing.T) {
		src := strings.Repeat("[a](", 50000)
		start := time.Now()

		got := render(t, src)

		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("expected the text to render in under 2s, took %v", elapsed)
		}
		if kinds(got)["link"] {
			t.Fatalf("expected no link inline in the plain text")
		}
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

		if !kinds(got)["strong"] {
			t.Fatalf("expected a strong inline in 20000 bytes of text, got %.200v", got)
		}
	})

	t.Run("empty text is an empty non-nil slice", func(t *testing.T) {
		if blocks := richtext.Markdown(""); blocks == nil || len(blocks) != 0 {
			t.Fatalf("expected an empty non-nil slice, got %#v", blocks)
		}
	})
}
