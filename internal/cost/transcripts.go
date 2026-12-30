// What each transcript of a project did, for those due to be read.

package cost

import (
	"cmp"
	"maps"
	"os"
	"slices"
	"time"
)

// Ref names a transcript of a project: a session's ID is its Session.
type Ref struct{ Session, ID string }

// Kept is what is kept of a transcript read before.
type Kept struct {
	Bead string
	Size int64
	// Purpose is what was worked out of what a session on no bead did, "" when
	// nothing was.
	Purpose string
}

// Transcript is what one session, or one agent it started, did.
type Transcript struct {
	ID, Session, Bead, Role, Description string
	StartedAt, EndedAt                   time.Time
	Turns, WorkingMinutes                int
	// Size is that of its file, in bytes.
	Size int64
	Days []Day
	// Did is what a session on no bead did, nil for an agent, for a session on a
	// bead and while an agent of it cannot be read.
	Did *Did
}

// Day is what the turns of one day took.
type Day struct {
	// Day is the date, as 2026-03-02.
	Day    string
	Tokens Tokens
}

// Changes are what Changed found.
type Changes struct {
	// Transcripts are in the order of their sessions, each session before its
	// agents.
	Transcripts []Transcript
	Skipped     []Skipped
	// Untimed are the files with turns left out as no row gives their time, and
	// how many, as Rows.
	Untimed []Skipped
	Unread  []error
}

// Changed reads the transcripts of the project at root, as Find finds them,
// that are due, and returns what each did, with its days in zone: those of
// which none is kept, or whose file has another size than the one kept, those
// on another bead than the one kept, and the sessions on no bead that are kept
// without a purpose. An agent leaves the bead kept of it only when its meta file
// and its parents' name another, or are all there and name none, or when it took
// the bead from its session, which is on another now. What is kept on a
// bead that is not among beads stays on it. The bead of a session that is not
// due is the one kept. It opens no other transcript, and
// reads none once ended says so.
//
// What cannot be read is in Unread, naming the file, and the rest is read. An
// agent that takes its session's bead waits for it to be read. It fails only
// when projectsDir cannot be listed.
func Changed(projectsDir, root string, beads []Bead, kept map[Ref]Kept, zone *time.Location, ended func() bool) (Changes, error) {
	read := reader{root: root, beads: map[string]Bead{}, kept: kept, zone: zone, ended: ended}
	for _, b := range beads {
		read.beads[b.ID] = b
	}
	sessions, err := sessionsOf(projectsDir, root, read.beads, func(err error) error {
		read.unread(err)
		return nil
	})
	if err != nil {
		return Changes{}, err
	}
	for _, id := range slices.Sorted(maps.Keys(sessions)) {
		read.session(sessions[id])
	}
	return read.changes, nil
}

// reader reads the transcripts of one project.
type reader struct {
	root    string
	beads   map[string]Bead
	kept    map[Ref]Kept
	zone    *time.Location
	ended   func() bool
	changes Changes
}

// unread notes why something cannot be read, once however often it is met.
func (r *reader) unread(err error) {
	if !slices.Contains(r.changes.Unread, err) {
		r.changes.Unread = append(r.changes.Unread, err)
	}
}

// read reads a whole transcript, as readRun does; none once the reading has
// ended.
func (r *reader) read(t transcriptFile) (run, bool, error) {
	if r.ended() {
		return run{}, false, nil
	}
	return readRun(t, time.Time{})
}

