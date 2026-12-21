package richtext_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"docket/internal/richtext"
)

// tree renders text through richtext.Markdown and decodes the JSON, so a
// test compares the tree contract and not Go field names. A bullet list's
// "start" is not part of the contract and is dropped.
func tree(t *testing.T, text string) any {
	t.Helper()

	raw, err := json.Marshal(richtext.Markdown(text))
	if err != nil {
		t.Fatalf("marshal the blocks of %q: %v", text, err)
	}
	var got any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	dropBulletStart(got)

	return got
}

func dropBulletStart(node any) {
	switch n := node.(type) {
	case []any:
		for _, child := range n {
			dropBulletStart(child)
		}
	case map[string]any:
		if n["kind"] == "list" && n["ordered"] == false {
			delete(n, "start")
		}
		for _, child := range n {
			dropBulletStart(child)
		}
	}
}

func requireTree(t *testing.T, text, wantJSON string) {
	t.Helper()

	var want any
	if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
		t.Fatalf("test's want is not JSON: %v", err)
	}
	dropBulletStart(want)

	got := tree(t, text)

	if !reflect.DeepEqual(want, got) {
		gotJSON, _ := json.Marshal(got)
		t.Fatalf("expected the tree of %q to be\n%s\ngot\n%s", text, wantJSON, gotJSON)
	}
}

func TestMarkdown_EmptyText(t *testing.T) {
	raw, err := json.Marshal(richtext.Markdown(""))
	if err != nil {
		t.Fatal(err)
	}

	if string(raw) != "[]" {
		t.Fatalf("expected empty text to marshal as [], got %s", raw)
	}
}

func TestMarkdown_Blocks(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "a paragraph is one text node",
			text: "hello",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"hello"}]}]`,
		},
		{
			name: "a soft line break is a break node",
			text: "one\ntwo",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"one"},{"kind":"break"},{"kind":"text","text":"two"}]}]`,
		},
		{
			name: "a hard line break is a break node",
			text: "one  \ntwo",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"one"},{"kind":"break"},{"kind":"text","text":"two"}]}]`,
		},
		{
			name: "a level one heading",
			text: "# Plan",
			want: `[{"kind":"heading","level":1,"inlines":[{"kind":"text","text":"Plan"}]}]`,
		},
		{
			name: "a level six heading",
			text: "###### Deep",
			want: `[{"kind":"heading","level":6,"inlines":[{"kind":"text","text":"Deep"}]}]`,
		},
		{
			name: "a bulleted list of tight items",
			text: "- a\n- b",
			want: `[{"kind":"list","ordered":false,"items":[
				{"task":null,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"a"}]}]},
				{"task":null,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"b"}]}]}]}]`,
		},
		{
			name: "an ordered list keeps its first number",
			text: "3. a\n4. b",
			want: `[{"kind":"list","ordered":true,"start":3,"items":[
				{"task":null,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"a"}]}]},
				{"task":null,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"b"}]}]}]}]`,
		},
		{
			name: "a task list marks done and open items",
			text: "- [x] done\n- [ ] open\n- plain",
			want: `[{"kind":"list","ordered":false,"items":[
				{"task":true,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"done"}]}]},
				{"task":false,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"open"}]}]},
				{"task":null,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"plain"}]}]}]}]`,
		},
		{
			name: "a nested quote",
			text: "> a\n>\n> > b",
			want: `[{"kind":"quote","blocks":[
				{"kind":"paragraph","inlines":[{"kind":"text","text":"a"}]},
				{"kind":"quote","blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"b"}]}]}]}]`,
		},
		{
			name: "a rule separates two paragraphs",
			text: "one\n\n***\n\ntwo",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"one"}]},
				{"kind":"rule"},
				{"kind":"paragraph","inlines":[{"kind":"text","text":"two"}]}]`,
		},
		{
			name: "a table has aligned columns, header cells and rows",
			text: "| a | b | c | d |\n|:--|:-:|--:|---|\n| 1 | **2** | 3 | 4 |",
			want: `[{"kind":"table","align":["left","center","right","none"],
				"head":[[{"kind":"text","text":"a"}],[{"kind":"text","text":"b"}],[{"kind":"text","text":"c"}],[{"kind":"text","text":"d"}]],
				"rows":[[[{"kind":"text","text":"1"}],[{"kind":"strong","inlines":[{"kind":"text","text":"2"}]}],[{"kind":"text","text":"3"}],[{"kind":"text","text":"4"}]]]}]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireTree(t, tt.text, tt.want)
		})
	}
}

