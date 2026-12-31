// The order of the Keeper's calls for a line, and what a state file that cannot
// be written or a new log file that cannot start leaves. Lines go through a
// log.Door over a real log, and the trace holds the writes and the callbacks.

package projection_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logjson"

	"github.com/stretchr/testify/require"
)

var (
	sameDay = time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	nextDay = time.Date(2026, 3, 11, 8, 0, 0, 0, time.UTC)
)

// tracedFolder notes each write of a state file, with the seq it holds, and each
// start it keeps. While broken is set no file is written.
type tracedFolder struct {
	projection.Folder

	t      *testing.T
	trace  *[]string
	broken *error
}

func (f tracedFolder) Write(name string, text []byte) error {
	f.t.Helper()
	var file struct {
		Seq int `json:"seq"`
	}
	if err := json.Unmarshal(text, &file, logjson.Reading); err != nil {
		f.t.Errorf("expected a state file of %s: %v", name, err)
	}
	*f.trace = append(*f.trace, fmt.Sprintf("write %s@%d", name, file.Seq))
	if *f.broken != nil {
		return *f.broken
	}
	return f.Folder.Write(name, text)
}

func (f tracedFolder) KeepStart(seq int) error {
	*f.trace = append(*f.trace, fmt.Sprintf("keep start %d", seq))
	return f.Folder.KeepStart(seq)
}

// keeping is a Keeper over a log of one line of 2026-03-10, whose state files
// are written, and all that it calls.
type keeping struct {
	dir    string
	log    *log.Log
	keeper *projection.Keeper[*kept]
	door   *log.Door

	trace []string
	// broken fails each write of a state file.
	broken error
	// now is what Now says first; each later call says an hour more.
	now   time.Time
	asked int
	// applied are the things given to Applied.
	applied             []*kept
	unsaved, notStarted []error
	// onStarted is what Started does.
	onStarted func(last log.Line, now time.Time)
}

func startKeeping(t *testing.T, now time.Time) *keeping {
	t.Helper()
	k := &keeping{dir: t.TempDir(), now: now, onStarted: func(log.Line, time.Time) {}}
	from, folder := openLogIn(t, k.dir, map[string]string{current: entry(1, rung)})
	things, _, err := projection.Start(from, folder, freshKept)
	require.NoError(t, err, "setup: start on the log")
	traced := tracedFolder{Folder: folder, t: t, trace: &k.trace, broken: &k.broken}
	files := newFiles(from, folder)
	files.State, files.Saver = traced, projection.NewSaver(traced)
	k.log = from
	k.keeper = &projection.Keeper[*kept]{
		Kept:  things,
		Files: files,
		Now: func() time.Time {
			k.asked++
			return k.now.Add(time.Duration(k.asked-1) * time.Hour)
		},
		Applied: func(things *kept) {
			k.applied = append(k.applied, things)
			k.trace = append(k.trace, fmt.Sprintf("applied %v", things.applied))
		},
		Unsaved:    func(err error) { k.unsaved = append(k.unsaved, err) },
		NotStarted: func(err error) { k.notStarted = append(k.notStarted, err) },
		Started: func(last log.Line, now time.Time) {
			k.trace = append(k.trace, "started")
			k.onStarted(last, now)
		},
	}
	k.door = log.NewDoor(from, k.keeper)
	k.keeper.Save()
	k.trace = nil
	return k
}

// write writes a line of the kind through the door.
func (k *keeping) write(t *testing.T, kind string) log.Line {
	t.Helper()
	line, err := k.door.Write("s1", kind, struct{}{}, nil)
	require.NoError(t, err, "expected the line %s to be written", kind)
	return line
}

func seqsIn(lines []log.Line) []int {
	seqs := []int{}
	for _, l := range lines {
		seqs = append(seqs, l.Seq)
	}
	return seqs
}

func TestKeeper_Check_asks_the_set_and_changes_nothing(t *testing.T) {
	things := freshKept()
	keeper := &projection.Keeper[*kept]{Kept: things}

	taken := keeper.Check(log.Line{Action: rung, Data: jsontext.Value(`{}`)})
	refused := keeper.Check(log.Line{Action: "drum.beaten", Data: jsontext.Value(`{}`)})

	require.NoError(t, taken, "expected a known kind to be taken")
	var refusal *log.RefusalError
	require.ErrorAs(t, refused, &refusal, "expected an unknown kind to be refused")
	require.Equal(t, known{}, knownOf(things), "expected Check to change nothing")
}

