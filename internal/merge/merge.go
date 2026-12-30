// Package merge is the branches handed to docket to land on main: which wait
// and in what order, what comes of each, the order of the steps that land them
// and the texts a session is told. Running a program and reading the request
// that hands a branch in are not of it.
package merge

import (
	"cmp"
	"slices"
	"strings"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
)

// Branch is a branch that waits to land: the session that handed it in, the main
// checkout of its repository and its name.
type Branch struct {
	Session string
	Project string
	Name    string
}

// Queue is the branches that wait, in the order they came. It changes by a line
// alone, told to its Projection, and is not safe for concurrent use.
type Queue struct {
	file file
}

// New returns an empty Queue.
func New() *Queue {
	return &Queue{}
}

// Projection returns what the Queue takes of the log, and its state file.
func (q *Queue) Projection() projection.Projection {
	return projection.Projection{Name: "merge", Format: 4, Holds: &q.file, Takes: map[string]projection.Plan{
		log.ActionOpened: q.file.planOpened, logline.ActionMergeRequested: q.file.planRequested,
		logline.ActionMergeLanded: q.file.planLanded, logline.ActionMergeFinished: q.file.planFinished,
		logline.ActionMergeReturned: q.file.planReturned,
	}, Added: true}
}

// Waiting returns a copy of the branches that wait, in the order they came.
func (q *Queue) Waiting() []Branch {
	var waiting []Branch
	for _, w := range q.file.Waiting {
		waiting = append(waiting, w.Branch)
	}
	return waiting
}

// LandedAt returns the commit main has with the project's waiting branch of the
// name once it has landed, "" for one that has not or does not wait.
func (q *Queue) LandedAt(project, name string) string {
	if i := q.file.index(project, name); i >= 0 {
		return q.file.Waiting[i].Landed
	}
	return ""
}

// ChangedAfter reports whether a line after seq added or took out a branch of
// the session.
func (q *Queue) ChangedAfter(session string, seq int) bool { return q.file.Changed[session] > seq }

// NotLanded says that the branches of the session that wait, named in the order
// they came, have not landed yet, "" when none waits.
func (q *Queue) NotLanded(session string) string {
	var names []string
	for _, w := range q.file.Waiting {
		if w.Session == session {
			names = append(names, w.Name)
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0] + " has not landed yet; its outcome arrives as a message"
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last] + " have not landed yet; their outcomes arrive as messages"
}

// beingLanded is what a session is told when it hands in a branch of its own that
// is being landed, or has landed and is still to be told of.
const beingLanded = `%s is being landed. Wait for the message about it, then rebase on main and call the merge tool again. Also write down why you handed it in again: bd -C /home/ba/workspace/docket comments add dk-p096 "<what you changed, and why after the first hand-in>"`

// MayHandIn tells what a hand-in of the project's branch of the name by the session
// meets: waits is true when it waits already as the session's and is neither
// being landed nor has landed. A log.Conflict refusal says that it waits as
// another's, which is named by what nameOf gives for it, else by its id, or else
// that it is the session's and being landed: landing says so of a branch a run or
// a push is under way for, and one that has landed waits for its session to be
// told.
func (q *Queue) MayHandIn(session, project, name string, nameOf func(string) string, landing bool) (waits bool, err error) {
	i := q.file.index(project, name)
	if i < 0 {
		return false, nil
	}
	other := q.file.Waiting[i].Session
	if other != session {
		return false, log.Refuse(log.Conflict, "%s was handed in by %s", name, cmp.Or(nameOf(other), other))
	}
	if landing || q.HasLanded(session, project, name) {
		return false, log.Refuse(log.Conflict, beingLanded, name)
	}
	return true, nil
}

// HasLanded reports whether the project's branch of the name waits as the
// session's and has landed: it is still to be finished.
func (q *Queue) HasLanded(session, project, name string) bool {
	i := q.file.index(project, name)
	return i >= 0 && q.file.Waiting[i].Session == session && q.file.Waiting[i].Landed != ""
}

// queued is a branch that waits, with the commit main has once it has landed and
// its session is still to be told.
type queued struct {
	Branch

	Landed string `json:",omitempty"`
}

// file is what the state file of the queue holds, under the names of its fields.
type file struct {
	// Waiting are the branches that wait, in the order they came.
	Waiting []queued
	// Changed holds the seq of the last line of the current log file that added
	// or took out a branch of each session.
	Changed map[string]int `json:",omitempty"`
}

// changed keeps that the line at seq added or took out a branch of the session.
func (f *file) changed(session string, seq int) {
	if f.Changed == nil {
		f.Changed = map[string]int{}
	}
	f.Changed[session] = seq
}

func (f *file) planOpened(log.Line) (func(), error) {
	return func() { f.Changed = nil }, nil
}

func (f *file) planRequested(l log.Line) (func(), error) {
	var d logline.MergeRequested
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if d.Project == "" {
		return nil, log.Refuse(log.Invalid, "project is empty")
	}
	if d.Branch == "" {
		return nil, log.Refuse(log.Invalid, "branch is empty")
	}
	if i := f.index(d.Project, d.Branch); i >= 0 {
		return nil, log.Refuse(log.Conflict, "branch %s of %s already waits, handed in by session %s", d.Branch, d.Project, f.Waiting[i].Session)
	}
	return func() {
		f.Waiting = append(f.Waiting, queued{Session: l.Session, Project: d.Project, Name: d.Branch})
		f.changed(l.Session, l.Seq)
	}, nil
}

func (f *file) planLanded(l log.Line) (func(), error) {
	var d logline.MergeLanded
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	i := f.index(d.Project, d.Branch)
	if i < 0 {
		return nil, notWaiting(d.Project, d.Branch)
	}
	return func() { f.Waiting[i].Landed = d.Commit }, nil
}

func (f *file) planFinished(l log.Line) (func(), error) {
	var d logline.MergeFinished
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return f.planLeaves(d.Project, d.Branch, l.Seq)
}

func (f *file) planReturned(l log.Line) (func(), error) {
	var d logline.MergeReturned
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	return f.planLeaves(d.Project, d.Branch, l.Seq)
}

// planLeaves takes the project's waiting branch of the name out of the queue, as
// of the line at seq.
func (f *file) planLeaves(project, name string, seq int) (func(), error) {
	i := f.index(project, name)
	if i < 0 {
		return nil, notWaiting(project, name)
	}
	return func() {
		f.changed(f.Waiting[i].Session, seq)
		f.Waiting = slices.Delete(f.Waiting, i, i+1)
	}, nil
}

func notWaiting(project, name string) error {
	return log.Refuse(log.NotFound, "branch %s of %s does not wait", name, project)
}

// index is that of the project's waiting branch of the name, -1 for none.
func (f *file) index(project, name string) int {
	return slices.IndexFunc(f.Waiting, func(b queued) bool { return b.Project == project && b.Name == name })
}
