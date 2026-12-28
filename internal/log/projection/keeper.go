package projection

import (
	"time"

	"docket/internal/log"
)

// Keeper is the log's Told over the caller's things and their files. It is not
// safe for concurrent use.
type Keeper[T Kept[T]] struct {
	Kept  T
	Files *Files[T]
	Now   func() time.Time
	// Applied is called once a line is told, before any file is written, and
	// once more with the things of a new log file.
	Applied func(kept T)
	// Unsaved is told why state files were not written, NotStarted why no new
	// log file was. Docket goes on.
	Unsaved, NotStarted func(error)
	// Started is called in a new log file. last is the line that ended the old.
	Started func(last log.Line, now time.Time)
}

// Check returns the refusal of the line, changing nothing.
func (k *Keeper[T]) Check(line log.Line) error { return k.Kept.Set().Check(line) }

// Apply tells the line to the things.
func (k *Keeper[T]) Apply(line log.Line) error { return k.Kept.Apply(line) }

// Written saves what the line changed, and starts a new log file when one is
// due, as Files.Due tells. On a failure to start one the log goes on in the
// current file, and it is tried again after the next line.
func (k *Keeper[T]) Written(line log.Line) {
	k.Applied(k.Kept)
	k.Save()
	now := k.Now()
	if !k.Files.Due(k.Kept, now) {
		return
	}
	restarted, err := k.Files.StartNew(k.Kept, now)
	if err != nil {
		k.NotStarted(err)
		return
	}
	k.Kept = restarted
	k.Applied(k.Kept)
	k.Save()
	k.Started(line, now)
}

// Save writes each state file that a line changed since it was last written. One
// that cannot be written is told to Unsaved and tried again after the next line;
// a start takes the lines it misses from the log.
func (k *Keeper[T]) Save() {
	if err := k.Files.Saver.Save(k.Kept.Set()); err != nil {
		k.Unsaved(err)
	}
}
