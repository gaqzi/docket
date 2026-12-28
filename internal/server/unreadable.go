package server

import (
	"fmt"
	"io/fs"
	"sync"

	"docket/internal/errout"
)

// unreadableFolders holds the folders already named on stderr as ones that
// cannot be read. Its zero value holds none, and it is safe for concurrent use.
type unreadableFolders struct {
	named sync.Map
}

// lines returns one stderr line for each failure whose folder was not named
// before, and takes the folder as named from then on.
func (u *unreadableFolders) lines(failures []*fs.PathError) []string {
	var lines []string
	for _, f := range failures {
		if _, named := u.named.LoadOrStore(f.Path, true); !named {
			lines = append(lines, fmt.Sprintf("cannot read folder %s: %v\n", errout.OneLine(f.Path), f.Err))
		}
	}
	return lines
}

// reportUnreadable names on stderr, at once, each folder of failures not named
// before.
func (s *server) reportUnreadable(failures []*fs.PathError) {
	for _, line := range s.unreadable.lines(failures) {
		errout.Printf(s.stderr, "%s", line)
	}
}
