package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/session"
)

const busyState = `{"status":"busy","project":"/work/shop"}`

// messaged is the page's message to the session.
func messaged(seq int, session, batch, text string) log.Line {
	return line(seq, "p1", logline.ActionMessaged, `{"session":"`+session+`","batch":"`+batch+`","text":"`+text+`"}`)
}

// claimedMessage is the claim of a message.
func claimedMessage(seq int, session, batch string) log.Line {
	return line(seq, session, "batch.claimed", `{"batch":"`+batch+`","format":"kind","kind":"message"}`)
}

func ended(seq int, session string) log.Line { return plain(seq, session, logline.ActionEnded) }

// refusalOf is err as a refusal, nil for no error.
func refusalOf(t *testing.T, err error) *log.RefusalError {
	t.Helper()
	if err == nil {
		return nil
	}
	var refusal *log.RefusalError
	require.ErrorAs(t, err, &refusal, "expected a RefusalError")
	return refusal
}

func overSession(how string) *log.RefusalError {
	return &log.RefusalError{Kind: log.Conflict, Text: "session s1 " + how}
}

func TestState_NextBatch_gives_a_resumed_session_the_message_from_before_its_end(t *testing.T) {
	t.Parallel()
	s := apply(t, said(1, "s1", busyState), messaged(2, "s1", "b1", "Continue"), ended(3, "s1"))
	got, waits := s.Prompts.NextBatch("s1")

	applyNext(t, s, claimedMessage(0, "s1", "b1"))

	require.True(t, waits, "expected a batch for s1")
	require.Equal(t, session.Batch{ID: "b1", Text: "Continue", Kind: "message"}, got, "expected the message")
	require.Equal(t, overSession("has ended"), refusalOf(t, s.CheckMessage("s1")), "expected no new message taken")
}
