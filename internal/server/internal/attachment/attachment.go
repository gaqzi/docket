// Package attachment stores the files a report attaches.
package attachment

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

// ErrTooLarge says an attachment holds more bytes than there is room for.
var ErrTooLarge = errors.New("attachment is too large")

// StoreError says an attachment cannot be stored. Its text names only the
// attachment's base name, never where it was going; Err holds the whole cause.
// Find it with errors.As.
type StoreError struct {
	Name string
	Err  error
}

func (e *StoreError) Error() string { return "cannot store attachment " + e.Name }

// Unwrap gives the cause.
func (e *StoreError) Unwrap() error { return e.Err }

// Store writes r to the new file at dest and returns its size. It fails with
// ErrTooLarge when r holds more than room bytes, and with a *StoreError when
// the file cannot be made or written.
func Store(dest string, r io.Reader, room int) (int, error) {
	fail := func(err error) error {
		return &StoreError{Name: filepath.Base(dest), Err: err}
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, fail(err)
	}
	n, err := io.Copy(f, io.LimitReader(r, int64(room)+1))
	if err != nil {
		_ = f.Close()
		return 0, fail(err)
	}
	if err := f.Close(); err != nil {
		return 0, fail(err)
	}
	if n > int64(room) {
		return 0, ErrTooLarge
	}
	return int(n), nil
}
