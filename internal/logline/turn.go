// Every format a line of version 1 had is here, and nowhere else.

package logline

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strconv"
	"strings"

	"docket/internal/log"
)

// The formats of the lines of version 1. A change format says the line carries a
// change id. Those of asks.posted say what the line carries: the kind of work,
// and with follows an ask that follows an earlier card, and each with the topic
// suffix a topic too. Those of session.sent say it carries the answers sent.
const (
	formatChange = "change"

	formatKind              = "kind"
	formatKindChange        = "kind-change"
	formatKindFollows       = "kind-follows"
	formatKindChangeFollows = "kind-change-follows"
	topicSuffix             = "-topic"

	formatAnswers       = "answers"
	formatAnswersChange = "answers-change"

	formatPageCommit       = "page-commit"
	formatPageCommitChange = "page-commit-change"

	formatOutcome     = "outcome"
	formatClaimedKind = "kind"
	formatPrompt      = "prompt"
	formatRemoved     = "removed"
	formatBranch      = "branch"
)

// older is the data of a line of version 1 as it is turned: its members by name.
type older map[string]jsontext.Value

// turns says, by action, how the data of a line is turned. An action with none
// has no format but the change one.
var turns = map[string]func(log.Line, older) (changed bool, err error){
	ActionPosted:        turnPosted,
	ActionSent:          turnSent,
	ActionReportFiled:   turnFiled,
	ActionReviewed:      turnOnly(formatOutcome),
	ActionClaimed:       turnClaimed,
	ActionSessionState:  turnState,
	ActionRenameSettled: turnRenameSettled,
	ActionSessionLeft:   turnLeft,
	ActionLandCalledOff: turnCalledOff,
}

// Turn returns the data of a line of version 1 of the action as a line of version
// 2 holds it: without its format and, where the format said what the line holds,
// saying it by what it holds. The data holds no name twice and nothing that is not
// UTF-8. It returns data that is no object, and data with nothing to turn, as it
// is. It refuses, with a *log.RefusalError, a format the action does not have, and
// a format whose part the data lacks.
func Turn(action string, data jsontext.Value) (jsontext.Value, error) {
	keys := older(membersOf(data))
	if keys == nil {
		return data, nil
	}
	turn, own := turns[action]
	if !own {
		turn = turnOnly(formatChange)
	}
	_, had := keys["format"]
	changed, err := turn(log.Line{Action: action, Data: data}, keys)
	if err != nil {
		return nil, err
	}
	if !had && !changed {
		return data, nil
	}
	delete(keys, "format")
	return json.Marshal(keys, json.Deterministic(true))
}

// unknownFormat refuses a line that has a format none of the known ones.
func unknownFormat(l log.Line, keys older, known ...string) error {
	format, present := keys["format"]
	if !present || slices.ContainsFunc(known, func(k string) bool { return string(format) == strconv.Quote(k) }) {
		return nil
	}
	return log.Refuse(log.Invalid, "data of %s has an unknown format %s", l.Action, format)
}

func lacks(l log.Line, format, part string) error {
	return log.Refuse(log.Invalid, "data of %s has the format %q and no %s", l.Action, format, part)
}

// turnOnly turns a line that may have the one format, which says nothing.
func turnOnly(format string) func(log.Line, older) (bool, error) {
	return func(l log.Line, keys older) (bool, error) {
		return false, unknownFormat(l, keys, format)
	}
}

func turnPosted(l log.Line, keys older) (bool, error) {
	var known []string
	for _, format := range []string{formatKind, formatKindChange, formatKindFollows, formatKindChangeFollows} {
		known = append(known, strconv.Quote(format), strconv.Quote(format+topicSuffix))
	}
	if format, present := keys["format"]; present && !slices.Contains(known, string(format)) {
		return false, log.Refuse(log.Invalid, "unknown %s format %s", l.Action, format)
	}
	var d struct {
		Posted

		Format string `json:"format,omitempty"`
	}
	if err := Read(l, &d); err != nil {
		return false, err
	}
	return false, checkPosted(l, d.Format, d.Posted)
}

// checkPosted refuses an asks.posted line that lacks a part its format names.
func checkPosted(l log.Line, format string, d Posted) error {
	if format != "" && d.Kind == "" {
		return lacks(l, format, "kind")
	}
	base, hasTopic := strings.CutSuffix(format, topicSuffix)
	if (base == formatKindChange || base == formatKindChangeFollows) && d.Change == "" {
		return lacks(l, format, "change")
	}
	if (base == formatKindFollows || base == formatKindChangeFollows) && !anyFollows(d.Asks) {
		return lacks(l, format, "follows")
	}
	if hasTopic && d.Topic == "" {
		return lacks(l, format, "topic")
	}
	return nil
}

