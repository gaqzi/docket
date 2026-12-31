package server

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"

	"docket/internal/log"
	"docket/internal/things"
)

// The page part of a report may name a card docket holds by a card reference
// rather than send it: a card of a board with a cardRef key. What follows puts
// the held cards back, leaving every other value as sent, and refuses a
// reference it cannot use. A value that is not of the shape that can hold a
// reference is left as sent.

type jsonObject = map[string]jsontext.Value

// cardRef is a card as a report's page names it instead of sending it.
type cardRef struct {
	Ref    *string `json:"cardRef"`
	Status string  `json:"status"`
	Answer string  `json:"answer"`
	// Follows is nil when the reference gives nothing of a quote.
	Follows *quoteRef `json:"follows"`
}

// quoteRef is what a card reference gives of the card's quote.
type quoteRef struct {
	Answer string `json:"answer"`
}

// resolvePage returns the page with each card reference, in the model's board
// and in those of the messages, replaced by the card held, and without the
// model's boardTag. It fails with a Conflict *log.RefusalError for a board
// from another log or a card that is not held, and with an Invalid one for a
// board whose seq cannot be read or a card reference that does not decode to a
// card id and a known status.
func resolvePage(held *things.Things, page pageParts) (pageParts, error) {
	var err error
	if page.Model, err = resolveModel(held, page.Model); err != nil {
		return pageParts{}, fmt.Errorf("cannot resolve the model: %w", err)
	}
	if page.Messages, err = resolveMessages(held, page.Messages); err != nil {
		return pageParts{}, fmt.Errorf("cannot resolve the messages: %w", err)
	}
	return page, nil
}

func resolveModel(held *things.Things, raw jsontext.Value) (jsontext.Value, error) {
	var model jsonObject
	if !decodes(raw, &model) || model == nil {
		return raw, nil
	}
	tag := stringOf(model["boardTag"])
	delete(model, "boardTag")
	if sent, ok := model["board"]; ok {
		resolved, err := resolveBoard(held, sent, tag)
		if err != nil {
			return nil, err
		}
		model["board"] = resolved
	}
	return json.Marshal(model, pageText)
}

func resolveMessages(held *things.Things, raw jsontext.Value) (jsontext.Value, error) {
	var messages []jsontext.Value
	if err := json.Unmarshal(raw, &messages, pageText); err != nil {
		return nil, fmt.Errorf("cannot decode the messages: %w", err)
	}
	for i, sent := range messages {
		resolved, err := resolveMessage(held, sent)
		if err != nil {
			return nil, err
		}
		messages[i] = resolved
	}
	return json.Marshal(messages, pageText)
}

func resolveMessage(held *things.Things, raw jsontext.Value) (jsontext.Value, error) {
	var message jsonObject
	if !decodes(raw, &message) {
		return raw, nil
	}
	kind := stringOf(message["type"])
	sent, ok := message["board"]
	if !ok || (kind != "BoardLoaded" && kind != "BoardChanged") {
		return raw, nil
	}
	resolved, err := resolveBoard(held, sent, stringOf(message["tag"]))
	if err != nil {
		return nil, err
	}
	message["board"] = resolved
	return json.Marshal(message, pageText)
}

// resolveBoard returns the board with its card references replaced. A board
// that holds one must carry, as tag, an ETag of the log line held at its seq.
func resolveBoard(held *things.Things, raw jsontext.Value, tag string) (jsontext.Value, error) {
	var view jsonObject
	// shapes tells that each session is an object or null, and sent holds each
	// as sent: one that docket puts nothing into is left so.
	var shapes []jsonObject
	var sent []jsontext.Value
	if !decodes(raw, &view) || !decodes(view["sessions"], &shapes) || !decodes(view["sessions"], &sent) {
		return raw, nil
	}
	named := false
	for i, session := range shapes {
		cards, resolved, err := resolveCards(held, session["cards"])
		if err != nil {
			return nil, err
		}
		if !resolved {
			continue
		}
		session["cards"], named = cards, true
		if sent[i], err = json.Marshal(session, pageText); err != nil {
			return nil, fmt.Errorf("cannot encode the session: %w", err)
		}
	}
	if !named {
		return raw, nil
	}
	if err := checkSameLog(held, view["seq"], tag); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(sent, pageText)
	if err != nil {
		return nil, fmt.Errorf("cannot encode the sessions: %w", err)
	}
	view["sessions"] = encoded
	return json.Marshal(view, pageText)
}

