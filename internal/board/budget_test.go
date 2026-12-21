package board

// These tests assume richtext.TableCells(string) int, richtext.Cost(string) int
// (the cells a text spends: 0 for a text over Markdown's source limit, else
// its TableCells) and richtext.PlainText(string) []Block, and a budget of 4,096 table cells per
// posted line spent in order on the briefing, then each ask's why and detail
// bodies. They stay serial because they swap the package-level markdown seam.

import (
	"encoding/json"
	"strings"
	"testing"

	"docket/internal/log"
	"docket/internal/richtext"
)

// costing returns a table text of lines lines whose first header cell is tag
// and whose every line holds pipes pipes, so its table cost is (pipes+1) x lines.
func costing(t *testing.T, tag string, pipes, lines, cost int) string {
	t.Helper()
	cols := pipes - 1
	row := func(cell string) string { return "|" + strings.Repeat(cell+"|", cols) }
	text := "|" + tag + "|" + strings.Repeat("a|", cols-1) + "\n" + row("-") + strings.Repeat("\n"+row("1"), lines-2)
	requireEqual(t, cost, richtext.TableCells(text), "the table cost of the text "+tag)
	return text
}

type budgetAsk struct {
	why     string
	details []string
}

// budgetLine is an asks.posted line of the briefing and one ask per entry, the
// asks named tag1, tag2 and so on.
func budgetLine(t *testing.T, session string, seq int, tag, briefing string, asks ...budgetAsk) log.Line {
	t.Helper()
	p := Posted{Project: "docket", Source: "epic", Briefing: briefing}
	for i, a := range asks {
		ask := Ask{ID: tag + string(rune('1'+i)), Question: "q", Options: []string{"a", "b"}, Why: a.why}
		for _, body := range a.details {
			ask.Details = append(ask.Details, Detail{Title: "t", Body: body})
		}
		p.Asks = append(p.Asks, ask)
	}
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return log.Line{Seq: seq, Session: session, Action: ActionPosted, Data: data}
}

func cardOf(t *testing.T, s *State, id string) Card {
	t.Helper()
	for _, sess := range s.ChangedSince(0).Sessions {
		for _, c := range sess.Cards {
			if c.ID == id {
				return c
			}
		}
	}
	t.Fatalf("expected a card %s on the board", id)
	return Card{}
}

func TestState_Apply_RendersAWhyPlainOnceTheLineHasSpentItsCellBudget(t *testing.T) {
	texts := countRenders(t)
	s := New()
	w1, w2, w3 := costing(t, "w1", 49, 40, 2000), costing(t, "w2", 49, 40, 2000), costing(t, "w3", 49, 40, 2000)

	mustNoError(t, s.Apply(budgetLine(t, "s1", 1, "a", "b", budgetAsk{why: w1}, budgetAsk{why: w2}, budgetAsk{why: w3, details: []string{"d3"}})))

	requireSameTexts(t, []string{"b", w1, w2, "d3"}, texts, "the briefing, the first two whys and the small detail through markdown, the third why not")
	requireEqual(t, richtext.Markdown(w1), cardOf(t, s, "a1").WhyDoc, "the first why, at 2,001 of 4,096, as markdown")
	requireEqual(t, richtext.Markdown(w2), cardOf(t, s, "a2").WhyDoc, "the second why, at 4,001 of 4,096, as markdown")
	requireEqual(t, richtext.PlainText(w3), cardOf(t, s, "a3").WhyDoc, "the third why, which would reach 6,001, as plain text")
	requireEqual(t, richtext.Markdown("d3"), cardOf(t, s, "a3").Details[0].BodyDoc, "the detail after the plain why, which still fits, as markdown")
}

