package log

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"docket/internal/logjson"
)

// The actions of the first line of a file that follows a closed one.
const (
	// ActionOpened says no more than that the state files hold what the log held
	// before it.
	ActionOpened = "log.opened"
	// ActionStarted is that of a file from before the state files. Its data is a
	// Started.
	ActionStarted = "log.started"
)

// Started is the data of a log.started line.
type Started struct {
	// Closed is the closed file's name, and Seq its last seq.
	Closed string `json:"closed"`
	Seq    int    `json:"seq"`
	// Thread, Prompt and Report are the last ids given, "" when none was.
	Thread string `json:"card,omitempty"`
	Prompt string `json:"batch,omitempty"`
	Report string `json:"report,omitempty"`
	// Projects are the project folders docket knew when it closed the file.
	Projects []string `json:"projects,omitempty"`
	// Apply names the rows to apply, Repeats those read only for their change
	// id and reply.
	Apply   []Rows `json:"apply"`
	Repeats []Rows `json:"repeats"`
}

// Rows names rows of one closed file, by a plain file name and their seqs.
type Rows struct {
	File string `json:"file"`
	Seqs []int  `json:"seqs"`
}

// Row is a line read from a closed file.
type Row struct {
	Line

	File string
}

// Named returns copies of the lists of the rows the first line names, the rows
// to apply and those of repeats, each in seq order. Both are empty for a file
// with no log.started line and for a Log made by New, which reads no other file.
func (l *Log) Named() (apply, repeats []Row) {
	return slices.Clone(l.apply), slices.Clone(l.repeats)
}

// readStarted returns the data of the file's first line, the zero Started when
// that is no log.started line. It fails when a log.started line's seq is not one
// past the seq it follows, and, for any other line but a log.opened one, when its
// seq is not 1.
func readStarted(first Line) (Started, error) {
	var started Started
	if first.Action == ActionOpened {
		return started, nil
	}
	if first.Action == ActionStarted {
		if err := json.Unmarshal(first.Data, &started, logjson.Reading); err != nil {
			return Started{}, fmt.Errorf("data of %s is not valid: %w", ActionStarted, err)
		}
	}
	if want := started.Seq + 1; first.Seq != want {
		return Started{}, fmt.Errorf("seq is %d, want %d", first.Seq, want)
	}
	return started, nil
}

// readRows returns the rows named, read from the files in folder, in seq order.
func readRows(folder string, named []Rows) ([]Row, error) {
	var rows []Row
	for _, of := range named {
		read, err := readRowsOf(folder, of)
		if err != nil {
			return nil, err
		}
		rows = append(rows, read...)
	}
	slices.SortFunc(rows, func(a, b Row) int { return cmp.Compare(a.Seq, b.Seq) })
	return rows, nil
}

// readRowsOf returns the rows named of one closed file in folder. Its errors
// name the file and a seq.
func readRowsOf(folder string, named Rows) ([]Row, error) {
	if len(named.Seqs) == 0 {
		return nil, nil
	}
	closed, err := readClosedFile(folder, named.File)
	if err != nil {
		return nil, fmt.Errorf("cannot read seq %d of %q: %w", named.Seqs[0], named.File, err)
	}
	rows := make([]Row, 0, len(named.Seqs))
	for _, seq := range named.Seqs {
		line, err := closed.line(seq)
		if err != nil {
			return nil, fmt.Errorf("cannot read seq %d of %q: %w", seq, named.File, err)
		}
		rows = append(rows, Row{File: named.File, Line: line})
	}
	return rows, nil
}

// closedFile is the text of each line of a closed file, and the seq of the
// first.
type closedFile struct {
	texts [][]byte
	first int
}

// readClosedFile reads the file name of folder, parsing only its first line.
func readClosedFile(folder, name string) (closedFile, error) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return closedFile{}, errors.New("not a plain file name")
	}
	raw, err := os.ReadFile(filepath.Join(folder, name))
	if err != nil {
		return closedFile{}, err
	}
	texts := bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n"))
	var first Line
	// The decoder's error is left out here and in line, as it may quote a row.
	if json.Unmarshal(texts[0], &first, logjson.Reading) != nil {
		return closedFile{}, errors.New("the file's first line is not a log line")
	}
	return closedFile{texts: texts, first: first.Seq}, nil
}

// line returns the line with the seq, found by its place in the file.
func (f closedFile) line(seq int) (Line, error) {
	place := seq - f.first
	if place < 0 || place >= len(f.texts) {
		return Line{}, errors.New("the file has no line with that seq")
	}
	var line Line
	if json.Unmarshal(f.texts[place], &line, logjson.Reading) != nil {
		return Line{}, errors.New("the line is not a log line")
	}
	if line.Seq != seq {
		return Line{}, fmt.Errorf("the line there has seq %d", line.Seq)
	}
	return line, nil
}
