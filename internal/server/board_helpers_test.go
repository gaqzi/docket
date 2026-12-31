package server_test

import (
	"encoding/json/jsontext"
	"maps"
	"runtime"
	"strings"

	"docket/internal/backlog/scheduler"
)

// unsetSlots is the slots of a server given no count and no cores, with no number
// set.
func unsetSlots() map[string]any {
	cores := runtime.NumCPU()
	return slotsShown(float64(scheduler.MaxRuns(cores)), float64(cores))
}

// emptyBoard is the reply of a board with no session, at the seq.
func emptyBoard(seq int) map[string]any {
	return map[string]any{"seq": seq, "sessions": []any{}, "home": "", "units": []any{}, "running": []any{},
		"scheduler": map[string]any{"on": false, "runs": []any{}, "slots": unsetSlots()}, "reports": []any{}, "prefixes": []any{}, "feed": []any{}}
}

// boardWith is the JSON of emptyBoard at the seq with the fields set.
func boardWith(seq int, fields map[string]any) string {
	board := emptyBoard(seq)
	maps.Copy(board, fields)
	return mustJSONString(board)
}

// para is the tree of a text of one plain line.
func para(text string) string {
	return `[{"kind":"paragraph","inlines":[{"kind":"text","text":"` + text + `"}]}]`
}

// shopCard is the card JSON for a card posted with okAsk by story-1 of the shop session.
func shopCard(id, question, status, answer string) string {
	return `{"id":"` + id + `","source":"story-1","briefing":"` + briefing + `","briefingDoc":` + para(briefing) + `,"kind":"story","question":"` + question + `","options":["8080","9090"],` +
		`"recommendation":"Use 8080","why":"It is free on every machine.","whyDoc":` + para("It is free on every machine.") + `,"details":[{"title":"Today","body":"We log everything at info.","bodyDoc":` + para("We log everything at info.") + `}],` +
		`"status":"` + status + `","answer":"` + answer + `"}`
}

// withUndo is the board JSON naming the card whose pick an undo would take back.
func withUndo(board, card string) string {
	return strings.TrimSuffix(board, "}") + `,"undo":"` + card + `"}`
}

// boardOf is the board JSON for one session holding the cards, at the seq. A
// card argument may be several cards with commas between them.
func boardOf(seq int, cards ...string) string {
	held := jsontext.Value("[" + strings.Join(cards, ",") + "]")
	return boardWith(seq, map[string]any{"sessions": []any{map[string]any{"session": "s1", "project": "/work/shop", "cards": held}}})
}

// loadedBoard is the JSON of a first load at seq with the sessions.
func (e *rexEnv) loadedBoard(seq int, sessions ...map[string]any) string {
	return boardWith(seq, map[string]any{"sessions": append([]map[string]any{}, sessions...), "home": e.home, "whole": true})
}