func TestMarkdown_Inlines(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "emphasis, strong and strike nest their text",
			text: "*a* **b** ~~c~~",
			want: `[{"kind":"paragraph","inlines":[
				{"kind":"emphasis","inlines":[{"kind":"text","text":"a"}]},{"kind":"text","text":" "},
				{"kind":"strong","inlines":[{"kind":"text","text":"b"}]},{"kind":"text","text":" "},
				{"kind":"strike","inlines":[{"kind":"text","text":"c"}]}]}]`,
		},
		{
			name: "inline code is a code node",
			text: "run `go.mod` now",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"run "},{"kind":"code","text":"go.mod"},{"kind":"text","text":" now"}]}]`,
		},
		{
			name: "an image becomes its alt text",
			text: "![a cat](cat.png)",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"a cat"}]}]`,
		},
		{
			name: "inline raw html stays literal text in one node",
			text: "<b>bold</b> <script>x()</script>",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"<b>bold</b> <script>x()</script>"}]}]`,
		},
		{
			name: "a backslash escape gives the character without the backslash",
			text: `\*not\* emphasis`,
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"*not* emphasis"}]}]`,
		},
		{
			name: "entities are decoded in text",
			text: "a &amp; b &lt;b&gt;",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"a & b <b>"}]}]`,
		},
		{
			name: "an escaped ampersand stays literal and is not decoded as an entity",
			text: `\&amp; ok`,
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"&amp; ok"}]}]`,
		},
		{
			name: "an escaped ampersand in a link target stays literal",
			text: `[x](https://ex.com/a\&quot;b)`,
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"web","target":"https://ex.com/a&quot;b","inlines":[{"kind":"text","text":"x"}]}]}]`,
		},
		{
			name: "an escape and an entity sit beside real emphasis",
			text: `\# *a* &amp; b`,
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"# "},{"kind":"emphasis","inlines":[{"kind":"text","text":"a"}]},{"kind":"text","text":" & b"}]}]`,
		},
		{
			name: "a raw html block becomes a paragraph of text lines",
			text: "<div>\nhi\n</div>",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"<div>"},{"kind":"break"},{"kind":"text","text":"hi"},{"kind":"break"},{"kind":"text","text":"</div>"}]}]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireTree(t, tt.text, tt.want)
		})
	}
}

func TestMarkdown_Links(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "an https target is web",
			text: "[x](https://example.com/a)",
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"web","target":"https://example.com/a","inlines":[{"kind":"text","text":"x"}]}]}]`,
		},
		{
			name: "an http target is web",
			text: "[x](http://example.com)",
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"web","target":"http://example.com","inlines":[{"kind":"text","text":"x"}]}]}]`,
		},
		{
			name: "a bare url autolinks as web labelled by the url",
			text: "see https://example.com/a",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"see "},{"kind":"link","link":"web","target":"https://example.com/a","inlines":[{"kind":"text","text":"https://example.com/a"}]}]}]`,
		},
		{
			name: "a target without scheme is a path",
			text: "[x](docs/spec.md)",
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"path","target":"docs/spec.md","inlines":[{"kind":"text","text":"x"}]}]}]`,
		},
		{
			name: "a javascript target is other",
			text: "[x](javascript:alert(1))",
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"other","target":"javascript:alert(1)","inlines":[{"kind":"text","text":"x"}]}]}]`,
		},
		{
			name: "a data target is other",
			text: "[x](data:text/plain,hi)",
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"other","target":"data:text/plain,hi","inlines":[{"kind":"text","text":"x"}]}]}]`,
		},
		{
			name: "an anchor target is other",
			text: "[x](#top)",
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"other","target":"#top","inlines":[{"kind":"text","text":"x"}]}]}]`,
		},
		{
			name: "a protocol-relative target is other",
			text: "[x](//host/a)",
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"other","target":"//host/a","inlines":[{"kind":"text","text":"x"}]}]}]`,
		},
		{
			name: "a mailto target is other",
			text: "[x](mailto:a@b.c)",
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"other","target":"mailto:a@b.c","inlines":[{"kind":"text","text":"x"}]}]}]`,
		},
		{
			name: "an entity in a target is decoded",
			text: "[go](https://ex.com/a&quot;b)",
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"web","target":"https://ex.com/a\"b","inlines":[{"kind":"text","text":"go"}]}]}]`,
		},
		{
			name: "an email autolink is other, never a path",
			text: "mail a@b.com now",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"mail "},{"kind":"link","link":"other","target":"a@b.com","inlines":[{"kind":"text","text":"a@b.com"}]},{"kind":"text","text":" now"}]}]`,
		},
		{
			name: "a reference link resolves to its definition",
			text: "[x][ref]\n\n[ref]: https://x.com",
			want: `[{"kind":"paragraph","inlines":[{"kind":"link","link":"web","target":"https://x.com","inlines":[{"kind":"text","text":"x"}]}]}]`,
		},
		{
			name: "a link reference definition leaves no empty paragraph",
			text: "text\n\n[ref]: https://x.com",
			want: `[{"kind":"paragraph","inlines":[{"kind":"text","text":"text"}]}]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireTree(t, tt.text, tt.want)
		})
	}
}

func TestMarkdown_CodeBlocks(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "no language is one token of class empty",
			text: "```\nplain text\n```",
			want: `[{"kind":"code","language":"","tokens":[{"class":"","text":"plain text"}]}]`,
		},
		{
			name: "an unknown language is one token of class empty",
			text: "```klingon\nqapla'\n```",
			want: `[{"kind":"code","language":"klingon","tokens":[{"class":"","text":"qapla'"}]}]`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireTree(t, tt.text, tt.want)
		})
	}
}

