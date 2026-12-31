// The Door's order of steps and what each failure leaves undone, with a made-up
// Told and a made-up log that note into one trace.

package log_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
)

// asked is one step a Door took, with what it was given.
type asked struct {
	Step    string
	Line    log.Line
	Session string
	Kind    string
	Data    any
}

// doorParts are a made-up Told and a made-up log, each able to fail, and the
// gate beside them.
type doorParts struct {
	trace []asked
	// appended is the line Append returns, also beside its error.
	appended                             log.Line
	refusal, gateNo, appendErr, applyErr error
}

func (p *doorParts) Check(line log.Line) error {
	p.trace = append(p.trace, asked{Step: "check", Line: line})
	return p.refusal
}

func (p *doorParts) Apply(line log.Line) error {
	p.trace = append(p.trace, asked{Step: "apply", Line: line})
	return p.applyErr
}

func (p *doorParts) Written(line log.Line) {
	p.trace = append(p.trace, asked{Step: "written", Line: line})
}

func (p *doorParts) Append(session, action string, data any) (log.Line, error) {
	p.trace = append(p.trace, asked{Step: "append", Session: session, Kind: action, Data: data})
	return p.appended, p.appendErr
}

func (p *doorParts) gate() error {
	p.trace = append(p.trace, asked{Step: "gate"})
	return p.gateNo
}

func (p *doorParts) write() (log.Line, error) {
	return log.NewDoor(p, p).Write("s1", "bell.rung", map[string]int{"times": 2}, p.gate)
}

func appendedLine() log.Line {
	return log.Line{Seq: 7, At: time.Date(2026, 3, 10, 8, 0, 0, 0, time.UTC), Session: "s1", Action: "bell.rung", Data: jsontext.Value(`{"times":2}`)}
}

var (
	checkedStep  = asked{Step: "check", Line: log.Line{Session: "s1", Action: "bell.rung", Data: jsontext.Value(`{"times":2}`)}}
	gateStep     = asked{Step: "gate"}
	appendedStep = asked{Step: "append", Session: "s1", Kind: "bell.rung", Data: map[string]int{"times": 2}}
)

func TestDoor_Write_asks_writes_and_only_then_tells_the_line(t *testing.T) {
	applied, written := asked{Step: "apply", Line: appendedLine()}, asked{Step: "written", Line: appendedLine()}
	cases := []struct {
		name  string
		gated bool
		want  []asked
	}{
		{"with a gate, asked after Check", true, []asked{checkedStep, gateStep, appendedStep, applied, written}},
		{"with no gate", false, []asked{checkedStep, appendedStep, applied, written}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := &doorParts{appended: appendedLine()}
			gates := map[bool]func() error{true: p.gate}

			got, err := log.NewDoor(p, p).Write("s1", "bell.rung", map[string]int{"times": 2}, gates[c.gated])

			require.NoError(t, err, "expected Write to write the line")
			require.Equal(t, appendedLine(), got, "expected the line as Append returned it")
			require.Equal(t, c.want, p.trace, "expected the steps of Write")
		})
	}
}

func TestDoor_Write_asks_nothing_about_data_that_does_not_encode(t *testing.T) {
	p := &doorParts{appended: appendedLine()}

	got, err := log.NewDoor(p, p).Write("s1", "bell.rung", make(chan int), p.gate)

	// v2 says "cannot" or "unable to", picked at random in each process.
	require.Regexp(t, `^cannot encode bell\.rung data: json: .+ from Go chan int$`, err, "expected Write to fail on the data")
	var unsupported *json.SemanticError
	require.ErrorAs(t, err, &unsupported, "expected the error of the encoding")
	require.Equal(t, log.Line{}, got, "expected no line")
	require.Empty(t, p.trace, "expected nothing asked and nothing written")
}

func TestDoor_Write_returns_the_refusal_as_it_is_and_writes_nothing(t *testing.T) {
	cases := []struct {
		name   string
		gateNo error
	}{
		{"with the gate open", nil},
		{"over a gate that says no", errors.New("docket is stopping")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			refusal := &log.RefusalError{Kind: log.Conflict, Text: "already rung"}
			p := &doorParts{appended: appendedLine(), refusal: refusal, gateNo: c.gateNo}

			got, err := p.write()

			require.Same(t, refusal, err, "expected the refusal of Check, unwrapped")
			require.Equal(t, log.Line{}, got, "expected no line")
			require.Equal(t, []asked{checkedStep}, p.trace, "expected the gate not asked and nothing written")
		})
	}
}

