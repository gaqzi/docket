package projection

import (
	"bytes"
	"encoding/json"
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

// File is what one state file is to hold: Seq is that of the last line that
// changed it.
type File struct {
	Name string
	Seq  int

	format int
	holds  any
}

// Text returns the text of the file.
func (f File) Text() ([]byte, error) {
	state, err := json.Marshal(f.holds)
	if err != nil {
		return nil, fmt.Errorf("cannot encode the state file %s.json: %w", f.Name, err)
	}
	text, err := json.Marshal(envelope{Format: f.format, Seq: f.Seq, State: state})
	return append(text, '\n'), err
}

// Files returns each state file as the last line left it. Its text is to be
// taken before the next line.
func (s *Set) Files() []File {
	var files []File
	for _, t := range s.told {
		if t.Name != "" {
			files = append(files, File{Name: t.Name, Seq: t.seq, format: t.Format, holds: t.Holds})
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
// since. The file of an Added projection may be left out of texts that hold
// others, and that projection is then empty. A file that its projection's Whole
// finds wrong is damaged too. It fails when a text says something this docket or
// its log, which stops at the line at last, does not know of: a format, a field
// or a line. Neither damaged nor an error quotes what a file holds.
func (s *Set) Load(texts map[string][]byte, from, last int) (usable bool, damaged []string, err error) {
	behind := false
	for _, t := range s.told {
		if t.Name == "" {
			continue
		}
		text, found := texts[t.Name]
		// A docket from before an added file wrote none: beside the others, its
		// projection starts empty.
		if !found && len(texts) > 0 && t.Added {
			continue
		}
		var e envelope
		switch {
		case len(text) == 0:
			damaged = append(damaged, t.Name+".json is missing or empty")
			continue
		case json.Unmarshal(text, &e) != nil:
			damaged = append(damaged, t.Name+".json is not whole JSON")
			continue
		case e.Format < firstFormat || e.Format > t.Format:
			return false, nil, fmt.Errorf("%s.json has the unknown format %d", t.Name, e.Format)
		case e.Seq > last:
			return false, nil, fmt.Errorf("%s.json covers line %d and the log stops at line %d", t.Name, e.Seq, last)
		case decodeKnown(text, &envelope{}) != nil, decodeKnown(e.State, t.Holds) != nil:
			return false, nil, fmt.Errorf("%s.json does not hold what docket keeps in it", t.Name)
		}
		t.seq = e.Seq
		behind = behind || e.Seq < from || e.Format == firstFormat && from > 0
	}
	for _, t := range s.told {
		if t.Whole == nil {
			continue
		}
		if err := t.Whole(); err != nil {
			damaged = append(damaged, t.Name+".json "+err.Error())
		}
	}
	return !behind && len(damaged) == 0, damaged, nil
}

// decodeKnown decodes the text into v, and fails on a field v does not have.
func decodeKnown(text []byte, v any) error {
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	return decoder.Decode(v)
}

// CheckSame fails unless each state file of other, a Set of the same projections,
// holds the same as that of s. The error names the files that differ and no value,
// as one is the key that signs notifications.
func (s *Set) CheckSame(other *Set) error {
	var names []string
	for i, t := range s.told {
		if t.Name != "" && !reflect.DeepEqual(t.Holds, other.told[i].Holds) {
			names = append(names, t.Name+".json")
		}
	}
	if len(names) > 0 {
		return fmt.Errorf("the state files would lose or change what is in %v", names)
	}
	return nil
}
