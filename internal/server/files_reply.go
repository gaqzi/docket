package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf16"

	"docket/internal/richtext"
)

// colouredFloor is the size up to which a coloured reply keeps its tokens,
// however much they grow it. A reply of up to 16 KiB takes 0.13 s at 1 Mbit/s,
// so it never meets fileWriteTimeout, and a small file must still show coloured.
const colouredFloor = 16 << 10

// textReply is the reply for a text file.
type textReply struct {
	Path   string        `json:"path"`
	Kind   string        `json:"kind"`
	Text   string        `json:"text"`
	Tokens []tokenLength `json:"tokens,omitempty"`
}

// tokenLength is a token as sent: its class and the length of its text. The
// text itself is sent once, in the reply's text.
type tokenLength [2]any

// tokenLengths gives each token's class and length. The length counts UTF-16
// code units, as the page's String does: two for a rune outside the Basic
// Multilingual Plane, where Go's len counts bytes.
func tokenLengths(tokens []richtext.Token) []tokenLength {
	var lengths []tokenLength
	for _, token := range tokens {
		units := 0
		for _, r := range token.Text {
			units += utf16.RuneLen(r)
		}
		lengths = append(lengths, tokenLength{token.Class, units})
	}

	return lengths
}

// encodedReply is a reply's body as it goes over the wire.
type encodedReply struct {
	body    []byte
	gzipped bool
}

// encodeTextReply encodes reply, gzipped when compress is set. The tokens are
// left out when the reply with them, as sent, is larger than colouredFloor and
// larger than the reply without them uncompressed, so that a large coloured
// file opens wherever a plain one does.
func encodeTextReply(reply textReply, compress bool) (encodedReply, error) {
	uncoloured := reply
	uncoloured.Tokens = nil
	plain, err := encodeJSON(uncoloured)
	if err != nil {
		return encodedReply{}, fmt.Errorf("cannot encode the reply for %s: %w", reply.Path, err)
	}
	if len(reply.Tokens) > 0 {
		coloured, err := encodeBody(reply, compress)
		if err != nil {
			return encodedReply{}, fmt.Errorf("cannot encode the coloured reply for %s: %w", reply.Path, err)
		}
		if len(coloured.body) <= max(len(plain), colouredFloor) {
			return coloured, nil
		}
	}
	encoded, err := encodeBody(uncoloured, compress)
	if err != nil {
		return encodedReply{}, fmt.Errorf("cannot compress the reply for %s: %w", reply.Path, err)
	}

	return encoded, nil
}

// encodeBody is encodeJSON, gzipped when compress is set.
func encodeBody(reply textReply, compress bool) (encodedReply, error) {
	body, err := encodeJSON(reply)
	if err != nil || !compress {
		return encodedReply{body: body}, err
	}
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write(body); err != nil {
		return encodedReply{}, fmt.Errorf("cannot gzip %d bytes: %w", len(body), err)
	}
	if err := w.Close(); err != nil {
		return encodedReply{}, fmt.Errorf("cannot gzip %d bytes: %w", len(body), err)
	}

	return encodedReply{body: packed.Bytes(), gzipped: true}, nil
}

// encodeJSON encodes body as request.Answer does.
func encodeJSON(body any) ([]byte, error) {
	var out bytes.Buffer
	if err := json.NewEncoder(&out).Encode(body); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// acceptsGzip reports whether the Accept-Encoding header lines name gzip with a
// weight above nought.
func acceptsGzip(header []string) bool {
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

// writeTextReply writes an encoded text reply. A failed write is the reader's
// loss alone, as in request.Answer.
func writeTextReply(w http.ResponseWriter, status int, reply encodedReply) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Vary", "Accept-Encoding")
	w.Header().Set("Content-Length", strconv.Itoa(len(reply.body)))
	if reply.gzipped {
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.WriteHeader(status)
	_, _ = w.Write(reply.body) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}
