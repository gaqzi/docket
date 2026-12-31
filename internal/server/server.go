// Package server is the docket's HTTP side: it validates a request, writes its
// log line, and only then changes the board and answers. It also runs Rex, bd,
// git and land-branches, reads and writes files, sends notifications, and starts
// the rounds of the landings and of the scheduler.
//
// A rule about a thing is not of it. What of each thing is here:
//
//   - A session: the locks and waits, beside what takes them; what a claim says
//     and the session's use of docket, in docket_use.go; opening its tab, its
//     random tab label and the text of its start, in sessions.go; what the tab
//     label of a run's start is made of, in scheduler.go; the reports that came
//     in before their tab was logged, in sessions.go.
//   - A landing: the handler of a land, in land.go; the poll and the hand-off's
//     file, in handoff.go; the owner's close, in close.go.
//   - A thread: the lengths and signs of an ask, in this file; trying the files an
//     ask names, in unopened.go, with the order of the steps of a call of asks in
//     internal/askcall; reading a thread of a closed log file, in earlier.go;
//     finding and decoding the card references of a saved page, in report_refs.go,
//     as a report and a thread may not use each other. Which files a call names,
//     what a thread shows as seen, and which change an undo takes back, are of
//     thread.
//   - The beads: running bd and taking its errors apart, in backlog.go, beads.go,
//     priority.go and reportlist.go; the request that sets a priority, in
//     priority.go; which project has a bead, handed to the backlog, in
//     reportlist.go. Which bead bd does not have, and so is not asked for again,
//     is of backlog.
//   - The trends: the hourly cost look that lists the closed beads, reads what
//     each due one took from the transcripts and logs it, in costs.go, with the
//     order of its steps in internal/costlog. Which closings are due is of
//     trend. What the Trends section is answered, in trends.go, is of trend too.
//   - The scheduler: when a round runs, the reads of the beads and the start of a
//     run, in scheduler.go; what the scan says of a run's unit, in nudge.go.
//   - The feed: whether an entry a session posts is complete, and, for each
//     line written, what docket knew as it was about to be and the lines that
//     follow it on the feed, in feed.go. Which lines those are is of feed.
//   - The merge queue: asking git of a branch a session hands in, taking it in,
//     and handing the steps that land what waits their lock, log, git and
//     land-branches, in merge.go. The reasons git gives for refusing a hand-in,
//     and their order, are in internal/handin. The order of those steps and what
//     a session is told are of merge.
//   - The devices to notify: reading the name of a request, sending and the line
//     of a new key, in notifications.go.
//   - A change: what each kind answers, beside its handler.
//   - A project: the trusted folders, in this file and replay.go, which of them
//     are remembered after a restart being of project; what makes a folder
//     absolute, in sessions.go; its files, in files.go and internal/projectfile,
//     which of them the page may read being of projectfile.
//   - A report: reading and storing an upload and checking the saved page, in
//     reports.go and internal/attachment; reading its folder and its bead, in
//     reportlist.go and newfile.go. Which reports are closed, as their bead is, is
//     of report.
//   - A unit: writing its status line, in this file; the standing last logged,
//     there and in replay.go and newfile.go. Whether it is blocked, and what it
//     waits on only then, is of work.
package server