func TestDoor_Write_returns_the_error_of_the_gate_as_it_is_and_writes_nothing(t *testing.T) {
	no := errors.New("docket is stopping")
	p := &doorParts{appended: appendedLine(), gateNo: no}

	got, err := p.write()

	require.Same(t, no, err, "expected the error of the gate, unwrapped")
	require.Equal(t, log.Line{}, got, "expected no line")
	require.Equal(t, []asked{checkedStep, gateStep}, p.trace, "expected nothing written")
}

func TestDoor_Write_marks_a_failed_write_and_tells_nobody(t *testing.T) {
	full := errors.New("disk full")
	p := &doorParts{appended: appendedLine(), appendErr: full}

	got, err := p.write()

	require.ErrorContains(t, err, "cannot write the log: disk full", "expected Write to fail on the write")
	var failed *log.WriteError
	require.ErrorAs(t, err, &failed, "expected a WriteError")
	require.ErrorIs(t, err, full, "expected the cause")
	require.Equal(t, log.Line{}, got, "expected no line")
	require.Equal(t, []asked{checkedStep, gateStep, appendedStep}, p.trace, "expected nobody told")
}

func TestDoor_Write_does_not_call_Written_when_the_written_line_cannot_be_applied(t *testing.T) {
	cause := errors.New("no such bell")
	p := &doorParts{appended: appendedLine(), applyErr: cause}

	got, err := p.write()

	require.ErrorContains(t, err, "cannot apply logged line 7: no such bell", "expected Write to fail on Apply")
	require.ErrorIs(t, err, cause, "expected the cause")
	var failed *log.WriteError
	require.NotErrorAs(t, err, &failed, "expected no WriteError, as the line is written")
	require.Equal(t, log.Line{}, got, "expected no line")
	require.Equal(t, []asked{checkedStep, gateStep, appendedStep, {Step: "apply", Line: appendedLine()}}, p.trace, "expected no Written")
}

// reader is a Told that reads the log's file as each line is applied, and
// writes one line of its own through its door when the first is written.
type reader struct {
	t    *testing.T
	path string
	door *log.Door
	// onDisk is the file as each Apply found it.
	onDisk []string
	// written are the lines given to Written.
	written []log.Line
}

func (r *reader) Check(log.Line) error { return nil }

func (r *reader) Apply(log.Line) error {
	r.t.Helper()
	raw, err := os.ReadFile(r.path)
	if err != nil {
		r.t.Errorf("expected the log to be read: %v", err)
	}
	r.onDisk = append(r.onDisk, string(raw))
	return nil
}

func (r *reader) Written(line log.Line) {
	r.t.Helper()
	r.written = append(r.written, line)
	if len(r.written) > 1 {
		return
	}
	_, err := r.door.Write("s2", "gong.struck", struct{}{}, nil)
	if err != nil {
		r.t.Errorf("expected a line written from within Written: %v", err)
	}
}

func TestDoor_Write_tells_a_line_that_is_on_disk_and_takes_a_line_from_within_Written(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	l, err := log.Open(path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "setup: open the log")
	r := &reader{t: t, path: path}
	r.door = log.NewDoor(l, r)

	got, err := r.door.Write("s1", "bell.rung", struct{}{}, nil)

	require.NoError(t, err, "expected Write to write the line")
	lines := l.Lines()
	require.Len(t, lines, 2, "expected both lines written")
	require.Equal(t, []any{1, "bell.rung", 2, "gong.struck"}, []any{lines[0].Seq, lines[0].Action, lines[1].Seq, lines[1].Action}, "expected the line from within Written after the first")
	require.Equal(t, lines[0], got, "expected the first line returned")
	require.Equal(t, lines, r.written, "expected each line given to Written")
	require.Len(t, r.onDisk, 2, "expected each line applied")
	require.Contains(t, r.onDisk[0], `"action":"bell.rung"`, "expected the first line on disk as it is applied")
	require.Contains(t, r.onDisk[1], `"action":"gong.struck"`, "expected the second line on disk as it is applied")
}
