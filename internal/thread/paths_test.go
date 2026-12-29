// Which paths a call's texts name, as the page links them. What one text's
// paths are is the table of internal/richtext.

package thread_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/logline"
	"docket/internal/thread"
)

func TestFilePaths_gives_each_path_once_in_the_order_the_texts_first_name_them(t *testing.T) {
	posted := logline.Posted{
		Project:  "/work/shop",
		Briefing: "see in/briefing.go:4 and /work/shop/in/absolute.go",
		Asks: []logline.Ask{
			{
				Question:       "is in/question.go right?",
				Options:        []string{"keep in/first.go", "drop in/second.go"},
				Recommendation: "keep in/recommendation.go",
				Why:            "in/why.go calls in/briefing.go",
				Details: []logline.Detail{
					{Title: "in/title.go", Body: "in/body.go and in/question.go:9"},
					{Title: "in/next-title.go", Body: "in/next-body.go"},
				},
			},
			{
				Question:       "and in/later.go?",
				Options:        []string{"in/first.go", "no"},
				Recommendation: "in/later.go:2",
				Why:            "in/last.go",
			},
		},
	}

	got := thread.FilePaths("/work/shop", posted)

	want := []string{
		"in/briefing.go", "/work/shop/in/absolute.go", "in/question.go", "in/first.go", "in/second.go",
		"in/recommendation.go", "in/why.go", "in/title.go", "in/body.go", "in/next-title.go", "in/next-body.go",
		"in/later.go", "in/last.go",
	}
	require.Equal(t, want, got, "expected each path of the call once, in the order it first comes")
}

func TestFilePaths_reads_a_markdown_links_label_only_in_the_texts_shown_as_written(t *testing.T) {
	linked := func(path string) string { return "[" + path + "](https://example.com)" }
	posted := logline.Posted{
		Briefing: linked("in/briefing.go"),
		Asks: []logline.Ask{{
			Question:       linked("in/question.go"),
			Options:        []string{linked("in/option.go")},
			Recommendation: linked("in/recommendation.go"),
			Why:            linked("in/why.go"),
			Details:        []logline.Detail{{Title: linked("in/title.go"), Body: linked("in/body.go")}},
		}},
	}

	got := thread.FilePaths("/work/shop", posted)

	want := []string{"in/question.go", "in/option.go", "in/recommendation.go", "in/title.go"}
	require.Equal(t, want, got, "expected no path from the label of a link in the briefing, the why or a body")
}

func TestFilePaths_finds_the_paths_of_a_why_where_the_page_draws_them(t *testing.T) {
	cases := []struct {
		name string
		why  string
		want []string
	}{
		{"in inline code", "run `web/a.go` first", []string{"web/a.go"}},
		{"in bold", "See **web/gone.go**", []string{"web/gone.go"}},
		{"in a code block, over the pieces it is coloured in", "```go\nopen(\"web/a.go\") // web/b.go:3\n```", []string{"web/a.go", "web/b.go"}},
		{"in a heading", "## web/a.go", []string{"web/a.go"}},
		{"in the items of a list", "- web/a.go\n- web/b.go", []string{"web/a.go", "web/b.go"}},
		{"in a quote", "> web/a.go", []string{"web/a.go"}},
		{"in the head and rows of a table", "| web/a.go |\n|---|\n| web/b.go |", []string{"web/a.go", "web/b.go"}},
		{"in none when bold cuts it in two", "**web**/a.go", nil},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			posted := logline.Posted{Asks: []logline.Ask{{Why: tt.why}}}

			got := thread.FilePaths("/work/shop", posted)

			require.Equal(t, tt.want, got, "expected the paths of the why %q", tt.why)
		})
	}
}
