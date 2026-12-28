package testsetup

import (
	"cmp"
	"io/fs"
	"slices"
)

// UnreadFolder is a folder handed back as unread, with the system's error.
type UnreadFolder struct {
	Path string
	Err  error
}

// Unread lists what was handed back by path, each once, as a folder read twice
// may be handed back twice; nil when there is none.
func Unread(handed []*fs.PathError) []UnreadFolder {
	var folders []UnreadFolder
	for _, e := range handed {
		folders = append(folders, UnreadFolder{e.Path, e.Err})
	}
	slices.SortFunc(folders, func(a, b UnreadFolder) int { return cmp.Compare(a.Path, b.Path) })
	return slices.Compact(folders)
}