func TestMarkdown_GoCodeBlockIsHighlighted(t *testing.T) {
	text := "```go\nfunc main() {}\n```"

	blocks, ok := tree(t, text).([]any)
	if !ok || len(blocks) != 1 {
		t.Fatalf("expected one block for %q, got %v", text, blocks)
	}
	block, _ := blocks[0].(map[string]any)
	tokens, _ := block["tokens"].([]any)

	var joined strings.Builder
	for _, tok := range tokens {
		joined.WriteString(tok.(map[string]any)["text"].(string))
	}

	if block["kind"] != "code" || block["language"] != "go" {
		t.Fatalf("expected a go code block, got %v", block)
	}
	if joined.String() != "func main() {}" {
		t.Fatalf("expected the tokens to concatenate to the code, got %q", joined.String())
	}
	want := map[string]any{"class": "kd", "text": "func"}
	if !reflect.DeepEqual(want, tokens[0]) {
		t.Fatalf("expected the first token to be %v, got %v", want, tokens[0])
	}
}

func TestMarkdown_StoryExample(t *testing.T) {
	text := "Two steps:\n- read `go.mod`\n- run it\n\n```go\nfunc main() {}\n```"

	blocks, ok := tree(t, text).([]any)
	if !ok || len(blocks) != 3 {
		t.Fatalf("expected a paragraph, a list and a code block, got %v", blocks)
	}
	wantHead := `[{"kind":"paragraph","inlines":[{"kind":"text","text":"Two steps:"}]},
		{"kind":"list","ordered":false,"items":[
			{"task":null,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"read "},{"kind":"code","text":"go.mod"}]}]},
			{"task":null,"blocks":[{"kind":"paragraph","inlines":[{"kind":"text","text":"run it"}]}]}]}]`
	var want any
	if err := json.Unmarshal([]byte(wantHead), &want); err != nil {
		t.Fatal(err)
	}
	dropBulletStart(want)

	if !reflect.DeepEqual(want, blocks[:2]) {
		t.Fatalf("expected the paragraph and list to be %s, got %v", wantHead, blocks[:2])
	}
	if code, _ := blocks[2].(map[string]any); code["kind"] != "code" || code["language"] != "go" {
		t.Fatalf("expected the third block to be go code, got %v", blocks[2])
	}
}
