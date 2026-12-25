package log

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"docket/internal/log/internal/datedname"
)

// ClosedFiles returns one path for each closed file beside the log at path: the
// first of its names by the day and then the number they were closed under, in
// that order. Names that lead to one file, by a hard link or a symlink, are one
// file, and a symlink that cannot be followed is a file of its own. A closed
// name that leads to the log itself, as a crash leaves one, is not among them,
// nor is a folder or a file deleted while they were listed. It fails when the
// log, its folder or a closed file that is there cannot be looked at.
func ClosedFiles(path string) ([]string, error) {
	closed, err := closedNames(path)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(closed))
	for i, names := range closed {
		paths[i] = names[0]
	}
	return paths, nil
}

// closedName is one closed name in the log's folder, and what it leads to.
type closedName struct {
	path   string
	day    time.Time
	number int
	info   fs.FileInfo
}

// closedNames returns the paths of every name of each closed file that
// ClosedFiles tells of: the names of a file by day and then number, and the
// files by their first name. It fails as ClosedFiles does.
func closedNames(path string) ([][]string, error) {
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
	return groupByFile(found), nil
}

// leadsTo returns what the name at path leads to, following symlinks, or what
// the name itself is when it cannot be followed.
func leadsTo(path string) (fs.FileInfo, error) {
	if info, err := os.Stat(path); err == nil {
		return info, nil
	}
	return os.Lstat(path)
}

// groupByFile returns the paths of names, those of one file together, keeping
// the order of names.
func groupByFile(names []closedName) [][]string {
	var files [][]string
	var infos []fs.FileInfo
	for _, name := range names {
		i := slices.IndexFunc(infos, func(info fs.FileInfo) bool { return os.SameFile(info, name.info) })
		if i < 0 {
			files = append(files, []string{name.path})
			infos = append(infos, name.info)
			continue
		}
		files[i] = append(files[i], name.path)
	}
	return files
}
