// Package server is the docket's HTTP side: it validates a request, writes its
// log line, and only then changes the board and answers.
package server

import (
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
	"net/http"
	"net/http/pprof"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"docket/internal/board"
	"docket/internal/clock"
	"docket/internal/log"
	"docket/internal/metrics"
	"docket/internal/push"
	"docket/internal/richtext"
	"docket/internal/work"
	"docket/web"
)

// Log is the log the server writes and replays; *log.Log satisfies it.
type Log interface {
	Lines() []log.Line
	Append(session, action string, data any) (log.Line, error)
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

// Bd is the bd program, which reads a bead and a project's issue prefix.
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
	scans      metrics.Recorder
	// stderr is where requests write; stopping silences it.
	stderr io.Writer
	// backgroundStderr is where the background work writes, stopping or not.
	backgroundStderr io.Writer
	// stopping says the connections are about to be cut.
	stopping atomic.Bool
	// reported holds each colonless record line already reported.
	reported map[[sha256.Size]byte]bool

	// background owns the prefix lookups and the sends to push devices.
	background *background
	prefixes   *prefixBook
	// shows limits the bd show runs in flight.
	shows chan struct{}
	// reads limits the file reads in flight.
	reads chan struct{}
	// colours colours the files read.
	colours    *richtext.Colourer
	git        string
	gitTimeout time.Duration

	sessionsDir string
	home        string
	units       []work.Unit
	located     []work.Located
	// scanned says a scan has ended; scannedAt, the mark of when the last one
	// did, means nothing until then.
	scanned   bool
	scannedAt clock.Mark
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
}

// Server is docket's HTTP handler. It is safe for concurrent use.
type Server struct {
	handler    http.Handler
	background *background
	stopping   *atomic.Bool
}

// ServeHTTP answers a request.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

// Stopping tells the server that its connections are about to be cut. From
// then on a request leaves no log line and prints nothing.
func (s *Server) Stopping() { s.stopping.Store(true) }

// Close ends the prefix lookups and the sends to push devices still running or
// waiting, and returns once they have. None starts afterwards. Call it once no
// more requests are to be served.
func (s *Server) Close() { s.background.Close() }

