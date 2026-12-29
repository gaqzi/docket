// Package askcall is a call of asks: the order of its steps, with docket's lock,
// its log, the owner's devices and the files handed in, and which of the files
// it names are told as not opening.
package askcall

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// limit is how long all the files of one call of asks are tried for.
const limit = 3 * time.Second

// Check gives the status the page would get for a file, and why it is refused,
// if it is. An error says that the file could not be answered for.
type Check func(ctx context.Context, path string) (status int, why string, err error)

// unopenedFile is a file an ask names that the page is known not to open: its
// path as written, without a line number, and the reason the page would show.
type unopenedFile struct {
	Path string `json:"path"`
	Why  string `json:"why"`
}

// Call answers one call of asks. Every field is set.
type Call struct {
	// Lock is docket's lock.
	Lock sync.Locker
	// Log logs the asks, or finds them logged before, while Lock is held. It
	// returns the reply to the call; fresh says that the asks were logged just
	// now, and ok is false when the call has been answered.
	Log func() (reply map[string]any, fresh, ok bool)
	// Notify tells the owner of fresh asks, while Lock is held.
	Notify func(ctx context.Context)
	// Unlocked runs once Lock is free again, before any file is tried.
	Unlocked func()
	// Files returns the paths the asks name, in order, and what tries one.
	Files func() ([]string, Check)
}

// Run takes the steps of the call, and returns the reply to write, with the
// files that do not open under "unopened", which is left out when there is none.
// When false, the call has been answered. No lock is held while files are tried.
func (c Call) Run(ctx context.Context) (map[string]any, bool) {
	reply, ok := c.logged(ctx)
	c.Unlocked()
	if !ok {
		return nil, false
	}
	if unopened := c.try(ctx); len(unopened) > 0 {
		reply["unopened"] = unopened
	}
	return reply, true
}

// logged logs the asks and notifies the owner of them, holding Lock.
func (c Call) logged(ctx context.Context) (map[string]any, bool) {
	c.Lock.Lock()
	defer c.Lock.Unlock()
	reply, fresh, ok := c.Log()
	if fresh {
		c.Notify(ctx)
	}
	return reply, ok
}

// try tries the files in order, within limit for all of them, and gives those
// known not to open. One not tried in time is not among them.
func (c Call) try(ctx context.Context) []unopenedFile {
	paths, check := c.Files()
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	var unopened []unopenedFile
	for _, path := range paths {
		if ctx.Err() != nil {
			break
		}
		if status, why, err := check(ctx, path); err == nil && knownUnopened(status) {
			unopened = append(unopened, unopenedFile{Path: path, Why: why})
		}
	}
	return unopened
}

// knownUnopened reports whether the status says that the file does not open, and
// not only that it could not be read this time.
func knownUnopened(status int) bool {
	switch status {
	case http.StatusForbidden, http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType:
		return true
	}
	return false
}
