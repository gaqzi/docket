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
// log files, the current one counted, and that nothing needs: it holds none of
// the lines whose seqs are needed, and no file kept from before the state files
// names a row of it. The closed files are those of ClosedFiles, and their age is
// the seq of their first line. A file under several names counts once, is needed
// when any of its names is, and loses all of them when it is deleted. It first
// mends the current file, as Mend does, so that after Start the new file is
// flushed before anything goes. It returns the seq of the first line of each file
// kept, the current one's last. The seqs are nil only when it looked at nothing
// and deleted nothing, so a caller must then delete nothing either.
//
// It deletes nothing, and fails, for a Log made by New, when Mend fails, when the
// closed files cannot be listed, and while the first line of one cannot be read;
// that error names the file and does not quote the line. A failed remove does not
// stop the others; their errors are joined, each naming the path.
func (l *Log) DeleteOld(remove func(path string) error, needed []int) ([]int, error) {
	if l.path == "" {
		return nil, errors.New("cannot delete old logs: the log has no path")
	}
	if err := l.Mend(); err != nil {
		return nil, fmt.Errorf("cannot mend the log before deleting old ones: %w", err)
	}
	closed, err := readStarts(l.path)
	if err != nil {
		return nil, fmt.Errorf("cannot delete old logs: %w", err)
	}
	var failed []error
	var kept []int
	current := closedStart{started: l.started}
	if first, ok := l.First(); ok {
		current.seq = first.Seq
	}
	for _, file := range markKept(closed, current, needed) {
		if file.kept {
			kept = append(kept, file.seq)
			continue
		}
		for _, path := range file.names {
			if err := remove(path); err != nil {
				failed = append(failed, fmt.Errorf("cannot delete the old log %s: %w", path, err))
			}
		}
	}
	return kept, errors.Join(failed...)
}

// closedStart is what the first line of a closed file tells, and the paths of
// its names.
type closedStart struct {
	names   []string
	seq     int
	started Started
	kept    bool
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

// markKept returns the files, closed ones and the current, from the oldest to the
// newest, with those marked that are kept (see DeleteOld).
func markKept(closed []closedStart, current closedStart, needed []int) []closedStart {
	files := slices.Clone(closed)
	slices.SortStableFunc(files, func(a, b closedStart) int { return cmp.Compare(a.seq, b.seq) })
	files = append(files, current)
	pointed := map[string]bool{}
	// From the newest, so that a file kept marks what it points to before that
	// older file is looked at.
	for i := len(files) - 1; i >= 0; i-- {
		file := &files[i]
		holds := func(seq int) bool { return seq >= file.seq && (i+1 == len(files) || seq < files[i+1].seq) }
		isPointedTo := func(path string) bool { return pointed[filepath.Base(path)] }
		file.kept = i >= len(files)-keptFiles || slices.ContainsFunc(needed, holds)
		if file.kept {
			markPointed(pointed, file.started)
		}
		file.kept = file.kept || slices.ContainsFunc(file.names, isPointedTo)
	}
	return files
}

// markPointed marks the name of each file that started names a row of.
func markPointed(pointed map[string]bool, started Started) {
	for _, of := range slices.Concat(started.Apply, started.Repeats) {
		if len(of.Seqs) > 0 {
			pointed[of.File] = true
		}
	}
}
