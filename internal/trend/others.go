// Which of the projects that are not shown got worse.

package trend

import (
	"maps"
	"path/filepath"
	"slices"
)

// othersWorse are the names, in order, of the projects but the one shown whose
// work got worse. stories are those of all projects up to the day shown, oldest
// first. Of two folders of one name it is the one whose story closed last.
func othersWorse(shown string, stories []storyKept) []string {
	folders := map[string]string{}
	of := map[string][]storyKept{}
	for _, s := range stories {
		folders[filepath.Base(s.folder)] = s.folder
		of[s.folder] = append(of[s.folder], s)
	}
	var names []string
	for _, name := range slices.Sorted(maps.Keys(folders)) {
		if name != shown && verdictOf(of[folders[name]]).Heading == gotWorse {
			names = append(names, name)
		}
	}
	return names
}
