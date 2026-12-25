package log

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"docket/internal/log/internal/datedname"
)

// ClosedFiles returns the paths of the closed files beside the log at path, by
// the day and then the number they were closed under. A closed name that the
// log itself has as a second name, left by a crash, is not among them, nor is a
// folder. It fails when the log or its folder cannot be looked at.
func ClosedFiles(path string) ([]string, error) {
	current, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot look at the log %s: %w", path, err)
	}
	folder := filepath.Dir(path)
	items, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("cannot list the closed files in %s: %w", folder, err)
	}
	type closed struct {
		name   string
		day    time.Time
		number int
	}
	var found []closed
	for _, item := range items {
		day, number, ok := datedname.Parse(path, item.Name())
		if !ok || item.IsDir() {
			continue
		}
		info, err := item.Info()
		if err != nil {
			return nil, fmt.Errorf("cannot look at the closed file %s: %w", item.Name(), err)
		}
		if !os.SameFile(current, info) {
			found = append(found, closed{name: item.Name(), day: day, number: number})
		}
	}
	slices.SortFunc(found, func(a, b closed) int {
		return cmp.Or(a.day.Compare(b.day), cmp.Compare(a.number, b.number))
	})
	paths := make([]string, len(found))
	for i, file := range found {
		paths[i] = filepath.Join(folder, file.name)
	}
	return paths, nil
}
