package server

import (
	"encoding/json"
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

type jsonObject = map[string]json.RawMessage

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

func resolveModel(held *things.Things, raw json.RawMessage) (json.RawMessage, error) {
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
	return json.Marshal(model)
}

func resolveMessages(held *things.Things, raw json.RawMessage) (json.RawMessage, error) {
	var messages []json.RawMessage
	if err := json.Unmarshal(raw, &messages); err != nil {
		return nil, fmt.Errorf("cannot decode the messages: %w", err)
	}
	for i, sent := range messages {
		resolved, err := resolveMessage(held, sent)
		if err != nil {
			return nil, err
		}
		messages[i] = resolved
	}
	return json.Marshal(messages)
}

func resolveMessage(held *things.Things, raw json.RawMessage) (json.RawMessage, error) {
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
	return json.Marshal(message)
}

// resolveBoard returns the board with its card references replaced. A board
// that holds one must carry, as tag, an ETag of the log line held at its seq.
func resolveBoard(held *things.Things, raw json.RawMessage, tag string) (json.RawMessage, error) {
	var view jsonObject
	var sessions []jsonObject
	if !decodes(raw, &view) || !decodes(view["sessions"], &sessions) {
		return raw, nil
	}
	named := false
	for _, session := range sessions {
		var threads []json.RawMessage
		if !decodes(session["cards"], &threads) {
			continue
		}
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
				return nil, err
			}
			thread, err := heldThread(held, ref)
			if err != nil {
				return nil, err
			}
			threads[i], named = thread, true
		}
		encoded, err := json.Marshal(threads)
		if err != nil {
			return nil, fmt.Errorf("cannot encode the cards: %w", err)
		}
		session["cards"] = encoded
	}
	if !named {
		return raw, nil
	}
	if err := checkSameLog(held, view["seq"], tag); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(sessions)
	if err != nil {
		return nil, fmt.Errorf("cannot encode the sessions: %w", err)
	}
	view["sessions"] = encoded
	return json.Marshal(view)
}

func checkSameLog(held *things.Things, rawSeq json.RawMessage, tag string) error {
	var seq int
	if err := json.Unmarshal(rawSeq, &seq); err != nil {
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
func decodeCardRef(sent json.RawMessage, fields jsonObject) (cardRef, error) {
	var ref cardRef
	known := []string{"open", "later", "answered", "sent", "withdrawn"}
	if err := json.Unmarshal(sent, &ref); err != nil {
		return cardRef{}, refused("page is not valid: cannot decode the reference to thread %s: %v", fields["cardRef"], err)
	}
	if ref.Ref == nil || !slices.Contains(known, ref.Status) {
		return cardRef{}, refused("page is not valid: cannot use the reference to thread %s, status sent: %s",
			fields["cardRef"], fields["status"])
	}
	return ref, nil
}

// heldThread encodes the thread the reference names under the reference's status
// and answer; a sent or withdrawn thread keeps its own answer. The quote of a
// thread that has one takes the answer the reference gives for it, whatever the
// status.
func heldThread(held *things.Things, ref cardRef) (json.RawMessage, error) {
	thread, ok := held.Thread.View(*ref.Ref)
	if !ok {
		return nil, &log.RefusalError{Kind: log.Conflict, Text: fmt.Sprintf("page names thread %s that docket does not have", *ref.Ref)}
	}
	thread.Status = ref.Status
	if ref.Status != "sent" && ref.Status != "withdrawn" {
		thread.Answer = ref.Answer
	}
	if thread.Follows != nil && ref.Follows != nil {
		thread.Follows.Answer = ref.Follows.Answer
	}
	encoded, err := json.Marshal(thread)
	if err != nil {
		return nil, fmt.Errorf("cannot encode card %s: %w", thread.ID, err)
	}
	return encoded, nil
}

// stringOf is the JSON string raw holds, "" when it holds none.
func stringOf(raw json.RawMessage) string {
	var s string
	if !decodes(raw, &s) {
		return ""
	}
	return s
}

// decodes reports whether raw decodes into the value into points at.
func decodes(raw json.RawMessage, into any) bool {
	return json.Unmarshal(raw, into) == nil
}
