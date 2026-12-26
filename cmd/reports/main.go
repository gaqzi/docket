// Command reports lists the reports filed to the docket log, and to the closed
// files beside it, that the owner has not reviewed, each with its text, its
// files and the actions before it, and records the outcome of a review. It tells
// what the page of each report recorded of its connection. It opens the log
// files read-only and writes nothing but a reviewed file, and only under done.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"docket/internal/log"
)

const (
	actionsBefore = 5
	dataLimit     = 200
	reviewedName  = "reviewed"
	unreviewed    = "unreviewed"
)

var beadID = regexp.MustCompile(`^[a-z]+-[a-z0-9]+(\.[0-9]+)*$`)

// entry is one line of the log.
type entry struct {
	Seq     int             `json:"seq"`
	At      string          `json:"at"`
	Session string          `json:"session"`
	Action  string          `json:"action"`
	Data    json.RawMessage `json:"data"`
}

// filed is the data of a report.filed entry that the listing shows.
type filed struct {
	ID    string `json:"id"`
	Build string `json:"build"`
	// PageCommit is empty on a line from before reports named it.
	PageCommit string `json:"pageCommit"`
	Text       string `json:"text"`
}

// report is a filed report with its position in its log file.
type report struct {
	filed

	at    string
	index int
	// reviewHidden is set when an attachment is named like the review record.
	reviewHidden bool
	// connection is read only for the reports the listing shows in full.
	connection connection
}

// logFile is the lines of one log file and the reports filed in it.
type logFile struct {
	entries []entry
	reports []report
}

// usageError is a mistake in the command line, which exits with status 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

func main() {
	err := run(os.Args[1:], os.Stdout, os.Stderr)
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, err)
	if _, ok := errors.AsType[usageError](err); ok {
		os.Exit(2)
	}
	os.Exit(1)
}

// run executes one command line, writing the listing to stdout. For -h or
// -help it writes the flag usage to stderr and returns nil. It returns a
// usageError for a mistake in the command line and any other error when the
// request is refused or the listing cannot be written.
func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("reports", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	logPath := flags.String("log", defaultLogPath(), "the docket log to read")
	all := flags.Bool("all", false, "list every report with its outcome, one line each")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			flags.SetOutput(stderr)
			flags.Usage()
			return nil
		}
		return usageError{msg: err.Error()}
	}
	rest := flags.Args()
	switch {
	case len(rest) == 0:
		return listing(*logPath, *all, stdout)
	case rest[0] == "done" && len(rest) == 3:
		return done(*logPath, rest[1], rest[2])
	default:
		return usageError{msg: "usage: reports [--log FILE] [--all] | reports [--log FILE] done ID OUTCOME"}
	}
}

// escape returns s quoted when it holds a control character or a line or
// paragraph separator, so that it cannot forge a line or drive the terminal,
// and s unchanged otherwise.
func escape(s string) string {
	for _, c := range s {
		if unicode.IsControl(c) || unicode.In(c, unicode.Zl, unicode.Zp) {
			return strconv.Quote(s)
		}
	}
	return s
}

// listing writes the reports of every log file, in the order they were filed:
// those not reviewed, each with the actions before it in its own file, or with
// all one line for every report.
func listing(logPath string, all bool, stdout io.Writer) error {
	files, err := readLogs(logPath)
	if err != nil {
		return err
	}
	absLog, err := filepath.Abs(logPath)
	if err != nil {
		return fmt.Errorf("resolve log path %q: %w", logPath, err)
	}
	folder := reportsFolder(absLog)
	for _, file := range files {
		for _, r := range file.reports {
			if err := list(stdout, folder, r, file.entries, all); err != nil {
				return err
			}
		}
	}
	return nil
}

// list writes the listing of one report of the file with the entries: its
// summary line with all, and otherwise its block, or nothing once reviewed. It
// returns an error when the report cannot be read or the listing not written.
func list(stdout io.Writer, folder string, r report, entries []entry, all bool) error {
	outcome, err := readOutcome(folder, r)
	if err != nil {
		return err
	}
	if all {
		if _, err := fmt.Fprintln(stdout, summaryLine(r, outcome)); err != nil {
			return fmt.Errorf("cannot write the listing: %w", err)
		}
		return nil
	}
	if outcome != unreviewed {
		return nil
	}
	files, err := listFiles(folder, r)
	if err != nil {
		return err
	}
	r.connection = readConnection(folder, r.ID)
	if _, err := fmt.Fprint(stdout, block(r, files, entries)); err != nil {
		return fmt.Errorf("cannot write the listing: %w", err)
	}
	return nil
}

