package notification

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
)

// ForAsks is the message that tells of one call of asks.
func ForAsks(source string, count int, first string) ([]byte, error) {
	noun := "threads"
	if count == 1 {
		noun = "thread"
	}
	message, err := pushMessage(map[string]string{"title": fmt.Sprintf("%d %s from %s", count, noun, source), "body": first})
	if err != nil {
		return nil, fmt.Errorf("cannot encode the message of %d asks from %s: %w", count, source, err)
	}
	return message, nil
}

// ForWaiting is the message that tells that the session, named name or ""
// without a name, waits for waitingFor in its terminal.
func ForWaiting(session, name, waitingFor string) ([]byte, error) {
	title := cmp.Or(name, firstRunes(session, 8))
	if short := firstRunes(title, 100); short != title {
		title = short + "…"
	}
	message, err := pushMessage(map[string]string{"title": title + " is waiting for you",
		"body": cmp.Or(waitingFor, "It has a prompt in its terminal."), "screen": "work"})
	if err != nil {
		return nil, fmt.Errorf("cannot encode the message of the waiting session %s: %w", session, err)
	}
	return message, nil
}

// firstRunes returns the first n characters of s, or all of a shorter s.
func firstRunes(s string, n int) string {
	runes := []rune(s)
	return string(runes[:min(n, len(runes))])
}

// pushMessage encodes the fields of a message a device gets.
func pushMessage(fields map[string]string) ([]byte, error) {
	var message bytes.Buffer
	encoder := json.NewEncoder(&message)
	// Escaped as six bytes each, <, > and & could overfill a push record.
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(fields); err != nil {
		return nil, err
	}
	return message.Bytes(), nil
}
