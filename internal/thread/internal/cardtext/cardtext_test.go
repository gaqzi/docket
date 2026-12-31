package cardtext_test

import (
	"encoding/json/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/richtext"
	"docket/internal/testsetup"
	"docket/internal/thread/internal/cardtext"
)

// recordingRenderer returns a Renderer and the texts it renders as markdown, in
// the order it renders them.
func recordingRenderer() (*cardtext.Renderer, *[]string) {
	texts := &[]string{}
	return cardtext.New(func(text string) []richtext.Block {
		*texts = append(*texts, text)
		return richtext.Markdown(text)
	}), texts
}

// postedLine is a line of one briefing and two asks, each with a why and one
// detail body, all five texts distinct by tag.
func postedLine(tag string) (cardtext.Line, cardtext.Texts) {
	return cardtext.Line{Session: "s1", Action: "asks.posted", Data: tag}, cardtext.Texts{
		Briefing: "briefing " + tag,
		Asks: []cardtext.AskTexts{
			{Why: "why one " + tag, Details: []string{"body one " + tag}},
			{Why: "why two " + tag, Details: []string{"body two " + tag}},
		},
	}
}

func textsOf(tag string) []string {
	return []string{"briefing " + tag, "why one " + tag, "body one " + tag, "why two " + tag, "body two " + tag}
}

// docsOf is the trees of the texts of postedLine(tag).
func docsOf(tag string) cardtext.Docs {
	md := richtext.Markdown
	return cardtext.Docs{
		Briefing: md("briefing " + tag),
		Asks: []cardtext.AskDocs{
			{Why: md("why one " + tag), Details: [][]richtext.Block{md("body one " + tag)}},
			{Why: md("why two " + tag), Details: [][]richtext.Block{md("body two " + tag)}},
		},
	}
}

// costing returns a table text of lines lines whose first header cell is tag
// and whose every line holds pipes pipes, so its table cost is (pipes+1) x lines.
func costing(t *testing.T, tag string, pipes, lines, cost int) string {
	t.Helper()
	cols := pipes - 1
	row := func(cell string) string { return "|" + strings.Repeat(cell+"|", cols) }
	text := "|" + tag + "|" + strings.Repeat("a|", cols-1) + "\n" + row("-") + strings.Repeat("\n"+row("1"), lines-2)
	require.Equal(t, cost, richtext.TableCells(text), "expected the table cost of the text %s", tag)
	return text
}

// requireTree requires the tree want. A tree can be a table of thousands of
// cells, so a failure shows only where the two first differ.
func requireTree(t *testing.T, want, got []richtext.Block, msg string) {
	t.Helper()
	same := reflect.DeepEqual(want, got)
	require.True(t, same, "%s; %s", msg, testsetup.FirstDifference(want, got))
}

// requireTexts requires the texts want, in any order. A text can be a table of
// thousands of cells, so a failure shows only the start of each, and where the
// two lists first differ.
func requireTexts(t *testing.T, want, got []string, msg string) {
	t.Helper()
	want, got = slices.Sorted(slices.Values(want)), slices.Sorted(slices.Values(got))
	same := reflect.DeepEqual(want, got)
	require.True(t, same, "%s; expected %.20q, got %.20q; %s", msg, want, got, testsetup.FirstDifference(want, got))
}

func requireTableBlock(t *testing.T, blocks []richtext.Block, msg string) {
	t.Helper()
	raw, err := json.Marshal(blocks)
	require.NoError(t, err, "expected the blocks of %s to encode", msg)
	require.Contains(t, string(raw), `"kind":"table"`, "expected %s to hold a table block", msg)
}

func TestRenderer_Render_an_equal_line_again_renders_each_text_once(t *testing.T) {
	r, texts := recordingRenderer()
	line, posted := postedLine("x")

	r.Render(line, posted)
	docs := r.Render(line, posted)

	require.ElementsMatch(t, textsOf("x"), *texts, "expected each of the five texts rendered once across two renders of the line")
	require.Equal(t, docsOf("x"), docs, "expected the trees of line x")
}

func TestRenderer_Render_a_first_line_renders_each_text_once(t *testing.T) {
	r, texts := recordingRenderer()

	docs := r.Render(postedLine("x"))

	require.ElementsMatch(t, textsOf("x"), *texts, "expected each of the five texts rendered once by one render")
	require.Equal(t, docsOf("x"), docs, "expected the trees of line x")
}

