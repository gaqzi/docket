// What the rows of one transcript say.

package cost

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"syscall"
	"time"
)

// run is what was read of one transcript.
type run struct {
	transcriptFile

	times []time.Time
	// messages holds the usage of each assistant message, by its id.
	messages map[string]usage
	// size is that of the file when it was opened.
	size int64
	// skipped is how many rows are not JSON.
	skipped int
}

// usage is what one message took of a model.
type usage struct {
	model  string
	tokens Tokens
	// at is when its row was written.
	at time.Time
}

// row is what is decoded of a transcript's row.
type row struct {
	Type      string     `json:"type"`
	Timestamp time.Time  `json:"timestamp"`
	Message   rowMessage `json:"message"`
}

type rowMessage struct {
	ID    string   `json:"id"`
	Model string   `json:"model"`
	Usage rowUsage `json:"usage"`
}

type rowUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
}

// asWritten takes what another program wrote with a byte that is not UTF-8, or
// half a character, and reads U+FFFD in its place.
var asWritten = jsontext.AllowInvalidUTF8(true)

// rowOptions reads a row in which a value of another shape than expected is
// passed over and leaves its field empty, so that the rest of it counts. A time
// that is a text but no time still fails the row.
var rowOptions = json.JoinOptions(asWritten, json.WithUnmarshalers(json.JoinUnmarshalers(
	onlyFrom[row]('{'), onlyFrom[rowMessage]('{'), onlyFrom[rowUsage]('{'),
	onlyFrom[string]('"'), onlyFrom[time.Time]('"'),
	json.UnmarshalFromFunc(wholeNumber),
)))

// onlyFrom has a T read as usual from a value of the kind, and passes over any
// other.
func onlyFrom[T any](kind jsontext.Kind) *json.Unmarshalers {
	return json.UnmarshalFromFunc(func(dec *jsontext.Decoder, _ *T) error {
		if dec.PeekKind() == kind {
			return errors.ErrUnsupported
		}
		return dec.SkipValue()
	})
}

// wholeNumber reads a whole number, and passes over any other value.
func wholeNumber(dec *jsontext.Decoder, into *int64) error {
	value, err := dec.ReadValue()
	if err != nil {
		return err
	}
	var number int64
	if json.Unmarshal(value, &number) == nil {
		*into = number
	}
	return nil
}

// readRun reads a transcript, if it was changed after changedAfter. found is
// false when it was not. It fails when the transcript cannot be read, one that
// is gone since it was listed included, or its meta file could not be taken.
func readRun(t transcriptFile, changedAfter time.Time) (read run, found bool, err error) {
	if t.metaErr != nil {
		return run{}, false, t.metaErr
	}
	file, info, err := openRegular(t.path)
	if err != nil {
		return run{}, false, fmt.Errorf("read a transcript: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if !info.ModTime().After(changedAfter) {
		return run{}, false, nil
	}
	read = run{transcriptFile: t, size: info.Size(), messages: map[string]usage{}}
	if err := eachRow(file, read.addRow); err != nil {
		return run{}, false, fmt.Errorf("read the transcript %s: %w", t.path, err)
	}
	return read, true, nil
}

// openRegular opens a file that another program writes, and returns what it is.
// It fails, naming the file, unless it is a regular one. The open does not wait,
// as that of a named pipe otherwise would, with nothing to end it.
func openRegular(path string) (*os.File, fs.FileInfo, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a regular file (mode %v)", path, info.Mode())
	}
	if err != nil {
		return nil, nil, errors.Join(err, file.Close())
	}
	return file, info, nil
}

// eachRow calls row with each line of a transcript that is not blank, one at a
// time: a row has no limit of length.
func eachRow(transcript io.Reader, row func(line []byte)) error {
	reader := bufio.NewReader(transcript)
	for {
		line, err := reader.ReadBytes('\n')
		// The last row may lack its newline, and then comes with io.EOF.
		if len(bytes.TrimSpace(line)) > 0 {
			row(line)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// addRow adds one row, counting it as skipped when it cannot be decoded and is
// written whole. A value of another shape than expected only leaves its field
// empty.
func (r *run) addRow(line []byte) {
	var read row
	if err := json.Unmarshal(line, &read, rowOptions); err != nil {
		// A last row without its newline is still being written.
		if bytes.HasSuffix(line, []byte("\n")) {
			r.skipped++
		}
		return
	}
	if !read.Timestamp.IsZero() {
		r.times = append(r.times, read.Timestamp)
	}
	if read.Type != "assistant" {
		return
	}
	said := read.Message.Usage
	counted, seen := r.messages[read.Message.ID]
	if seen && said.OutputTokens < counted.tokens.OutputTokens {
		// The message has the tokens of another row, and this one's time if it
		// has none yet.
		if counted.at.IsZero() {
			counted.at = read.Timestamp
			r.messages[read.Message.ID] = counted
		}
		return
	}
	// A message has the time of any of its rows.
	at := read.Timestamp
	if at.IsZero() {
		at = counted.at
	}
	r.messages[read.Message.ID] = usage{model: read.Message.Model, at: at, tokens: Tokens{
		OutputTokens:      said.OutputTokens,
		FreshInputTokens:  said.InputTokens + said.CacheCreationInputTokens,
		CachedInputTokens: said.CacheReadInputTokens,

		WrittenInputTokens: said.CacheCreationInputTokens,
	}}
}