// New replays the log into a board and returns the handler. It fails with
// "cannot read log line <n>: <reason>" on a line the board cannot apply.
//
// clk tells the handler the time.
// pageURL is the address of the page, given back to a session that posts asks.
// reportsDir holds one folder per filed report; it must not be empty.
// pushClient reaches the push services.
func New(sessionLog Log, clk Clock, pageURL, reportsDir string, bd Bd, git Git, pushClient *http.Client, opts ...Option) (*Server, error) {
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
	prom := metrics.NewPrometheus()
	if set.stderr == nil {
		set.stderr = io.Discard
	}
	owner := newBackground()
	s := &server{background: owner, backgroundStderr: set.stderr, reported: map[[sha256.Size]byte]bool{}, scans: prom, url: pageURL, clock: clk, log: sessionLog, board: board.New(), reportsDir: reportsDir, build: set.build, sessionsDir: set.sessionsDir, home: set.home, prefixes: newPrefixBook(bd, owner), shows: make(chan struct{}, maxBdRuns), reads: make(chan struct{}, maxFileReads), colours: richtext.NewColourer(), git: git.Path, gitTimeout: git.Limit,
		logged: map[[2]string]work.Standing{}, trusted: map[string]bool{},
		hosts: map[string]bool{}, push: pushClient}
	s.stderr = requestStderr{w: set.stderr, stopping: &s.stopping}
	for _, host := range set.hosts {
		s.hosts[strings.ToLower(host)] = true
	}
	for i, line := range sessionLog.Lines() {
		if err := s.board.Apply(line); err != nil {
			return nil, fmt.Errorf("cannot read log line %d: %v", i+1, err)
		}
		if line.Action == board.ActionStatus {
			var st work.Standing
			if err := json.Unmarshal(line.Data, &st); err != nil {
				return nil, fmt.Errorf("cannot read log line %d: %v", i+1, err)
			}
			s.logged[[2]string{st.Project, st.Unit}] = st
			if work.HasRecord(st.Project, st.Unit) {
				s.trusted[st.Project] = true
			}
		}
	}
	if len(s.hosts) > 0 {
		signer, err := s.signingKey()
		if err != nil {
			return nil, err
		}
		s.signer = signer
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", serveBoardShell)
	mux.HandleFunc("GET /_internal/style-guide/{$}", serveGuideShell)
	mux.HandleFunc("GET /app.js", serveApp)
	mux.HandleFunc("GET /style.css", serveStyle)
	mux.HandleFunc("GET /manifest.webmanifest", serveManifest)
	mux.HandleFunc("GET /sw.js", serveServiceWorker)
	mux.HandleFunc("GET /icon-180.png", servePNG(web.Icon180))
	mux.HandleFunc("GET /icon-192.png", servePNG(web.Icon192))
	mux.HandleFunc("GET /icon-512.png", servePNG(web.Icon512))
	mux.HandleFunc("GET /api/board", s.getBoard)
	mux.HandleFunc("GET /api/beads/{id}", s.getBead)
	mux.HandleFunc("GET /api/files", s.getFile)
	mux.HandleFunc("POST /api/reports", s.postReport)
	mux.HandleFunc("GET /api/reports/{id}", s.getReport)
	mux.HandleFunc("POST /api/asks", s.postAsks)
	mux.HandleFunc("POST /api/cards/{id}/answer", s.postAnswer)
	mux.HandleFunc("POST /api/cards/{id}/later", s.postLater)
	mux.HandleFunc("POST /api/undo", s.postUndo)
	mux.HandleFunc("POST /api/sessions/{session}/send", s.postSend)
	mux.HandleFunc("POST /api/sessions/{session}/withdraw", s.postWithdraw)
	mux.HandleFunc("POST /api/sessions/{session}/claim", s.postClaim)
	mux.HandleFunc("POST /api/sessions/{session}/state", s.postState)
	mux.HandleFunc("POST /api/notifications", s.postNotifications)
	mux.Handle("GET /metrics", prom)
	mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("GET /debug/pprof/profile", limitProfileSeconds(pprof.Profile))
	mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("GET /debug/pprof/trace", limitProfileSeconds(pprof.Trace))
	return &Server{handler: guardHosts(set.addresses, set.httpsHosts, timeRequests(clk, prom, mux)), background: owner, stopping: &s.stopping}, nil
}

// timeRequests serves each request with next and records its route pattern,
// status code and duration; a request no route matched is recorded as
// "unmatched".
func timeRequests(clk Clock, rec metrics.Recorder, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := clk.Start()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(sw, r)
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
	code    int
	written bool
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

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

const shell = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>docket</title>
%s</head>
<body>
<div id="app"></div>
<script src="/app.js"></script>
<script>
// The page's changes not yet sent, kept for a reload. Each write reads the key
// again and touches only its own entry, so that two tabs never drop each
// other's. Storage that is blocked or full leaves the page working.
const unsentKey = "docket.unsent";
function readUnsent() {
  try {
    return localStorage.getItem(unsentKey);
  } catch (err) {
    console.warn("cannot read " + unsentKey, err);
    return null;
  }
}
function writeUnsent(write) {
  let held;
  try {
    held = JSON.parse(readUnsent());
  } catch (err) {
    console.warn("replacing unreadable " + unsentKey, err);
  }
  if (!Array.isArray(held)) held = [];
  const id = write.remove || (write.add || write.replace).id;
  const at = held.findIndex((change) => change && change.id === id);
  if (write.add) held.push(write.add);
  else if (at < 0) return;
  else if (write.replace) held[at] = write.replace;
  else held.splice(at, 1);
  try {
    localStorage.setItem(unsentKey, JSON.stringify(held));
  } catch (err) {
    console.warn("cannot write " + unsentKey, err);
  }
}
// The reports not yet filed, files and page snapshot included, kept for a
// reload. A report that blocked or full storage would not take is held for this
// load only.
const reportStoreName = "docket-reports";
const unstored = new Map();
function inReportStore(mode, run) {
  return new Promise((done, fail) => {
    const open = indexedDB.open(reportStoreName);
    open.onupgradeneeded = () => open.result.createObjectStore(reportStoreName, {keyPath: "id"});
    open.onerror = () => fail(open.error);
    open.onsuccess = () => {
      const db = open.result;
      // A throw here would not reject the promise by itself, and every later
      // operation would wait for it.
      try {
        const transaction = db.transaction(reportStoreName, mode);
        const request = run(transaction.objectStore(reportStoreName));
        transaction.oncomplete = () => { db.close(); done(request.result); };
        transaction.onabort = () => { db.close(); fail(transaction.error); };
      } catch (err) {
        db.close();
        fail(err);
      }
    };
  });
}
async function listReports() {
  let held = [];
  try {
    held = await inReportStore("readonly", (store) => store.getAll());
  } catch (err) {
    console.warn("cannot list " + reportStoreName, err);
  }
  const reports = held.concat(Array.from(unstored.values())).sort((a, b) => a.at - b.at);
  return {listed: reports.map((r) => ({id: r.id, text: r.text, files: r.files.map((f) => f.name)}))};
}
async function readReport(id) {
  let record = unstored.get(id);
  try {
    record = record || await inReportStore("readonly", (store) => store.get(id));
  } catch (err) {
    console.warn("cannot read report " + id, err);
    return {read: {id, unread: true}};
  }
  if (!record) return {read: {id, gone: true}};
  return {read: {id, found: {page: record.page, refPage: record.refPage, files: record.files}}};
}
// When the report was first stored, which orders the list after a reload.
async function storedAt(id) {
  try {
    const held = unstored.get(id) || await inReportStore("readonly", (store) => store.get(id));
    if (held) return held.at;
  } catch (err) {
    console.warn("cannot read report " + id, err);
  }
  return Date.now();
}
async function putReport(report) {
  const record = {...report, at: await storedAt(report.id)};
  try {
    await inReportStore("readwrite", (store) => store.put(record));
    unstored.delete(record.id);
  } catch (err) {
    console.warn("cannot store report " + record.id, err);
    unstored.set(record.id, record);
  }
}
async function removeReport(id) {
  unstored.delete(id);
  try {
    await inReportStore("readwrite", (store) => store.delete(id));
  } catch (err) {
    console.warn("cannot remove report " + id, err);
  }
}
async function runReportOperation(operation) {
  if (operation.put) await putReport(operation.put);
  else if (operation.remove) await removeReport(operation.remove);
  else if (operation.read) app.ports.reportStored.send(await readReport(operation.read));
  else app.ports.reportStored.send(await listReports());
}
// One operation at a time, in the order the page asked for them.
let reportOperations = Promise.resolve();
function runReportStore(operations) {
  for (const operation of operations) {
    reportOperations = reportOperations
      .then(() => runReportOperation(operation))
      .catch((err) => console.warn("report storage operation failed", err));
  }
}
// Web push, which Elm cannot reach: the page asks to turn it on or off and is
// told what the browser did.
const webPush = window.isSecureContext && "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
async function pushManager() {
  return (await navigator.serviceWorker.ready).pushManager;
}
async function findPush() {
  if (!webPush) return {found: null};
  await navigator.serviceWorker.register("/sw.js");
  const held = await (await pushManager()).getSubscription();
  return {found: {blocked: Notification.permission === "denied", subscription: held && held.toJSON()}};
}
async function turnOnPush(key) {
  // Asked before anything is awaited: an iPhone asks only inside the press.
  const permission = await Notification.requestPermission();
  if (permission === "denied") return findPush();
  if (permission !== "granted") return null;
  const manager = await pushManager();
  const held = await manager.getSubscription();
  if (held) await held.unsubscribe();
  const bytes = atob(key.replace(/-/g, "+").replace(/_/g, "/"));
  const applicationServerKey = Uint8Array.from(bytes, (c) => c.charCodeAt(0));
  const made = await manager.subscribe({userVisibleOnly: true, applicationServerKey});
  return {turnedOn: made.toJSON()};
}
async function turnOffPush() {
  const held = await (await pushManager()).getSubscription();
  if (!held) return findPush();
  const ended = held.toJSON();
  await held.unsubscribe();
  return {turnedOff: ended};
}
function reportPush(done) {
  done
    .then((report) => report && app.ports.pushReported.send(report))
    .catch((err) => console.warn("web push failed", err));
}
// The glide to a card is the browser's smooth scroll. A touch and a press on the
// page's scroll bar stop one, and the owner's wheel is taken over while one is
// under way. glidingTo is where a glide under way ends.
let glidingTo = null;
function endGlide() {
  glidingTo = null;
  window.removeEventListener("wheel", wheelDuringGlide);
}
function glidedThere() {
  if (glidingTo !== null && Math.abs(window.scrollY - glidingTo) < 1) endGlide();
}
function stopGlide() {
  if (glidingTo === null) return;
  endGlide();
  window.scrollTo({top: window.scrollY, behavior: "instant"});
}
// Whether an element between the target and the page has a scroll of its own
// that can move the way the wheel turns.
function scrollsItself(target, dx, dy) {
  const canMove = (overflow, at, size, shown, delta) =>
    (overflow === "auto" || overflow === "scroll") && ((delta < 0 && at > 0) || (delta > 0 && at + shown < size - 1));
  for (let el = target; el && el !== document.body && el !== document.documentElement; el = el.parentElement) {
    const style = getComputedStyle(el);
    if (canMove(style.overflowY, el.scrollTop, el.scrollHeight, el.clientHeight, dy)) return true;
    if (canMove(style.overflowX, el.scrollLeft, el.scrollWidth, el.clientWidth, dx)) return true;
  }
  return false;
}
// The pixels in one unit of a wheel event's delta: a pixel, a line or a page.
function wheelUnit(mode) {
  if (mode === WheelEvent.DOM_DELTA_LINE) return 40;
  if (mode === WheelEvent.DOM_DELTA_PAGE) return window.innerHeight;
  return 1;
}
// Chromium drops a wheel notch that lands during a smooth scroll, so the page is
// scrolled by it here. A zoom and an element's own scroll are the browser's.
function wheelDuringGlide(e) {
  if (e.ctrlKey || scrollsItself(e.target, e.deltaX, e.deltaY)) return;
  e.preventDefault();
  stopGlide();
  const unit = wheelUnit(e.deltaMode);
  window.scrollBy({left: e.deltaX * unit, top: e.deltaY * unit, behavior: "instant"});
}
function glide(y) {
  if (y === null) return stopGlide();
  const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (!still) {
    // The page scrolls no further than its end.
    glidingTo = Math.min(y, document.documentElement.scrollHeight - window.innerHeight);
    window.addEventListener("wheel", wheelDuringGlide, {passive: false});
    glidedThere();
  } else endGlide();
  window.scrollTo({top: y, behavior: still ? "instant" : "smooth"});
}
window.addEventListener("scroll", glidedThere, {passive: true});
window.addEventListener("touchstart", stopGlide, {passive: true});
window.addEventListener("pointerdown", (e) => {
  if (e.clientX >= document.documentElement.clientWidth) stopGlide();
}, {passive: true});
// A click outside an open bead closes it. It is heard in the capture phase, as
// options and links keep their clicks to themselves. A press that began inside
// is not such a click, wherever it was let go; a key's click (detail 0) has no
// press. The page listens only while a bead is open.
const keepsBeadOpen = '[data-piece="bead-panel"], [data-piece="report-box"], [data-piece="report-button"]';
let pressKeepsBeadOpen = false;
window.addEventListener("pointerdown", (e) => {
  pressKeepsBeadOpen = e.target.closest(keepsBeadOpen) !== null;
}, {capture: true, passive: true});
window.addEventListener("click", (e) => {
  if (e.target.closest(keepsBeadOpen) || (e.detail > 0 && pressKeepsBeadOpen)) return;
  app.ports.clickedOutsideBead.send(null);
}, {capture: true});
const app = Elm.Main.init({node: document.getElementById("app"), flags: {page: %s, report: %s, pageBuild: "%s", view: "%s", unsent: readUnsent(), touch: matchMedia("not ((hover: hover) and (pointer: fine))").matches}});
app.ports.storeUnsent.subscribe(writeUnsent);
app.ports.reportStore.subscribe(runReportStore);
app.ports.glide.subscribe(glide);
app.ports.push.subscribe((ask) => reportPush(ask.on ? turnOnPush(ask.on) : turnOffPush()));
reportPush(findPush());
</script>
</body>
</html>
`

// boardHead links what the board shell loads and what a phone installs it
// from.
const boardHead = `<link rel="stylesheet" href="/style.css">
<link rel="manifest" href="/manifest.webmanifest">
<link rel="apple-touch-icon" href="/icon-180.png">
`

// currentPageBuild is the id of the page files this binary serves.
var currentPageBuild = pageBuild(shell, boardHead, web.App, web.Style)

// pageBuild is the id of the page files: a hash of their content, so it changes
// when one of them does and not with the Go build.
func pageBuild(shell, head string, app, style []byte) string {
	h := sha256.New()
	for _, file := range [][]byte{[]byte(shell), []byte(head), app, style} {
		sum := sha256.Sum256(file)
		h.Write(sum[:])
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func serveBoardShell(w http.ResponseWriter, r *http.Request) {
	report := []byte("null")
	if id := r.URL.Query().Get("report"); id != "" {
		// json.Marshal escapes <, > and &, so the value cannot close the script.
		report, _ = json.Marshal(id)
	}
	writeShell(w, boardHead, report, "board")
}

// serveGuideShell answers with the shell that starts the page as the style
// guide, which links the stylesheet as the board shell does, and nothing to
// install.
func serveGuideShell(w http.ResponseWriter, _ *http.Request) {
	writeShell(w, "<link rel=\"stylesheet\" href=\"/style.css\">\n", []byte("null"), "style-guide")
}

func writeShell(w http.ResponseWriter, head string, report []byte, view string) {
	page, err := json.Marshal(newPageID())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// The ID is minted per response, so a cached shell would share one.
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprintf(w, shell, head, page, report, currentPageBuild, view)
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
	_, _ = w.Write(web.App)
}

func serveStyle(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	// A reload after a newer build must not take a cached copy.
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(web.Style)
}

func serveManifest(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	_, _ = w.Write(web.Manifest)
}

func serveServiceWorker(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write(web.ServiceWorker)
}

func servePNG(image []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(image)
	}
}

// boardReply is the body of GET /api/board.
type boardReply struct {
	board.View
	Units    []work.Unit `json:"units"`
	Prefixes []string    `json:"prefixes"`
	Home     string      `json:"home"`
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
		_, _ = io.WriteString(s.stderr, report)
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
	_, _ = w.Write(buf.Bytes())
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
	tags := entityTags(values)
	return len(tags) > 0 && !slices.ContainsFunc(tags, func(tag string) bool {
		return tag == "*" || strings.HasPrefix(tag, `"`+lineID)
	})
}

