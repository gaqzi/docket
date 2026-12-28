// Package server is the docket's HTTP side: it validates a request, writes its
// log line, and only then changes the board and answers.
package server

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/pprof"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"docket/internal/board"
	"docket/internal/clock"
	"docket/internal/errout"
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/metrics"
	"docket/internal/push"
	"docket/internal/rex"
	"docket/internal/richtext"
	"docket/internal/server/internal/pageshell"
	"docket/internal/server/internal/projectfile"
	"docket/internal/sessionfile"
	"docket/internal/work"
	"docket/web"
)

// Log is the log the server writes and replays; *log.Log satisfies it.
type Log interface {
	Lines() []log.Line
	Named() (apply, repeats []log.Row)
	Append(session, action string, data any) (log.Line, error)
	// First, ClosedName, Next and Start are what starting a new file takes.
	First() (log.Line, bool)
	ClosedName(zone *time.Location) (string, error)
	Next(at time.Time, closed string) (log.Next, error)
	// Before returns the closed file that the line with the seq follows, nil for none.
	Before(seq int) (*log.Log, error)
	Start(next log.Next) error
	// DeleteOld deletes the closed files that are no longer kept, and returns the
	// seq of the first line of those that are.
	DeleteOld(remove func(path string) error, needed []int) ([]int, error)
	// ClosedFiles returns the closed files, oldest first. It is called without
	// the server's lock, while other methods run.
	ClosedFiles() ([]string, error)
}

// StateFiles are the files that hold what is still open, by name, and what they
// held when each log file was started, by the seq of its first line;
// projection.Folder satisfies it.
type StateFiles interface {
	Read() (map[string][]byte, error)
	ReadStart(seq int) (map[string][]byte, error)
	Write(name string, text []byte) error
	KeepStart(seq int) error
	Starts() ([]int, error)
	DropStart(seq int) error
	DropStarts(kept []int) error
}

// Clock tells the server the time; clock.System satisfies it. Handlers call it
// from many goroutines at once.
type Clock interface {
	// Now returns the time of day.
	Now() time.Time
	// Start returns a mark to measure elapsed time from.
	Start() clock.Mark
	// Since returns the time elapsed since Start returned m.
	Since(m clock.Mark) time.Duration
}

// recorder takes one observation per served request and per work-status scan;
// *metrics.Prometheus satisfies it.
type recorder interface {
	// ObserveRequest records that a request matching the route pattern was
	// answered with the status code after the duration.
	ObserveRequest(route string, code int, d time.Duration)
	// ObserveScan records that a work-status scan took the duration and read
	// the session files, work-status directories and records.
	ObserveScan(d time.Duration, sessionFiles, dirs, records int)
	// ObserveLinesWithoutColon adds n to the count of record lines with no colon.
	ObserveLinesWithoutColon(n int)
	// ObserveUnreadableProgressValues adds n to the count of record progress
	// values that cannot be read.
	ObserveUnreadableProgressValues(n int)
	// ObserveIncompleteProgressGroups adds n to the count of reports of a
	// record progress group that lacks a required line.
	ObserveIncompleteProgressGroups(n int)
}

// Bd is the bd program. It reads a bead, a project's issue prefix and its beads
// and ready beads, and it writes a bead's priority, which changes the
// project's beads database.
type Bd struct {
	Path string
	// Limit ends each run.
	Limit time.Duration
}

// Git is the git program, which shows which files a project holds.
type Git struct {
	Path string
	// Limit ends each run.
	Limit time.Duration
}

// Rex is the rex program, which opens a started session's tab.
type Rex struct {
	Path string
	// Limit ends together all the runs of one start, land, close, restart or
	// request for the hand-off. It counts from a start's or a land's arrival,
	// from a close's turn and from the first run of the other two.
	Limit time.Duration
}

// unitsMaxAge is how old the last scan may be before a request rescans.
const unitsMaxAge = 3 * time.Second

