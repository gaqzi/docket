// Package smallfile reads a file that another program owns, without getting
// stuck on it.
package smallfile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"syscall"
)

// maxBytes caps what is read from one file.
const maxBytes = 64 * 1024

// Read reads path only if it is a regular file, not a symlink, FIFO or device,
// of at most 64 KiB; otherwise it returns an error. An Lstat first skips
// anything not regular, so a device is never opened. The open then refuses a
// symlink, does not block and takes no controlling terminal, and the open handle
// is checked again, so a file swapped for a FIFO after the Lstat cannot stall
// the read.
func Read(path string) ([]byte, error) {
	linfo, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !linfo.Mode().IsRegular() {
		return nil, fmt.Errorf("read %s: not a regular file (mode %v)", path, linfo.Mode())
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("read %s: not a regular file (mode %v)", path, info.Mode())
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(data) > maxBytes {
		return nil, fmt.Errorf("read %s: over %d bytes", path, maxBytes)
	}
	return data, nil
}

// Unlisted returns what to hand back for the error of an os.ReadDir: nothing
// for nil or for a path that does not exist or is not a directory, else the
// error with the path.
func Unlisted(err error) []*fs.PathError {
	failure, ok := errors.AsType[*fs.PathError](err)
	if !ok || errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}
	return []*fs.PathError{failure}
}