// session reads the due transcripts of one session and its agents.
func (r *reader) session(s *session) {
	ref := Ref{Session: s.id, ID: s.id}
	bead, unknown, purposeless := s.bead, false, false
	if kept, ok := r.kept[ref]; ok {
		bead, purposeless = kept.Bead, kept.Bead == "" && kept.Purpose == ""
	}
	changed := s.path != "" && (r.due(ref, s.path) || s.bead != "" && r.moved(ref, s.bead))
	if changed || s.path != "" && purposeless {
		run, found, err := r.read(transcriptFile{path: s.path, role: mainRole})
		if bead = s.bead; found && bead == "" {
			bead, err = beadOfSession(s.path, r.root, r.beads)
		}
		bead = r.on(ref, bead)
		var did *Did
		if err == nil && found && bead == "" {
			did, err = r.didOnNoBead(s)
		}
		if err != nil {
			r.unread(err)
			unknown = true
		} else if found && (changed || did != nil || bead != "") {
			// One read for its purpose alone, which still cannot be told, is not new.
			r.add(Transcript{ID: s.id, Session: s.id, Bead: bead, Did: did}, run)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(s.agents)) {
		ref, agent := Ref{Session: s.id, ID: id}, s.agents[id]
		named, whole := beadNamedFor(id, s.agents, r.beads)
		inherits := named == ""
		to := cmp.Or(named, bead)
		// A kept agent stays on its bead when bd lists that one no more, and when
		// its meta files are not there to say that it names no bead. One that has
		// the bead kept of its session follows that instead.
		kept, isKept := r.kept[ref]
		stays := isKept && (!whole || r.unlisted(kept.Bead)) && kept.Bead != r.kept[Ref{Session: s.id, ID: s.id}].Bead
		if stays {
			to = kept.Bead
		}
		// An agent that takes its session's bead waits while that cannot be told,
		// unless there is something to say of its meta file.
		waits := inherits && !stays && unknown && agent.metaErr == nil
		if due := r.due(ref, agent.path) || r.moved(ref, to); waits || !due {
			continue
		}
		run, found, err := r.read(agent.transcriptFile)
		if err != nil {
			r.unread(err)
		} else if found {
			r.add(Transcript{ID: id, Session: s.id, Bead: r.on(ref, to)}, run)
		}
	}
}

// didOnNoBead is what the session did, which is told of one on no bead. It is
// nil while the meta file of one of its agents, or a folder of them, cannot be
// read, as a role may be missing. It notes each of those meta files as unread.
func (r *reader) didOnNoBead(s *session) (*Did, error) {
	whole := !s.unlisted
	for _, id := range slices.Sorted(maps.Keys(s.agents)) {
		if err := s.agents[id].metaErr; err != nil {
			r.unread(err)
			whole = false
		}
	}
	if !whole {
		return nil, nil
	}
	did, err := didOf(s.path)
	if err != nil {
		return nil, err
	}
	for _, id := range slices.Sorted(maps.Keys(s.agents)) {
		did.Roles = append(did.Roles, s.agents[id].role)
	}
	return &did, nil
}

// moved reports whether the transcript that its files put on bead is on another
// than the one kept of it, false for one of which none is kept.
func (r *reader) moved(ref Ref, bead string) bool {
	kept, ok := r.kept[ref]
	return ok && r.on(ref, bead) != kept.Bead
}

// on is the bead of a transcript that its files put on bead: the one kept of it
// while bd lists that one no more, and else bead.
func (r *reader) on(ref Ref, bead string) string {
	if kept := r.kept[ref].Bead; r.unlisted(kept) {
		return kept
	}
	return bead
}

// unlisted reports whether bead is one that bd lists no more.
func (r *reader) unlisted(bead string) bool {
	_, listed := r.beads[bead]
	return bead != "" && !listed
}

// due reports whether the transcript at path is to be read: none is kept of it,
// or its file has another size than the one kept. One that cannot be looked at
// is, so that reading it says why.
func (r *reader) due(ref Ref, path string) bool {
	kept, ok := r.kept[ref]
	if !ok {
		return true
	}
	info, err := os.Stat(path)
	return err != nil || info.Size() != kept.Size
}

// add adds what was read of the transcript that of names, unless it has no
// turn: a turn is a message of the model that took something, at a time.
func (r *reader) add(of Transcript, read run) {
	if read.skipped > 0 {
		r.changes.Skipped = append(r.changes.Skipped, Skipped{File: read.path, Rows: read.skipped})
	}
	slices.SortFunc(read.times, time.Time.Compare)
	days, untimed := map[string]Tokens{}, 0
	for _, m := range read.messages {
		if m.tokens == (Tokens{}) {
			continue
		}
		// A turn without a time is of no day.
		if m.at.IsZero() {
			untimed++
			continue
		}
		of.Turns++
		day := m.at.In(r.zone).Format(time.DateOnly)
		days[day] = days[day].plus(m.tokens)
	}
	if untimed > 0 {
		r.changes.Untimed = append(r.changes.Untimed, Skipped{File: read.path, Rows: untimed})
	}
	if of.Turns == 0 {
		return
	}
	for _, day := range slices.Sorted(maps.Keys(days)) {
		of.Days = append(of.Days, Day{Day: day, Tokens: days[day]})
	}
	of.Role, of.Description, of.Size = read.role, read.purpose, read.size
	of.StartedAt, of.EndedAt = read.times[0].UTC(), read.times[len(read.times)-1].UTC()
	of.WorkingMinutes = minutes(working(read.times))
	r.changes.Transcripts = append(r.changes.Transcripts, of)
}
