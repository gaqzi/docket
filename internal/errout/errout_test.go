package errout_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/errout"
)

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestPrintfWritesTheFormattedTextWithoutAddingALineBreak(t *testing.T) {
	var stderr bytes.Buffer

	errout.Printf(&stderr, "cannot read %q after %d tries", "a.json", 2)

	require.Equal(t, `cannot read "a.json" after 2 tries`, stderr.String(), "expected Printf to write the formatted text alone")
}

func TestPrintfKeepsTheLineBreakOfTheFormat(t *testing.T) {
	var stderr bytes.Buffer

	errout.Printf(&stderr, "cannot save: %v\n", errors.New("disk full"))

	require.Equal(t, "cannot save: disk full\n", stderr.String(), "expected Printf to write the format's one line break")
}

func TestPrintfReturnsWhenTheWriteFails(t *testing.T) {
	closed := writerFunc(func(p []byte) (int, error) {
		if string(p) != "cannot save\n" {
			t.Errorf("expected Printf to write %q, got %q", "cannot save\n", p)
		}
		return 0, errors.New("stderr is closed")
	})

	require.NotPanics(t, func() { errout.Printf(closed, "cannot save\n") }, "expected Printf to return despite the failed write")
}
