package projection

import "errors"

// fileWriter puts text in place of the state file of the name, as a Folder does.
type fileWriter interface {
	Write(name string, text []byte) error
}

// Saver writes the state files of a Set, each only when a line has changed it
// since the Saver last wrote it. It is not safe for concurrent use.
type Saver struct {
	files fileWriter
	// saved is the seq each state file was last written at.
	saved map[string]int
}

// NewSaver returns a Saver that writes by files, and has written nothing yet.
// One made with nil saves nothing.
func NewSaver(files fileWriter) *Saver {
	return &Saver{files: files, saved: map[string]int{}}
}

// Save writes each state file of set whose seq it has not written. It tries every
// one and returns the failures joined; one that failed is written by a later Save.
func (s *Saver) Save(set *Set) error {
	if s.files == nil {
		return nil
	}
	var failed []error
	for _, file := range set.Files() {
		if seq, written := s.saved[file.Name]; written && seq == file.Seq {
			continue
		}
		text, err := file.Text()
		if err == nil {
			err = s.files.Write(file.Name, text)
		}
		if err != nil {
			failed = append(failed, err)
			continue
		}
		s.saved[file.Name] = file.Seq
	}
	return errors.Join(failed...)
}

// Forget has the next Save write every state file.
func (s *Saver) Forget() {
	clear(s.saved)
}
