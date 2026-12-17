// Package server is the docket's HTTP side: it validates a request, writes its
// log line, and only then changes the board and answers.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"docket/internal/board"
	"docket/internal/log"
	"docket/web"
)

// Log is the log the server writes and replays; *log.Log satisfies it.
type Log interface {
	Lines() []log.Line
	Append(session, action string, data any) (log.Line, error)
}

// Options holds what New needs.
type Options struct {
	Log Log
	// URL is the address of the page, given back to a session that posts asks.
	URL string
}

type server struct {
	mu    sync.Mutex
	url   string
	log   Log
	board *board.State
}

// New replays the log into a board and returns the handler. It fails with
// "cannot read log line <n>: <reason>" on a line the board cannot apply.
func New(opts Options) (http.Handler, error) {
	s := &server{url: opts.URL, log: opts.Log, board: board.New()}
	for i, line := range opts.Log.Lines() {
		if err := s.board.Apply(line); err != nil {
			return nil, fmt.Errorf("cannot read log line %d: %v", i+1, err)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", serveShell)
	mux.HandleFunc("GET /app.js", serveApp)
	mux.HandleFunc("GET /api/board", s.getBoard)
	mux.HandleFunc("POST /api/asks", s.postAsks)
	mux.HandleFunc("POST /api/cards/{id}/answer", s.postAnswer)
	mux.HandleFunc("POST /api/cards/{id}/later", s.postLater)
	mux.HandleFunc("POST /api/sessions/{session}/send", s.postSend)
	mux.HandleFunc("POST /api/sessions/{session}/claim", s.postClaim)
	return mux, nil
}

const shell = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>docket</title>
</head>
<body>
<div id="app"></div>
<script src="/app.js"></script>
<script>
Elm.Main.init({node: document.getElementById("app"), flags: {page: crypto.randomUUID()}});
</script>
</body>
</html>
`

func serveShell(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(shell))
}

func serveApp(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write(web.App)
}

func (s *server) getBoard(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusOK, s.board.View())
}

type askRequest struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Source  string `json:"source"`
	Blocks  string `json:"blocks"`
	Asks    []struct {
		Question       string         `json:"question"`
		Options        []string       `json:"options"`
		Recommendation string         `json:"recommendation"`
		Why            string         `json:"why"`
		Details        []board.Detail `json:"details"`
	} `json:"asks"`
}

// firstViolation returns the text of the first rule the call breaks, or "".
func (r askRequest) firstViolation() string {
	if r.Source == "" || len(r.Asks) == 0 {
		return "An ask call needs a source and at least one ask."
	}
	if r.Blocks == "" {
		return "An ask call needs blocks: what waits on the answers and what carries on meanwhile."
	}
	for i, a := range r.Asks {
		n := i + 1
		switch {
		case a.Question == "" || a.Recommendation == "":
			return fmt.Sprintf("Ask %d needs a question and a recommendation.", n)
		case len(a.Options) < 2 || len(a.Options) > 9:
			return fmt.Sprintf("Ask %d needs two to nine options: put the one you suggest first, the same choice as its recommendation.", n)
		case a.Why == "":
			return fmt.Sprintf("Ask %d needs a why: two or three lines on why the recommendation beats the others.", n)
		case len(a.Details) > 8:
			return fmt.Sprintf("Ask %d has more than eight details.", n)
		}
	}
	if r.Session == "" {
		return "session is empty"
	}
	if r.Project == "" {
		return "project is empty"
	}
	return ""
}

func (s *server) postAsks(w http.ResponseWriter, r *http.Request) {
	var req askRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if v := req.firstViolation(); v != "" {
		writeError(w, http.StatusBadRequest, v)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := s.board.NextCardIDs(len(req.Asks))
	posted := board.Posted{Project: req.Project, Source: req.Source, Blocks: req.Blocks}
	for i, a := range req.Asks {
		posted.Asks = append(posted.Asks, board.Ask{ID: ids[i], Question: a.Question, Options: a.Options,
			Recommendation: a.Recommendation, Why: a.Why, Details: a.Details})
	}
	if _, err := s.record(req.Session, board.ActionPosted, posted); err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ids": ids, "url": s.url})
}

func (s *server) postAnswer(w http.ResponseWriter, r *http.Request) {
	page, ok := pageID(w, r)
	if !ok {
		return
	}
	var req struct {
		Answer string `json:"answer"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	card := r.PathValue("id")
	if _, err := s.record(page, board.ActionAnswered, board.Answered{Card: card, Answer: req.Answer}); err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (s *server) postLater(w http.ResponseWriter, r *http.Request) {
	page, ok := pageID(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.record(page, board.ActionLater, board.Later{Card: r.PathValue("id")}); err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (s *server) postSend(w http.ResponseWriter, r *http.Request) {
	page, ok := pageID(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sent := board.Sent{Session: r.PathValue("session"), Batch: s.board.NextBatchID()}
	if _, err := s.record(page, board.ActionSent, sent); err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"batch": sent.Batch})
}

func (s *server) postClaim(w http.ResponseWriter, r *http.Request) {
	session := r.PathValue("session")
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.board.Knows(session) {
		writeError(w, http.StatusNotFound, "unknown session "+session)
		return
	}
	batch, ok := s.board.NextBatch(session)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, err := s.record(session, board.ActionClaimed, board.Claimed{Batch: batch.ID}); err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"batch": batch.ID, "text": batch.Text})
}

// record checks the line against the board, appends it to the log, and only
// then applies it. The caller holds s.mu.
func (s *server) record(session, action string, data any) (log.Line, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return log.Line{}, fmt.Errorf("cannot encode %s data: %w", action, err)
	}
	if err := s.board.Check(log.Line{Session: session, Action: action, Data: raw}); err != nil {
		return log.Line{}, err
	}
	line, err := s.log.Append(session, action, data)
	if err != nil {
		return log.Line{}, &logWriteError{err}
	}
	if err := s.board.Apply(line); err != nil {
		return log.Line{}, fmt.Errorf("cannot apply logged line %d: %w", line.Seq, err)
	}
	return line, nil
}

// logWriteError marks a failed log write.
type logWriteError struct{ err error }

func (e *logWriteError) Error() string { return "cannot write the log: " + e.err.Error() }
func (e *logWriteError) Unwrap() error { return e.err }

func pageID(w http.ResponseWriter, r *http.Request) (string, bool) {
	page := r.Header.Get("Docket-Page")
	if page == "" {
		writeError(w, http.StatusBadRequest, "missing Docket-Page header")
		return "", false
	}
	return page, true
}

func writeFailure(w http.ResponseWriter, err error) {
	var refusal *board.Refusal
	if errors.As(err, &refusal) {
		status := map[board.Kind]int{board.Invalid: http.StatusBadRequest, board.NotFound: http.StatusNotFound, board.Conflict: http.StatusConflict}[refusal.Kind]
		writeError(w, status, refusal.Text)
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

func writeError(w http.ResponseWriter, status int, text string) {
	writeJSON(w, status, map[string]string{"error": text})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
