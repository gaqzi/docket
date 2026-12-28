package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"docket/internal/log"
	"docket/internal/request"
	"docket/internal/thread"
)

// cardReply is a card as GET /api/cards/{id} answers it: its Status and Answer
// hide those of the card and are never set, so the reply has neither.
type cardReply struct {
	thread.Card

	Status string `json:"status,omitempty"`
	Answer string `json:"answer,omitempty"`
}

// getCard answers the whole of one card, held by the board or else read from
// the closed log files. The files are read without s.mu.
func (s *server) getCard(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	card, held := s.board.Thread.Card(id)
	given := s.board.Thread.Given(id)
	s.mu.Unlock()
	if held {
		request.Answer(w, http.StatusOK, cardReply{Card: card})
		return
	}
	if !given {
		request.Refuse(w, http.StatusNotFound, "unknown thread "+id)
		return
	}
	card, found, err := s.closedCard(id)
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
	request.Answer(w, http.StatusOK, cardReply{Card: card})
}

// closedCard reads the closed files, newest first, until one holds the card. A
// file deleted since it was listed is passed over.
func (s *server) closedCard(id string) (thread.Card, bool, error) {
	paths, err := s.log.ClosedFiles()
	if err != nil {
		return thread.Card{}, false, fmt.Errorf("cannot look for thread %s: %w", id, err)
	}
	for _, path := range slices.Backward(paths) {
		card, found, err := cardInFile(path, id)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || found {
			return card, found, err
		}
	}
	return thread.Card{}, false, nil
}

// cardInFile returns the card with the id from the log file at path, and
// whether the file holds it. An error names the file.
func cardInFile(path, id string) (thread.Card, bool, error) {
	name := filepath.Base(path)
	raw, err := os.ReadFile(path)
	if err != nil {
		return thread.Card{}, false, fmt.Errorf("cannot read the closed log file %s: %w", name, err)
	}
	lines, err := decodeLines(raw)
	if err != nil {
		return thread.Card{}, false, fmt.Errorf("cannot read the closed log file %s: %w", name, err)
	}
	card, found, err := thread.FromLines(lines, id)
	if err != nil {
		return thread.Card{}, false, fmt.Errorf("cannot read the closed log file %s: %w", name, err)
	}
	return card, found, nil
}

// decodeLines returns the log lines of raw, the bytes of a log file.
func decodeLines(raw []byte) ([]log.Line, error) {
	var lines []log.Line
	for text := range bytes.Lines(raw) {
		var line log.Line
		if err := json.Unmarshal(text, &line); err != nil {
			return nil, fmt.Errorf("line %d: %w", len(lines)+1, err)
		}
		lines = append(lines, line)
	}
	return lines, nil
}
