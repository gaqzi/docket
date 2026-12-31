package log

import (
	"bufio"
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"docket/internal/log/internal/datedname"
	"docket/internal/logjson"
)

// ClosedFiles returns one path for each closed file beside the log at path: the
// first of its names by the day and then the number they were closed under, in
// that order. Names that lead to one file, by a hard link or a symlink, are one
// file, and a symlink that cannot be followed is a file of its own. A closed
// name that leads to the log itself, as a crash leaves one, is not among them,
// nor is a folder or a file deleted while they were listed. It fails when the
// log, its folder or a closed file that is there cannot be looked at.
func ClosedFiles(path string) ([]string, error) {
	current, err := leadsTo(path)
	if err != nil {
		return nil, fmt.Errorf("cannot look at the log %s: %w", path, err)
	}
	folder := filepath.Dir(path)
	items, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("cannot list the closed files in %s: %w", folder, err)
	}
	var found []closedName
	for _, item := range items {
		day, number, ok := datedname.Parse(path, item.Name())
		if !ok || item.IsDir() {
			continue
		}
		named := filepath.Join(folder, item.Name())
		info, err := leadsTo(named)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("cannot look at the closed file %s: %w", item.Name(), err)
		}
		if !os.SameFile(current, info) {
			found = append(found, closedName{path: named, day: day, number: number, info: info})
		}
	}
	slices.SortFunc(found, func(a, b closedName) int {
		return cmp.Or(a.day.Compare(b.day), cmp.Compare(a.number, b.number))
	})
	return firstNames(found), nil
}

// ClosedFiles returns ClosedFiles of the log's path, and none for a Log made by
// New, which has no path. Unlike the other methods it is safe to call while
// another goroutine uses the Log, as it reads only the path, which never
// changes.
func (l *Log) ClosedFiles() ([]string, error) {
	if l.path == "" {
		return nil, nil
	}
	return ClosedFiles(l.path)
}

// closedName is one closed name in the log's folder, and what it leads to.
type closedName struct {
	path   string
	day    time.Time
	number int
	info   fs.FileInfo
}

// leadsTo returns what the name at path leads to, following symlinks, or what
// the name itself is when it cannot be followed.
func leadsTo(path string) (fs.FileInfo, error) {
	if info, err := os.Stat(path); err == nil {
		return info, nil
	}
	return os.Lstat(path)
}

// firstNames returns the path of the first name of each file, keeping the order of
// names.
func firstNames(names []closedName) []string {
	var paths []string
	var infos []fs.FileInfo
	for _, name := range names {
		if slices.ContainsFunc(infos, func(info fs.FileInfo) bool { return os.SameFile(info, name.info) }) {
			continue
		}
		paths = append(paths, name.path)
		infos = append(infos, name.info)
	}
	return paths
}

// Name returns the base name of the log file, "." for a Log made by New.
func (l *Log) Name() string {
	return filepath.Base(l.path)
}

// Before returns the closed file whose last line comes just before the line with
// the seq, only to be read, or nil when there is none beside the log. It fails when
// the first line of a closed file, or any line of that one, cannot be read.
func (l *Log) Before(seq int) (*Log, error) {
	closed, err := readStarts(l.path)
	if err != nil {
		return nil, err
	}
	var last *closedStart
	for i, file := range closed {
		if file.seq < seq && (last == nil || file.seq > last.seq) {
			last = &closed[i]
		}
	}
	if last == nil {
		return nil, nil
	}
	raw, err := os.ReadFile(last.path)
	if err != nil {
		return nil, fmt.Errorf("cannot read the closed file: %w", err)
	}
	before, err := read(last.path, nil, raw, func(int, int) {})
	if err != nil {
		return nil, fmt.Errorf("cannot read the closed file %s: %w", filepath.Base(last.path), err)
	}
	if before.nextSeq() != seq {
		return nil, nil
	}
	return before, nil
}

// closedStart is a closed file, and the seq of its first line.
type closedStart struct {
	path string
	seq  int
}

// readStarts reads the first line of each closed file beside the log at path, in
// the order of ClosedFiles. Its error names the file and does not quote the line.
func readStarts(path string) ([]closedStart, error) {
	paths, err := ClosedFiles(path)
	if err != nil {
		return nil, err
	}
	starts := make([]closedStart, 0, len(paths))
	for _, path := range paths {
		start, err := readStart(path)
		if err != nil {
			return nil, fmt.Errorf("cannot read the first line of %s: %w", path, err)
		}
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
	if json.Unmarshal(text, &first, logjson.Reading) != nil {
		return closedStart{}, errors.New("it is not a log line")
	}
	if _, err := readStarted(first); err != nil {
		return closedStart{}, errors.New("it cannot start a log file")
	}
	return closedStart{path: path, seq: first.Seq}, nil
}
