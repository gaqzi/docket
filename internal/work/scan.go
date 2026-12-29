// Package work reads the work-status records that dispatchers and workers
// write, and lists them as the units the board shows. It also keeps, from the
// log, what docket last wrote down of each unit, and words what there is to say
// of a record that cannot be read. It also says whether a unit is blocked, and
// only then what it waits on.
package work

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"docket/internal/sessionfile"
	"docket/internal/smallfile"
	"docket/internal/work/internal/record"
)

// Unit is one line of work as the board shows it.
type Unit struct {
	Unit     string `json:"unit"`
	Project  string `json:"project"`
	Title    string `json:"title"`
	Standing string `json:"standing"`
	Step     string `json:"step"`
	// WaitingOn is "human" or an RFC 3339 time; Until is that time as HH:MM in
	// its own offset, set only for a blocked unit; Why says what it waits for.
	WaitingOn string `json:"waitingOn,omitempty"`
	Until     string `json:"until,omitempty"`
	Why       string `json:"why,omitempty"`
	// Stopped is set for a working or blocked unit whose session no longer runs.
	Stopped bool `json:"stopped,omitempty"`
	// Branch and Land are the branch a done unit is ready to land from and the
	// question to put to the owner.
	Branch string `json:"branch,omitempty"`
	Land   string `json:"land,omitempty"`
	// Leftovers are the "<path or branch> not on main" leftovers of a landed
	// unit; the unit stays listed while it has any.
	Leftovers []string `json:"leftovers,omitempty"`
	// Progress is how far a working, blocked or done unit has come, nil when
	// its record does not say.
	Progress *Progress `json:"progress,omitempty"`
	// Session is the id of the session the record names, empty when it names
	// none; SessionName is the name of the session file that holds that id,
	// empty when no file does.
	Session     string `json:"session"`
	SessionName string `json:"sessionName"`
	// ProjectPath and State come from the record and stay off the page: the
	// docket uses them to log a status line for the unit.
	ProjectPath string `json:"-"`
	State       string `json:"-"`
}

// BlockedOn says whether the unit is blocked, that is, cannot go on until what
// it waits for is there, and gives its WaitingOn, which may be empty. For a unit
// that is not blocked, on is empty whatever its record names.
func (u Unit) BlockedOn() (on string, blocked bool) {
	if u.Standing != "blocked" {
		return "", false
	}
	return u.WaitingOn, true
}

// Progress is how far a unit has come, as its record says. Started, when the
// record's timing began, and TimedTo, when the record was written, are
// milliseconds since 1970 in UTC; Worked, Waited and StoryTimes are seconds.
type Progress struct {
	Stories     int `json:"stories"`
	StoriesDone int `json:"storiesDone"`
	// LastStep is empty when the record names no last step.
	LastStep string `json:"lastStep,omitempty"`
	Started  int64  `json:"started"`
	TimedTo  int64  `json:"timedTo"`
	Worked   int    `json:"worked"`
	Waited   int    `json:"waited"`
	// StoryTimes holds the time each finished story took, in the order they
	// finished; empty, never nil, when the record says none.
	StoryTimes []int `json:"storyTimes"`
}

// Line is one record line as written: its number, counted from 1 at the
// "version: 1" line, and its text.
type Line = record.Line

// Located is a unit with the path of the record it came from.
type Located struct {
	Unit Unit
	Path string
	// NoColon holds the record's lines that have no colon.
	NoColon []Line
	// UnreadableProgress holds the record's lines with a progress value that
	// cannot be read.
	UnreadableProgress []Line
	// MissingProgress holds the keys the record's progress group needs and
	// lacks, in the contract's order.
	MissingProgress []string
	// Modified is the record file's modification time.
	Modified time.Time
}

// ScanStats counts one scan. SessionFiles counts the session files the scan
// was given; Records and Dirs count what it read: the records it read
// successfully (a record that does not parse still counts) and the
// work-status directories it listed.
type ScanStats struct {
	SessionFiles int
	Dirs         int
	Records      int
}

// ScanLocated returns every record found under the working directories of the
// sessions of files, with its path and modification time, in discovery order, so
// a caller can inspect each one. It does not dedupe records of one unit; UnitsOf
// does. A record or a directory that cannot be read is skipped. Each directory
// that could not be listed is handed back, except one that does not exist or is
// not a directory; what was listed of it still counts. Each remembered project
// path is scanned as well, once even when a session works there, so a unit
// survives its session's end. It also returns the counts of the session files it
// was given and of what it read.
func ScanLocated(files sessionfile.Files, remembered ...string) ([]Located, ScanStats, []*fs.PathError) {
	stats := ScanStats{SessionFiles: files.Len()}
	var found []Located
	var unreadable []*fs.PathError
	seen := map[string]bool{}
	cwds := append(files.Folders(), remembered...)
	for _, cwd := range cwds {
		if seen[cwd] {
			continue
		}
		seen[cwd] = true
		paths, dirs, unlistedDirs := recordPaths(cwd)
		stats.Dirs += dirs
		unreadable = append(unreadable, unlistedDirs...)
		for _, path := range paths {
			text, err := smallfile.Read(path)
			if err != nil {
				continue
			}
			stats.Records++
			parsed, err := record.Parse(string(text))
			if err != nil {
				continue
			}
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			unit := toUnit(filepath.Base(path), parsed, stopped(files, parsed))
			unit.SessionName = files.NameOf(parsed.Session)
			found = append(found, Located{Unit: unit, Path: path, NoColon: parsed.NoColon,
				UnreadableProgress: parsed.UnreadableProgress, MissingProgress: parsed.MissingProgress,
				Modified: info.ModTime()})
		}
	}
	return found, stats, unreadable
}