// resolveCards returns the cards with each card reference replaced, and whether
// they held one.
func resolveCards(held *things.Things, raw jsontext.Value) (jsontext.Value, bool, error) {
	var threads []jsontext.Value
	if !decodes(raw, &threads) {
		return raw, false, nil
	}
	named := false
	for i, sent := range threads {
		var fields jsonObject
		if !decodes(sent, &fields) {
			continue
		}
		if _, isRef := fields["cardRef"]; !isRef {
			continue
		}
		ref, err := decodeCardRef(sent, fields)
		if err != nil {
			return nil, false, err
		}
		thread, err := heldThread(held, ref)
		if err != nil {
			return nil, false, err
		}
		threads[i], named = thread, true
	}
	if !named {
		return raw, false, nil
	}
	encoded, err := json.Marshal(threads, pageText)
	if err != nil {
		return nil, false, fmt.Errorf("cannot encode the cards: %w", err)
	}
	return encoded, true, nil
}

func checkSameLog(held *things.Things, rawSeq jsontext.Value, tag string) error {
	var seq int
	if err := json.Unmarshal(rawSeq, &seq, pageText); err != nil {
		return refused("page is not valid: board seq %q: %v", rawSeq, err)
	}
	if !strings.HasPrefix(tag, `"`+held.LineID(seq)) {
		return &log.RefusalError{Kind: log.Conflict, Text: fmt.Sprintf("page holds the board at seq %d from another log", seq)}
	}
	return nil
}

// decodeCardRef decodes sent, whose members are fields. It fails with an
// Invalid *log.RefusalError if it does not decode, or unless it names a card
// id and a known status.
func decodeCardRef(sent jsontext.Value, fields jsonObject) (cardRef, error) {
	var ref cardRef
	known := []string{"open", "later", "answered", "sent", "withdrawn"}
	if err := json.Unmarshal(sent, &ref, pageText); err != nil {
		return cardRef{}, refused("page is not valid: cannot decode the reference to thread %s: %v", fields["cardRef"], err)
	}
	if ref.Ref == nil || !slices.Contains(known, ref.Status) {
		return cardRef{}, refused("page is not valid: cannot use the reference to thread %s, status sent: %s",
			fields["cardRef"], fields["status"])
	}
	return ref, nil
}

// heldThread encodes the thread the reference names as seen with the status and
// answers the reference gives.
func heldThread(held *things.Things, ref cardRef) (jsontext.Value, error) {
	thread, ok := held.Thread.View(*ref.Ref)
	if !ok {
		return nil, &log.RefusalError{Kind: log.Conflict, Text: fmt.Sprintf("page names thread %s that docket does not have", *ref.Ref)}
	}
	var quoted *string
	if ref.Follows != nil {
		quoted = &ref.Follows.Answer
	}
	encoded, err := json.Marshal(thread.AsSeen(ref.Status, ref.Answer, quoted), pageText)
	if err != nil {
		return nil, fmt.Errorf("cannot encode card %s: %w", thread.ID, err)
	}
	return encoded, nil
}

// stringOf is the JSON string raw holds, "" when it holds none.
func stringOf(raw jsontext.Value) string {
	var s string
	if !decodes(raw, &s) {
		return ""
	}
	return s
}

// decodes reports whether raw decodes into the value into points at.
func decodes(raw jsontext.Value, into any) bool {
	return json.Unmarshal(raw, into, pageText) == nil
}