func TestRenderer_Render_a_line_after_another_renders_its_own_texts(t *testing.T) {
	r, texts := recordingRenderer()

	r.Render(postedLine("x"))
	docs := r.Render(postedLine("y"))

	require.ElementsMatch(t, append(textsOf("x"), textsOf("y")...), *texts, "expected the render of x to render x and that of y to render y")
	require.Equal(t, docsOf("y"), docs, "expected the trees of line y")
}

func TestRenderer_Render_a_why_past_the_spent_cell_budget_is_plain(t *testing.T) {
	r, texts := recordingRenderer()
	w1, w2, w3 := costing(t, "w1", 49, 40, 2000), costing(t, "w2", 49, 40, 2000), costing(t, "w3", 49, 40, 2000)

	docs := r.Render(cardtext.Line{Data: "a"}, cardtext.Texts{Briefing: "b", Asks: []cardtext.AskTexts{{Why: w1}, {Why: w2}, {Why: w3, Details: []string{"d3"}}}})

	requireTexts(t, []string{"b", w1, w2, "d3"}, *texts, "expected the briefing, the first two whys and the small detail through markdown, the third why not")
	requireTree(t, richtext.Markdown(w1), docs.Asks[0].Why, "expected the first why, at 2,001 of 4,096, as markdown")
	requireTree(t, richtext.Markdown(w2), docs.Asks[1].Why, "expected the second why, at 4,001 of 4,096, as markdown")
	requireTree(t, richtext.PlainText(w3), docs.Asks[2].Why, "expected the third why, which would reach 6,001, as plain text")
	requireTree(t, richtext.Markdown("d3"), docs.Asks[2].Details[0], "expected the detail after the plain why, which still fits, as markdown")
}

func TestRenderer_Render_a_text_costing_the_whole_budget_is_markdown(t *testing.T) {
	r, _ := recordingRenderer()
	whole := costing(t, "whole", 63, 64, 4096)

	docs := r.Render(cardtext.Line{Data: "a"}, cardtext.Texts{Briefing: whole})

	requireTree(t, richtext.Markdown(whole), docs.Briefing, "expected a briefing of 4,096 of 4,096 cells as markdown")
}

func TestRenderer_Render_a_text_costing_one_cell_over_the_budget_is_plain(t *testing.T) {
	r, texts := recordingRenderer()
	whole := costing(t, "whole", 63, 64, 4096)

	docs := r.Render(cardtext.Line{Data: "a"}, cardtext.Texts{Briefing: "b", Asks: []cardtext.AskTexts{{Why: whole}}})

	requireTexts(t, []string{"b"}, *texts, "expected only the briefing, of 1 cell, through markdown")
	requireTree(t, richtext.PlainText(whole), docs.Asks[0].Why, "expected the why, which would reach 4,097 of 4,096, as plain text")
}

func TestRenderer_Render_the_first_asks_detail_is_counted_before_the_second_asks_why(t *testing.T) {
	r, _ := recordingRenderer()
	detail, why := costing(t, "d1", 49, 40, 2000), costing(t, "w2", 49, 50, 2500)

	docs := r.Render(cardtext.Line{Data: "a"}, cardtext.Texts{Briefing: "b", Asks: []cardtext.AskTexts{{Why: "w1", Details: []string{detail}}, {Why: why}}})

	requireTree(t, richtext.Markdown(detail), docs.Asks[0].Details[0], "expected the first ask's detail, at 2,002 of 4,096, as markdown")
	requireTree(t, richtext.PlainText(why), docs.Asks[1].Why, "expected the second ask's why, which would reach 4,502, as plain text")
}

