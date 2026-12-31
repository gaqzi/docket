package projection

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"

	"docket/internal/logjson"
)

// firstFormat is the format of the first state files, which lack fields added
// since. The docket that wrote them logged lines whose effect they do not show,
// such as a message the owner wrote to a session after its land.
const firstFormat = 1

type envelope struct {
	Format int            `json:"format"`
	Seq    int            `json:"seq"`
	State  jsontext.Value `json:"state"`
}

// Contents is what one state file is to hold: Seq is that of the last line that
// changed it.
type Contents struct {
	Name string
	Seq  int

	format int
	holds  any
}

// Text returns the text of the file.
func (f Contents) Text() ([]byte, error) {
	state, err := json.Marshal(f.holds, logjson.Writing)
	if err != nil {
		return nil, fmt.Errorf("cannot encode the state file %s.json: %w", f.Name, err)
	}
	text, err := json.Marshal(envelope{Format: f.format, Seq: f.Seq, State: state}, logjson.Writing)
	return append(text, '\n'), err
}

// Files returns each state file as the last line left it. Its text is to be
// taken before the next line.
func (s *Set) Files() []Contents {
	var files []Contents
	for _, f := range s.files {
		if f.Name != "" {
			files = append(files, Contents{Name: f.Name, Seq: f.seq(), format: f.Format, holds: f.Join()})
		}
	}
	return files
}

// Load reads the texts of the state files into a Set that is still empty, to which
// the lines after them are then to be applied. usable is false when one of them
// cannot be used, and the Set is then to be thrown away: damaged tells of each
// that is missing or not whole, one may stop before the line at from, as a crash
// leaves it, and one of format 1 is not used as it stands unless from is 0, as
// for the copy from the start of a log file, so that it is built again from the
// log, which can hold lines whose effect it does not show. One of a later format
// is used as it stands: no line of the docket that wrote it sets a field added
// since. An Added file may be left out of texts that hold others, and its
// projections are then empty. A file that its Whole finds wrong is damaged too.
// It fails when a text says something this docket or its log, which stops at the
// line at last, does not know of: a format, a field or a line. Neither damaged nor
// an error quotes what a file holds.
func (s *Set) Load(texts map[string][]byte, from, last int) (usable bool, damaged []string, err error) {
	behind := false
	for _, f := range s.files {
		if f.Name == "" {
			continue
		}
		text, found := texts[f.Name]
		// A docket from before an added file wrote none: beside the others, its
		// projections start empty.
		if !found && len(texts) > 0 && f.Added {
			continue
		}
		var e envelope
		read := f.Empty()
		switch {
		case len(text) == 0:
			damaged = append(damaged, f.Name+".json is missing or empty")
			continue
		case json.Unmarshal(text, &e, logjson.Reading) != nil:
			damaged = append(damaged, f.Name+".json is not whole JSON")
			continue
		case e.Format < firstFormat || e.Format > f.Format:
			return false, nil, fmt.Errorf("%s.json has the unknown format %d", f.Name, e.Format)
		case e.Seq > last:
			return false, nil, fmt.Errorf("%s.json covers line %d and the log stops at line %d", f.Name, e.Seq, last)
		// v2 reads a state of null as one with nothing in it, its maps gone.
		case e.State.Kind() == jsontext.KindNull, decodeKnown(text, &envelope{}) != nil, decodeKnown(e.State, read) != nil:
			return false, nil, fmt.Errorf("%s.json does not hold what docket keeps in it", f.Name)
		}
		f.Deal(read)
		for _, t := range f.parts {
			t.seq = e.Seq
		}
		behind = behind || e.Seq < from || e.Format == firstFormat && from > 0
	}
	for _, f := range s.files {
		if f.Whole == nil {
			continue
		}
		if err := f.Whole(); err != nil {
			damaged = append(damaged, f.Name+".json "+err.Error())
		}
	}
	return !behind && len(damaged) == 0, damaged, nil
}

// decodeKnown decodes the text into v, and fails on a field v does not have.
func decodeKnown(text []byte, v any) error {
	return json.Unmarshal(text, v, logjson.Reading, json.RejectUnknownMembers(true))
}

// CheckSame fails unless each state file of other, a Set of the same projections,
// holds the same as that of s, and so does what each projection in no file Holds.
// The error names the files that differ; when none does, it says that something
// no state file holds differs. It gives no value, as one is the key that signs
// notifications.
func (s *Set) CheckSame(other *Set) error {
	var names []string
	unheld := false
	for i, f := range s.files {
		switch {
		case reflect.DeepEqual(f.Join(), other.files[i].Join()):
		case f.Name == "":
			unheld = true
		default:
			names = append(names, f.Name+".json")
		}
	}
	if len(names) > 0 {
		return fmt.Errorf("the state files would lose or change what is in %v", names)
	}
	if unheld {
		return errors.New("the state files would lose or change something no state file holds")
	}
	return nil
}