type server struct {
	mu         sync.Mutex
	url        string
	clock      Clock
	reportsDir string
	build      string
	log        Log
	board      *board.State
	// zone is where a day of the log ends, and stateFiles what a start reads
	// beside the current log file; nil for a log kept in one file.
	zone       *time.Location
	stateFiles StateFiles
	// saver writes the state files; guarded by mu.
	saver *projection.Saver
	// removeLog deletes an old log file.
	removeLog func(path string) error
	scans     recorder
	// stderr is where requests and the landing watcher write; stopping silences
	// it.
	stderr io.Writer
	// backgroundStderr is where the other background work writes, stopping or
	// not.
	backgroundStderr io.Writer
	// stopping says the connections are about to be cut.
	stopping atomic.Bool
	// reported holds each record line, and each record's set of missing
	// progress keys, already reported.
	reported map[[sha256.Size]byte]bool
	// unreadable holds the folders already reported as ones that cannot be read.
	unreadable unreadableFolders

	// lastSeq is the seq of the last line applied, for the backlog to read
	// without s.mu.
	lastSeq atomic.Int64
	// prioritizing holds the priority changes in flight.
	prioritizing changeGate

	// background owns the prefix lookups, the bd and rex runs of requests, the
	// landing watcher and the sends to push devices.
	background *background
	prefixes   *prefixBook
	// shows limits the bd show runs in flight.
	shows chan struct{}
	// backlogRuns limits the backlog's bd list, bd ready and bd update runs in
	// flight.
	backlogRuns chan struct{}
	// known is what knownProjects last returned, for the backlog and priority
	// changes.
	known projectSnapshot
	// beaded is what the board last held of the reports in beads, for the backlog.
	beaded reportSnapshot
	// goneBeads holds the beads of reports that bd said are not found.
	goneBeads sync.Map
	// unreadBeads holds why beads of reports could not be read, as far as
	// written to stderr.
	unreadBeads unreadReasons
	// recovering is set while this process goes through the older reports, and
	// stays set afterwards unless no folder named a bead.
	recovering atomic.Bool
	// unitsScanned says that the projects of the first units scan have been
	// passed to prefixes, or that there is no sessions folder to scan.
	unitsScanned atomic.Bool
	// reads limits the file reads in flight.
	reads chan struct{}
	// colours colours the files read.
	colours    *richtext.Colourer
	files      *projectfile.Reader
	git        string
	gitTimeout time.Duration

	sessionsDir string
	home        string
	units       []work.Unit
	located     []work.Located
	// running holds the sessions the last scan found running, and docket what is
	// known of their use of docket; guarded by mu.
	running []sessionfile.Running
	docket  docketUse
	// scanned says a scan has ended; scannedAt, the mark of when the last one
	// did, means nothing until then.
	scanned   bool
	scannedAt clock.Mark
	// missed holds the sessions flagged as idle that the last scan able to tell
	// found held by no running process; guarded by mu.
	missed map[string]bool
	// hosts holds the names that notify (WithHosts), lower case.
	hosts map[string]bool
	push  *http.Client
	// signer signs push messages; nil when no name notifies.
	signer *ecdsa.PrivateKey
	// tokens are the signatures of signer that messages reuse.
	tokens push.Tokens
	// logged is the last standing logged for each [project path, unit].
	logged map[[2]string]work.Standing
	// trusted holds the logged project paths worth scanning: one that is an
	// ancestor of a record found there, or, after a replay, one that still
	// holds a record of the unit logged for it.
	trusted map[string]bool
	// startSeq is the seq of the last line a new log file was started with, or the
	// board's seq once New had replayed a file that starts with log.started, 0 for
	// any other file. See fromBeforeStart.
	startSeq uint64

	// doneUnlogged holds, by change id, the seq each change that logged no line,
	// having been done already, was answered with; guarded by mu.
	doneUnlogged map[string]int

	// startMu lets one start run at a time, so that a resend waits for the
	// first; it is taken before mu.
	startMu   sync.Mutex
	workspace string
	rex       rex.Program
	// closeMu lets one close of a landed or replaced session's tab run at a
	// time, the owner's or docket's own of a landed one, so that a resend or a
	// second close waits for the first; it is taken after pollMu and before mu.
	closeMu sync.Mutex
	// opening holds, by token, a channel for each start now running, closed
	// when it ends; guarded by mu.
	opening map[string]chan struct{}
	// earlyReports holds, by token, the last report of a tab the log did not
	// have; guarded by mu.
	earlyReports map[string]earlyReport
	logDir       string
	// landings holds each session whose land is now running, and each that docket
	// has typed into since it started and whose landing has not been stopped
	// since: called off, removed or ended; guarded by mu.
	landings map[string]bool

	// started is the mark of when New was called.
	started clock.Mark

	// pollMu lets one poll run at a time and guards tried and heldEnter; it is
	// taken before startMu.
	pollMu sync.Mutex
	// tried holds each step of a land that rex was asked to take, so that none
	// is taken twice when its line cannot be logged.
	tried map[landStep]bool
	// heldEnter holds, by the step, the block a request was pasted into with its
	// Enter held back. It covers a handoff.pasted line that could not be logged.
	heldEnter map[landStep]string

	// passes times the scheduler's passes, nil for one every passInterval.
	passes <-chan time.Time
	// kick asks for a pass at once; it holds one, so that asking never waits.
	kick chan struct{}
	// idleFlags holds, by bead, since when each run flagged as idle after its
	// nudge has stood so; guarded by mu.
	idleFlags map[string]time.Time
	// heldNudges holds, by token, the block a nudge was pasted into and not
	// submitted in, which covers a scheduler.pasted line that could not be
	// logged, and unloggedNudges each token typed into whose scheduler.nudged
	// line could not be. Only the scheduler's loop touches them.
	heldNudges     map[string]string
	unloggedNudges map[string]bool
	// goos is the operating system, which sets the mode of a scheduled session.
	goos string
	// maxRuns is how many runs the scheduler has unfinished at once.
	maxRuns int
}

// Server is docket's HTTP handler. It is safe for concurrent use.
type Server struct {
	handler    http.Handler
	background *background
	colours    *richtext.Colourer
	stopping   *atomic.Bool
	// server is what Poll and Watch work on.
	server *server
}

// ServeHTTP answers a request.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

// Stopping tells the server that its connections are about to be cut. From
// then on a request leaves no log line and prints nothing, and no rex step
// begins. A rex step already begun is finished and its lines are logged.
func (s *Server) Stopping() { s.stopping.Store(true) }

// Close ends the prefix lookups, every other bd run, the landing watcher, the
// scheduler, the sends to push devices and the colouring of files still running
// or waiting, and returns once they have. It does not end the rex runs of a step
// under way: it waits for the step, each run within its limit, and for the lines it logs. Call
// Stopping first: it is Stopping that has a start, a land or a close of a tab
// sent later get no answer and take no step, and without it a priority change
// waiting its turn may still start its bd. Nothing else starts afterwards, and
// no rex run does, so a file read later is answered plain, a priority change or
// a bead read sent later gets no answer, and a backlog read later says of each
// project it would have read that docket is stopping. Call Close once no more
// requests are to be served.
func (s *Server) Close() {
	s.background.Close()
	s.colours.Close()
}

