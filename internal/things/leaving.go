package things

import (
	"slices"
	"time"

	"docket/internal/log"
	"docket/internal/merge"
)

// Outside is what Leaving needs to know that the log does not hold. No func of
// it may be nil.
type Outside struct {
	// Runs reports whether the session is running, as session.Running says. told
	// is false when the session files cannot tell.
	Runs func(session string) (runs, told bool)
	// Landing reports whether docket is running a land of the session now.
	Landing func(session string) bool
	// Found reports whether the last look for work found the unit.
	Found func(project, unit string) bool
	// Projects are folders docket knows that the log may not show.
	Projects []string
	// Now is the time of the new log file.
	Now time.Time
}

// Leaving returns the lines that take out of the state files what is over with,
// and that keep the folders of o.Projects. A run long over leaves once no session
// of it stays on the board.
func (t *Things) Leaving(o Outside) []log.Entry {
	waits := func(id string) bool {
		_, prompt := t.Prompts.Next(id)
		return prompt || slices.ContainsFunc(t.Merge.Waiting(), func(b merge.Branch) bool { return b.Session == id })
	}
	keeps := func(id string, removed bool) bool { return t.Landing.Keeps(id, o.Landing(id), removed) }
	lines := t.Session.Leaving(o.Runs, t.Scheduler.UnderWay, waits, keeps)
	left := map[string]bool{}
	for _, l := range lines {
		left[l.Session] = true
	}
	onPage := func(id string) bool {
		sess := t.Session.Find(id)
		return sess != nil && sess.Removed == 0 && !left[id]
	}
	lines = append(lines, t.Scheduler.LongOver(o.Now, onPage)...)
	lines = append(lines, t.Work.Over(o.Found)...)
	return append(lines, t.Session.NewFolders(o.Projects)...)
}