func TestKeeper_Apply_is_that_of_the_things_not_of_their_set(t *testing.T) {
	things := freshKept()
	keeper := &projection.Keeper[*kept]{Kept: things}

	err := keeper.Apply(line())

	require.NoError(t, err, "expected the line to be applied")
	require.Equal(t, known{Bell: []int{5}, Applied: []int{5}}, knownOf(things), "expected the line told by the things' Apply")
}

func TestKeeper_Written_tells_Applied_then_saves_when_no_new_file_is_due(t *testing.T) {
	k := startKeeping(t, sameDay)
	things := k.keeper.Kept

	k.write(t, rung)

	require.Equal(t, []string{"applied [1 2]", "write bell@2"}, k.trace, "expected the calls for the line")
	require.Len(t, k.applied, 1, "expected Applied once")
	require.Same(t, things, k.applied[0], "expected Applied to get the things")
}

func textOf(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	require.NoError(t, err, "expected %s to be read", path)
	return string(text)
}

// startSeen is what Started finds as it is called.
type startSeen struct {
	Last       log.Line
	Now        time.Time
	Keeper     *kept
	Bell, Gong string
}

func TestKeeper_Written_goes_on_in_a_new_file_with_new_things(t *testing.T) {
	k := startKeeping(t, nextDay)
	old := k.keeper.Kept
	var seen []startSeen
	k.onStarted = func(last log.Line, now time.Time) {
		seen = append(seen, startSeen{last, now, k.keeper.Kept,
			textOf(t, filepath.Join(k.dir, bellNow)), textOf(t, filepath.Join(k.dir, gongNow))})
	}

	got := k.write(t, rung)

	require.Equal(t, []string{
		"applied [1 2]", "write bell@2",
		"write bell@2", "write gong@0", "keep start 3",
		"applied [3]", "write bell@3", "write gong@3", "started",
	}, k.trace, "expected the calls for a line that ends a file")
	require.Len(t, k.applied, 2, "expected Applied for the old things and the new")
	require.Same(t, old, k.applied[0], "expected Applied to get the old things first")
	require.NotSame(t, old, k.applied[1], "expected Applied to get new things after")
	require.Equal(t, known{Bell: []int{1, 2}, Applied: []int{1, 2}}, knownOf(old), "expected the old things left at the old file's end")
	require.Equal(t, []startSeen{{
		Last:   got,
		Now:    nextDay,
		Keeper: k.applied[1],
		Bell:   stateFile(3, "[1,2]") + "\n",
		Gong:   stateFile(3, "null") + "\n",
	}}, seen, "expected Started to find the new things kept and saved")
	require.Same(t, k.applied[1], seen[0].Keeper, "expected the very things last given to Applied")
	require.Equal(t, 1, k.asked, "expected the time asked once")
	require.Equal(t, []log.Line{{Seq: 3, At: nextDay, Action: log.ActionOpened, Data: jsontext.Value(`{}`)}}, k.log.Lines(), "expected the new file dated as Started was told")
}

func TestKeeper_Written_keeps_the_line_and_writes_the_state_file_after_the_next_when_it_cannot(t *testing.T) {
	k := startKeeping(t, sameDay)
	full := errors.New("the disk is full")
	k.broken = full

	k.write(t, rung)
	unsaved, lines, applied := k.unsaved, seqsIn(k.log.Lines()), k.keeper.Kept.applied
	k.broken = nil
	k.write(t, struck)

	require.Len(t, unsaved, 1, "expected Unsaved told once")
	require.ErrorIs(t, unsaved[0], full, "expected Unsaved told why")
	require.Equal(t, []int{1, 2}, lines, "expected the line kept in the log")
	require.Equal(t, []int{1, 2}, applied, "expected the line applied")
	require.Len(t, k.unsaved, 1, "expected nothing more once the disk works")
	require.Equal(t, stateFile(2, "[1,2]")+"\n", textOf(t, filepath.Join(k.dir, bellNow)), "expected bell.json written after the next line")
}

