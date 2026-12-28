package projection_test

import (
	"errors"
	"testing"

	"docket/internal/log/projection"

	"github.com/stretchr/testify/require"
)

var errNotWritten = errors.New("cannot write the file")

// notingWriter notes the name of each file it is given, and fails for failing.
// The names are compared because a write that was not needed leaves the same
// file, and Save returns only its failures.
type notingWriter struct {
	failing string
	names   []string
}

func (w *notingWriter) Write(name string, _ []byte) error {
	w.names = append(w.names, name)
	if name == w.failing {
		return errNotWritten
	}
	return nil
}

func TestSaver_Save_tries_every_file_although_one_cannot_be_written(t *testing.T) {
	writer := &notingWriter{failing: "bell"}

	err := projection.NewSaver(writer).Save(freshKept().set)

	require.ErrorIs(t, err, errNotWritten, "expected the error of the write")
	require.Equal(t, []string{"bell", "gong"}, writer.names, "expected the files Save tried")
}

func TestSaver_Save_writes_a_file_again_that_could_not_be_written(t *testing.T) {
	writer := &notingWriter{failing: "bell"}
	saver, set := projection.NewSaver(writer), freshKept().set
	require.ErrorIs(t, saver.Save(set), errNotWritten, "setup: fail to write bell")
	writer.failing, writer.names = "", nil

	err := saver.Save(set)

	require.NoError(t, err, "expected Save to write")
	require.Equal(t, []string{"bell"}, writer.names, "expected the files Save wrote")
}

func TestSaver_Save_writes_only_the_file_a_line_has_changed(t *testing.T) {
	writer := &notingWriter{}
	saver, set := projection.NewSaver(writer), freshKept().set
	require.NoError(t, saver.Save(set), "setup: write both files")
	apply(t, set, lineOf(1, rung))
	writer.names = nil

	err := saver.Save(set)

	require.NoError(t, err, "expected Save to write")
	require.Equal(t, []string{"bell"}, writer.names, "expected the files Save wrote")
}