// UnitsOf keeps one record for each pair of project path and unit name: the
// one modified last, or on a tie the one whose path sorts first. A path found
// twice is one record. Each survivor sits where the first record of its pair
// appeared. It returns the survivors' units, not ordered, never nil.
func UnitsOf(located []Located) []Unit {
	type key struct{ project, unit string }
	at := map[key]int{}
	var kept []Located
	for _, r := range located {
		k := key{r.Unit.ProjectPath, r.Unit.Unit}
		i, ok := at[k]
		if !ok {
			at[k] = len(kept)
			kept = append(kept, r)
			continue
		}
		if c := r.Modified.Compare(kept[i].Modified); c > 0 || (c == 0 && r.Path < kept[i].Path) {
			kept[i] = r
		}
	}
	units := make([]Unit, 0, len(kept))
	for _, r := range kept {
		units = append(units, r.Unit)
	}
	return units
}

// Shown keeps the units the board lists: all but a landed unit with no
// leftover not on main. The result is never nil.
func Shown(units []Unit) []Unit {
	shown := []Unit{}
	for _, u := range units {
		if u.Standing == "landed" && len(u.Leftovers) == 0 {
			continue
		}
		shown = append(shown, u)
	}
	return shown
}

// recordPaths lists the unit records under cwd, skipping the writer's dotfile
// temp records, counts the work-status directories it listed, and returns the
// directories it could not list. A cwd that is not absolute and clean has none.
// Directories are listed by name, so glob characters in cwd match only
// themselves.
func recordPaths(cwd string) ([]string, int, []*fs.PathError) {
	if !filepath.IsAbs(cwd) || filepath.Clean(cwd) != cwd {
		return nil, 0, nil
	}
	listed := 0
	var paths []string
	roots := []string{cwd}
	worktrees, unreadable := dirNames(filepath.Join(cwd, ".claude", "worktrees"))
	for _, name := range worktrees {
		roots = append(roots, filepath.Join(cwd, ".claude", "worktrees", name))
	}
	for _, root := range roots {
		dispatch := filepath.Join(root, ".dispatch")
		runs, unlistedDispatch := dirNames(dispatch)
		unreadable = append(unreadable, unlistedDispatch...)
		for _, run := range runs {
			dir := filepath.Join(dispatch, run, "work-status")
			entries, err := os.ReadDir(dir)
			if err == nil {
				listed++
			}
			unreadable = append(unreadable, smallfile.Unlisted(err)...)
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".") {
					continue
				}
				paths = append(paths, filepath.Join(dir, e.Name()))
			}
		}
	}
	return paths, listed, unreadable
}

// dirNames lists the names of the entries of dir, as far as they could be read,
// and returns dir's failure if it could not be listed.
func dirNames(dir string) ([]string, []*fs.PathError) {
	entries, err := os.ReadDir(dir)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, smallfile.Unlisted(err)
}

// HasRecord reports whether a record file for unit exists under project, by
// the same rules as ScanLocated; a project that is not absolute and clean has
// none. It also hands back the directories it could not list, as ScanLocated
// does.
func HasRecord(project, unit string) (bool, []*fs.PathError) {
	paths, _, unreadable := recordPaths(project)
	has := slices.ContainsFunc(paths, func(path string) bool {
		return filepath.Base(path) == unit
	})
	return has, unreadable
}

func toUnit(file string, r record.Record, stopped bool) Unit {
	u := Unit{Stopped: stopped, Unit: file, Project: filepath.Base(r.Project), Title: r.Title, Standing: r.Standing, Step: r.Step, WaitingOn: r.WaitingOn, Why: r.Why, Branch: r.Branch, Land: r.Land,
		Session: r.Session, ProjectPath: r.Project, State: r.State}
	if r.Standing == "landed" {
		u.Leftovers = notOnMain(r.Leftover)
	}
	if r.Progress != nil && slices.Contains([]string{"working", "blocked", "done"}, r.Standing) {
		u.Progress = toProgress(*r.Progress)
	}
	if r.Standing == "blocked" {
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00"} {
			if t, err := time.Parse(layout, r.WaitingOn); err == nil {
				u.Until = t.Format("15:04")
				break
			}
		}
	}
	return u
}

func toProgress(p record.Progress) *Progress {
	return &Progress{
		Stories: p.Stories, StoriesDone: p.StoriesDone, LastStep: p.LastStep,
		Started: p.Started.UnixMilli(), TimedTo: p.TimedTo.UnixMilli(),
		Worked: p.Worked, Waited: p.Waited,
		StoryTimes: append([]int{}, p.StoryTimes...),
	}
}

// notOnMain keeps the leftovers that end in " not on main", in order.
func notOnMain(leftovers []string) []string {
	var kept []string
	for _, l := range leftovers {
		if strings.HasSuffix(l, " not on main") {
			kept = append(kept, l)
		}
	}
	return kept
}

// Order sorts units in place by standing (done, blocked, working, landed,
// then any other), project, then unit, and returns them.
func Order(units []Unit) []Unit {
	rank := func(standing string) int {
		if i := slices.Index([]string{"done", "blocked", "working", "landed"}, standing); i >= 0 {
			return i
		}
		return 4
	}
	slices.SortStableFunc(units, func(a, b Unit) int {
		return cmp.Or(cmp.Compare(rank(a.Standing), rank(b.Standing)),
			cmp.Compare(a.Project, b.Project), cmp.Compare(a.Unit, b.Unit))
	})
	return units
}

// stopped reports whether a working or blocked record has lost its session.
func stopped(files sessionfile.Files, r record.Record) bool {
	if r.Standing != "working" && r.Standing != "blocked" {
		return false
	}
	return !files.Holds(r.SessionPID, r.Session)
}
