// What docket keeps of each session and agent: the latest that a line told of
// it.

package trend

import (
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// TranscriptsProjection returns what the Trends take of the log for the
// transcripts, and their state file.
func (t *Trends) TranscriptsProjection() projection.Projection {
	return projection.Projection{Name: "transcripts", Format: 2, Holds: &t.transcripts, Takes: map[string]projection.Plan{
		log.ActionOpened: projection.Nothing, logline.ActionTranscriptsCost: t.transcripts.plan,
	}, Added: true}
}

// Kept is what is kept of a transcript that tells whether to read it again.
type Kept struct {
	Session, ID, Bead string
	Size              int64
	Purpose           string
}

// Kept returns what is kept of each transcript of the project, in no order.
func (t *Trends) Kept(project string) []Kept {
	of := t.transcripts.Projects[project]
	if of == nil {
		return nil
	}
	var kept []Kept
	for _, session := range of.Sessions {
		for _, one := range session {
			kept = append(kept, Kept{Session: one.Session, ID: one.ID, Bead: one.Bead, Size: one.Size, Purpose: one.Purpose})
		}
	}
	return kept
}

// transcriptsFile is what the state file of the transcripts holds.
type transcriptsFile struct {
	// Projects is by the project's folder.
	Projects map[string]*projectTranscripts `json:"Projects"`
}

type projectTranscripts struct {
	// Sessions holds, by session, its transcript and those of its agents, by id.
	Sessions map[string]map[string]logline.Transcript `json:"Sessions"`
}

func (f *transcriptsFile) plan(l log.Line) (func(), error) {
	var d logline.TranscriptsCost
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Project == "" {
		return nil, log.Refuse(log.Invalid, "data of %s lacks a project", l.Action)
	}
	for _, one := range d.Transcripts {
		if one.Session == "" || one.ID == "" {
			return nil, log.Refuse(log.Invalid, "data of %s has a transcript without a session or an id: session %q, id %q",
				l.Action, one.Session, one.ID)
		}
	}
	return func() { f.keep(d) }, nil
}

// keep puts each transcript of the line in place of what was held of it.
func (f *transcriptsFile) keep(d logline.TranscriptsCost) {
	p := f.Projects[d.Project]
	if p == nil {
		p = &projectTranscripts{Sessions: map[string]map[string]logline.Transcript{}}
		f.Projects[d.Project] = p
	}
	for _, one := range d.Transcripts {
		if p.Sessions[one.Session] == nil {
			p.Sessions[one.Session] = map[string]logline.Transcript{}
		}
		p.Sessions[one.Session][one.ID] = one
	}
}
