// The story runs whose stories are written.

package scheduler

import (
	"docket/internal/errout"
	"docket/internal/logline"
)

// finishStoryRuns logs that the stories are written of each unfinished story run
// whose bead the beads list without the label that asks for them. It takes looks.
func (rd *Round) finishStoryRuns(beads []Bead) {
	written := map[beadKey]bool{}
	for _, b := range beads {
		if !b.Bead.HasDefineLabel() {
			written[beadKey{b.Project, b.Bead.ID}] = true
		}
	}
	for _, key := range rd.writingStories() {
		if written[key] {
			err := rd.recordBegun(logline.ActionSchedulerDefined, logline.SchedulerDefined{Bead: key.id})
			if err != nil {
				errout.Printf(rd.Stderr, "scheduler cannot log that the stories of %s are written: %v\n", errout.OneLine(key.id), err)
			}
		}
	}
}

// writingStories is Runs.writingStories. It takes a look.
func (rd *Round) writingStories() (keys []beadKey) {
	rd.Look(func(held Held) { keys = held.Runs.writingStories() })
	return keys
}