// done records the outcome of the report with the id, filed in any log file.
func done(logPath, id, outcome string) error {
	if err := checkOutcome(outcome); err != nil {
		return err
	}
	files, err := readLogs(logPath)
	if err != nil {
		return err
	}
	var reports []report
	for _, file := range files {
		reports = append(reports, file.reports...)
	}
	if !slices.ContainsFunc(reports, func(r report) bool { return r.ID == id }) {
		return fmt.Errorf("no report %s", id)
	}
	absLog, err := filepath.Abs(logPath)
	if err != nil {
		return fmt.Errorf("resolve log path %q: %w", logPath, err)
	}
	folder := reportsFolder(absLog)
	target := reportWithID(reports, id)
	if hidesReview(target) {
		return fmt.Errorf("%s has an attachment named %s, which hides its review record", id, reviewedName)
	}
	current, err := readOutcome(folder, target)
	if err != nil {
		return err
	}
	if current != unreviewed {
		return fmt.Errorf("%s is already reviewed: %s", id, escape(current))
	}
	return writeOutcome(folder, id, outcome)
}

// checkOutcome refuses an outcome that is neither a bead id nor dropped: why.
func checkOutcome(outcome string) error {
	if why, ok := strings.CutPrefix(outcome, "dropped:"); ok {
		if strings.TrimSpace(why) == "" {
			return errors.New("dropped needs a why")
		}
		return nil
	}
	if !beadID.MatchString(outcome) {
		return fmt.Errorf("an outcome is a bead id or dropped: why, got %q", outcome)
	}
	return nil
}

// reportWithID returns the first report with the id, which the caller knows exists.
func reportWithID(reports []report, id string) report {
	for _, r := range reports {
		if r.ID == id {
			return r
		}
	}
	return report{}
}

// hidesReview reports whether an attachment of r is named like the review record.
func hidesReview(r report) bool {
	return r.reviewHidden
}

// summaryLine is the --all line of a report: id, time, outcome, first line of text.
func summaryLine(r report, outcome string) string {
	return fmt.Sprintf("%s %s %s %s", escape(r.ID), escape(r.at), escape(outcome), escape(firstLine(r.Text)))
}

// pageCommitLine says which commit the page of a report was filed from, and how
// it compares with the server's where both are known.
func pageCommitLine(server, page string) string {
	switch {
	case page == "" || page == "unknown":
		return "page commit: unknown"
	case server == "unknown":
		return "page commit: " + escape(page)
	case page == server:
		return "page commit: " + escape(page) + " (same as the server's)"
	}
	return "page commit: " + escape(page) + " (differs from the server's " + escape(server) + ")"
}

// block is the listing of one report: a header with the first line of its
// text, the rest of the text, its page's commit, its connection, its files and
// the actions before it.
func block(r report, files []string, entries []entry) string {
	var b strings.Builder
	first, rest, _ := strings.Cut(r.Text, "\n")
	fmt.Fprintf(&b, "%s %s %s %s\n", escape(r.ID), escape(r.at), escape(r.Build), escape(first))
	for line := range strings.Lines(rest) {
		fmt.Fprintf(&b, "  %s\n", escape(strings.TrimRight(line, "\n")))
	}
	fmt.Fprintln(&b, pageCommitLine(r.Build, r.PageCommit))
	b.WriteString(connectionLines(r.connection))
	if len(files) > 0 {
		b.WriteString("files:\n")
		for _, f := range files {
			fmt.Fprintf(&b, "  %s\n", escape(f))
		}
	}
	b.WriteString("actions before it:\n")
	for _, e := range entries[max(0, r.index-actionsBefore):r.index] {
		fmt.Fprintf(&b, "  %s\n", actionLine(e))
	}
	return b.String()
}

// actionLine is "<seq> <at> <action> <session> <data>", the data of a report.filed
// line without the page snapshot, cut to dataLimit bytes. The data of the line
// that holds the private key is left out, and of a line about a device only the
// host is shown.
func actionLine(e entry) string {
	data := compactData(e)
	return fmt.Sprintf("%d %s %s %s %s", e.Seq, escape(e.At), escape(e.Action), escape(e.Session), escape(cut(data, dataLimit)))
}

// compactData is the entry's data as compact JSON, and, for a
// report.filed entry, without the page snapshot. Data that is
// not an object is returned compacted as it is. The data of a
// notifications.keys entry is replaced by a note, and that of a
// notifications.on, notifications.off or notifications.forgotten entry by a
// note of its host.
func compactData(e entry) string {
	switch e.Action {
	case "notifications.keys":
		return "(keys left out)"
	case "notifications.on", "notifications.off", "notifications.forgotten":
		return hostOnly(e.Data)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, e.Data); err != nil {
		return string(e.Data)
	}
	if e.Action != "report.filed" {
		return compact.String()
	}
	kept, err := withoutSnapshot(compact.Bytes())
	if err != nil {
		return compact.String()
	}
	return kept
}