func TestKeeper_Written_still_tries_a_new_file_when_the_state_files_cannot_be_written(t *testing.T) {
	k := startKeeping(t, nextDay)
	full := errors.New("the disk is full")
	k.broken = full

	k.write(t, rung)

	require.Len(t, k.unsaved, 1, "expected Unsaved told once")
	require.ErrorIs(t, k.unsaved[0], full, "expected Unsaved told why")
	require.Len(t, k.notStarted, 1, "expected a new file tried")
	require.ErrorIs(t, k.notStarted[0], full, "expected NotStarted told why")
	require.Equal(t, []int{1, 2}, seqsIn(k.log.Lines()), "expected the log to go on in the current file")
}

func TestKeeper_Written_goes_on_with_the_old_things_when_a_new_file_cannot_start_and_tries_again(t *testing.T) {
	k := startKeeping(t, nextDay)
	old := k.keeper.Kept
	var lasts []log.Line
	k.onStarted = func(last log.Line, _ time.Time) { lasts = append(lasts, last) }
	// A folder that is not empty is where the new file is written.
	inTheWay := filepath.Join(k.dir, current+".new")
	require.NoError(t, os.MkdirAll(filepath.Join(inTheWay, "in the way"), 0o700), "setup: block the new file")

	k.write(t, rung)
	notStarted, kept, applied, started, lines := len(k.notStarted), k.keeper.Kept, len(k.applied), len(lasts), seqsIn(k.log.Lines())
	require.NoError(t, os.RemoveAll(inTheWay), "setup: clear the way")
	next := k.write(t, struck)

	require.Equal(t, 1, notStarted, "expected NotStarted told")
	require.Same(t, old, kept, "expected the old things kept")
	require.Equal(t, 1, applied, "expected Applied once")
	require.Equal(t, 0, started, "expected Started not called")
	require.Equal(t, []int{1, 2}, lines, "expected the line kept in the current file")
	require.Len(t, k.notStarted, 1, "expected the next try to succeed")
	require.Equal(t, []log.Line{next}, lasts, "expected Started after the next line")
	require.Equal(t, []int{4}, seqsIn(k.log.Lines()), "expected a new file")
}

func TestKeeper_Written_takes_a_line_from_within_Started_into_the_new_file(t *testing.T) {
	k := startKeeping(t, nextDay)
	k.onStarted = func(log.Line, time.Time) {
		k.write(t, struck)
		k.trace = append(k.trace, "end of Started")
	}

	got := k.write(t, rung)

	require.Equal(t, []string{
		"applied [1 2]", "write bell@2",
		"write bell@2", "write gong@0", "keep start 3",
		"applied [3]", "write bell@3", "write gong@3", "started",
		"applied [3 4]", "write gong@4", "end of Started",
	}, k.trace, "expected the calls of the line inside those of the start")
	require.Equal(t, 2, got.Seq, "expected the line that ended the old file")
	require.Equal(t, []int{3, 4}, seqsIn(k.log.Lines()), "expected the line in the new file, and no second file")
	require.Equal(t, known{Gong: []int{4}, Applied: []int{3, 4}, Bell: []int{1, 2}}, knownOf(k.keeper.Kept), "expected the new things told the line")
}

func TestKeeper_Written_without_state_files_is_Applied_alone(t *testing.T) {
	k := startKeeping(t, nextDay.AddDate(0, 0, 1))
	k.keeper.Files = &projection.Files[*kept]{Log: k.log, Saver: projection.NewSaver(nil), Zone: time.UTC, Fresh: freshKept}

	k.write(t, rung)

	require.Equal(t, []string{"applied [1 2]"}, k.trace, "expected Applied alone")
	require.Equal(t, []int{1, 2}, seqsIn(k.log.Lines()), "expected no new file")
	require.Empty(t, k.notStarted, "expected no try at a new file")
}

func TestKeeper_Save_only_saves_though_a_new_file_is_due(t *testing.T) {
	full := errors.New("the disk is full")
	cases := []struct {
		name    string
		broken  error
		unsaved int
	}{
		{"with a disk that works", nil, 0},
		{"with a failure told to Unsaved", full, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			k := startKeeping(t, nextDay)
			k.keeper.Files.Saver.Forget()
			k.broken = c.broken

			k.keeper.Save()

			require.Equal(t, []string{"write bell@1", "write gong@0"}, k.trace, "expected the files written and nothing else")
			require.Len(t, k.unsaved, c.unsaved, "expected the calls of Unsaved")
			require.ErrorIs(t, errors.Join(k.unsaved...), c.broken, "expected Unsaved told why")
			require.Equal(t, []int{1}, seqsIn(k.log.Lines()), "expected no new file")
		})
	}
}
