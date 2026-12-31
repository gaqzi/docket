package server_test

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
)

// memoryLog is a log file in memory, of which only what an Append asks is there.
type memoryLog struct{ bytes.Buffer }

var errNotAppending = errors.New("not asked of an append")

func (*memoryLog) ReadAt([]byte, int64) (int, error) { return 0, errNotAppending }

func (*memoryLog) Sync() error { return nil }

func (*memoryLog) Truncate(int64) error { return errNotAppending }

// fileOpened is the one type of data docket logs that no other package can
// build, so the test takes its type from the line docket logs of an opened file.
// The file of testdata is what docket writes of it, and changes only when the form
// changes on purpose, with a new version of the line.
func TestFileOpened_is_written_byte_for_byte(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile("testdata/v2-bytes/file-opened.txt")
	require.NoError(t, err, "setup: read the lines expected")
	typ := loggedType(t, logline.ActionFileOpened)
	file := &memoryLog{}
	at := func() time.Time { return time.Date(2026, time.December, 25, 10, 0, 0, 0, time.UTC) }
	written, err := log.New(file, nil, at, logline.Turn, func(int, int) {})
	require.NoError(t, err, "setup: an empty log")

	_, err = written.Append("p1", logline.ActionFileOpened, fieldsSet(t, typ, "a <b> & c\u2028d\xff", 502))
	require.NoError(t, err, "expected the line with every field set to be written")
	_, err = written.Append("p1", logline.ActionFileOpened, reflect.Zero(typ).Interface())
	require.NoError(t, err, "expected the line with every field empty to be written")

	require.Equal(t, string(want), file.String(), "expected each line as written before")
}

// loggedType is the type of the data docket logs as a file is opened.
func loggedType(t *testing.T, action string) reflect.Type {
	t.Helper()
	f := startFiles(t)
	f.ask("s1", f.plainProject("shop"))
	logged := map[string]reflect.Type{}
	f.log.onData = func(action string, data any) { logged[action] = reflect.TypeOf(data) }
	f.open("s1", "cart.go")
	require.Contains(t, logged, action, "setup: expected the line to be logged")
	return logged[action]
}

// fieldsSet is a value of the struct type with every string field text and every
// int field number.
func fieldsSet(t *testing.T, typ reflect.Type, text string, number int) any {
	t.Helper()
	value := reflect.New(typ).Elem()
	for field, of := range value.Fields() {
		switch field.Type.Kind() {
		case reflect.String:
			of.SetString(text)
		case reflect.Int:
			of.SetInt(int64(number))
		default:
			t.Fatalf("setup: expected a field this can set, not %s", field.Name)
		}
	}
	return value.Interface()
}