// hostOnly is a note of the host in the data of an entry about a device, or,
// when it has no readable host, that the device is left out.
func hostOnly(data json.RawMessage) string {
	var device struct {
		Host string `json:"host"`
	}
	if err := json.Unmarshal(data, &device); err != nil || device.Host == "" {
		return "(device left out)"
	}
	return "(host " + device.Host + ")"
}

// withoutSnapshot rebuilds a JSON object without the page snapshot keys (model,
// messages, scroll), keeping the other keys in the order they had.
func withoutSnapshot(object []byte) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(object))
	if _, err := dec.Token(); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteByte('{')
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return "", err
		}
		key, ok := keyToken.(string)
		if !ok {
			return "", fmt.Errorf("expected a key, got %v", keyToken)
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return "", err
		}
		if key == "model" || key == "messages" || key == "scroll" {
			continue
		}
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		quoted, err := json.Marshal(key)
		if err != nil {
			return "", err
		}
		b.Write(quoted)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	return b.String(), nil
}

// cut shortens s to at most limit bytes without splitting a character.
func cut(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	end := limit
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

// reportsIn returns the report.filed entries in log order.
func reportsIn(entries []entry) ([]report, error) {
	var reports []report
	for i, e := range entries {
		if e.Action != "report.filed" {
			continue
		}
		var f struct {
			filed

			Attachments []string `json:"attachments"`
		}
		if err := json.Unmarshal(e.Data, &f); err != nil {
			return nil, fmt.Errorf("report.filed on line %d: %w", i+1, err)
		}
		reports = append(reports, report{filed: f.filed, at: e.At, index: i, reviewHidden: slices.Contains(f.Attachments, reviewedName)})
	}
	return reports, nil
}

// readLogs reads the closed files beside the log and then the log, and returns
// them in that order. A closed file that is gone once listed, as one docket
// deleted meanwhile, is left out. It reads the log before it lists the closed
// files, so that a new file started meanwhile can list a report twice but never
// leaves one out.
func readLogs(logPath string) ([]logFile, error) {
	current, err := readLogFile(logPath)
	if err != nil {
		return nil, err
	}
	paths, err := log.ClosedFiles(logPath)
	if err != nil {
		return nil, err
	}
	files := make([]logFile, 0, len(paths)+1)
	for _, path := range paths {
		closed, err := readLogFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		files = append(files, closed)
	}
	return append(files, current), nil
}

// readLogFile reads one log file and picks out its reports.
func readLogFile(path string) (logFile, error) {
	entries, err := readLog(path)
	if err != nil {
		return logFile{}, err
	}
	reports, err := reportsIn(entries)
	if err != nil {
		return logFile{}, fmt.Errorf("read log %s: %w", path, err)
	}
	return logFile{entries: entries, reports: reports}, nil
}

// readLog reads every line of one log file, opening it read-only.
func readLog(path string) ([]entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}
	defer func() { _ = f.Close() }()
	var entries []entry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 64<<20)
	for line := 1; scanner.Scan(); line++ {
		if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
			continue
		}
		var e entry
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("read log %s line %d: %w", path, line, err)
		}
		entries = append(entries, e)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read log %s: %w", path, err)
	}
	return entries, nil
}

// reportsFolder is the folder of the reports, beside the log.
func reportsFolder(absLog string) string {
	return filepath.Join(filepath.Dir(absLog), "reports")
}

// readOutcome returns the content of the report's reviewed file, or
// unreviewed when it has none or when the file is an attachment.
func readOutcome(folder string, r report) (string, error) {
	id := r.ID
	if hidesReview(r) {
		return unreviewed, nil
	}
	content, err := os.ReadFile(filepath.Join(folder, id, reviewedName))
	if errors.Is(err, fs.ErrNotExist) {
		return unreviewed, nil
	}
	if err != nil {
		return "", fmt.Errorf("read outcome of report %s: %w", id, err)
	}
	return strings.TrimRight(string(content), "\n"), nil
}

func writeOutcome(folder, id, outcome string) error {
	path := filepath.Join(folder, id, reviewedName)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if _, err := fmt.Fprintln(f, outcome); err != nil {
		_ = f.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

// listFiles returns the absolute paths of the files in the report's folder,
// leaving out the reviewed file unless it is an attachment.
func listFiles(folder string, r report) ([]string, error) {
	id := r.ID
	dir := filepath.Join(folder, id)
	items, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list files of report %s: %w", id, err)
	}
	var files []string
	for _, item := range items {
		if item.Name() != reviewedName || hidesReview(r) {
			files = append(files, filepath.Join(dir, item.Name()))
		}
	}
	return files, nil
}

// defaultLogPath is the log the server reads by default.
func defaultLogPath() string {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "log.jsonl"
		}
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "docket", "log.jsonl")
}
