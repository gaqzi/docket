package board

// These tests are internal because they count renders through the package
// seam `var markdown func(string) []richtext.Block`. They stay serial because
// they swap that package-level seam.

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"docket/internal/log"
	"docket/internal/richtext"
)

func requireEqual(t *testing.T, want, got any, msg string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected %s\nwant %+v\ngot  %+v", msg, want, got)
	}
}

func requireSameTexts(t *testing.T, want []string, got *[]string, msg string) {
	t.Helper()
	w := slices.Sorted(slices.Values(want))
	g := slices.Sorted(slices.Values(*got))
	requireEqual(t, w, g, msg)
}

// countRenders swaps the markdown seam for a wrapper that records each text it
// is asked to render, and returns the recorded texts.
func countRenders(t *testing.T) *[]string {
	t.Helper()
	real := markdown
	var texts []string
	markdown = func(text string) []richtext.Block {
		texts = append(texts, text)
		return real(text)
	}
	t.Cleanup(func() { markdown = real })
	return &texts
}

// postedLine is an asks.posted line of one briefing and two asks, each with a
// why and one detail body, all five texts distinct by tag.
func postedLine(t *testing.T, seq int, tag string) log.Line {
	t.Helper()
	data, err := json.Marshal(Posted{
		Project:  "docket",
		Source:   "epic",
		Briefing: "briefing " + tag,
		Asks: []Ask{
			{ID: "c" + tag + "1", Question: "q1", Options: []string{"a", "b"}, Why: "why one " + tag,
				Details: []Detail{{Title: "t", Body: "body one " + tag}}},
			{ID: "c" + tag + "2", Question: "q2", Options: []string{"a", "b"}, Why: "why two " + tag,
				Details: []Detail{{Title: "t", Body: "body two " + tag}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return log.Line{Seq: seq, Session: "s1", Action: ActionPosted, Data: data}
}

func textsOf(tag string) []string {
	return []string{"briefing " + tag, "why one " + tag, "body one " + tag, "why two " + tag, "body two " + tag}
}

func mustNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

// wantTrees asserts that the two cards of the line tagged tag show the trees
// of that tag's texts.
func wantTrees(t *testing.T, s *State, tag string) {
	t.Helper()
	cards := s.ChangedSince(0).Sessions[0].Cards
	if len(cards) != 2 {
		t.Fatalf("expected the two asks of line %s as cards, got %d", tag, len(cards))
	}
	md := richtext.Markdown
	requireEqual(t, md("briefing "+tag), cards[0].BriefingDoc, "the briefing tree of line "+tag+" on card 1")
	requireEqual(t, md("briefing "+tag), cards[1].BriefingDoc, "the briefing tree of line "+tag+" on card 2")
	requireEqual(t, md("why one "+tag), cards[0].WhyDoc, "the why tree of line "+tag+" on card 1")
	requireEqual(t, md("why two "+tag), cards[1].WhyDoc, "the why tree of line "+tag+" on card 2")
	requireEqual(t, md("body one "+tag), cards[0].Details[0].BodyDoc, "the body tree of line "+tag+" on card 1")
	requireEqual(t, md("body two "+tag), cards[1].Details[0].BodyDoc, "the body tree of line "+tag+" on card 2")
}

func TestState_Apply_RendersEachTextOnceAfterCheck(t *testing.T) {
	texts := countRenders(t)
	s := New()
	l := postedLine(t, 1, "x")

	mustNoError(t, s.Check(l))
	mustNoError(t, s.Apply(l))

	requireSameTexts(t, textsOf("x"), texts, "each of the five texts rendered once across Check then Apply")
	wantTrees(t, s, "x")
}

func TestState_Apply_RendersEachTextOnceOnReplay(t *testing.T) {
	texts := countRenders(t)
	s := New()

	mustNoError(t, s.Apply(postedLine(t, 1, "x")))

	requireSameTexts(t, textsOf("x"), texts, "each of the five texts rendered once by Apply alone")
	wantTrees(t, s, "x")
}

func TestState_Apply_RendersItsOwnLineAfterCheckOfAnother(t *testing.T) {
	texts := countRenders(t)
	s := New()

	mustNoError(t, s.Check(postedLine(t, 1, "x")))
	mustNoError(t, s.Apply(postedLine(t, 1, "y")))

	requireSameTexts(t, append(textsOf("x"), textsOf("y")...), texts, "Check of x to render x and Apply of y to render y")
	wantTrees(t, s, "y")
}

func TestState_Apply_ShowsTheTreesOfTheLineAfterTwoChecks(t *testing.T) {
	countRenders(t)
	s := New()
	l := postedLine(t, 1, "x")

	mustNoError(t, s.Check(l))
	mustNoError(t, s.Check(l))
	mustNoError(t, s.Apply(l))

	wantTrees(t, s, "x")
}

func TestState_Apply_RendersOnceAfterARefusedCheck(t *testing.T) {
	texts := countRenders(t)
	s := New()
	refused := log.Line{Seq: 1, Session: "s1", Action: ActionPosted, Data: json.RawMessage(`{"asks": 5}`)}

	if s.Check(refused) == nil {
		t.Fatal("expected Check to refuse data whose asks is a number")
	}
	mustNoError(t, s.Apply(postedLine(t, 1, "y")))

	requireSameTexts(t, textsOf("y"), texts, "only the applied line's five texts rendered, none for the refused one")
	wantTrees(t, s, "y")
}
