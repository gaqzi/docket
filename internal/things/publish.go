package things

import (
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// subscribe returns who takes lines, in the order they are told. It is the one
// place that lists them; what each takes is said here, or by the package of the
// thing it belongs to.
func (t *Things) subscribe() []projection.Projection {
	sessionsFile := &projection.File{Name: "sessions", Format: 8, Older: olderSessions, Empty: emptySessionsFile,
		Join: func() any { return joinSessions(t.Session, t.Landing, t.Thread) },
		Deal: func(read any) { dealSessions(read, t.Session, t.Landing, t.Thread) }}
	ofLogFile, keptThreads := t.Thread.Projections(sessionsFile)
	return []projection.Projection{
		ofLogFile,
		{Holds: &t.marks, Takes: map[string]projection.Plan{
			log.ActionOpened: t.planOpened,
			// Nothing of either is held anywhere.
			logline.ActionFileOpened: projection.Nothing, logline.ActionPrioritized: projection.Nothing,
		}},
		t.Scheduler.Marks(),
		t.Report.Projection(),
		t.Prompts.Projection(),
		t.Session.Projection(sessionsFile),
		t.Landing.Projection(sessionsFile),
		keptThreads,
		t.Work.Projection(),
		t.Notification.Projection(),
		t.Change.Projection(),
		t.Scheduler.Projection(),
		t.Feed.Projection(),
		t.Trend.Projection(),
		t.Trend.TranscriptsProjection(),
		t.Merge.Projection(),
	}
}

// Check reports the log.RefusalError Apply would give the line, changing
// nothing.
func (t *Things) Check(l log.Line) error {
	return t.told.Check(l)
}

// Apply tells the line to each projection that has not taken it yet, or returns
// an error and changes nothing. A refusal is a *log.RefusalError.
func (t *Things) Apply(l log.Line) error {
	if err := t.told.Apply(l); err != nil {
		return err
	}
	t.Thread.ForgetRendered()
	t.lineIDs[l.Seq] = lineID(l)
	return nil
}

// checkAndFillIn refuses a line whose mark cannot be read, and returns the line
// as the projections are to get it, with its answers.
func (t *Things) checkAndFillIn(l log.Line) (log.Line, error) {
	if _, err := logline.ReadMark(l); err != nil {
		return log.Line{}, err
	}
	return t.Thread.FillIn(l)
}
