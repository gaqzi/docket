package request

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"docket/internal/errout"
)

// MaxBody caps the JSON body of a request that carries one, and a hand-off
// file; the message the server logs for a larger one says 1 MiB.
const MaxBody = 1 << 20

var sessionPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

var changePattern = regexp.MustCompile(`^[A-Za-z0-9:-]{1,80}$`)

// IsJSON reports whether the request's Content-Type is application/json.
func IsJSON(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}

// Read reads all of the request's body, at most MaxBody bytes of it, and
// decodes its JSON into into. A byte that is not UTF-8, or half of a character,
// is read as U+FFFD, and a name into does not have is passed over. A body that
// did not arrive whole fails with an *UnreadError, which holds an
// *http.MaxBytesError for one over MaxBody.
func Read(w http.ResponseWriter, r *http.Request, into any) error {
	body, err := readAll(w, r)
	if err != nil {
		return err
	}
	return decode(body, into)
}

// ReadOptional is Read for a request that need not send a body: an empty one
// leaves into as it is.
func ReadOptional(w http.ResponseWriter, r *http.Request, into any) error {
	body, err := readAll(w, r)
	if err != nil || len(body) == 0 {
		return err
	}
	return decode(body, into)
}

// UnreadError is a body that did not arrive whole.
type UnreadError struct {
	Cause error
}

func (e *UnreadError) Error() string { return "cannot read the body: " + e.Cause.Error() }

// Unwrap returns Cause.
func (e *UnreadError) Unwrap() error { return e.Cause }

func readAll(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	if err != nil {
		return nil, &UnreadError{Cause: err}
	}
	return body, nil
}

func decode(body []byte, into any) error {
	return json.Unmarshal(body, into, jsontext.AllowInvalidUTF8(true))
}

// RefuseBody answers a body that could not be decoded: 413 when it was
// over the cap, else 400.
func RefuseBody(w http.ResponseWriter, err error) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		Refuse(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("body is over %d bytes", MaxBody))
		return
	}
	Refuse(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
}

// Page returns the id in the request's Docket-Page header. It answers, and
// returns false, on a request without one.
func Page(w http.ResponseWriter, r *http.Request) (string, bool) {
	page := r.Header.Get("Docket-Page")
	if page == "" {
		Refuse(w, http.StatusBadRequest, "missing Docket-Page header")
		return "", false
	}
	return page, true
}

// Change returns the request's Docket-Change id, "" when it has no such
// header. It answers, and returns false, on more than one such header or an id
// that is not valid.
func Change(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.Header.Values("Docket-Change")
	if len(values) == 0 {
		return "", true
	}
	if len(values) > 1 || !changePattern.MatchString(values[0]) {
		Refuse(w, http.StatusBadRequest, "Docket-Change is not valid")
		return "", false
	}
	return values[0], true
}

// SessionViolation returns why session is not a session id, or "".
func SessionViolation(session string) string {
	if !sessionPattern.MatchString(session) {
		return "session must be 1 to 128 letters, digits, dots, underscores or hyphens"
	}
	return ""
}

// OneLineViolation returns the text of the rule value breaks as the named
// field, or "": at most limit bytes and no control characters.
func OneLineViolation(field, value string, limit int) string {
	if v := LengthViolation(field, value, limit); v != "" {
		return v
	}
	for _, c := range value {
		if errout.BreaksLine(c) {
			return fmt.Sprintf("%s must not contain control characters such as line breaks or tabs.", field)
		}
	}
	return ""
}

// LengthViolation returns the text of the rule value breaks as the named
// field, or "": at most limit bytes.
func LengthViolation(field, value string, limit int) string {
	if len(value) > limit {
		return fmt.Sprintf("%s is %d bytes; the limit is %d.", field, len(value), limit)
	}
	return ""
}

// SinceSeq returns the seq the query's since names, nil when it has none.
func SinceSeq(query url.Values) (*uint64, error) {
	if !query.Has("since") {
		return nil, nil
	}
	seq, err := strconv.ParseUint(query.Get("since"), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("since must be a non-negative integer, got %q", query.Get("since"))
	}
	return &seq, nil
}

// EntityTags lists the tags of the If-None-Match header values, without any
// weak prefix.
func EntityTags(values []string) []string {
	var tags []string
	for _, value := range values {
		for candidate := range strings.SplitSeq(value, ",") {
			if tag := strings.TrimPrefix(strings.TrimSpace(candidate), "W/"); tag != "" {
				tags = append(tags, tag)
			}
		}
	}
	return tags
}

// IfNoneMatchHits reports whether any If-None-Match header value is "*" or
// lists etag, comparing weakly as RFC 9110 requires for If-None-Match.
func IfNoneMatchHits(values []string, etag string) bool {
	tags := EntityTags(values)
	return slices.Contains(tags, "*") || slices.Contains(tags, etag)
}

// AcceptsGzip reports whether the Accept-Encoding header lines name gzip with a
// weight above nought.
func AcceptsGzip(header []string) bool {
	for coding := range strings.SplitSeq(strings.Join(header, ","), ",") {
		name, params, _ := strings.Cut(coding, ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		weight, weighted := strings.CutPrefix(strings.TrimSpace(params), "q=")
		if !weighted {
			return true
		}
		q, err := strconv.ParseFloat(weight, 64)

		return err == nil && q > 0
	}

	return false
}