func TestRenderer_Render_the_briefing_is_counted_first_and_a_plain_text_costs_nothing(t *testing.T) {
	r, texts := recordingRenderer()
	br := costing(t, "br", 29, 100, 3000)
	w1, w2, w3 := costing(t, "w1", 49, 30, 1500), costing(t, "w2", 49, 20, 1000), costing(t, "w3", 49, 20, 1000)

	docs := r.Render(cardtext.Line{Data: "a"}, cardtext.Texts{Briefing: br, Asks: []cardtext.AskTexts{{Why: w1}, {Why: w2}, {Why: w3}}})

	requireTexts(t, []string{br, w2}, *texts, "expected the briefing and the second why through markdown only")
	requireTree(t, richtext.Markdown(br), docs.Briefing, "expected the briefing, spent first at 3,000, as markdown")
	requireTree(t, richtext.PlainText(w1), docs.Asks[0].Why, "expected the first why, which would reach 4,500, as plain text")
	requireTree(t, richtext.Markdown(w2), docs.Asks[1].Why, "expected the second why, at 4,000 because the plain one cost nothing, as markdown")
	requireTree(t, richtext.PlainText(w3), docs.Asks[2].Why, "expected the third why, which would reach 5,000, as plain text")
}

func TestRenderer_Render_each_posted_line_has_its_own_cell_budget(t *testing.T) {
	r, _ := recordingRenderer()
	first := cardtext.Texts{Briefing: "b", Asks: []cardtext.AskTexts{{Why: costing(t, "a1", 49, 40, 2000)}, {Why: costing(t, "a2", 49, 40, 2000)}, {Why: costing(t, "a3", 49, 40, 2000)}}}
	second := cardtext.Texts{Briefing: "b", Asks: []cardtext.AskTexts{{Why: costing(t, "b1", 49, 40, 2000)}, {Why: costing(t, "b2", 49, 40, 2000)}, {Why: costing(t, "b3", 49, 40, 2000)}}}

	firstDocs := r.Render(cardtext.Line{Session: "s1", Data: "a"}, first)
	secondDocs := r.Render(cardtext.Line{Session: "s2", Data: "b"}, second)

	requireTree(t, richtext.PlainText(costing(t, "a3", 49, 40, 2000)), firstDocs.Asks[2].Why, "expected the third why of the first line as plain text")
	requireTree(t, richtext.Markdown(costing(t, "b1", 49, 40, 2000)), secondDocs.Asks[0].Why, "expected the first why of the second line, on a fresh budget, as markdown")
	requireTree(t, richtext.Markdown(costing(t, "b2", 49, 40, 2000)), secondDocs.Asks[1].Why, "expected the second why of the second line as markdown")
	requireTree(t, richtext.PlainText(costing(t, "b3", 49, 40, 2000)), secondDocs.Asks[2].Why, "expected the third why of the second line as plain text")
}

func TestRenderer_Render_ordinary_prose_goes_through_markdown_however_many_there_are(t *testing.T) {
	r, texts := recordingRenderer()
	prose := "first line\nsecond line"
	ask := cardtext.AskTexts{Why: prose, Details: []string{prose}}

	docs := r.Render(cardtext.Line{Data: "a"}, cardtext.Texts{Briefing: prose, Asks: []cardtext.AskTexts{ask, ask, ask, ask, ask, ask, ask, ask, ask}})

	require.Len(t, *texts, 19, "expected the briefing and nine whys and nine details, each through markdown")
	requireTree(t, richtext.Markdown(prose), docs.Asks[8].Why, "expected the last why as markdown")
	requireTree(t, richtext.Markdown(prose), docs.Asks[8].Details[0], "expected the last detail as markdown")
}

func TestRenderer_Render_a_text_shown_plain_for_its_length_costs_nothing(t *testing.T) {
	r, _ := recordingRenderer()
	briefing := strings.Repeat("abcde\n", 4090)
	why := "|a|b|\n|-|-|\n|1|2|"
	require.Equal(t, 4090, richtext.TableCells(briefing), "expected the table cost of the over-long briefing")
	require.Equal(t, 12, richtext.TableCells(why), "expected the table cost of the why")

	docs := r.Render(cardtext.Line{Data: "a"}, cardtext.Texts{Briefing: briefing, Asks: []cardtext.AskTexts{{Why: why}}})

	requireTree(t, richtext.PlainText(briefing), docs.Briefing, "expected the briefing, over 20,000 bytes, as plain text")
	requireTree(t, richtext.Markdown(why), docs.Asks[0].Why, "expected the why, which fits because the plain briefing cost nothing, as markdown")
	requireTableBlock(t, docs.Asks[0].Why, "the why")
}
