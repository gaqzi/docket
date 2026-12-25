package log

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
)

// keptFiles is how many of the newest log files are kept, the current one
// included.
const keptFiles = 8

// DeleteOld deletes, with remove, each closed file that is older than the last 8
// log files, the current one counted, and that none of those 8 names a row of.
// The closed files are those of ClosedFiles, and their age is the seq of their
// first line. A file under several names counts once, is pointed to when any of
// its names is, and loses all of them when it is deleted. It first mends the
// current file, as Mend does, so that after Start the new file is flushed before
// anything goes.
//
// It deletes nothing, and fails, for a Log made by New, when Mend fails, when the
// closed files cannot be listed, and while the first line of one cannot be read;
// that error names the file and does not quote the line. A failed remove does not
// stop the others; their errors are joined, each naming the path.
func (l *Log) DeleteOld(remove func(path string) error) error {
	if l.path == "" {
		return errors.New("cannot delete old logs: the log has no path")
	}
	if err := l.Mend(); err != nil {
		return fmt.Errorf("cannot mend the log before deleting old ones: %w", err)
	}
	closed, err := readStarts(l.path)
	if err != nil {
		return fmt.Errorf("cannot delete old logs: %w", err)
	}
	var failed []error
	for _, path := range oldFiles(l.started, closed) {
		if err := remove(path); err != nil {
			failed = append(failed, fmt.Errorf("cannot delete the old log %s: %w", path, err))
		}
	}
	return errors.Join(failed...)
}

// closedStart is what the first line of a closed file tells, and the paths of
// its names.
type closedStart struct {
	names   []string
	seq     int
	started Started
}

// readStarts reads the first line of each closed file beside the log at path,
// once for each file, in the order of ClosedFiles.
func readStarts(path string) ([]closedStart, error) {
	files, err := closedNames(path)
	if err != nil {
		return nil, err
	}
	starts := make([]closedStart, 0, len(files))
	for _, names := range files {
		start, err := readStart(names[0])
		if err != nil {
			return nil, fmt.Errorf("cannot read the first line of %s: %w", names[0], err)
		}
		start.names = names
		starts = append(starts, start)
	}
	return starts, nil
}

// readStart reads the first line of the closed file at path, and no more of it
// than a read buffer holds past that line.
func readStart(path string) (closedStart, error) {
	file, err := os.Open(path)
	if err != nil {
		return closedStart{}, err
	}
	text, readErr := bufio.NewReader(file).ReadBytes('\n')
	if errors.Is(readErr, io.EOF) {
		readErr = nil
	}
	if err := cmp.Or(readErr, file.Close()); err != nil {
		return closedStart{}, err
	}
	var first Line
	// The errors of the decoder and of readStarted are left out, as they may
	// quote the line.
	if json.Unmarshal(text, &first) != nil {
		return closedStart{}, errors.New("it is not a log line")
	}
	started, err := readStarted(first)
	if err != nil {
		return closedStart{}, errors.New("it cannot start a log file")
	}
	return closedStart{seq: first.Seq, started: started}, nil
}

// oldFiles returns the paths of every name of the closed files that are not
// among the last keptFiles files and that none of those names a row of, by any
// name. current is the data of the current file's first line.
func oldFiles(current Started, closed []closedStart) []string {
	byAge := slices.Clone(closed)
	slices.SortStableFunc(byAge, func(a, b closedStart) int { return cmp.Compare(a.seq, b.seq) })
	older := max(len(byAge)-(keptFiles-1), 0)
	pointed := map[string]bool{}
	markPointed(pointed, current)
	for _, file := range byAge[older:] {
		markPointed(pointed, file.started)
	}
	var old []string
	for _, file := range byAge[:older] {
		if !slices.ContainsFunc(file.names, func(path string) bool { return pointed[filepath.Base(path)] }) {
			old = append(old, file.names...)
		}
	}
	return old
}

// markPointed marks the name of each file that started names a row of.
func markPointed(pointed map[string]bool, started Started) {
	for _, of := range slices.Concat(started.Apply, started.Repeats) {
		if len(of.Seqs) > 0 {
			pointed[of.File] = true
		}
	}
}