// entityTags lists the tags of the If-None-Match header values, without any
// weak prefix.
func entityTags(values []string) []string {
	var tags []string
	for _, value := range values {
		for _, candidate := range strings.Split(value, ",") {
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

// boardBody builds the reply to a page at since (see cardsFor), the LineID of
// its seq, and the stderr lines the scan it ran owes, for the caller to write.
// named says the request came to a name that notifies. The prefix lookups it
// starts outlive ctx.
func (s *server) boardBody(ctx context.Context, since *uint64, match []string, named bool) (boardReply, string, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var reports []string
	body := boardReply{Units: []work.Unit{}, Home: s.home}
	body.View, body.Whole = s.cardsFor(since, match)
	body.Undo, _ = s.board.LastChange()
	if s.sessionsDir != "" {
		if !s.scanned || s.clock.Since(s.scannedAt) > unitsMaxAge {
			start := s.clock.Start()
			var stats work.ScanStats
			s.located, stats = work.ScanLocated(s.sessionsDir, s.rememberedProjects()...)
			s.scans.ObserveScan(s.clock.Since(start), stats.SessionFiles, stats.Dirs, stats.Records)
			reports = s.reportColonless()
			s.units = work.Order(work.UnitsOf(s.located))
			s.scanned, s.scannedAt = true, s.clock.Start()
			s.trustProjects()
			s.logStatuses()
		}
		body.Units = work.Shown(s.units)
	}
	s.prefixes.observe(ctx, s.knownProjects(s.board.Projects()))
	body.Prefixes = sortedPrefixes(s.prefixes.byProject())
	var err error
	if named {
		body.Notifications, err = s.notifications()
	}
	return body, s.board.LineID(body.Seq), reports, err
}

// cardsFor returns the changes since the page's seq, or the shown board and
// true when there is no seq, the board is behind it, or the page's tags show it
// came from another log. The caller holds s.mu.
func (s *server) cardsFor(since *uint64, match []string) (board.View, bool) {
	if since == nil || *since > uint64(s.board.Seq()) || fromOtherLog(match, s.board.LineID(int(*since))) {
		return s.board.Shown(), true
	}
	return s.board.ChangedSince(int(*since)), false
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
	var reports []string
	fresh := 0
	for _, l := range s.located {
		for _, line := range l.NoColon {
			key := colonlessKey(l.Path, line)
			if s.reported[key] {
				continue
			}
			s.reported[key] = true
			fresh++
			reports = append(reports, fmt.Sprintf("work-status record %s line %d has no colon: %q\n",
				escapeControl(l.Path), line.Number, line.Text))
		}
	}
	s.scans.ObserveLinesWithoutColon(fresh)
	return reports
}

// colonlessKey is a fixed-size identity for a record line: the path's length
// and the line number frame the fields, so no two lines share a key.
func colonlessKey(path string, line work.Line) [sha256.Size]byte {
	return sha256.Sum256([]byte(fmt.Sprintf("%d:%s\x00%d\x00%s", len(path), path, line.Number, line.Text)))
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
		if _, err := s.record(u.Session, board.ActionStatus, standing); err != nil {
			fmt.Fprintf(s.stderr, "cannot log status of unit %s in %s: %v\n", u.Unit, u.ProjectPath, err)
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
	Session  string `json:"session"`
	Project  string `json:"project"`
	Source   string `json:"source"`
	Briefing string `json:"briefing"`
	Kind     string `json:"kind"`
	Asks     []struct {
		Question       string         `json:"question"`
		Options        []string       `json:"options"`
		Recommendation string         `json:"recommendation"`
		Why            string         `json:"why"`
		Details        []board.Detail `json:"details"`
	} `json:"asks"`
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
		return "An ask call needs a source and at least one ask."
	}
	if r.Briefing == "" {
		return "An ask call needs briefing: where the work stands and what waits on the answers."
	}
	if strings.TrimSpace(r.Kind) == "" {
		return "An ask call needs a kind: security, bug, review, story, or a short tag of your own."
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
		case hasDetailForUnlistedOption(a.Details, a.Options):
			return fmt.Sprintf("Ask %d has a detail for an option it does not list.", n)
		}
	}
	if r.Project == "" {
		return "project is empty"
	}
	return ""
}

// hasDetailForUnlistedOption reports whether a detail names an option that
// equals none of options exactly.
func hasDetailForUnlistedOption(details []board.Detail, options []string) bool {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	// A resend returns here, so the owner is not notified again.
	if s.answerResent(w, id) {
		return
	}
	ids := s.board.NextCardIDs(len(req.Asks))
	posted := board.Posted{Mark: board.PostedMarkOf(id), Project: req.Project, Source: req.Source, Kind: req.Kind, Briefing: req.Briefing}
	for i, a := range req.Asks {
		posted.Asks = append(posted.Asks, board.Ask{ID: ids[i], Question: a.Question, Options: a.Options,
			Recommendation: a.Recommendation, Why: a.Why, Details: a.Details})
	}
	line, err := s.record(req.Session, board.ActionPosted, posted)
	if err != nil {
		s.writeFailure(w, err)
		return
	}
	s.writeChangeReply(w, line)
	message, err := askMessage(req.Source, len(req.Asks), req.Asks[0].Question)
	if err != nil {
		fmt.Fprintf(s.stderr, "cannot notify of the asks of session %s: %v\n", req.Session, err)
		return
	}
	// The sends outlive the request.
	s.notify(r.Context(), req.Session, message, s.notifiable())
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
	s.applyChange(w, page, board.ActionAnswered, board.Answered{Mark: mark, Card: r.PathValue("id"), Answer: req.Answer})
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
	s.applyChange(w, page, board.ActionLater, board.Later{Mark: mark, Card: r.PathValue("id")})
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
	s.applyChange(w, page, board.ActionUndone, board.Undone{Mark: mark, Card: cmp.Or(req.Card, last)})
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
	s.applyChange(w, page, board.ActionSent, board.Sent{Mark: mark, Session: r.PathValue("session"), Batch: s.board.NextBatchID()})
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
	s.applyChange(w, r.PathValue("session"), board.ActionWithdrawn, board.Withdrawn{Mark: board.MarkOf(id), Cards: req.Cards})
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
		s.writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"batch": batch.ID, "text": batch.Text})
}