func TestState_Apply_CountsTheBriefingFirstAndChargesNothingForAPlainText(t *testing.T) {
	texts := countRenders(t)
	s := New()
	br := costing(t, "br", 29, 100, 3000)
	w1, w2, w3 := costing(t, "w1", 49, 30, 1500), costing(t, "w2", 49, 20, 1000), costing(t, "w3", 49, 20, 1000)

	mustNoError(t, s.Apply(budgetLine(t, "s1", 1, "a", br, budgetAsk{why: w1}, budgetAsk{why: w2}, budgetAsk{why: w3})))

	requireSameTexts(t, []string{br, w2}, texts, "the briefing and the second why through markdown only")
	requireEqual(t, richtext.Markdown(br), cardOf(t, s, "a1").BriefingDoc, "the briefing, spent first at 3,000, as markdown")
	requireEqual(t, richtext.PlainText(w1), cardOf(t, s, "a1").WhyDoc, "the first why, which would reach 4,500, as plain text")
	requireEqual(t, richtext.Markdown(w2), cardOf(t, s, "a2").WhyDoc, "the second why, at 4,000 because the plain one cost nothing, as markdown")
	requireEqual(t, richtext.PlainText(w3), cardOf(t, s, "a3").WhyDoc, "the third why, which would reach 5,000, as plain text")
}

func TestState_Apply_GivesEachPostedLineItsOwnCellBudget(t *testing.T) {
	countRenders(t)
	s := New()
	first := budgetLine(t, "s1", 1, "a", "b", budgetAsk{why: costing(t, "a1", 49, 40, 2000)}, budgetAsk{why: costing(t, "a2", 49, 40, 2000)}, budgetAsk{why: costing(t, "a3", 49, 40, 2000)})
	second := budgetLine(t, "s2", 2, "b", "b", budgetAsk{why: costing(t, "b1", 49, 40, 2000)}, budgetAsk{why: costing(t, "b2", 49, 40, 2000)}, budgetAsk{why: costing(t, "b3", 49, 40, 2000)})

	mustNoError(t, s.Apply(first))
	mustNoError(t, s.Apply(second))

	requireEqual(t, richtext.PlainText(costing(t, "a3", 49, 40, 2000)), cardOf(t, s, "a3").WhyDoc, "the third why of the first line as plain text")
	requireEqual(t, richtext.Markdown(costing(t, "b1", 49, 40, 2000)), cardOf(t, s, "b1").WhyDoc, "the first why of the second line, on a fresh budget, as markdown")
	requireEqual(t, richtext.Markdown(costing(t, "b2", 49, 40, 2000)), cardOf(t, s, "b2").WhyDoc, "the second why of the second line as markdown")
	requireEqual(t, richtext.PlainText(costing(t, "b3", 49, 40, 2000)), cardOf(t, s, "b3").WhyDoc, "the third why of the second line as plain text")
}

func TestState_Apply_RendersOrdinaryProseThroughMarkdownHoweverManyThereAre(t *testing.T) {
	texts := countRenders(t)
	s := New()
	prose := "first line\nsecond line"
	var asks []budgetAsk
	for range 9 {
		asks = append(asks, budgetAsk{why: prose, details: []string{prose}})
	}

	mustNoError(t, s.Apply(budgetLine(t, "s1", 1, "a", prose, asks...)))

	requireEqual(t, 19, len(*texts), "the briefing and nine whys and nine details, each through markdown")
	requireEqual(t, richtext.Markdown(prose), cardOf(t, s, "a9").WhyDoc, "the last why as markdown")
	requireEqual(t, richtext.Markdown(prose), cardOf(t, s, "a9").Details[0].BodyDoc, "the last detail as markdown")
}

func requireTableBlock(t *testing.T, blocks []richtext.Block, msg string) {
	t.Helper()
	raw, err := json.Marshal(blocks)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"kind":"table"`) {
		t.Fatalf("expected %s to hold a table block, got %s", msg, raw)
	}
}

func TestState_Apply_ChargesNothingForATextMarkdownShowsPlainForItsLength(t *testing.T) {
	countRenders(t)
	s := New()
	briefing := strings.Repeat("abcde\n", 4090)
	why := "|a|b|\n|-|-|\n|1|2|"
	requireEqual(t, 4090, richtext.TableCells(briefing), "the table cost of the over-long briefing")
	requireEqual(t, 12, richtext.TableCells(why), "the table cost of the why")

	mustNoError(t, s.Apply(budgetLine(t, "s1", 1, "a", briefing, budgetAsk{why: why})))

	requireEqual(t, richtext.PlainText(briefing), cardOf(t, s, "a1").BriefingDoc, "the briefing, over 20,000 bytes, as plain text")
	requireEqual(t, richtext.Markdown(why), cardOf(t, s, "a1").WhyDoc, "the why, which fits because the plain briefing cost nothing, as markdown")
	requireTableBlock(t, cardOf(t, s, "a1").WhyDoc, "the why")
}
