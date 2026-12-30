package main

// One run at a time has the turn in a repository: it holds the lock of the run.
// Another one looks at that lock again and again until it is free.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// lockPoll is how long a run that waits lets pass between two looks at the lock.
const lockPoll = 100 * time.Millisecond

// takeTurn returns the file at path, which it makes with its folder when needed,
// with its lock taken for this run. While another run holds the lock it says
// once on warn that it waits, and waits. A run that waited returns errStopped,
// without the lock, when ctx is done by then. The lock is
// that of the file at path: one taken on a file that has been removed or
// replaced is given up, and the file there now is waited for.
func takeTurn(ctx context.Context, path string, warn io.Writer) (*os.File, error) {
	waited := false
	for {
		file, err := openLock(path)
		if err != nil {
			return nil, err
		}
		waited, err = awaitLock(ctx, file, waited, warn)
		if err != nil {
			return nil, errors.Join(file.Close(), err)
		}
		if waited && ctx.Err() != nil {
			return nil, errors.Join(release(file), errStopped)
		}
		there, err := isAtItsPath(file)
		if err != nil {
			return nil, errors.Join(release(file), err)
		}
		if there {
			return file, nil
		}
		if err := release(file); err != nil {
			return nil, fmt.Errorf("give up the lock of the removed %s: %w", path, err)
		}
	}
}

// openLock opens the lock file at path, which no program that is started gets.
func openLock(path string) (*os.File, error) {
	work := filepath.Dir(path)
	if err := os.MkdirAll(work, 0o700); err != nil {
		return nil, fmt.Errorf("make the folder of the run %s: %w", work, err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open the lock of the run: %w", err)
	}
	return file, nil
}

// awaitLock takes the lock of file, looking again every lockPoll for as long as
// another holds it, and returns errStopped once ctx is done meanwhile.
// waited says whether the run has waited before, and has so said it on warn;
// hasWaited whether it has by now.
func awaitLock(ctx context.Context, file *os.File, waited bool, warn io.Writer) (hasWaited bool, err error) {
	for {
		taken, err := tryLock(file)
		if err != nil || taken {
			return waited, err
		}
		if !waited {
			if _, err := fmt.Fprintln(warn, "waiting for another landing in this repository"); err != nil {
				return waited, fmt.Errorf("say that the run waits for %s: %w", file.Name(), err)
			}
			waited = true
		}
		select {
		case <-ctx.Done():
			return waited, errStopped
		case <-time.After(lockPoll):
		}
	}
}

// tryLock takes the lock of file unless another holds it, and says whether it
// did.
func tryLock(file *os.File) (bool, error) {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock %s: %w", file.Name(), err)
	}
	return true, nil
}

// isAtItsPath says whether the open file is still the one at the path it was
// opened by.
func isAtItsPath(file *os.File) (bool, error) {
	opened, err := file.Stat()
	if err != nil {
		return false, fmt.Errorf("look at the open %s: %w", file.Name(), err)
	}
	there, err := os.Stat(file.Name())
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for %s: %w", file.Name(), err)
	}
	return os.SameFile(opened, there), nil
}
