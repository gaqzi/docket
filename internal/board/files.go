package board

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

// firstFormat is the format of the first state files, which lack fields added
// since. The docket that wrote them logged lines whose effect they do not show,
// such as a message the owner wrote to a session after its land.
const firstFormat = 1

type envelope struct {
	Format int             `json:"format"`
	Seq    int             `json:"seq"`
	State  json.RawMessage `json:"state"`
}

// StateFile is what one state file is to hold: Seq is that of the last line that
// changed it.
type StateFile struct {
	Name string
	Seq  int

	format int
	holds  any
}

// Text returns the text of the file.
func (f StateFile) Text() ([]byte, error) {
	state, err := json.Marshal(f.holds)
	if err != nil {
		return nil, fmt.Errorf("cannot encode the state file %s.json: %w", f.Name, err)
	}
	text, err := json.Marshal(envelope{Format: f.format, Seq: f.Seq, State: state})
	return append(text, '\n'), err
}

// StateFiles returns each state file as the last line left it. Its text is to be
// taken before the next line.
func (s *State) StateFiles() []StateFile {
	var files []StateFile
	for _, p := range s.told.Projections() {
		if p.Name != "" {
			files = append(files, StateFile{Name: p.Name, Seq: s.told.SeqOf(p.Name), format: p.Format, holds: p.Holds})
		}
	}
	return files
}

// AddedFiles are the state files the first docket did not write. A docket from
// before one of them leaves it out beside the others.
var AddedFiles = []string{SchedulerFile, FeedFile}

// Load returns the state the texts of the state files hold, to which the lines
// after them are to be applied. It returns nil when one of them cannot be used:
// damaged tells of each that is missing or not whole, one may stop before the
// line at from, as a crash leaves it, and one of firstFormat is not used as it
// stands unless from is 0, as for the copy from the start of a log file, so that
// it is built again from the log, which can hold lines whose effect it does not
// show. One of a later format is used as it stands: no line of the docket that
// wrote it sets a field added since. The file of an Added projection may be left
// out of texts that hold others, and that projection is then empty. A file that
// its projection's Whole finds wrong is damaged too. It fails when a text says
// something this docket or its log, which stops at the line at last, does not
// know of: a format, a field or a line. Neither damaged nor an error quotes what
// a file holds.
func Load(texts map[string][]byte, from, last int) (state *State, damaged []string, err error) {
	s := New()
	behind := false
	for _, p := range s.told.Projections() {
		if p.Name == "" {
			continue
		}
		text, found := texts[p.Name]
		// A docket from before an added file wrote none: beside the others, its
		// projection starts empty.
		if !found && len(texts) > 0 && p.Added {
			continue
		}
		var e envelope
		switch {
		case len(text) == 0:
			damaged = append(damaged, p.Name+".json is missing or empty")
			continue
		case json.Unmarshal(text, &e) != nil:
			damaged = append(damaged, p.Name+".json is not whole JSON")
			continue
		case e.Format < firstFormat || e.Format > p.Format:
			return nil, nil, fmt.Errorf("%s.json has the unknown format %d", p.Name, e.Format)
		case e.Seq > last:
			return nil, nil, fmt.Errorf("%s.json covers line %d and the log stops at line %d", p.Name, e.Seq, last)
		case decodeKnown(text, &envelope{}) != nil, decodeKnown(e.State, p.Holds) != nil:
			return nil, nil, fmt.Errorf("%s.json does not hold what docket keeps in it", p.Name)
		}
		s.told.SetSeqOf(p.Name, e.Seq)
		behind = behind || e.Seq < from || e.Format == firstFormat && from > 0
	}
	for _, p := range s.told.Projections() {
		if p.Whole == nil {
			continue
		}
		if err := p.Whole(); err != nil {
			damaged = append(damaged, p.Name+".json "+err.Error())
		}
	}
	if behind || len(damaged) > 0 {
		return nil, damaged, nil
	}
	return s, nil, nil
}

// decodeKnown decodes the text into v, and fails on a field v does not have.
func decodeKnown(text []byte, v any) error {
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	return decoder.Decode(v)
}

// CheckSame fails unless other holds the same as s, the cards included. The error
// names the state files that differ and no value, as one is the key that signs
// notifications.
func (s *State) CheckSame(other *State) error {
	var names []string
	others := other.told.Projections()
	for i, p := range s.told.Projections() {
		if p.Name != "" && !reflect.DeepEqual(p.Holds, others[i].Holds) {
			names = append(names, p.Name+".json")
		}
	}
	if len(names) > 0 {
		return fmt.Errorf("the state files would lose or change what is in %v", names)
	}
	// What follows from the rest, or how far each projection has come, may differ.
	want := *s
	want.told, want.texts = other.told, other.texts
	want.messageDocs, want.entryDocs = other.messageDocs, other.entryDocs
	if !reflect.DeepEqual(&want, other) || s.Seq() != other.Seq() {
		return errors.New("the state files would lose or change something no state file holds")
	}
	return nil
}