// turnSent gives a line of an answers format with no answers an empty list, as it
// sent none, and takes the answers from any other, which sent what the cards then
// held.
func turnSent(l log.Line, keys older) (bool, error) {
	var d struct {
		Sent

		Format string `json:"format,omitempty"`
	}
	if err := Read(l, &d); err != nil {
		return false, err
	}
	if err := unknownFormat(l, keys, "", formatChange, formatAnswers, formatAnswersChange); err != nil {
		return false, err
	}
	switch d.Format {
	case formatAnswersChange:
		if d.Change == "" {
			return false, lacks(l, d.Format, "change")
		}
		fallthrough
	case formatAnswers:
		if d.Answers != nil {
			return false, nil
		}
		keys["answers"] = jsontext.Value("[]")
		return true, nil
	}
	_, held := keys["answers"]
	delete(keys, "answers")
	return held, nil
}

func turnFiled(l log.Line, keys older) (bool, error) {
	if err := unknownFormat(l, keys, formatChange, formatPageCommit, formatPageCommitChange); err != nil {
		return false, err
	}
	var d struct {
		Filed

		Format string `json:"format,omitempty"`
	}
	if err := Read(l, &d); err != nil {
		return false, err
	}
	if (d.Format == formatPageCommit || d.Format == formatPageCommitChange) && d.PageCommit == "" {
		return false, lacks(l, d.Format, "page commit")
	}
	if d.Format == formatPageCommitChange && d.Change == "" {
		return false, lacks(l, d.Format, "change")
	}
	return false, nil
}

func turnClaimed(l log.Line, keys older) (bool, error) {
	if err := unknownFormat(l, keys, formatClaimedKind); err != nil {
		return false, err
	}
	if _, present := keys["format"]; !present {
		return false, nil
	}
	var d Claimed
	if err := Read(l, &d); err != nil {
		return false, err
	}
	if d.Kind != MessageKind {
		return false, log.Refuse(log.Invalid, "data of %s has the format %q and the kind %q, not %q", l.Action, formatClaimedKind, d.Kind, MessageKind)
	}
	return false, nil
}

// turnState takes the change from a line that holds the owner's message, which
// was never read as a change.
func turnState(l log.Line, keys older) (bool, error) {
	if err := unknownFormat(l, keys, formatChange, formatPrompt); err != nil {
		return false, err
	}
	if string(keys["format"]) == strconv.Quote(formatPrompt) {
		delete(keys, "change")
	}
	return false, nil
}

func turnRenameSettled(l log.Line, keys older) (bool, error) {
	return false, unknownFormat(l, keys)
}

func turnLeft(l log.Line, keys older) (bool, error) {
	if err := unknownFormat(l, keys, formatRemoved); err != nil {
		return false, err
	}
	if _, present := keys["format"]; !present {
		return false, nil
	}
	var d SessionLeft
	if err := Read(l, &d); err != nil {
		return false, err
	}
	if !d.Removed {
		return false, lacks(l, formatRemoved, "removed")
	}
	return false, nil
}

// turnCalledOff takes the branch from a line with no format, which was read as
// one of a thread.
func turnCalledOff(l log.Line, keys older) (bool, error) {
	if err := unknownFormat(l, keys, formatBranch); err != nil {
		return false, err
	}
	if _, present := keys["format"]; !present {
		_, held := keys["branch"]
		delete(keys, "branch")
		return held, nil
	}
	var d CalledOff
	if err := Read(l, &d); err != nil {
		return false, err
	}
	if d.Branch == "" {
		return false, lacks(l, formatBranch, "branch")
	}
	return false, nil
}

// TurnMembers returns the JSON object with each member put through turn, its
// names sorted. It returns a value that is no object as it is, for whoever reads
// it to refuse. It turns what an older state file keeps of lines.
func TurnMembers(object jsontext.Value, turn func(name string, value jsontext.Value) (jsontext.Value, error)) (jsontext.Value, error) {
	members := membersOf(object)
	if members == nil {
		return object, nil
	}
	for name, value := range members {
		turned, err := turn(name, value)
		if err != nil {
			return nil, err
		}
		members[name] = turned
	}
	return json.Marshal(members, json.Deterministic(true))
}

// membersOf returns the members of a JSON object by name, nil for a value that is
// no object.
func membersOf(value jsontext.Value) map[string]jsontext.Value {
	var members map[string]jsontext.Value
	if json.Unmarshal(value, &members) != nil {
		return nil
	}
	return members
}