import (
	"bufio"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/pprof"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
	"docket/internal/change"
	"docket/internal/clock"
	"docket/internal/direnv"
	"docket/internal/errout"
	"docket/internal/feed"
	"docket/internal/git"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/merge"
	"docket/internal/metrics"
	"docket/internal/notification"
	"docket/internal/project"
	"docket/internal/push"
	"docket/internal/report"
	"docket/internal/request"
	"docket/internal/rex"
	"docket/internal/richtext"
	"docket/internal/server/internal/askcall"
	"docket/internal/server/internal/envload"
	"docket/internal/server/internal/pageshell"
	"docket/internal/server/internal/projectfile"
	"docket/internal/session"
	"docket/internal/session/landing"
	"docket/internal/sessionfile"
	"docket/internal/things"
	"docket/internal/thread"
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
	// Mend flushes a new file's name, unless a line written since has.
	Mend() error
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

// Git is the git program, which shows which files a project holds and pushes
// the main that a branch landed on.
type Git struct {
	Path string
	// Limit ends each run but a push.
	Limit time.Duration
	// PushLimit ends a push.
	PushLimit time.Duration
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
	// log is for all but writing a line, which goes through door.
	log Log
	// door writes each line and tells it to the board; guarded by mu.
	door *log.Door
	// board is what the door's Keeper holds too. A new log file puts a fresh one
	// in its place, so nothing else keeps a pointer to it.
	board *things.Things
	// stateFiles is what a start reads beside the current log file; nil for a log
	// kept in one file.
	stateFiles StateFiles
	scans      recorder
	// stderr is where requests and the landing watcher write; stopping silences
	// it.
	stderr io.Writer
	// failures answers a request that failed, with nothing for errStopping.
	failures request.Failures
	// backgroundStderr is where the other background work writes, stopping or
	// not.
	backgroundStderr io.Writer
	// stopping says the connections are about to be cut.
	stopping atomic.Bool
	// complaints holds which complaints about records have been made. It is never
	// the board's, as a new log file puts a fresh board in the old one's place.
	complaints work.Complaints
	// unreadable holds the folders already reported as ones that cannot be read.
	unreadable unreadableFolders

	// lastSeq is the seq of the last line applied, for the backlog to read
	// without s.mu.
	lastSeq atomic.Int64
	// prioritizing holds the priority changes in flight.
	prioritizing change.Gate

	// background owns the prefix lookups, the bd and rex runs of requests, the
	// landing watcher and the sends to push devices.
	background *background
	prefixes   *project.Prefixes
	// bd is the bd of requests, and the time limit of each run.
	bd Bd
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
	// standings is what docket last held of the work on the beads, for the
	// backlog.
	standings standingSnapshot
	// missingBeads holds the beads of reports that bd said it does not have.
	missingBeads backlog.Missing
	// unreadBeads holds why beads of reports could not be read, as far as
	// written to stderr.
	unreadBeads backlog.Reasons
	// unitsScanned says that the projects of the first units scan have been
	// passed to prefixes, or that there is no sessions folder to scan.
	unitsScanned atomic.Bool
	// reads limits the file reads in flight.
	reads chan struct{}
	// colours colours the files read.
	colours *richtext.Colourer
	files   *projectfile.Reader
	git     git.Program

	sessionsDir string
	home        string
	units       []work.Unit
	located     []work.Located
	// unitsRead says that units holds what a scan read; guarded by mu.
	unitsRead bool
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
	// names holds the names that notify (WithHosts).
	names notification.Names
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

	// unlogged holds the changes that logged no line. It is the server's and not
	// the board's, as a new log file puts a fresh board in the old one's place;
	// guarded by mu.
	unlogged change.Unlogged
	// answers says what the reply to a change of each kind holds.
	answers change.Answers

	// startMu lets one start run at a time, so that a resend waits for the
	// first; it is taken before mu.
	startMu   sync.Mutex
	workspace string
	rex       rex.Program
	direnv    direnv.Program
	// loads holds the loads of environments that starts wait for.
	loads *envload.Loads
	// steps takes the steps of a landing.
	steps landing.Steps
	// merges lands the branches that wait, nil without WithLandBranches.
	merges *merge.Steps
	// mergeKick asks for them to be landed; it holds one, so that asking never
	// waits.
	mergeKick chan struct{}
	// closeMu lets one close of a landed or replaced session's tab run at a
	// time, the owner's or docket's own of a landed one, so that a resend or a
	// second close waits for the first; it is taken after pollMu and before mu.
	closeMu sync.Mutex
	// opening holds, by tab label, a channel for each start now running, closed
	// when it ends; guarded by mu.
	opening map[string]chan struct{}
	// earlyReports holds, by tab label, the last report of a tab the log did not
	// have; guarded by mu.
	earlyReports map[string]earlyReport
	logDir       string
	// landingNow is which sessions are landing now; guarded by mu.
	landingNow landing.Now

	// started is the mark of when New was called.
	started clock.Mark

	// pollMu lets one poll run at a time and guards what steps remembers; it is
	// taken before startMu.
	pollMu sync.Mutex

	// transcripts is the folder of Claude Code's transcripts, "" for no cost looks.
	transcripts string
	// zone is docket's time zone, whose days the tokens of a transcript are of.
	zone *time.Location
	// costLookMu lets one cost look run at a time; it is taken before mu.
	costLookMu sync.Mutex

	// passes times the scheduler's passes, nil for one every passInterval.
	passes <-chan time.Time
	// costLooks times the cost looks after the first, nil for one every
	// costLookInterval.
	costLooks <-chan time.Time
	// kick asks for a pass at once; it holds one, so that asking never waits.
	kick chan struct{}
	// loaded asks for the pass after a load, and holds one as kick does.
	loaded chan struct{}
	// round takes the scheduler's rounds.
	round scheduler.Round
	// goos is the operating system, which sets the mode of a scheduled session
	// and the mode given with the projects.
	goos string
	// maxRuns is how many runs the scheduler has unfinished at once while the
	// owner has set no number.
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
// then on a request leaves no log line and prints nothing, no rex step
// begins, and each load of an environment is ended. A rex step already begun is finished and its lines are logged.
func (s *Server) Stopping() {
	s.stopping.Store(true)
	s.server.loads.Stop()
}

// Close ends the prefix lookups, every other bd run, the landing watcher, the
// scheduler, the sends to push devices and the colouring of files still running
// or waiting, and returns once they have. A land-branches run under way gets
// SIGTERM, and is killed if it does not end. It does not end the rex runs of a step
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
func New(sessionLog Log, clk Clock, pageURL, reportsDir string, bd Bd, gitRuns Git, rexRuns Rex, pushClient *http.Client, opts ...Option) (*Server, error) {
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
	cores := cmp.Or(set.cores, runtime.NumCPU())
	s := &server{
		url:        pageURL,
		clock:      clk,
		reportsDir: reportsDir,
		build:      set.build,
		answers: change.Answers{
			logline.ActionPosted: postedAnswer(pageURL), logline.ActionWithdrawn: withdrawnAnswer, logline.ActionUndone: undoneAnswer,
			logline.ActionSent: sentAnswer, logline.ActionReportFiled: filedAnswer, logline.ActionFeedPosted: feedPostedAnswer,
			logline.ActionStarted: startedAnswer,
		},
		log:              sessionLog,
		stateFiles:       set.stateFiles,
		scans:            prom,
		backgroundStderr: set.stderr,
		background:       owner,
		prefixes:         project.NewPrefixes(owner.start, askPrefix(bd, owner, set.stderr), maxBdRuns),
		bd:               bd,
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
		git:          git.Program(gitRuns),
		sessionsDir:  set.sessionsDir,
		home:         set.home,
		logged:       map[[2]string]work.Standing{},
		trusted:      map[string]bool{},
		names:        notification.NewNames(set.hosts),
		push:         pushClient,
		workspace:    workspace,
		rex:          rex.Program{Path: rexRuns.Path, Limit: rexRuns.Limit, Join: owner.join, Stopping: errStopping},
		direnv:       direnv.Program{Path: cmp.Or(set.direnv, "direnv")},
		opening:      map[string]chan struct{}{},
		earlyReports: map[string]earlyReport{},
		logDir:       logDir,
		started:      clk.Start(),
		docket:       newDocketUse(),
		passes:       set.passes,
		costLooks:    set.costLooks,
		transcripts:  set.transcripts,
		zone:         cmp.Or(set.zone, time.Local),
		kick:         make(chan struct{}, 1),
		loaded:       make(chan struct{}, 1),
		mergeKick:    make(chan struct{}, 1),
		goos:         cmp.Or(set.goos, runtime.GOOS),
		maxRuns:      cmp.Or(set.maxRuns, scheduler.MaxRuns(cores)),
	}
	s.loads = &envload.Loads{Needed: direnv.HasEnvrc, Load: s.direnv.Load, Start: owner.start, Stopped: errStopping}
	s.files = projectfile.NewReader(projectfile.OS{}, s.git.Run)
	s.stderr = requestStderr{w: set.stderr, stopping: &s.stopping}
	s.failures = request.Failures{Stderr: s.stderr, Stopping: errStopping}
	s.steps = landing.Steps{Typist: s.rex, Look: s.look, LogDir: s.logDir, RefuseStep: s.refuseStep, RemoveHandOff: removeHandOff,
		Closer: s.rex, CloseMu: &s.closeMu,
		ReadHandOff: func(session string) (string, error) { return readHandOff(landing.HandOffPath(s.logDir, session)) },
		Stderr:      s.stderr, Now: s.clock.Now, SinceStart: func() time.Duration { return s.clock.Since(s.started) },
		StartMu: &s.startMu, FindTab: s.findTab, OpenTab: s.openTab, Load: s.loadRestart, Forget: s.loads.Forget, MarkOpening: s.markOpening, NewTabLabel: newTabLabel,
		Ending: s.successorEnding, Memory: &landing.Memory{},
		Limited: s.rex.Limited, RexText: rex.Text, RexReason: rex.Reason, CouldNot: rex.CouldNot}
	s.round = scheduler.Round{Typist: s.rex, Look: s.roundLook, Limited: s.rex.Limited, RefuseStep: s.refuseStep,
		Hold: s.holdNudge, RexText: rex.Text, RexReason: rex.Reason, Stderr: s.stderr,
		Tabs: s.tabIDs, NoSession: rex.NotFound, StartLock: &s.startMu,
		LabelledTabs: s.rex.LabelledTabs, Start: s.runStart, Open: s.openSessionTab, Load: s.loadRun, Forget: s.loads.Forget, MarkOpening: s.markOpening,
		UnsetSlots: s.maxRuns, Cores: cores, Stopping: errStopping, Observe: s.observeUnits, Beads: s.readProjectBeads}
	s.merges = s.mergeSteps(set.land)
	s.unitsScanned.Store(set.sessionsDir == "")
	if err := s.replayLog(); err != nil {
		return nil, err
	}
	keeper := s.newKeeper(set.zone)
	s.door = log.NewDoor(sessionLog, keeper)
	s.lastSeq.Store(int64(s.board.Seq()))
	s.known.set(s.knownProjects(s.board.Session.Projects()))
	s.beaded.set(s.board.Report.InBeads())
	s.keepStandingFacts()
	if len(s.names) > 0 {
		signer, err := s.signingKey()
		if err != nil {
			return nil, err
		}
		s.signer = signer
	}
	// Beside a log with no line there is nothing to keep, and the next start would
	// take the files for those of a lost log.
	if s.board.Seq() > 0 {
		s.mu.Lock()
		keeper.Save()
		s.mu.Unlock()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.serveBoardShell)
	mux.HandleFunc("GET /work", s.serveWorkShell)
	mux.HandleFunc("GET /backlog", s.serveBacklogShell)
	mux.HandleFunc("GET /feed", s.serveFeedShell)
	mux.HandleFunc("GET /trends", s.serveTrendsShell)
	mux.HandleFunc("GET /_internal/style-guide/{$}", s.serveGuideShell)
	mux.HandleFunc("GET /app.js", serveApp)
	mux.HandleFunc("GET /style.css", serveStyle)
	mux.HandleFunc("GET /manifest.webmanifest", serveManifest)
	mux.HandleFunc("GET /sw.js", serveServiceWorker)
	mux.HandleFunc("GET /icon-180.png", servePNG(web.Icon180))
	mux.HandleFunc("GET /icon-192.png", servePNG(web.Icon192))
	mux.HandleFunc("GET /icon-512.png", servePNG(web.Icon512))
	mux.HandleFunc("GET /api/snapshot", s.getSnapshot)
	mux.HandleFunc("GET /api/beads/{id}", s.getBead)
	mux.HandleFunc("GET /api/backlog", s.getBacklog)
	mux.HandleFunc("GET /api/trends", s.getTrends)
	mux.HandleFunc("POST /api/beads/{id}/priority", s.postPriority)
	mux.HandleFunc("GET /api/files", s.getFile)
	mux.HandleFunc("POST /api/reports", s.postReport)
	mux.HandleFunc("GET /api/reports/{id}", s.getReport)
	mux.HandleFunc("GET /api/threads/{id}", s.getThread)
	mux.HandleFunc("POST /api/asks", s.postAsks)
	mux.HandleFunc("POST /api/threads/{id}/answer", s.postAnswer)
	mux.HandleFunc("POST /api/threads/{id}/park", s.postParked)
	mux.HandleFunc("POST /api/undo", s.postUndo)
	mux.HandleFunc("POST /api/scheduler", s.postScheduler)
	mux.HandleFunc("POST /api/scheduler/slots", s.postSlots)
	mux.HandleFunc("GET /api/projects", s.getProjects)
	mux.HandleFunc("POST /api/sessions/start", s.postStart)
	mux.HandleFunc("POST /api/sessions/{session}/started", s.postStarted)
	mux.HandleFunc("POST /api/sessions/{session}/ended", s.postEnded)
	mux.HandleFunc("POST /api/sessions/{session}/land", s.postLand)
	mux.HandleFunc("POST /api/sessions/{session}/close", s.postClose)
	mux.HandleFunc("POST /api/sessions/{session}/remove", s.postRemove)
	mux.HandleFunc("POST /api/sessions/{session}/merge", s.postMerge)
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
	mux.HandleFunc("GET /debug/pprof/profile", request.LimitProfile(pprof.Profile))
	mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("GET /debug/pprof/trace", request.LimitProfile(pprof.Trace))
	return &Server{handler: request.Guard(set.addresses, set.httpsHosts, timeRequests(clk, prom, mux)), background: owner, colours: s.colours, stopping: &s.stopping, server: s}, nil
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

func (s *server) serveTrendsShell(w http.ResponseWriter, r *http.Request) {
	s.serveAppShell(w, r, "trends")
}

func (s *server) serveFeedShell(w http.ResponseWriter, r *http.Request) {
	s.serveAppShell(w, r, "feed")
}

// serveAppShell answers with the shell that starts the page at view, handing it
// the report the query names.
func (s *server) serveAppShell(w http.ResponseWriter, r *http.Request, view string) {
	report := []byte("null")
	if id := r.URL.Query().Get("report"); id != "" {
		report = scriptValue(id)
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
	page, pageCommit := scriptValue(newPageID()), scriptValue(commit)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// The ID is minted per response, so a cached shell would share one.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Docket-Page-Build", currentPageBuild)
	_, _ = fmt.Fprintf(w, pageshell.Template, head, page, report, pageCommit, currentPageBuild, view) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
}

// scriptValue is value as a string of the shell's script. <, > and & are
// escaped, which keeps the value from closing the script.
func scriptValue(value string) []byte {
	data, _ := json.Marshal(value, jsontext.EscapeForHTML(true), jsontext.AllowInvalidUTF8(true)) //nolint:errcheck // a string always encodes
	return data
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

// schedulerReply is what GET /api/snapshot says of the scheduler.
type schedulerReply struct {
	On bool `json:"on"`
	// Runs is never nil in a board reply.
	Runs  []scheduler.Run `json:"runs"`
	Slots slotsReply      `json:"slots"`
	// Next is the bead that starts at the next free slot, nil when there is none.
	Next *nextReply `json:"next,omitempty"`
}

// slotsReply is how many slots there are, the most the owner can set, how many
// are taken and what the last pass found to keep the free ones empty.
type slotsReply struct {
	Of    int `json:"of"`
	Cores int `json:"cores"`
	Taken int `json:"taken"`
	// Held is nil before the first pass with the scheduler on, and while it is
	// off.
	Held *scheduler.Holdup `json:"held,omitempty"`
}

// nextReply names the bead the scheduler starts next.
type nextReply struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// snapshotReply is the body of GET /api/snapshot.
type snapshotReply struct {
	things.Snapshot

	Scheduler schedulerReply `json:"scheduler"`
	// Reports are the reports not reviewed and those in a bead not closed.
	Reports []report.Entry `json:"reports"`

	Units    []work.Unit   `json:"units"`
	Running  []runningLine `json:"running"`
	Prefixes []string      `json:"prefixes"`
	Home     string        `json:"home"`
	// Feed holds the unread entries of the feed, all of them in every reply.
	Feed []feed.Entry `json:"feed"`
	// Whole says the reply replaces the page's board; without it the reply
	// holds changes to merge into it.
	Whole bool `json:"whole,omitzero"`
	// Undo is the card an undo would take back, blank when there is none.
	Undo string `json:"undo,omitempty"`
	// Notifications is set only for a request at a name that notifies.
	Notifications *notificationsReply `json:"notifications,omitempty"`
}

func (s *server) getSnapshot(w http.ResponseWriter, r *http.Request) {
	since, err := request.SinceSeq(r.URL.Query())
	if err != nil {
		request.Refuse(w, http.StatusBadRequest, err.Error())
		return
	}
	match := r.Header.Values("If-None-Match")
	_, named := s.hostName(r)
	body, lineID, reports, err := s.snapshotBody(r.Context(), since, match, named)
	// Written after the lock is released so a slow stderr cannot hold it.
	for _, report := range reports {
		errout.Printf(s.stderr, "%s", report)
	}
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	etag, err := snapshotTag(lineID, body)
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	w.Header().Set("ETag", etag)
	// Beside the ETag, never in it: a new build leaves the board unchanged.
	w.Header().Set("Docket-Page-Build", currentPageBuild)
	w.Header().Set("Cache-Control", "no-store")
	if request.IfNoneMatchHits(match, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	request.Answer(w, http.StatusOK, body)
}

// snapshotTag is the ETag of the state a page holds after the reply: lineID, the
// log line at the reply's seq, then the hash of the reply with no cards. A load
// and a changes reply of one state therefore share it. The keys of a map are
// sorted for the hash, so that one state has one tag.
func snapshotTag(lineID string, reply snapshotReply) (string, error) {
	reply.Sessions, reply.Whole = []things.SessionPart{}, false
	data, err := request.Encode(reply, json.Deterministic(true))
	if err != nil {
		return "", fmt.Errorf("cannot encode the tag of the board at seq %d: %w", reply.Seq, err)
	}
	sum := sha256.Sum256(data)
	return fmt.Sprintf(`"%s%x"`, lineID, sum[:4]), nil
}

// fromOtherLog reports whether the If-None-Match values carry entity tags of
// which none is "*" or was made at the log line lineID.
func fromOtherLog(values []string, lineID string) bool {
	return len(request.EntityTags(values)) > 0 && !taggedAt(values, lineID)
}

// taggedAt reports whether the If-None-Match values carry an entity tag that is
// "*" or was made at the log line lineID.
func taggedAt(values []string, lineID string) bool {
	return slices.ContainsFunc(request.EntityTags(values), func(tag string) bool {
		return tag == "*" || strings.HasPrefix(tag, `"`+lineID)
	})
}

// snapshotBody builds the reply to a page at since (see threadsFor), with all the
// units and running sessions whatever since says, the LineID of its seq, and
// the stderr lines the scan it ran owes, for the caller to write. named says
// the request came to a name that notifies. The prefix lookups it starts
// outlive ctx.
func (s *server) snapshotBody(ctx context.Context, since *uint64, match []string, named bool) (snapshotReply, string, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var reports []string
	body := snapshotReply{Units: []work.Unit{}, Running: []runningLine{}, Home: s.home}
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
	body.Snapshot, body.Whole = s.threadsFor(since, match)
	body.Undo, _ = s.board.Thread.LastChange()
	body.Scheduler.On = s.board.Scheduler.On()
	body.Scheduler.Runs = s.round.ShownRuns(s.roundHeld())
	body.Scheduler.Slots = slotsReply{Of: s.round.ShownSlots(s.roundHeld()), Cores: s.round.Cores,
		Taken: s.round.ShownTaken(s.roundHeld()), Held: s.round.ShownHoldup(s.roundHeld())}
	if next, ok := s.round.ShownNext(s.roundHeld()); ok {
		body.Scheduler.Next = &nextReply{ID: next.Bead.ID, Title: next.Bead.Title}
	}
	body.Feed = s.board.Feed.Unread()
	body.Reports = s.board.Report.Listed()
	s.refreshProjects(ctx)
	body.Prefixes = project.SortedPrefixes(s.prefixes.ByProject())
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
	reports, counts := s.complaints.New(s.located)
	s.scans.ObserveLinesWithoutColon(counts.NoColon)
	s.scans.ObserveUnreadableProgressValues(counts.UnreadableProgress)
	s.scans.ObserveIncompleteProgressGroups(counts.IncompleteProgress)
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
	known := s.knownProjects(s.board.Session.Projects())
	s.known.set(known)
	s.prefixes.Observe(ctx, known)
	s.unitsScanned.Store(true)
}

// scanUnits reads the units of the sessions' folders and of the trusted
// folders, trusts their projects, and keeps the sessions that run, marking
// when each was first found. It returns the names the session files give and the
// folders it could not read, which it leaves to the caller to report. The
// caller holds s.mu.
func (s *server) scanUnits() (sessionfile.Names, []*fs.PathError) {
	start := s.clock.Start()
	files, unreadable := sessionfile.Read(s.sessionsDir)
	located, stats, unlisted := work.ScanLocated(files, s.trustedProjects()...)
	unreadable = append(unreadable, unlisted...)
	s.located = located
	names := files.Names()
	s.running = files.Running()
	s.scans.ObserveScan(s.clock.Since(start), stats.SessionFiles, stats.Dirs, stats.Records)
	s.units, s.unitsRead = work.Order(work.UnitsOf(s.located)), true
	s.trustProjects()
	s.docket.markFound(s.running, s.clock)
	s.keepStandingFacts()
	return names, unreadable
}

// threadsFor returns the changes since the page's seq, or the shown board and
// true when there is no seq, the board is behind it, the page may hold the
// board from before this start, or the page's tags show it came from another
// log. The caller holds s.mu.
func (s *server) threadsFor(since *uint64, match []string) (things.Snapshot, bool) {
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

// knownProjects is project.Known of the sessions' project paths, those of the
// scanned units and the trusted ones. The caller holds s.mu.
func (s *server) knownProjects(sessionProjects []string) []string {
	var ofUnits []string
	for _, u := range s.units {
		ofUnits = append(ofUnits, u.ProjectPath)
	}
	return project.Known(sessionProjects, ofUnits, s.trusted)
}

// trustedProjects lists every trusted folder, sorted and without repeats. The
// caller holds s.mu.
func (s *server) trustedProjects() []string {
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
			errout.Printf(s.stderr, "cannot log status of unit %s in %s: %v\n", errout.OneLine(u.Unit), errout.OneLine(u.ProjectPath), err)
			continue
		}
		s.logged[[2]string{u.ProjectPath, u.Unit}] = standing
	}
}

// trustProjects trusts the project of each scanned unit whose record makes
// it one to trust, as project.Trusts says. The caller holds s.mu.
func (s *server) trustProjects() {
	for _, l := range s.located {
		dir := l.Unit.ProjectPath
		if project.Trusts(dir, l.Path) {
			s.trusted[dir] = true
		}
	}
}

type askRequest struct {
	Session  string     `json:"session"`
	Project  string     `json:"project"`
	Source   string     `json:"source"`
	Topic    string     `json:"topic"`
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

// ask is the entry as an ask to log, without an id or a quote.
func (a askEntry) ask() logline.Ask {
	return logline.Ask{Question: a.Question, Options: a.Options,
		Recommendation: a.Recommendation, Why: a.Why, Details: a.Details, Follows: a.Follows}
}

// posted is the call as thread.Violation reads it, before its asks have ids.
func (r askRequest) posted() logline.Posted {
	asks := make([]logline.Ask, len(r.Asks))
	for i, a := range r.Asks {
		asks[i] = a.ask()
	}
	return logline.Posted{Project: r.Project, Source: r.Source, Topic: r.Topic, Kind: r.Kind, Briefing: r.Briefing, Asks: asks}
}

// firstViolation returns the text of the first rule the call breaks, or "".
func (r askRequest) firstViolation() string {
	if v := r.firstFieldViolation(); v != "" {
		return v
	}
	return thread.Violation(r.posted())
}

// firstFieldViolation returns the text of the first length or character rule
// a field breaks, or "".
func (r askRequest) firstFieldViolation() string {
	if v := request.SessionViolation(r.Session); v != "" {
		return v
	}
	violations := []string{request.LengthViolation("project", r.Project, 1000), request.OneLineViolation("source", r.Source, 200), request.OneLineViolation("topic", r.Topic, 200),
		request.LengthViolation("briefing", r.Briefing, 20000), request.OneLineViolation("kind", r.Kind, 40)}
	for _, a := range r.Asks {
		violations = append(violations, request.OneLineViolation("question", a.Question, 500),
			request.OneLineViolation("recommendation", a.Recommendation, 500), request.LengthViolation("why", a.Why, 4000))
		for _, o := range a.Options {
			violations = append(violations, request.OneLineViolation("option", o, 200))
		}
		for _, d := range a.Details {
			violations = append(violations, request.LengthViolation("detail title", d.Title, 200), request.LengthViolation("detail body", d.Body, 20000))
		}
	}
	for _, v := range violations {
		if v != "" {
			return v
		}
	}
	return ""
}

func (s *server) postAsks(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	id, ok := request.Change(w, r)
	if !ok {
		return
	}
	var req askRequest
	if err := request.Read(w, r, &req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	// A blank topic is none.
	if strings.TrimSpace(req.Topic) == "" {
		req.Topic = ""
	}
	if v := req.firstViolation(); v != "" {
		request.Refuse(w, http.StatusBadRequest, v)
		return
	}
	var posted changeAnswer
	var reports []string
	body, ok := askcall.Call{
		Lock: &s.mu,
		Log: func() (map[string]any, bool, bool) {
			var fresh, ok bool
			posted, reports, fresh, ok = s.logAsks(w, id, req)
			return posted.body, fresh, ok
		},
		Notify: func(ctx context.Context) { s.notifyOfAsks(ctx, req) },
		// Printed once the lock is free, so that a slow stderr cannot hold it.
		Unlocked: func() {
			for _, report := range reports {
				errout.Printf(s.stderr, "%s", report)
			}
		},
		Files: func() ([]string, askcall.Check) { return s.askedFiles(req) },
	}.Run(r.Context())
	if !ok {
		return
	}
	posted.body = body
	posted.write(w)
}

// changeAnswer is the reply to a change that logged a line, and the line's seq.
type changeAnswer struct {
	body map[string]any
	seq  int
}

// logAsks logs the call's asks, or finds the line of a call sent before. It
// returns the reply to write, and what is to be reported on stderr; fresh says
// that the asks were logged just now, so that the owner is to be notified, and
// when ok is false, it has answered. The caller holds s.mu.
func (s *server) logAsks(w http.ResponseWriter, id string, req askRequest) (answer changeAnswer, reports []string, fresh, ok bool) {
	// A resend returns here, so the owner is not notified again.
	if seq, done := s.unlogged.Seq(id); done {
		writeDone(w, seq)
		return changeAnswer{}, nil, false, false
	}
	if line, ok := s.board.Marked(id); ok {
		answer, ok = s.changeAnswerTo(w, line)
		return answer, nil, false, ok
	}
	// A run's unit can be done before the next look; its status is logged first,
	// so that the card counts as posted since.
	if s.sessionsDir != "" && s.board.Scheduler.UnderWay(req.Session) {
		reports = s.rescanUnits()
	}
	asks, err := s.board.Thread.Number(req.Session, req.posted().Asks)
	if err != nil {
		s.failures.Write(w, err)
		return changeAnswer{}, reports, false, false
	}
	posted := logline.Posted{Mark: logline.MarkOf(id), Project: req.Project, Source: req.Source, Topic: req.Topic, Kind: req.Kind, Briefing: req.Briefing, Asks: asks}
	line, err := s.record(req.Session, logline.ActionPosted, posted)
	if err != nil {
		s.failures.Write(w, err)
		return changeAnswer{}, reports, false, false
	}
	// Before the answer, so that the session's next read lists its project.
	s.known.set(s.knownProjects(s.board.Session.Projects()))
	answer, ok = s.changeAnswerTo(w, line)
	return answer, reports, true, ok
}

// notifyOfAsks tells the owner's devices of the call's asks. The caller holds
// s.mu.
func (s *server) notifyOfAsks(ctx context.Context, req askRequest) {
	message, err := notification.ForAsks(req.Source, len(req.Asks), req.Asks[0].Question)
	if err != nil {
		errout.Printf(s.stderr, "cannot notify of the asks of session %s: %v\n", req.Session, err)
		return
	}
	// The sends outlive the request.
	s.notify(ctx, req.Session, "the asks of session", message, s.board.Notification.Notifiable(s.names))
}

// postedAnswer says what a session is told of the asks it posted: their ids, and
// url, the page's address.
func postedAnswer(url string) func(change.Reply) map[string]any {
	return func(d change.Reply) map[string]any {
		ids := make([]string, len(d.Asks))
		for i, a := range d.Asks {
			ids[i] = a.ID
		}
		return map[string]any{"ids": ids, "url": url}
	}
}

func (s *server) postAnswer(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	var req struct {
		Answer string `json:"answer"`
	}
	if err := request.Read(w, r, &req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	s.applyChange(w, page, logline.ActionAnswered, logline.Answered{Mark: mark, Thread: r.PathValue("id"), Answer: req.Answer})
}

func (s *server) postParked(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	s.applyChange(w, page, logline.ActionParked, logline.Parked{Mark: mark, Thread: r.PathValue("id")})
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
	if err := request.ReadOptional(w, r, &req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	thread, err := s.board.Thread.ToUndo(req.Card)
	if err != nil {
		s.failures.Write(w, err)
		return
	}
	// The board refuses a named card that is not the last change.
	s.applyChange(w, page, logline.ActionUndone, logline.Undone{Mark: mark, Thread: thread})
}

// undoneAnswer names the card the undo restored.
func undoneAnswer(d change.Reply) map[string]any { return map[string]any{"card": d.Thread} }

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
	s.applyChange(w, page, logline.ActionSent, logline.Sent{Mark: mark, Session: r.PathValue("session"), Prompt: s.board.Prompts.NextID(), Answers: s.board.Thread.Answers(r.PathValue("session"))})
}

// sentAnswer names the prompt the answers were sent as.
func sentAnswer(d change.Reply) map[string]any { return map[string]any{"batch": d.Prompt} }

func (s *server) postWithdraw(w http.ResponseWriter, r *http.Request) {
	if !request.IsJSON(r) {
		request.Refuse(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	id, ok := request.Change(w, r)
	if !ok {
		return
	}
	var req struct {
		Cards []string `json:"cards"`
	}
	if err := request.Read(w, r, &req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, id) {
		return
	}
	s.applyChange(w, r.PathValue("session"), logline.ActionWithdrawn, logline.Withdrawn{Mark: logline.MarkOf(id), Threads: req.Cards})
}

// withdrawnAnswer names the cards withdrawn.
func withdrawnAnswer(d change.Reply) map[string]any { return map[string]any{"withdrawn": d.Threads} }

// postClaim hands the session what is next in line for it, a prompt or a rename,
// also when the board does not hold the session. The body is optional and says
// whether the session runs with docket; that is held for any session, known or
// not. It also names the last rename the session ran, which settles it. The body
// is read before mu is taken, so that one that stalls holds up no other request,
// and one that cannot be read claims and changes nothing.
func (s *server) postClaim(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("session")
	said, err := readClaimWord(w, r)
	if err != nil {
		request.RefuseBody(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.docket.claimed[id] = said.docket
	if err := s.settleRename(id, said.renamed); err != nil {
		s.failures.Write(w, err)
		return
	}
	prompt, rename := s.board.Session.NextInLine(id, s.board.Prompts, said.renames)
	if prompt != nil {
		s.givePrompt(w, id, *prompt)
		return
	}
	if rename != nil {
		request.Answer(w, http.StatusOK, renameReply(*rename))
		return
	}
	if !s.board.Session.Knows(id) {
		request.Refuse(w, http.StatusNotFound, "unknown session "+id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// givePrompt logs that the session claimed the prompt and answers with it. The
// caller holds s.mu.
func (s *server) givePrompt(w http.ResponseWriter, session string, prompt session.Prompt) {
	if _, err := s.record(session, logline.ActionClaimed, logline.ClaimedOf(prompt.ID, prompt.Kind)); err != nil {
		s.failures.Write(w, err)
		return
	}
	request.Answer(w, http.StatusOK, claimReply(prompt))
}

// claimReply is the reply that gives out the prompt: its kind only for one that
// has a kind.
func claimReply(prompt session.Prompt) map[string]string {
	reply := map[string]string{"batch": prompt.ID, "text": prompt.Text}
	if prompt.Kind != "" {
		reply["kind"] = prompt.Kind
	}
	return reply
}

// pageChange reads who sent a change from the page and its mark. It answers,
// and returns false, on a bad header or a change id answerResent answers, so a
// resend gets the first reply whatever its body holds.
func (s *server) pageChange(w http.ResponseWriter, r *http.Request) (string, logline.Mark, bool) {
	page, ok := request.Page(w, r)
	if !ok {
		return "", logline.Mark{}, false
	}
	id, ok := request.Change(w, r)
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
	if seq, done := s.unlogged.Seq(id); done {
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
		s.failures.Write(w, err)
		return
	}
	s.writeChangeReply(w, line)
}

func (s *server) writeChangeReply(w http.ResponseWriter, line log.Line) {
	if answer, ok := s.changeAnswerTo(w, line); ok {
		answer.write(w)
	}
}

// changeAnswerTo is the reply to the change the line logged. When false, it has
// answered.
func (s *server) changeAnswerTo(w http.ResponseWriter, line log.Line) (changeAnswer, bool) {
	body, err := s.answers.To(line)
	if err != nil {
		s.failures.Write(w, err)
		return changeAnswer{}, false
	}
	return changeAnswer{body: body, seq: line.Seq}, true
}

func (a changeAnswer) write(w http.ResponseWriter) {
	// The page keeps the change on its card until its board reaches this seq.
	w.Header().Set("Docket-Seq", strconv.Itoa(a.seq))
	request.Answer(w, http.StatusOK, a.body)
}

// record checks a line and logs it, and refuses one the board takes with
// errStopping once the server is stopping. It fails as Write of a log.Door does.
// The line of a step already taken goes through recordStep instead. The
// caller holds s.mu.
func (s *server) record(session, action string, data any) (log.Line, error) {
	return s.write(session, action, data, s.refuseStep)
}

// recordStep checks the line of a step already taken and logs it, though the
// server is stopping: Close waits for the step. The step is a rex step, whose
// caller is between rex.Limited and the call of its func, one of a branch
// handed in: that it landed, is finished or came back, or a send that the push
// service answered that it no longer knows the device. The caller holds s.mu.
func (s *server) recordStep(session, action string, data any) (log.Line, error) {
	return s.write(session, action, data, nil)
}

// write logs a line, as Write of a log.Door does, and right after it what the
// line puts on the feed or takes off it. The caller holds s.mu, so that no other
// request's line comes between; the opening lines of a new log file can.
func (s *server) write(session, action string, data any, gate func() error) (log.Line, error) {
	// Asked first: the line can start a new log file, which lets go of a session.
	known := s.knownBefore(session, data)
	line, err := s.door.Write(session, action, data, gate)
	if err != nil {
		return log.Line{}, err
	}
	s.followOnFeed(session, action, data, known)
	return line, nil
}
