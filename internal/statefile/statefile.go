// Package statefile keeps the state files of a log: in the folder projection beside
// it, one JSON file for each kind of thing still open, and beside each log file kept,
// in a folder of their own, the same files as they stood when it was started.
package statefile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	extension = ".json"
)

// Folder is the folder of the state files of one log.
type Folder struct {
	path string
	// starts is the path of each folder KeepStart makes, but for the seq of the log
	// file's first line at its end.
	starts string
}

// Beside returns the folder for the log at path: projection, with log.from-41 for
// the start of the file of log.jsonl that begins at seq 41. Logs in one folder would
// share projection, as they share its reports.
func Beside(path string) Folder {
	return Folder{
		path:   filepath.Join(filepath.Dir(path), "projection"),
		starts: strings.TrimSuffix(path, filepath.Ext(path)) + ".from-",
	}
}

// Read returns the text of each state file, by its name without the extension;
// none when there is no folder.
func (f Folder) Read() (map[string][]byte, error) { return readFolder(f.path) }

// ReadStart returns what Read did when the log file whose first line has the seq
// was started.
func (f Folder) ReadStart(seq int) (map[string][]byte, error) { return readFolder(f.start(seq)) }

func (f Folder) start(seq int) string {
	return f.starts + strconv.Itoa(seq)
}

func readFolder(folder string) (map[string][]byte, error) {
	items, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot list the state files: %w", err)
	}
	texts := map[string][]byte{}
	for _, item := range items {
		name, ok := strings.CutSuffix(item.Name(), extension)
		if !ok || item.IsDir() {
			continue
		}
		if texts[name], err = os.ReadFile(filepath.Join(folder, item.Name())); err != nil {
			return nil, fmt.Errorf("cannot read a state file: %w", err)
		}
	}
	return texts, nil
}

// Write puts text in place of the state file, so that at every moment there is a
// whole file under its name. Only the owner can read it. It syncs nothing: what a
// power cut takes is built again from the last start kept and the log.
func (f Folder) Write(name string, text []byte) error {
	if err := os.MkdirAll(f.path, 0o700); err != nil {
		return fmt.Errorf("cannot create the folder of the state files: %w", err)
	}
	path := filepath.Join(f.path, name+extension)
	if err := os.WriteFile(path+".new", text, 0o600); err != nil {
		return fmt.Errorf("cannot write the state file: %w", err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		return fmt.Errorf("cannot replace the state file: %w", err)
	}
	return nil
}

// KeepStart keeps the state files as they now are for the log file whose first
// line gets the seq, in place of what a crash may have left, and makes what it
// kept last through a power cut.
func (f Folder) KeepStart(seq int) error {
	start := f.start(seq)
	if err := os.RemoveAll(start); err != nil {
		return fmt.Errorf("cannot remove %s: %w", start, err)
	}
	if err := os.Mkdir(start, 0o700); err != nil {
		return fmt.Errorf("cannot create %s: %w", start, err)
	}
	items, err := os.ReadDir(f.path)
	if err != nil {
		return fmt.Errorf("cannot list the state files: %w", err)
	}
	for _, item := range items {
		if filepath.Ext(item.Name()) != extension {
			continue
		}
		// Write never changes a file in place, so a second name of it is a copy.
		kept := filepath.Join(start, item.Name())
		if err := os.Link(filepath.Join(f.path, item.Name()), kept); err != nil {
			return fmt.Errorf("cannot keep a state file: %w", err)
		}
		if err := syncPath(kept); err != nil {
			return err
		}
	}
	for _, folder := range []string{start, filepath.Dir(start)} {
		if err := syncPath(folder); err != nil {
			return err
		}
	}
	return nil
}

// DropStarts deletes what KeepStart kept for each seq but those given.
func (f Folder) DropStarts(kept []int) error {
	seqs, err := f.Starts()
	if err != nil {
		return err
	}
	var failed []error
	for _, seq := range seqs {
		if slices.Contains(kept, seq) {
			continue
		}
		if err := f.DropStart(seq); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// DropStart deletes what KeepStart kept for the seq, also when it kept only a
// part of it. It is no failure that it kept nothing.
func (f Folder) DropStart(seq int) error {
	start := f.start(seq)
	if err := os.RemoveAll(start); err != nil {
		return fmt.Errorf("cannot delete the state files kept in %s: %w", start, err)
	}
	return nil
}

// Starts returns each seq KeepStart kept the state files for.
func (f Folder) Starts() ([]int, error) {
	items, err := os.ReadDir(filepath.Dir(f.starts))
	if err != nil {
		return nil, fmt.Errorf("cannot list the state files: %w", err)
	}
	var seqs []int
	for _, item := range items {
		digits, ok := strings.CutPrefix(item.Name(), filepath.Base(f.starts))
		if seq, err := strconv.Atoi(digits); ok && err == nil && seq > 0 && digits == strconv.Itoa(seq) {
			seqs = append(seqs, seq)
		}
	}
	return seqs, nil
}

// syncPath syncs a file or a folder.
func syncPath(path string) error {
	at, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("cannot open %s: %w", path, err)
	}
	if err := errors.Join(at.Sync(), at.Close()); err != nil {
		return fmt.Errorf("cannot sync %s: %w", path, err)
	}
	return nil
}
