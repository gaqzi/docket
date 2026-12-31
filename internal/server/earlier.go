package server

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/request"
	"docket/internal/thread"
)

// threadReply is a thread as GET /api/threads/{id} answers it: its Status and Answer
// hide those of the thread and are never set, so the reply has neither.
type threadReply struct {
	thread.View

	Status string `json:"status,omitempty"`
	Answer string `json:"answer,omitempty"`
}

// getThread answers the whole of one thread, held by the board or else read from
// the closed log files. The files are read without s.mu.
func (s *server) getThread(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	t, held := s.board.Thread.View(id)
	given := s.board.Thread.Given(id)
	s.mu.Unlock()
	if held {
		request.Answer(w, http.StatusOK, threadReply{View: t})
		return
	}
	if !given {
		request.Refuse(w, http.StatusNotFound, "unknown thread "+id)
		return
	}
	t, found, err := s.closedThread(id)
	if err != nil {
		// Not failures.Write: a line the board refuses is the file's fault, not the
		// request's.
		request.Refuse(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		request.Refuse(w, http.StatusNotFound, "thread "+id+" is no longer in docket's log files")
		return
	}
	request.Answer(w, http.StatusOK, threadReply{View: t})
}

// closedThread reads the closed files, newest first, until one holds the thread. A
// file deleted since it was listed is passed over.
func (s *server) closedThread(id string) (thread.View, bool, error) {
	paths, err := s.log.ClosedFiles()
	if err != nil {
		return thread.View{}, false, fmt.Errorf("cannot look for thread %s: %w", id, err)
	}
	for _, path := range slices.Backward(paths) {
		t, found, err := threadInFile(path, id)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || found {
			return t, found, err
		}
	}
	return thread.View{}, false, nil
}

// threadInFile returns the thread with the id from the log file at path, and
// whether the file holds it. An error names the file.
func threadInFile(path, id string) (thread.View, bool, error) {
	name := filepath.Base(path)
	raw, err := os.ReadFile(path)
	if err != nil {
		return thread.View{}, false, fmt.Errorf("cannot read the closed log file %s: %w", name, err)
	}
	lines, err := decodeLines(raw)
	if err != nil {
		return thread.View{}, false, fmt.Errorf("cannot read the closed log file %s: %w", name, err)
	}
	t, found, err := thread.FromLines(lines, id)
	if err != nil {
		return thread.View{}, false, fmt.Errorf("cannot read the closed log file %s: %w", name, err)
	}
	return t, found, nil
}

// decodeLines returns the log lines of raw, the bytes of a log file.
func decodeLines(raw []byte) ([]log.Line, error) {
	var lines []log.Line
	for text := range bytes.Lines(raw) {
		var line log.Line
		if err := json.Unmarshal(text, &line, logjson.Reading); err != nil {
			return nil, fmt.Errorf("line %d: %w", len(lines)+1, err)
		}
		lines = append(lines, line)
	}
	return lines, nil
}
