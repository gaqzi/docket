// Package request is who may call, how a request is read, how a no is said, and
// "nothing new since you last asked".
package request

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"time"

	"docket/internal/errout"
	"docket/internal/log"
)

// Failures answers requests that failed.
type Failures struct {
	// Stderr takes the cause of a PublicError.
	Stderr io.Writer
	// Stopping is the error for which nothing is answered.
	Stopping error
}

// Write answers a request that failed with err. Stopping gets no answer, as the
// stop is about to cut the connection.
func (f Failures) Write(w http.ResponseWriter, err error) {
	if errors.Is(err, f.Stopping) {
		// A writer that cannot be cut is answered as for any failure.
		if CutByDeadline(w) {
			return
		}
	}
	if refusal, ok := errors.AsType[*log.RefusalError](err); ok {
		status := map[log.RefusalKind]int{log.Invalid: http.StatusBadRequest, log.NotFound: http.StatusNotFound, log.Conflict: http.StatusConflict}[refusal.Kind]
		Refuse(w, status, refusal.Text)
		return
	}
	if public, ok := errors.AsType[*PublicError](err); ok {
		errout.Printf(f.Stderr, "%s: %v\n", public.Text, public.Cause)
		Refuse(w, http.StatusInternalServerError, public.Text)
		return
	}
	Refuse(w, http.StatusInternalServerError, err.Error())
}

// CutByDeadline gives the request's connection a write deadline long past, which
// lets nothing out and closes it. It reports false for a writer that takes no
// deadline, which the caller has still to answer.
func CutByDeadline(w http.ResponseWriter) bool {
	return http.NewResponseController(w).SetWriteDeadline(time.Unix(1, 0)) == nil
}

// PublicError is a failure whose text is safe to answer with; Cause holds the
// detail that is only written to stderr.
type PublicError struct {
	Text  string
	Cause error
}

func (e *PublicError) Error() string { return e.Text }

// Unwrap returns Cause.
func (e *PublicError) Unwrap() error { return e.Cause }

// Refuse answers the status with text as the error.
func Refuse(w http.ResponseWriter, status int, text string) {
	Answer(w, status, map[string]string{"error": text})
}

// Answer answers the status with body as JSON, and a body it cannot encode with
// 500 and the error as Refuse says it, so that an empty reply is never taken for
// a good one.
func Answer(w http.ResponseWriter, status int, body any) {
	data, err := Encode(body)
	if err != nil {
		// Refuse's body is two strings, which always encode.
		Refuse(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(data) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}

// Encode is body as docket sends it in a reply: JSON as encoding/json/v2 writes
// it by default, so a list that was never set is [], with U+FFFD for a byte
// that is not UTF-8. It fails on a value JSON cannot hold. The options are added
// for bytes that are not sent.
func Encode(body any, options ...json.Options) ([]byte, error) {
	return json.Marshal(body, jsontext.AllowInvalidUTF8(true), json.JoinOptions(options...))
}
