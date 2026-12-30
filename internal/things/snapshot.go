// The page's snapshot: what each thing says of its own part, joined.

package things

import (
	"docket/internal/richtext"
	"docket/internal/session"
	"docket/internal/thread"
)

// SessionPart is one session's part of a Snapshot, its threads among it.
// FirstPrompt is empty unless docket started the session; Landing says docket has typed "land the plane" into it,
// and LandNote, when not empty, says in its place how the land has gone.
// Closable says that the session has landed with nothing to hand over or been
// replaced, its tab is still open and each of its threads is sent or withdrawn.
// Ended says that the session has ended or docket has closed its tab, and it has
// posted no ask since. ReplacedBy, empty unless a successor replaced the
// session, is the session that last reported in from the successor's tab, else
// that tab's tab label. A replaced session is not
// marked Ended and, once it has ended, shows neither Landing nor LandNote; any
// other ended session shows no Landing, and no LandNote of having landed or of
// waiting for its hand-off. IdleSince is 0 unless the session is flagged: it
// last said it is idle, docket has not been turned off in it since, each of its
// threads is sent or withdrawn, it is not replaced, and it shows neither Landing
// nor a LandNote of having landed or of waiting for its hand-off, and no branch
// of it waits to land. It is then the
// time, in unix ms, of the state that began the current run of idle states.
// Messages are those not claimed, oldest first. A session the board does not
// hold has only its id, its name, the project it posted, its Messages and,
// while flagged, IdleSince, with Ended if it has ever ended or been closed.
type SessionPart struct {
	Session string `json:"session"`
	// Name is empty for a session never named.
	Name    string        `json:"name,omitempty"`
	Project string        `json:"project"`
	Threads []thread.View `json:"cards"`
	// Waiting is nil unless the session is waiting.
	Waiting   *session.Waiting `json:"waiting,omitempty"`
	IdleSince int64            `json:"idleSince,omitempty"`
	// LastPrompt and LastMessageDoc are the owner's last message and the
	// session's last response, set only with IdleSince.
	LastPrompt     string           `json:"lastPrompt,omitempty"`
	LastMessageDoc []richtext.Block `json:"lastMessageDoc,omitempty"`
	FirstPrompt    string           `json:"firstPrompt,omitempty"`
	// ScheduledFor is the bead the scheduler opened the session's tab for.
	ScheduledFor string            `json:"scheduledFor,omitempty"`
	Landing      bool              `json:"landing,omitempty"`
	LandNote     string            `json:"landNote,omitempty"`
	Closable     bool              `json:"closable,omitempty"`
	Ended        bool              `json:"ended,omitempty"`
	ReplacedBy   string            `json:"replacedBy,omitempty"`
	Messages     []session.Message `json:"messages,omitempty"`
	// Removed says that the owner removed the session; it then carries no threads
	// and nothing else but its id, name and project.
	Removed bool `json:"removed,omitempty"`
}

// Snapshot is what the page is sent of the sessions, whole or a selection of
// their threads; Seq is the last log seq applied.
type Snapshot struct {
	Seq      int           `json:"seq"`
	Sessions []SessionPart `json:"sessions"`
}

// Shown returns the board as the page first loads it: every session not removed,
// each with its threads that are neither sent nor withdrawn, then, in the order of
// their first state line, each session the board does not hold that is flagged
// as idle or has a message not claimed. Its Threads and Sessions are never nil.
func (t *Things) Shown() Snapshot {
	return t.joined(t.Session.Shown(t.Prompts, t.Thread.HasOutstanding, t.hidesIdle), t.Thread.Stack)
}

// ChangedSince returns the threads changed by a line after seq, or quoting a thread
// so changed, whatever their status, under their sessions; a session with none
// is left out unless its state changed, it was linked, or what is shown of its
// land, its end or its replacement changed after seq, a message of it was added,
// claimed or dropped after it, a branch of it was handed in or left the queue
// after it, or a scheduler.started line after it named it.
// A removed session is listed, marked Removed and with no threads, only when it
// was removed after seq. A session the board does not hold is also listed, after
// the others: flagged as idle when its state changed after seq, without
// IdleSince when its flag went after seq, when a branch of it was handed in or
// left the queue after seq, and with what messages it has when
// one was added, claimed or dropped after seq. Its Threads and Sessions are never
// nil.
func (t *Things) ChangedSince(seq int) Snapshot {
	threads := func(id string) []thread.View { return t.Thread.ChangedSince(id, seq) }
	parts := t.Session.ChangedSince(seq, t.Prompts, t.Thread.HasOutstanding, t.hidesIdle, func(id string) bool {
		return len(threads(id)) > 0 || t.Landing.ChangedAfter(id, seq) || t.Scheduler.MarkedAfter(id, seq) || t.Merge.ChangedAfter(id, seq)
	})
	return t.joined(parts, threads)
}

// joined is the board of the sessions' parts, each with what the others show of
// it. threads returns the threads to show of a session.
func (t *Things) joined(parts []session.Part, threads func(session string) []thread.View) Snapshot {
	snapshot := Snapshot{Seq: t.Seq(), Sessions: []SessionPart{}}
	for _, p := range parts {
		sp := SessionPart{Session: p.Session, Name: p.Name, Project: p.Project, Threads: []thread.View{},
			Waiting: p.Waiting, IdleSince: p.IdleSince, LastPrompt: p.LastPrompt, LastMessageDoc: p.LastMessageDoc,
			FirstPrompt: p.FirstPrompt, Ended: p.Ended, ReplacedBy: p.ReplacedBy, Messages: p.Messages, Removed: p.Removed}
		if p.Held != nil {
			sp.Threads = threads(p.Session)
			sp.Landing, sp.LandNote, sp.Closable = t.Landing.Shown(p.Held)
			sp.ScheduledFor = t.Scheduler.ScheduledFor(p.Held.TabLabel)
		}
		snapshot.Sessions = append(snapshot.Sessions, sp)
	}
	return snapshot
}

// Flagged returns the ids of the sessions that Shown flags as idle, and of
// those whose flag only a waiting branch takes, as their process can be gone
// like any other's, in Shown's order.
func (t *Things) Flagged() []string {
	return t.Session.Flagged(t.Thread.HasOutstanding, t.Landing.HidesIdle)
}