// New builds the board and returns the handler. A log file that starts with
// log.opened gives it the state files and then the file's lines, each state file
// taking those it does not cover. Any other gives it the rows its first line
// names to apply, those of repeats, and its lines. New fails with "cannot read
// log line <n>: <reason>" on a line the board cannot apply, and naming the file
// and the seq on a named row it cannot take. With WithDailyLog a line written,
// here or by a request, can start a new log file.
//
// clk tells the handler the time.
// pageURL is the address of the page, given back to a session that posts asks.
// reportsDir holds one folder per filed report; it must not be empty.
// pushClient reaches the push services.
func New(sessionLog Log, clk Clock, pageURL, reportsDir string, bd Bd, git Git, rexRuns Rex, pushClient *http.Client, opts ...Option) (*Server, error) {
	if reportsDir == "" {
		return nil, errors.New("reports folder is empty")
	}
	var set options
	for _, opt := range opts {
		opt.apply(&set)
	}
	if set.build == "" {
		set.build = BuildLabel(debug.ReadBuildInfo())
	}
	workspace, err := absoluteFolder("workspace", set.workspace)
	if err != nil {
		return nil, err
	}
	logDir, err := absoluteFolder("log", set.logDir)
	if err != nil {
		return nil, err
	}
	prom := metrics.NewPrometheus()
	if set.stderr == nil {
		set.stderr = io.Discard
	}
	owner := newBackground()
	s := &server{
		url:              pageURL,
		clock:            clk,
		reportsDir:       reportsDir,
		build:            set.build,
		log:              sessionLog,
		board:            board.New(),
		zone:             set.zone,
		stateFiles:       set.stateFiles,
		saver:            projection.NewSaver(set.stateFiles),
		removeLog:        set.removeLog,
		scans:            prom,
		backgroundStderr: set.stderr,
		reported:         map[[sha256.Size]byte]bool{},
		background:       owner,
		prefixes:         newPrefixBook(bd, owner, set.stderr),
		// One place for each bd show that may run at once, so that requests
		// cannot pile up processes. With none free the request is answered 503.
		shows: make(chan struct{}, maxBdRuns),
		// One place for each backlog bd run that may run at once; a read that
		// finds all taken waits for one, within the bd limit.
		backlogRuns: make(chan struct{}, maxBdRuns),
		// One place for each file that may be read at once, so that requests
		// cannot pile up reads. With none free the request is answered 503.
		reads:        make(chan struct{}, maxFileReads),
		colours:      richtext.NewColourer(cmp.Or(set.colourLimit, colourTime)),
		git:          git.Path,
		gitTimeout:   git.Limit,
		sessionsDir:  set.sessionsDir,
		home:         set.home,
		logged:       map[[2]string]work.Standing{},
		trusted:      map[string]bool{},
		hosts:        map[string]bool{},
		push:         pushClient,
		workspace:    workspace,
		rex:          rex.Program{Path: rexRuns.Path, Limit: rexRuns.Limit, Join: owner.join, Stopping: errStopping},
		opening:      map[string]chan struct{}{},
		earlyReports: map[string]earlyReport{},
		logDir:       logDir,
		started:      clk.Start(),
		landings:     map[string]bool{},
		doneUnlogged: map[string]int{},
		tried:        map[landStep]bool{},
		heldEnter:    map[landStep]string{},
		docket:       newDocketUse(),
		passes:       set.passes,
		kick:         make(chan struct{}, 1),
		goos:         cmp.Or(set.goos, runtime.GOOS),
		maxRuns:      cmp.Or(set.maxRuns, board.MaxRuns(runtime.NumCPU())),
	}
	s.heldNudges, s.unloggedNudges = map[string]string{}, map[string]bool{}
	s.files = projectfile.NewReader(projectfile.OS{}, s.runGit)
	s.stderr = requestStderr{w: set.stderr, stopping: &s.stopping}
	s.unitsScanned.Store(set.sessionsDir == "")
	for _, host := range set.hosts {
		s.hosts[strings.ToLower(host)] = true
	}
	if err := s.replayLog(); err != nil {
		return nil, err
	}
	s.lastSeq.Store(int64(s.board.Seq()))
	s.known.set(s.knownProjects(s.board.Projects()))
	s.beaded.set(s.board.BeadedReports())
	if len(s.hosts) > 0 {
		signer, err := s.signingKey()
		if err != nil {
			return nil, err
		}
		s.signer = signer
	}
	// Beside a log with no line there is nothing to keep, and checkNoState would
	// take the files for those of a lost log.
	if s.board.Seq() > 0 {
		s.mu.Lock()
		s.saveState()
		s.mu.Unlock()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.serveBoardShell)
	mux.HandleFunc("GET /work", s.serveWorkShell)
	mux.HandleFunc("GET /backlog", s.serveBacklogShell)
	mux.HandleFunc("GET /feed", s.serveFeedShell)
	mux.HandleFunc("GET /_internal/style-guide/{$}", s.serveGuideShell)
	mux.HandleFunc("GET /app.js", serveApp)
	mux.HandleFunc("GET /style.css", serveStyle)
	mux.HandleFunc("GET /manifest.webmanifest", serveManifest)
	mux.HandleFunc("GET /sw.js", serveServiceWorker)
	mux.HandleFunc("GET /icon-180.png", servePNG(web.Icon180))
	mux.HandleFunc("GET /icon-192.png", servePNG(web.Icon192))
	mux.HandleFunc("GET /icon-512.png", servePNG(web.Icon512))
	mux.HandleFunc("GET /api/board", s.getBoard)
	mux.HandleFunc("GET /api/beads/{id}", s.getBead)
	mux.HandleFunc("GET /api/backlog", s.getBacklog)
	mux.HandleFunc("POST /api/beads/{id}/priority", s.postPriority)
	mux.HandleFunc("GET /api/files", s.getFile)
	mux.HandleFunc("POST /api/reports", s.postReport)
	mux.HandleFunc("GET /api/reports/{id}", s.getReport)
	mux.HandleFunc("GET /api/cards/{id}", s.getCard)
	mux.HandleFunc("POST /api/asks", s.postAsks)
	mux.HandleFunc("POST /api/cards/{id}/answer", s.postAnswer)
	mux.HandleFunc("POST /api/cards/{id}/later", s.postLater)
	mux.HandleFunc("POST /api/undo", s.postUndo)
	mux.HandleFunc("POST /api/scheduler", s.postScheduler)
	mux.HandleFunc("GET /api/projects", s.getProjects)
	mux.HandleFunc("POST /api/sessions/start", s.postStart)
	mux.HandleFunc("POST /api/sessions/{session}/started", s.postStarted)
	mux.HandleFunc("POST /api/sessions/{session}/ended", s.postEnded)
	mux.HandleFunc("POST /api/sessions/{session}/land", s.postLand)
	mux.HandleFunc("POST /api/sessions/{session}/close", s.postClose)
	mux.HandleFunc("POST /api/sessions/{session}/remove", s.postRemove)
	mux.HandleFunc("POST /api/sessions/{session}/message", s.postMessage)
	mux.HandleFunc("POST /api/sessions/{session}/name", s.postName)
	mux.HandleFunc("POST /api/sessions/{session}/send", s.postSend)
	mux.HandleFunc("POST /api/sessions/{session}/withdraw", s.postWithdraw)
	mux.HandleFunc("POST /api/sessions/{session}/claim", s.postClaim)
	mux.HandleFunc("POST /api/sessions/{session}/state", s.postState)
	mux.HandleFunc("POST /api/sessions/{session}/off", s.postOff)
	mux.HandleFunc("POST /api/notifications", s.postNotifications)
	mux.HandleFunc("POST /api/feed", s.postFeed)
	mux.HandleFunc("POST /api/feed/{id}/read", s.postFeedRead)
	mux.Handle("GET /metrics", prom)
	mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("GET /debug/pprof/profile", limitProfileSeconds(pprof.Profile))
	mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("GET /debug/pprof/trace", limitProfileSeconds(pprof.Trace))
	return &Server{handler: guardHosts(set.addresses, set.httpsHosts, timeRequests(clk, prom, mux)), background: owner, colours: s.colours, stopping: &s.stopping, server: s}, nil
}

// timeRequests serves each request with next and records its route pattern,
// status code and duration; a request no route matched is recorded as
// "unmatched", and one whose connection was taken over is not recorded.
func timeRequests(clk Clock, rec recorder, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := clk.Start()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(sw, r)
		if sw.hijacked {
			return
		}
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		rec.ObserveRequest(route, sw.code, clk.Since(start))
	})
}