// pageChange reads who sent a change from the page and its mark. It answers,
// and returns false, on a bad header or a change id already logged, so a resend
// gets the first reply whatever its body holds.
func (s *server) pageChange(w http.ResponseWriter, r *http.Request) (string, board.Mark, bool) {
	page, ok := pageID(w, r)
	if !ok {
		return "", board.Mark{}, false
	}
	id, ok := changeID(w, r)
	if !ok {
		return "", board.Mark{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, id) {
		return "", board.Mark{}, false
	}
	return page, board.MarkOf(id), true
}

// answerResent answers a change id already logged and reports whether it did.
// The caller holds s.mu, and keeps holding it to log a new change.
func (s *server) answerResent(w http.ResponseWriter, id string) bool {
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
	var d struct {
		Card  string   `json:"card"`
		Cards []string `json:"cards"`
		Batch string   `json:"batch"`
		ID    string   `json:"id"`
		Asks  []struct {
			ID string `json:"id"`
		} `json:"asks"`
	}
	if err := json.Unmarshal(line.Data, &d); err != nil {
		return nil, fmt.Errorf("cannot read the data of logged line %d: %w", line.Seq, err)
	}
	switch line.Action {
	case board.ActionPosted:
		ids := make([]string, len(d.Asks))
		for i, a := range d.Asks {
			ids[i] = a.ID
		}
		return map[string]any{"ids": ids, "url": url}, nil
	case board.ActionWithdrawn:
		return map[string]any{"withdrawn": d.Cards}, nil
	case board.ActionUndone:
		return map[string]any{"card": d.Card}, nil
	case board.ActionSent:
		return map[string]any{"batch": d.Batch}, nil
	case board.ActionReportFiled:
		return map[string]any{"id": d.ID}, nil
	}
	return map[string]any{}, nil
}

// record checks a request's line and logs it, and refuses one the board takes
// with errStopping once the server is stopping. The caller holds s.mu.
func (s *server) record(session, action string, data any) (log.Line, error) {
	if err := s.checkLine(session, action, data); err != nil {
		return log.Line{}, err
	}
	if s.stopping.Load() {
		return log.Line{}, errStopping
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
// applies it. The caller holds s.mu.
func (s *server) appendLine(session, action string, data any) (log.Line, error) {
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

// writeFailure answers a request that failed with err. A line refused because
// the server is stopping gets no answer, as the stop is about to cut its
// connection.
func (s *server) writeFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, errStopping) {
		// A write deadline long past lets nothing out, and the connection is
		// closed. A writer that takes no deadline is answered as for any
		// failure.
		if cut := http.NewResponseController(w).SetWriteDeadline(time.Unix(1, 0)); cut == nil {
			return
		}
	}
	var refusal *board.Refusal
	if errors.As(err, &refusal) {
		status := map[board.Kind]int{board.Invalid: http.StatusBadRequest, board.NotFound: http.StatusNotFound, board.Conflict: http.StatusConflict}[refusal.Kind]
		writeError(w, status, refusal.Text)
		return
	}
	var public *publicError
	if errors.As(err, &public) {
		fmt.Fprintf(s.stderr, "%s: %v\n", public.text, public.cause)
		writeError(w, http.StatusInternalServerError, public.text)
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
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
	_ = json.NewEncoder(w).Encode(body)
}
