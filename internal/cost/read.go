// What the rows of one transcript say.

package cost

import (
	"bufio"
	"bytes"
	"encoding/json"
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
	transcript

	times []time.Time
	// messages holds the usage of each assistant message, by its id.
	messages map[string]usage
	// skipped is how many rows are not JSON.
	skipped int
}

// usage is what one message took of a model.
type usage struct {
	model  string
	tokens Tokens
}

// row is what is decoded of a transcript's row.
type row struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Message   struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage struct {
			InputTokens              int64 `json:"input_tokens"`
			CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
			CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
			OutputTokens             int64 `json:"output_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

// readRun reads a transcript, if it was changed after changedAfter. found is
// false when it was not, or is gone. It fails when the transcript's meta file
// could not be taken.
func readRun(t transcript, changedAfter time.Time) (read run, found bool, err error) {
	if t.metaErr != nil {
		return run{}, false, t.metaErr
	}
	file, info, err := openRegular(t.path)
	if errors.Is(err, fs.ErrNotExist) {
		return run{}, false, nil
	}
	if err != nil {
		return run{}, false, fmt.Errorf("read a transcript: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if !info.ModTime().After(changedAfter) {
		return run{}, false, nil
	}
	read = run{transcript: t, messages: map[string]usage{}}
	if err := read.addRows(file); err != nil {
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

// addRows adds the rows of a transcript, one at a time: a row has no limit of
// length.
func (r *run) addRows(rows io.Reader) error {
	reader := bufio.NewReader(rows)
	for {
		line, err := reader.ReadBytes('\n')
		// The last row may lack its newline, and then comes with io.EOF.
		if len(bytes.TrimSpace(line)) > 0 {
			r.addRow(line)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// addRow adds one row, counting it as skipped when it cannot be decoded. A
// value of another shape than expected only leaves its field empty.
func (r *run) addRow(line []byte) {
	var read row
	err := json.Unmarshal(line, &read)
	if _, otherShape := errors.AsType[*json.UnmarshalTypeError](err); err != nil && !otherShape {
		r.skipped++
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
		return
	}
	r.messages[read.Message.ID] = usage{model: read.Message.Model, tokens: Tokens{
		OutputTokens:      said.OutputTokens,
		FreshInputTokens:  said.InputTokens + said.CacheCreationInputTokens,
		CachedInputTokens: said.CacheReadInputTokens,
	}}
}