// statusWriter remembers the first status code written.
type statusWriter struct {
	http.ResponseWriter

	code     int
	written  bool
	hijacked bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.written {
		w.code = code
		w.written = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	w.written = true
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack takes the connection over, and notes that it did.
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	connection, buffered, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err != nil {
		return nil, nil, fmt.Errorf("hijack the connection: %w", err)
	}
	w.hijacked = true
	return connection, buffered, nil
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// currentPageBuild is the id of the page files this binary serves.
var currentPageBuild = pageshell.BuildID(pageshell.Template, pageshell.BoardHead, web.App, web.Style)

func (s *server) serveBoardShell(w http.ResponseWriter, r *http.Request) {
	s.serveAppShell(w, r, "board")
}

func (s *server) serveWorkShell(w http.ResponseWriter, r *http.Request) {
	s.serveAppShell(w, r, "work")
}

func (s *server) serveBacklogShell(w http.ResponseWriter, r *http.Request) {
	s.serveAppShell(w, r, "backlog")
}

func (s *server) serveFeedShell(w http.ResponseWriter, r *http.Request) {
	s.serveAppShell(w, r, "feed")
}

// serveAppShell answers with the shell that starts the page at view, handing it
// the report the query names.
func (s *server) serveAppShell(w http.ResponseWriter, r *http.Request, view string) {
	report := []byte("null")
	if id := r.URL.Query().Get("report"); id != "" {
		// json.Marshal escapes <, > and &, so the value cannot close the script.
		report, _ = json.Marshal(id) //nolint:errcheck // a string always encodes
	}
	writeShell(w, pageshell.BoardHead, s.build, report, view)
}

// serveGuideShell answers with the shell that starts the page as the style
// guide, which links the stylesheet as the board shell does, and nothing to
// install.
func (s *server) serveGuideShell(w http.ResponseWriter, _ *http.Request) {
	writeShell(w, "<link rel=\"stylesheet\" href=\"/style.css\">\n", s.build, []byte("null"), "style-guide")
}

func writeShell(w http.ResponseWriter, head, commit string, report []byte, view string) {
	page, err := json.Marshal(newPageID())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// json.Marshal escapes <, > and &, so the value cannot close the script.
	pageCommit, _ := json.Marshal(commit) //nolint:errcheck // a string always encodes
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// The ID is minted per response, so a cached shell would share one.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Docket-Page-Build", currentPageBuild)
	_, _ = fmt.Fprintf(w, pageshell.Template, head, page, report, pageCommit, currentPageBuild, view) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}

// newPageID returns a random UUIDv4. The page cannot mint its own: browsers
// leave crypto.randomUUID undefined outside a secure context, and docket is
// opened over plain HTTP on non-localhost names.
func newPageID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails since Go 1.24
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func serveApp(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	// A reload after a newer build must not take a cached copy.
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Docket-Page-Build", currentPageBuild)
	_, _ = w.Write(web.App) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}

func serveStyle(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	// A reload after a newer build must not take a cached copy.
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Docket-Page-Build", currentPageBuild)
	_, _ = w.Write(web.Style) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}

func serveManifest(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	_, _ = w.Write(web.Manifest) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}

func serveServiceWorker(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write(web.ServiceWorker) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}

func servePNG(image []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(image) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	}
}

// schedulerReply is what GET /api/board says of the scheduler.
type schedulerReply struct {
	On bool `json:"on"`
	// Runs is never nil in a board reply.
	Runs []board.Run `json:"runs"`
}

// boardReply is the body of GET /api/board.
type boardReply struct {
	board.View

	Scheduler schedulerReply `json:"scheduler"`
	// Reports are the reports not reviewed and those in a bead not closed.
	Reports []board.ListedReport `json:"reports"`

	Units    []work.Unit   `json:"units"`
	Running  []runningLine `json:"running"`
	Prefixes []string      `json:"prefixes"`
	Home     string        `json:"home"`
	// Feed holds the unread entries of the feed, all of them in every reply.
	Feed []board.FeedEntry `json:"feed"`
	// Whole says the reply replaces the page's board; without it the reply
	// holds changes to merge into it.
	Whole bool `json:"whole,omitempty"`
	// Undo is the card an undo would take back, blank when there is none.
	Undo string `json:"undo,omitempty"`
	// Notifications is set only for a request at a name that notifies.
	Notifications *notificationsReply `json:"notifications,omitempty"`
}

func (s *server) getBoard(w http.ResponseWriter, r *http.Request) {
	since, err := sinceSeq(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	match := r.Header.Values("If-None-Match")
	_, named := s.hostName(r)
	body, lineID, reports, err := s.boardBody(r.Context(), since, match, named)
	// Written after the lock is released so a slow stderr cannot hold it.
	for _, report := range reports {
		errout.Printf(s.stderr, "%s", report)
	}
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	etag, err := boardTag(lineID, body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("ETag", etag)
	// Beside the ETag, never in it: a new build leaves the board unchanged.
	w.Header().Set("Docket-Page-Build", currentPageBuild)
	w.Header().Set("Cache-Control", "no-store")
	if ifNoneMatchHits(match, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		http.Error(w, fmt.Sprintf("encode board: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(buf.Bytes()) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}

// sinceSeq returns the seq the query's since names, nil when it has none.
func sinceSeq(query url.Values) (*uint64, error) {
	if !query.Has("since") {
		return nil, nil
	}
	seq, err := strconv.ParseUint(query.Get("since"), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("since must be a non-negative integer, got %q", query.Get("since"))
	}
	return &seq, nil
}

// boardTag is the ETag of the state a page holds after the reply: lineID, the
// log line at the reply's seq, then the hash of the reply with no cards. A load
// and a changes reply of one state therefore share it.
func boardTag(lineID string, reply boardReply) (string, error) {
	reply.Sessions, reply.Whole = []board.SessionView{}, false
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(reply); err != nil {
		return "", fmt.Errorf("cannot encode the tag of the board at seq %d: %w", reply.Seq, err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return fmt.Sprintf(`"%s%x"`, lineID, sum[:4]), nil
}

// fromOtherLog reports whether the If-None-Match values carry entity tags of
// which none is "*" or was made at the log line lineID.
func fromOtherLog(values []string, lineID string) bool {
	return len(entityTags(values)) > 0 && !taggedAt(values, lineID)
}

// taggedAt reports whether the If-None-Match values carry an entity tag that is
// "*" or was made at the log line lineID.
func taggedAt(values []string, lineID string) bool {
	return slices.ContainsFunc(entityTags(values), func(tag string) bool {
		return tag == "*" || strings.HasPrefix(tag, `"`+lineID)
	})
}

// entityTags lists the tags of the If-None-Match header values, without any
// weak prefix.
func entityTags(values []string) []string {
	var tags []string
	for _, value := range values {
		for candidate := range strings.SplitSeq(value, ",") {
			if tag := strings.TrimPrefix(strings.TrimSpace(candidate), "W/"); tag != "" {
				tags = append(tags, tag)
			}
		}
	}
	return tags
}

// ifNoneMatchHits reports whether any If-None-Match header value is "*" or
// lists etag, comparing weakly as RFC 9110 requires for If-None-Match.
func ifNoneMatchHits(values []string, etag string) bool {
	tags := entityTags(values)
	return slices.Contains(tags, "*") || slices.Contains(tags, etag)
}

// boardBody builds the reply to a page at since (see cardsFor), with all the
// units and running sessions whatever since says, the LineID of its seq, and
// the stderr lines the scan it ran owes, for the caller to write. named says
// the request came to a name that notifies. The prefix lookups it starts
// outlive ctx.
func (s *server) boardBody(ctx context.Context, since *uint64, match []string, named bool) (boardReply, string, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var reports []string
	body := boardReply{Units: []work.Unit{}, Running: []runningLine{}, Home: s.home}
	if s.sessionsDir != "" {
		if !s.scanned || s.clock.Since(s.scannedAt) > unitsMaxAge {
			reports = s.rescanUnits()
		}
		body.Units = work.Shown(s.units)
		body.Running = s.docket.lines(s.running, s.clock)
		markTakingMessages(body.Running, s.board)
		markChosenNames(body.Running, s.board)
	}
	// After the scan, so that the reply holds what it logged.
	body.View, body.Whole = s.cardsFor(since, match)
	body.Undo, _ = s.board.LastChange()
	body.Scheduler.On = s.board.SchedulerOn()
	body.Scheduler.Runs = s.shownRuns()
	body.Feed = s.board.Feed()
	body.Reports = s.board.ListedReports()
	s.refreshProjects(ctx)
	body.Prefixes = sortedPrefixes(s.prefixes.byProject())
	var err error
	if named {
		body.Notifications, err = s.notifications()
	}
	return body, s.board.LineID(body.Seq), reports, err
}

// rescanUnits scans the units and logs their statuses and names. It returns the
// stderr lines the scan owes, for the caller to write once it holds s.mu no
// longer. The caller holds s.mu.
func (s *server) rescanUnits() (reports []string) {
	names, unreadable := s.scanUnits()
	// Before anything else reads a folder, so that these lines are written
	// after the lock is released.
	reports = append(s.reportColonless(), s.reportUnreadableProgress()...)
	reports = append(reports, s.reportIncompleteProgress()...)
	reports = append(reports, s.unreadable.lines(unreadable)...)
	s.scanned, s.scannedAt = true, s.clock.Start()
	s.logStatuses()
	s.logNames(names)
	reports = append(reports, s.endGoneSessions()...)
	if err := s.logReviewed(); err != nil {
		errout.Printf(s.stderr, "cannot log that a report is reviewed: %v\n", err)
	}
	return reports
}

// refreshProjects takes in the projects docket now knows and starts the prefix
// lookups of the new ones, which outlive ctx. The caller holds s.mu.
func (s *server) refreshProjects(ctx context.Context) {
	known := s.knownProjects(s.board.Projects())
	s.known.set(known)
	s.prefixes.observe(ctx, known)
	s.unitsScanned.Store(true)
}

// scanUnits reads the units of the sessions' folders and of the remembered
// projects, trusts their projects, and keeps the sessions that run, marking
// when each was first found. It returns the names the session files give and the
// folders it could not read, which it leaves to the caller to report. The
// caller holds s.mu.
func (s *server) scanUnits() (sessionfile.Names, []*fs.PathError) {
	start := s.clock.Start()
	files, unreadable := sessionfile.Read(s.sessionsDir)
	located, stats, unlisted := work.ScanLocated(files, s.rememberedProjects()...)
	unreadable = append(unreadable, unlisted...)
	s.located = located
	names := files.Names()
	s.running = files.Running()
	s.scans.ObserveScan(s.clock.Since(start), stats.SessionFiles, stats.Dirs, stats.Records)
	s.units = work.Order(work.UnitsOf(s.located))
	s.trustProjects()
	s.docket.markFound(s.running, s.clock)
	return names, unreadable
}

// cardsFor returns the changes since the page's seq, or the shown board and
// true when there is no seq, the board is behind it, the page may hold the
// board from before this start, or the page's tags show it came from another
// log. The caller holds s.mu.
func (s *server) cardsFor(since *uint64, match []string) (board.View, bool) {
	if since == nil || *since > uint64(s.board.Seq()) || s.fromBeforeStart(*since, match) || fromOtherLog(match, s.board.LineID(int(*since))) {
		return s.board.Shown(), true
	}
	return s.board.ChangedSince(int(*since)), false
}

// fromBeforeStart reports whether a page at since may hold the board as docket
// had it before this start: since is below startSeq, or at it with no tag made
// since the start. The caller holds s.mu.
func (s *server) fromBeforeStart(since uint64, match []string) bool {
	if since != s.startSeq {
		return since < s.startSeq
	}
	return s.startSeq > 0 && !taggedAt(match, s.board.LineID(int(since)))
}

// knownProjects lists, of the sessions' project paths and those of the scanned
// units, those worth a bd lookup: absolute, clean paths of existing
// directories, and for units only trusted ones. The caller holds s.mu.
func (s *server) knownProjects(sessionProjects []string) []string {
	var projects []string
	for _, project := range sessionProjects {
		if isProjectDir(project) {
			projects = append(projects, project)
		}
	}
	for _, u := range s.units {
		if s.trusted[u.ProjectPath] && isProjectDir(u.ProjectPath) {
			projects = append(projects, u.ProjectPath)
		}
	}
	return projects
}

// isProjectDir reports whether path is absolute, clean and an existing
// directory.
func isProjectDir(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// reportColonless returns one stderr line for each record line with no colon
// not reported before, and counts the new ones. The caller holds s.mu.
func (s *server) reportColonless() []string {
	reports := s.newLineReports(func(l work.Located) []work.Line { return l.NoColon }, "has no colon")
	s.scans.ObserveLinesWithoutColon(len(reports))
	return reports
}

// reportUnreadableProgress returns one stderr line for each record progress
// value that cannot be read and was not reported before, and counts the new
// ones. The caller holds s.mu.
func (s *server) reportUnreadableProgress() []string {
	reports := s.newLineReports(func(l work.Located) []work.Line { return l.UnreadableProgress }, "has a progress value docket cannot read")
	s.scans.ObserveUnreadableProgressValues(len(reports))
	return reports
}

// reportIncompleteProgress returns one stderr line for each record progress
// group that lacks a required line, unless that record was already reported as
// lacking the same lines, and counts the new ones. The caller holds s.mu.
func (s *server) reportIncompleteProgress() []string {
	var reports []string
	for _, l := range s.located {
		if len(l.MissingProgress) == 0 {
			continue
		}
		key := missingKey(l.Path, l.MissingProgress)
		if s.reported[key] {
			continue
		}
		s.reported[key] = true
		reports = append(reports, incompleteProgressLine(l.Path, l.MissingProgress))
	}
	s.scans.ObserveIncompleteProgressGroups(len(reports))
	return reports
}

// incompleteProgressLine is the stderr line for the record at path whose
// progress group lacks the keys of missing.
func incompleteProgressLine(path string, missing []string) string {
	quoted := make([]string, len(missing))
	for i, key := range missing {
		quoted[i] = strconv.Quote(key)
	}
	return fmt.Sprintf("work-status record %s has an incomplete progress group, missing %s\n",
		escapeControl(path), strings.Join(quoted, ", "))
}

// newLineReports returns one stderr line, saying complaint, for each record
// line that linesOf picks and that was not reported before. The caller holds
// s.mu.
func (s *server) newLineReports(linesOf func(work.Located) []work.Line, complaint string) []string {
	var reports []string
	for _, l := range s.located {
		for _, line := range linesOf(l) {
			key := lineKey(l.Path, line)
			if s.reported[key] {
				continue
			}
			s.reported[key] = true
			reports = append(reports, fmt.Sprintf("work-status record %s line %d %s: %q\n",
				escapeControl(l.Path), line.Number, complaint, line.Text))
		}
	}
	return reports
}

// lineKey is a fixed-size identity for a record line: the path's length and the
// line number frame the fields, so no two lines share a key.
func lineKey(path string, line work.Line) [sha256.Size]byte {
	return sha256.Sum256([]byte(fmt.Sprintf("%d:%s\x00%d\x00%s", len(path), path, line.Number, line.Text)))
}

// missingKey is a fixed-size identity for a record's set of missing progress
// keys: the path's length frames the path, and "missing" stands where lineKey
// has a line number, so it matches no line's key.
func missingKey(path string, missing []string) [sha256.Size]byte {
	return sha256.Sum256([]byte(fmt.Sprintf("%d:%s\x00missing\x00%s", len(path), path, strings.Join(missing, ","))))
}

// escapeControl writes each control character or line separator of s as a Go escape, so a path
// stays on one line; every other character is unchanged.
func escapeControl(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isLineBreakOrControl(r) {
			q := strconv.QuoteRune(r)
			b.WriteString(q[1 : len(q)-1])
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// rememberedProjects lists the project paths with a logged standing, sorted
// and without repeats. The caller holds s.mu.
func (s *server) rememberedProjects() []string {
	paths := []string{}
	for project := range s.trusted {
		paths = append(paths, project)
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

// logStatuses appends a status line for each scanned unit whose standing
// differs from the last one logged. A line that cannot be written is reported
// on stderr and tried again at the next scan. The caller holds s.mu.
func (s *server) logStatuses() {
	for _, u := range s.units {
		standing, changed := work.Changed(s.logged, u)
		if !changed {
			continue
		}
		if _, err := s.record(u.Session, logline.ActionStatus, standing); err != nil {
			errout.Printf(s.stderr, "cannot log status of unit %s in %s: %v\n", escapeControl(u.Unit), escapeControl(u.ProjectPath), err)
			continue
		}
		s.logged[[2]string{u.ProjectPath, u.Unit}] = standing
	}
}

// trustProjects remembers the project of each scanned unit whose record lies
// under it. The caller holds s.mu.
func (s *server) trustProjects() {
	for _, l := range s.located {
		project := l.Unit.ProjectPath
		if rel, err := filepath.Rel(project, l.Path); err == nil && filepath.IsAbs(project) &&
			rel != ".." && !strings.HasPrefix(rel, "../") {
			s.trusted[project] = true
		}
	}
}

type askRequest struct {
	Session  string     `json:"session"`
	Project  string     `json:"project"`
	Source   string     `json:"source"`
	Briefing string     `json:"briefing"`
	Kind     string     `json:"kind"`
	Asks     []askEntry `json:"asks"`
}

type askEntry struct {
	Question       string           `json:"question"`
	Options        []string         `json:"options"`
	Recommendation string           `json:"recommendation"`
	Why            string           `json:"why"`
	Details        []logline.Detail `json:"details"`
	Follows        string           `json:"follows"`
}

// firstViolation returns the text of the first rule the call breaks, or "".
func (r askRequest) firstViolation() string {
	if v := r.firstFieldViolation(); v != "" {
		return v
	}
	return r.firstShapeViolation()
}

// firstFieldViolation returns the text of the first length or character rule
// a field breaks, or "".
func (r askRequest) firstFieldViolation() string {
	if v := sessionViolation(r.Session); v != "" {
		return v
	}
	violations := []string{lengthViolation("project", r.Project, 1000), oneLineViolation("source", r.Source, 200),
		lengthViolation("briefing", r.Briefing, 20000), oneLineViolation("kind", r.Kind, 40)}
	for _, a := range r.Asks {
		violations = append(violations, oneLineViolation("question", a.Question, 500),
			oneLineViolation("recommendation", a.Recommendation, 500), lengthViolation("why", a.Why, 4000))
		for _, o := range a.Options {
			violations = append(violations, oneLineViolation("option", o, 200))
		}
		for _, d := range a.Details {
			violations = append(violations, lengthViolation("detail title", d.Title, 200), lengthViolation("detail body", d.Body, 20000))
		}
	}
	for _, v := range violations {
		if v != "" {
			return v
		}
	}
	return ""
}

// firstShapeViolation returns the text of the first missing part of the call, or "".
func (r askRequest) firstShapeViolation() string {
	if r.Source == "" || len(r.Asks) == 0 {
		return "A call that opens threads needs a source and at least one thread, and each thread must ask the owner something: a question with options."
	}
	if r.Briefing == "" {
		return "A call that opens threads needs a briefing: where the work stands and what waits on the answers."
	}
	if strings.TrimSpace(r.Kind) == "" {
		return "A call that opens threads needs a kind: security, bug, review, story, or a short tag of your own."
	}
	for i, a := range r.Asks {
		n := i + 1
		switch {
		case a.Question == "" || a.Recommendation == "":
			return fmt.Sprintf("Entry %d in asks: a thread must ask something, so it needs a question and a recommendation.", n)
		case len(a.Options) < 2 || len(a.Options) > 9:
			return fmt.Sprintf("Entry %d in asks: a thread needs two to nine options that could settle its question; put the one you suggest first, the same choice as its recommendation.", n)
		case a.Why == "":
			return fmt.Sprintf("Entry %d in asks: a thread needs a why, two or three lines on why the recommendation beats the others.", n)
		case len(a.Details) > 8:
			return fmt.Sprintf("Entry %d in asks: the thread has more than eight details.", n)
		case hasDetailForUnlistedOption(a.Details, a.Options):
			return fmt.Sprintf("Entry %d in asks: the thread has a detail for an option it does not list.", n)
		}
	}
	if r.Project == "" {
		return "project is empty"
	}
	return ""
}

// hasDetailForUnlistedOption reports whether a detail names an option that
// equals none of options exactly.
func hasDetailForUnlistedOption(details []logline.Detail, options []string) bool {
	for _, d := range details {
		if d.Option != "" && !slices.Contains(options, d.Option) {
			return true
		}
	}
	return false
}

func (s *server) postAsks(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	id, ok := changeID(w, r)
	if !ok {
		return
	}
	var req askRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeBodyError(w, err)
		return
	}
	if v := req.firstViolation(); v != "" {
		writeError(w, http.StatusBadRequest, v)
		return
	}
	var reports []string
	// Deferred before mu is taken, so that a slow stderr cannot hold the lock.
	defer func() {
		for _, report := range reports {
			errout.Printf(s.stderr, "%s", report)
		}
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	// A resend returns here, so the owner is not notified again.
	if s.answerResent(w, id) {
		return
	}
	// A run's unit can be done before the next look; its status is logged first,
	// so that the card counts as posted since.
	if s.sessionsDir != "" && s.board.UnderWay(req.Session) {
		reports = s.rescanUnits()
	}
	asks, err := s.numberedAsks(req.Session, req.Asks)
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	posted := logline.Posted{Mark: logline.PostedMarkOf(id, asks), Project: req.Project, Source: req.Source, Kind: req.Kind, Briefing: req.Briefing, Asks: asks}
	line, err := s.record(req.Session, logline.ActionPosted, posted)
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	// Before the answer, so that the session's next read lists its project.
	s.known.set(s.knownProjects(s.board.Projects()))
	s.writeChangeReply(w, line)
	message, err := askMessage(req.Source, len(req.Asks), req.Asks[0].Question)
	if err != nil {
		errout.Printf(s.stderr, "cannot notify of the asks of session %s: %v\n", req.Session, err)
		return
	}
	// The sends outlive the request.
	s.notify(r.Context(), req.Session, "the asks of session", message, s.notifiable())
}

// numberedAsks returns the entries of the session's call as the asks to log,
// under the next card ids, each follow-up with the quote its line holds. It
// refuses one that follows a card the session cannot name. The caller holds
// s.mu.
func (s *server) numberedAsks(session string, entries []askEntry) ([]logline.Ask, error) {
	ids := s.board.NextCardIDs(len(entries))
	asks := make([]logline.Ask, len(entries))
	for i, a := range entries {
		asks[i] = logline.Ask{ID: ids[i], Question: a.Question, Options: a.Options,
			Recommendation: a.Recommendation, Why: a.Why, Details: a.Details, Follows: a.Follows}
		if a.Follows == "" {
			continue
		}
		quoted, err := s.board.FinalQuote(session, a.Follows)
		if err != nil {
			return nil, fmt.Errorf("cannot follow thread %s for session %s: %w", a.Follows, session, err)
		}
		asks[i].Quoted = quoted
	}
	return asks, nil
}

func (s *server) postAnswer(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	var req struct {
		Answer string `json:"answer"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeBodyError(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	s.applyChange(w, page, logline.ActionAnswered, logline.Answered{Mark: mark, Card: r.PathValue("id"), Answer: req.Answer})
}

func (s *server) postLater(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	s.applyChange(w, page, logline.ActionLater, logline.Later{Mark: mark, Card: r.PathValue("id")})
}

func (s *server) postUndo(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	// The body is optional: Card names the change the page means to undo.
	var req struct {
		Card string `json:"card"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeBodyError(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	last, ok := s.board.LastChange()
	if !ok {
		writeError(w, http.StatusConflict, "nothing to undo")
		return
	}
	// The board refuses a named card that is not the last change.
	s.applyChange(w, page, logline.ActionUndone, logline.Undone{Mark: mark, Card: cmp.Or(req.Card, last)})
}

func (s *server) postSend(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	s.applyChange(w, page, logline.ActionSent, logline.Sent{Mark: logline.SentMarkOf(mark.Change), Session: r.PathValue("session"), Batch: s.board.NextBatchID(), Answers: s.board.Answers(r.PathValue("session"))})
}

func (s *server) postWithdraw(w http.ResponseWriter, r *http.Request) {
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	id, ok := changeID(w, r)
	if !ok {
		return
	}
	var req struct {
		Cards []string `json:"cards"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeBodyError(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, id) {
		return
	}
	s.applyChange(w, r.PathValue("session"), logline.ActionWithdrawn, logline.Withdrawn{Mark: logline.MarkOf(id), Cards: req.Cards})
}

// postClaim hands the session its next batch, of answers or a message, also
// when the board does not hold the session, and with none waiting the rename it
// has still to run, when it says it renames. The body is optional and says
// whether the session runs with docket; that is held for any session, known or
// not. It also names the last rename the session ran, which settles it. The body
// is read before mu is taken, so that one that stalls holds up no other request,
// and one that cannot be read claims and changes nothing.
func (s *server) postClaim(w http.ResponseWriter, r *http.Request) {
	session := r.PathValue("session")
	said, err := readClaimWord(w, r)
	if err != nil {
		writeBodyError(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.docket.claimed[session] = said.docket
	if err := s.settleRename(session, said.renamed); err != nil {
		s.writeFailure(w, err)
		return
	}
	if batch, ok := s.board.NextBatch(session); ok {
		s.giveBatch(w, session, batch)
		return
	}
	if rename, waits := s.board.WaitingRename(session); waits && said.renames {
		writeJSON(w, http.StatusOK, renameReply(rename))
		return
	}
	if !s.board.Knows(session) {
		writeError(w, http.StatusNotFound, "unknown session "+session)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// giveBatch logs that the session claimed the batch and answers with it. The
// caller holds s.mu.
func (s *server) giveBatch(w http.ResponseWriter, session string, batch board.Batch) {
	if _, err := s.record(session, logline.ActionClaimed, logline.ClaimedOf(batch.ID, batch.Kind)); err != nil {
		s.writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, claimReply(batch))
}

// claimReply is the reply that gives out the batch: its kind only for one that
// has a kind.
func claimReply(batch board.Batch) map[string]string {
	reply := map[string]string{"batch": batch.ID, "text": batch.Text}
	if batch.Kind != "" {
		reply["kind"] = batch.Kind
	}
	return reply
}

// pageChange reads who sent a change from the page and its mark. It answers,
// and returns false, on a bad header or a change id answerResent answers, so a
// resend gets the first reply whatever its body holds.
func (s *server) pageChange(w http.ResponseWriter, r *http.Request) (string, logline.Mark, bool) {
	page, ok := pageID(w, r)
	if !ok {
		return "", logline.Mark{}, false
	}
	id, ok := changeID(w, r)
	if !ok {
		return "", logline.Mark{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, id) {
		return "", logline.Mark{}, false
	}
	return page, logline.MarkOf(id), true
}

// answerResent answers a change id already logged, or answered as done with no
// line, and reports whether it did. The caller holds s.mu, and keeps holding it
// to log a new change.
func (s *server) answerResent(w http.ResponseWriter, id string) bool {
	if seq, done := s.doneUnlogged[id]; done {
		writeDone(w, seq)
		return true
	}
	line, ok := s.board.Marked(id)
	if ok {
		s.writeChangeReply(w, line)
	}
	return ok
}

// applyChange logs and applies a change from the page or a session, and answers
// it. The caller holds s.mu.
func (s *server) applyChange(w http.ResponseWriter, sender, action string, data any) {
	line, err := s.record(sender, action, data)
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	s.writeChangeReply(w, line)
}

func (s *server) writeChangeReply(w http.ResponseWriter, line log.Line) {
	reply, err := changeReply(line, s.url)
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	// The page keeps the change on its card until its board reaches this seq.
	w.Header().Set("Docket-Seq", strconv.Itoa(line.Seq))
	writeJSON(w, http.StatusOK, reply)
}

// changeReply is the reply to the change the line logged, the same when it is
// first made and when it is resent. url is the page's address, which the reply
// to posted asks carries.
func changeReply(line log.Line, url string) (map[string]any, error) {
	var d board.Reply
	if err := json.Unmarshal(line.Data, &d); err != nil {
		return nil, fmt.Errorf("cannot read the data of logged line %d: %w", line.Seq, err)
	}
	switch line.Action {
	case logline.ActionPosted:
		ids := make([]string, len(d.Asks))
		for i, a := range d.Asks {
			ids[i] = a.ID
		}
		return map[string]any{"ids": ids, "url": url}, nil
	case logline.ActionWithdrawn:
		return map[string]any{"withdrawn": d.Cards}, nil
	case logline.ActionUndone:
		return map[string]any{"card": d.Card}, nil
	case logline.ActionSent:
		return map[string]any{"batch": d.Batch}, nil
	case logline.ActionReportFiled, logline.ActionFeedPosted:
		return map[string]any{"id": d.ID}, nil
	case logline.ActionStarted:
		return map[string]any{"token": d.Token, "window": d.Window}, nil
	}
	return map[string]any{}, nil
}

// record checks a line and logs it, and refuses one the board takes with
// errStopping once the server is stopping. It fails as appendLine does. The line
// of a rex step already begun goes through recordStep instead. The caller holds
// s.mu.
func (s *server) record(session, action string, data any) (log.Line, error) {
	if err := s.checkLine(session, action, data); err != nil {
		return log.Line{}, err
	}
	if s.stopping.Load() {
		return log.Line{}, errStopping
	}
	return s.appendLine(session, action, data)
}

// recordStep checks the line of a rex step already begun and logs it, though the
// server is stopping: Close waits for the step. The caller holds s.mu, and is
// between rex.Limited and the call of its func.
func (s *server) recordStep(session, action string, data any) (log.Line, error) {
	if err := s.checkLine(session, action, data); err != nil {
		return log.Line{}, err
	}
	return s.appendLine(session, action, data)
}

// checkLine tells why the line cannot be logged: data does not encode, or the
// board refuses it. The caller holds s.mu.
func (s *server) checkLine(session, action string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("cannot encode %s data: %w", action, err)
	}
	return s.board.Check(log.Line{Session: session, Action: action, Data: raw})
}

// appendLine appends a line that checkLine passed to the log, and only then
// publishes it to the board, whose projections each write their state file. No
// projection writes a line, so each has a line before the next is written. It
// then starts a new log file when one is due. The caller holds s.mu.
func (s *server) appendLine(session, action string, data any) (log.Line, error) {
	line, err := s.log.Append(session, action, data)
	if err != nil {
		return log.Line{}, &logWriteError{err}
	}
	if err := s.board.Apply(line); err != nil {
		return log.Line{}, fmt.Errorf("cannot apply logged line %d: %w", line.Seq, err)
	}
	s.lastSeq.Store(int64(line.Seq))
	s.beaded.set(s.board.BeadedReports())
	s.saveState()
	s.startNewFileIfDue(line)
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

// changeID returns the request's Docket-Change id, "" when it has no such
// header.
func changeID(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.Header.Values("Docket-Change")
	if len(values) == 0 {
		return "", true
	}
	if len(values) > 1 || !changePattern.MatchString(values[0]) {
		writeError(w, http.StatusBadRequest, "Docket-Change is not valid")
		return "", false
	}
	return values[0], true
}

// writeFailure answers a request that failed with err. errStopping, for a line,
// a rex step or a bd run refused because the server is stopping and for a bd run
// that Close ended, gets no answer, as the stop is about to cut the connection.
func (s *server) writeFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, errStopping) {
		// A writer that cannot be cut is answered as for any failure.
		if cutByDeadline(w) {
			return
		}
	}
	if refusal, ok := errors.AsType[*log.RefusalError](err); ok {
		status := map[log.RefusalKind]int{log.Invalid: http.StatusBadRequest, log.NotFound: http.StatusNotFound, log.Conflict: http.StatusConflict}[refusal.Kind]
		writeError(w, status, refusal.Text)
		return
	}
	if public, ok := errors.AsType[*publicError](err); ok {
		errout.Printf(s.stderr, "%s: %v\n", public.text, public.cause)
		writeError(w, http.StatusInternalServerError, public.text)
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}

// cutByDeadline gives the request's connection a write deadline long past, which
// lets nothing out and closes it. It reports false for a writer that takes no
// deadline, which the caller has still to answer.
func cutByDeadline(w http.ResponseWriter) bool {
	return http.NewResponseController(w).SetWriteDeadline(time.Unix(1, 0)) == nil
}

// publicError is a failure whose text is safe to answer with; cause holds the
// detail that is only written to stderr.
type publicError struct {
	text  string
	cause error
}

func (e *publicError) Error() string { return e.text }
func (e *publicError) Unwrap() error { return e.cause }

func writeError(w http.ResponseWriter, status int, text string) {
	writeJSON(w, status, map[string]string{"error": text})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}
