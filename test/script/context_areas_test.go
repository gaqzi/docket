// Black-box tests of what script/context prints of an area: the real
// script/context, script/local/context.py, areas file, rules files and the
// page's modules and style files, copied into a temporary repo, with a
// stand-in bd on PATH that answers `bd export` with the records of the test.
// The scenarios of dk-raw9.9 are here, with the acceptance bullets and the
// rules of its design that need the printed output, because the module has no
// tests of its own. That the areas file agrees with the repo is in
// areas_file_test.go.

package script_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	beadID    = "dk-1"
	areasFile = ".beads/workflow-project-areas.json"

	noServerFolder = "  On the server it has no folder of its own."
	whichSide      = "  Which side does it change? Label it ui, server, session-mod or harness too: their decisions are printed only then."
	doesNotFit     = "━━ When something does not fit\n\n" +
		"  A thing that no area has a place for, or no word for, is a find, and worth as" +
		" much as the change you came for. Do not bend it to the nearest word, and do not" +
		" go on moving code around it. Put it to the owner: the thing, the word you" +
		" suggest with one sentence, the area that would own it, and the nearest word" +
		" there is. Go on with what does not depend on the answer. Name each find in the" +
		" bead's closing comment.\n"
)

// contextRepo is a temporary repo holding what script/context reads, and the
// folder of the stand-in bd.
func contextRepo(t *testing.T) (root, bin string) {
	t.Helper()
	root = t.TempDir()
	bin = t.TempDir()
	for _, rel := range []string{"script/context", "script/local/context.py", areasFile} {
		writeFile(t, filepath.Join(root, rel), realFile(t, "../../"+rel), "setup: copy %s", rel)
	}
	for _, rel := range []string{".claude/rules", "web/src", "web/style", "web/tests"} {
		require.NoError(t, os.CopyFS(filepath.Join(root, rel), os.DirFS("../../"+rel)), "setup: copy %s", rel)
	}
	writeFile(t, filepath.Join(bin, "bd"), "#!/bin/sh\n[ \"$*\" = export ] || exit 3\nexec cat \"${0%/*}/records\"\n", "setup: write the stand-in bd")
	return root, bin
}

// giveBead makes the bead with these labels the one record bd exports.
func giveBead(t *testing.T, bin string, labels ...string) {
	t.Helper()
	record, err := json.Marshal(map[string]any{"id": beadID, "title": "A bead", "status": "open", "labels": labels}, json.FormatNilSliceAsNull(true))
	require.NoError(t, err, "setup: encode the bead")
	require.NoError(t, os.WriteFile(filepath.Join(bin, "records"), append(record, '\n'), 0o644), "setup: write the bead")
}

type contextRun struct {
	code           int
	stdout, stderr string
}

func runContext(t *testing.T, root, bin string, args ...string) contextRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, filepath.Join(root, "script", "context"), args...)
	cmd.Env = prependPath(cleanEnv(), bin)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()

	code := 0
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exitErr.ExitCode()
	} else {
		require.NoError(t, err, "expected script/context %v to run", args)
	}
	return contextRun{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// printed is the output of a run that must succeed without a word on stderr.
func printed(t *testing.T, root, bin string, args ...string) string {
	t.Helper()
	got := runContext(t, root, bin, args...)
	require.Equal(t, contextRun{stdout: got.stdout}, got, "expected script/context %v to succeed", args)
	return got.stdout
}

func headings(out string) []string {
	var found []string
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "━━ ") {
			found = append(found, strings.TrimRight(line, " "))
		}
	}
	return found
}

// sectionOf is the lines from the heading to the next one, without the blank
// lines at its end; nil when the output has no such heading.
func sectionOf(out, heading string) []string {
	var found []string
	in := false
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "━━ ") {
			in = line == heading
		}
		if in {
			found = append(found, line)
		}
	}
	for len(found) > 0 && found[len(found)-1] == "" {
		found = found[:len(found)-1]
	}
	return found
}

// fromTo is the lines from the first that starts with prefix to the next blank
// one.
func fromTo(lines []string, prefix string) []string {
	start := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) })
	if start < 0 {
		return nil
	}
	rest := lines[start:]
	if end := slices.Index(rest, ""); end >= 0 {
		return rest[:end]
	}
	return rest
}

func endOf(out, heading string) string {
	_, after, found := strings.Cut(out, "\n"+heading+"\n")
	if !found {
		return ""
	}
	return heading + "\n" + after
}

func TestContext_a_bead_about_threads_that_changes_the_page_is_told_of_both(t *testing.T) {
	t.Parallel()
	root, bin := contextRepo(t)
	giveBead(t, bin, "area:threads", "area:ui")

	out := printed(t, root, bin, beadID)

	require.Equal(t, []string{
		"━━ Dependencies",
		"━━ Decisions for: threads ui",
		"━━ Rules: browser-tests",
		"━━ Rules: changing-the-page",
		"━━ Area: threads",
		"━━ Side: ui",
		"━━ When something does not fit",
	}, headings(out), "expected the rules of the page, the area and the side")
	require.Equal(t, []string{
		"━━ Area: threads",
		"",
		"  What sessions ask you, and what you answer.",
		"",
		"  Belongs here: what a thread shows, takes and gives back, and the order threads stand in.",
		"  Does not:",
		"  - what is true of a session without a thread, such as its name, its start or a message to it: sessions",
		"  - how a text or a key is drawn anywhere: kit",
		"  - how an answer is kept until docket has it: state",
		"",
		"  Folders: web/src/Threads/, web/tests/Threads/, web/style/Threads/, e2e/threads/, internal/thread/",
		"",
		"  Words it owns:",
		"  - thread: a matter a session opens with you: its ask and your answer; what comes back about it is a new thread, which quotes this one",
		"  - ask: the question a thread needs you to settle, with its options",
		"  - briefing: what a session says over the asks of one call: where the work stands and what waits on the answers",
		"  - stop: one thing the keys can go to",
		"  - active: where the owner is, on one thread or one briefing. The page marks it, and the keys act on it",
		"  - stack: one session's threads, under their project",
		"  - topic: the larger piece of work a thread's source is part of, such as its epic; the sources of one topic stand together under its heading",
		"  - park: to put a thread aside, to answer or leave later; the log says \"later\"",
		"  - as seen: a thread with the status and answers a page showed; one already sent or withdrawn keeps its own answer",
		"  - last change: the latest pick or park that can still be undone, what an undo naming no thread takes back",
		"",
		"  Words it borrows:",
		"  - session (sessions): one Claude Code session, whether it runs or has ended",
		"  - prompt (sessions): what a session is given next: its first prompt, your answers, or a message",
		"  - project (state): one folder of code, with its sessions and beads",
		"  - change (state): one thing you did, or a session sent, until docket has taken or refused it; docket takes it once, however often it is sent",
		"  - log line (state): one thing that happened, written down before docket changes what it holds, and never rewritten",
		"",
		"  On the page it may use: sessions, connection, state, kit. What it needs of any other area it asks for as an effect.",
		"  Its modules, one line each: script/context --area threads,ui",
	}, sectionOf(out, "━━ Area: threads"), "expected the whole of the area, without the server's line or modules")
	require.Equal(t, []string{
		"━━ Side: ui",
		"",
		"  The page: what you see and do, and its browser tests.",
		"  Folders: web/, e2e/",
	}, sectionOf(out, "━━ Side: ui"), "expected the side's sentence and folders")
	require.Equal(t, doesNotFit, endOf(out, "━━ When something does not fit"), "expected the output to end with what to do about a find")
}

// sessionsFolders gives the copy's areas file these folders of sessions under
// internal/, and no other. The encoder sorts the areas, so a test that uses it
// cannot show the order of the file.
func sessionsFolders(t *testing.T, root string, internal ...string) {
	t.Helper()
	path := filepath.Join(root, areasFile)
	var file map[string]map[string]map[string]any
	require.NoError(t, json.Unmarshal([]byte(realFile(t, path)), &file), "setup: read the areas file")
	sessions := file["areas"]["sessions"]
	dirs, ok := sessions["dirs"].([]any)
	require.True(t, ok, "setup: expected sessions to have folders")
	dirs = slices.DeleteFunc(dirs, func(d any) bool {
		s, isString := d.(string)
		return isString && strings.HasPrefix(s, "internal/")
	})
	for _, d := range internal {
		dirs = append(dirs, d)
	}
	sessions["dirs"] = dirs
	changed, err := json.Marshal(file, json.Deterministic(true))
	require.NoError(t, err, "setup: encode the areas file")
	require.NoError(t, os.WriteFile(path, changed, 0o644), "setup: write the areas file")
}

func TestContext_a_bead_about_sessions_that_changes_only_the_server_is_not_told_of_the_page(t *testing.T) {
	t.Parallel()
	root, bin := contextRepo(t)
	sessionsFolders(t, root)
	giveBead(t, bin, "area:sessions", "area:server")

	out := printed(t, root, bin, beadID)

	require.Equal(t, []string{
		"━━ Dependencies",
		"━━ Decisions for: server sessions",
		"━━ Area: sessions",
		"━━ Side: server",
		"━━ When something does not fit",
	}, headings(out), "expected no rules of the page and no side but the server")
	area := sectionOf(out, "━━ Area: sessions")
	require.Contains(t, strings.Join(area, "\n"), "\n  - landing: ", "expected a word sessions owns")
	require.Equal(t, []string{
		"  Folders: web/src/Sessions/, web/tests/Sessions/, web/style/Sessions/, e2e/sessions/",
		noServerFolder,
	}, fromTo(area, "  Folders: "), "expected its folders, then the line that says it has none on the server")
	require.Contains(t, area, "  Its modules, one line each: script/context --area sessions,ui", "expected the command for the modules whatever the sides")
	require.Equal(t, []string{
		"━━ Side: server",
		"",
		"  The program that keeps docket's record and acts for you: it runs bd, git and rex, and answers the page and the sessions.",
		"  Folders: internal/, cmd/docket/",
		"  What each package is for: docs/packages.md",
	}, sectionOf(out, "━━ Side: server"), "expected the side's sentence, folders and where its packages are told")
}

func TestContext_a_subject_with_a_folder_under_internal_lists_it_instead_of_the_server_line(t *testing.T) {
	t.Parallel()
	root, bin := contextRepo(t)
	sessionsFolders(t, root, "internal/sessions/")
	giveBead(t, bin, "area:sessions", "area:server")

	out := printed(t, root, bin, beadID)

	require.Equal(t, []string{
		"  Folders: web/src/Sessions/, web/tests/Sessions/, web/style/Sessions/, e2e/sessions/, internal/sessions/",
	}, fromTo(sectionOf(out, "━━ Area: sessions"), "  Folders: "), "expected the folder listed and no server line")
}

func TestContext_a_side_without_a_folder_is_printed_without_the_line_for_folders(t *testing.T) {
	t.Parallel()
	root, bin := contextRepo(t)
	path := filepath.Join(root, areasFile)
	var file map[string]map[string]map[string]any
	require.NoError(t, json.Unmarshal([]byte(realFile(t, path)), &file), "setup: read the areas file")
	file["areas"]["harness"]["dirs"] = []string{}
	changed, err := json.Marshal(file, json.Deterministic(true))
	require.NoError(t, err, "setup: encode the areas file")
	require.NoError(t, os.WriteFile(path, changed, 0o644), "setup: write the areas file")
	giveBead(t, bin, "area:sessions", "area:harness")

	out := printed(t, root, bin, beadID)

	require.Equal(t, []string{
		"━━ Side: harness",
		"",
		"  Tools that exist to make the harness work better: commands that work on their own, by hand or run by docket, and that know nothing of docket.",
	}, sectionOf(out, "━━ Side: harness"), "expected the side's sentence alone")
}

func TestContext_a_subject_without_a_side_is_asked_which_side_it_changes(t *testing.T) {
	t.Parallel()
	root, bin := contextRepo(t)
	giveBead(t, bin, "area:threads")

	out := printed(t, root, bin, beadID)

	require.Equal(t, []string{
		"━━ Dependencies",
		"━━ Decisions for: threads",
		"━━ Area: threads",
		"━━ When something does not fit",
	}, headings(out), "expected the area and no side")
	require.Contains(t, strings.Split(out, "\n"), whichSide, "expected the question about the side")
}

func TestContext_a_subject_asked_for_with_server_is_said_to_have_no_folder_there(t *testing.T) {
	t.Parallel()
	root, bin := contextRepo(t)
	sessionsFolders(t, root)
	giveBead(t, bin)

	out := printed(t, root, bin, "--area", "sessions,server")

	require.Contains(t, strings.Split(out, "\n"), noServerFolder, "expected the line in what --area sessions,server prints")
}

func TestContext_a_subject_asked_for_without_a_side_is_asked_which_side_it_changes(t *testing.T) {
	t.Parallel()
	root, bin := contextRepo(t)
	giveBead(t, bin)

	out := printed(t, root, bin, "--area", "threads")

	require.Contains(t, strings.Split(out, "\n"), whichSide, "expected the line in what --area threads prints")
}

// listRows is the lines of the list of areas, without blank lines, indents and
// list marks.
func listRows(out string) []string {
	var rows []string
	for _, line := range sectionOf(out, "━━ Areas") {
		if row := strings.TrimPrefix(strings.TrimSpace(line), "- "); row != "" {
			rows = append(rows, row)
		}
	}
	return rows
}

func TestContext_without_a_subject_the_areas_to_pick_from_are_listed(t *testing.T) {
	t.Parallel()
	list := []string{
		"━━ Areas",
		"What it is about (pick one, or two)",
		"kit: What anything is made of: text, keys, folds, scrolling.",
		"state: What docket keeps, and what you did that it has not confirmed yet.",
		"connection: How the page and docket reach each other, and how docket reaches your phone.",
		"sessions: One session from its start to its end.",
		"backlog: The beads not closed, and the scheduler that starts work on them.",
		"feed: What you read that needs no answer.",
		"reports: What you file about docket itself.",
		"threads: What sessions ask you, and what you answer.",
		"work: What every session is doing.",
		"trends: How the work goes over time, and whether to step in.",
		"page: What holds the sections together.",
		"Where it changes (pick each)",
		"ui: The page: what you see and do, and its browser tests.",
		"server: The program that keeps docket's record and acts for you: it runs bd, git and rex, and answers the page and the sessions.",
		"session-mod: The part of docket inside each session: the tools that ask, feed and land, and the prompt that brings the answers.",
		"harness: Tools that exist to make the harness work better: commands that work on their own, by hand or run by docket, and that know nothing of docket.",
		"Then: script/context --area <about>,<where>",
	}
	for _, tc := range []struct {
		name     string
		labels   []string
		args     []string
		headings []string
	}{
		{"a bead with only docket", []string{"area:docket"}, []string{beadID}, []string{
			"━━ Dependencies", "━━ Decisions for: docket", "━━ Areas", "━━ When something does not fit",
		}},
		{"a bead with no area", []string{}, []string{beadID}, []string{
			"━━ Dependencies", "━━ Decisions for:", "━━ Areas", "━━ When something does not fit",
		}},
		{"a bead with only a side", []string{"area:server"}, []string{beadID}, []string{
			"━━ Dependencies", "━━ Decisions for: server", "━━ Side: server", "━━ Areas", "━━ When something does not fit",
		}},
		{"a session without a bead", []string{}, []string{"--area", "docket"}, []string{
			"━━ Decisions for: docket", "━━ Areas", "━━ When something does not fit",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root, bin := contextRepo(t)
			giveBead(t, bin, tc.labels...)

			out := printed(t, root, bin, tc.args...)

			require.Equal(t, tc.headings, headings(out), "expected the list and no area")
			require.Equal(t, list, listRows(out), "expected the eleven subjects and the four sides, each with its sentence")
		})
	}
}

// elmFiles is the path of each .elm file under the folder, from the repo root.
func elmFiles(t *testing.T, root, folder string) []string {
	t.Helper()
	var found []string
	err := fs.WalkDir(os.DirFS(root), folder, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".elm") {
			found = append(found, path)
		}
		return err
	})
	require.NoError(t, err, "setup: list %s", folder)
	return found
}

// modulesListed is the paths of the rows that name a module of the folder and
// say something of it.
func modulesListed(lines []string, folder string) []string {
	var found []string
	for _, line := range lines {
		row, isRow := strings.CutPrefix(line, "  - "+folder+"/")
		if name, says, ok := strings.Cut(row, ": "); isRow && ok && says != "" {
			found = append(found, folder+"/"+name)
		}
	}
	return found
}

// replace removes these files and folders of the copy and writes the files.
func replace(t *testing.T, root string, removed []string, files map[string]string) {
	t.Helper()
	for _, rel := range removed {
		require.NoError(t, os.RemoveAll(filepath.Join(root, rel)), "setup: remove %s", rel)
	}
	for rel, content := range files {
		writeFile(t, filepath.Join(root, rel), content, "setup: write %s", rel)
	}
}

// fromLine is the lines from the first that starts with prefix to the end; nil
// when none does.
func fromLine(lines []string, prefix string) []string {
	start := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) })
	if start < 0 {
		return nil
	}
	return lines[start:]
}

func TestContext_the_areas_asked_for_are_printed_in_the_order_of_the_areas_file_with_their_modules(t *testing.T) {
	t.Parallel()
	root, bin := contextRepo(t)
	giveBead(t, bin)
	replace(t, root, []string{"web/src/Sessions", "web/style/Sessions", "web/tests/Sessions"}, map[string]string{
		"web/src/Sessions/Alpha.elm":       "module Sessions.Alpha exposing (a)\n\n{-| Draws the first thing. It does\nmore than that.\n-}\n\n\n{-| Another comment.\n-}\na =\n    1\n",
		"web/src/Sessions/Sub/Beta.elm":    "port module Sessions.Sub.Beta exposing (b)\n\n{-| Holds the second thing and what\nit knows of it. A second sentence.\n-}\n\nb =\n    2\n",
		"web/style/Sessions/start.css":     ".start {}\n",
		"web/tests/Sessions/AlphaTest.elm": "module Sessions.AlphaTest exposing (suite)\n",
	})

	out := printed(t, root, bin, "--area", "session-mod,ui,sessions,state")

	require.Equal(t, []string{
		"━━ Decisions for: session-mod ui sessions state",
		"━━ Rules: browser-tests",
		"━━ Rules: changing-the-page",
		"━━ Area: state",
		"━━ Area: sessions",
		"━━ Side: ui",
		"━━ Side: session-mod",
		"━━ When something does not fit",
	}, headings(out), "expected the subjects first, then the sides, each in the order of the areas file")
	require.NotContains(t, strings.Split(out, "\n"), noServerFolder, "expected no line on the server's folders without server")
	state := sectionOf(out, "━━ Area: state")
	require.Equal(t, []string{
		"  Does not:",
		"  - what a new snapshot does to the rest of the page: page",
		"  - sending a change: page",
		"  - how it is written as a request, and whether docket can be reached: connection",
	}, fromTo(state, "  Does not:"), "expected a row for each thing that goes elsewhere")
	require.Contains(t, state, "  Inside it, Changes may use: Snapshot", "expected what Changes may use")
	require.Contains(t, state, "  Inside it, Snapshot may use: none of the others", "expected what Snapshot may use")
	require.ElementsMatch(t, elmFiles(t, root, "web/src/State"), modulesListed(state, "web/src/State"), "expected a line for each module of State")
	require.Equal(t, []string{
		"  On the page it may use: connection, state, kit. What it needs of any other area it asks for as an effect.",
		"  Its modules:",
		"  - web/src/Sessions/Alpha.elm: Draws the first thing.",
		"  - web/src/Sessions/Sub/Beta.elm: Holds the second thing and what it knows of it.",
		"  - web/style/Sessions/start.css",
	}, fromLine(sectionOf(out, "━━ Area: sessions"), "  On the page it may use: "), "expected the modules and the style file in place of the command")
}

func TestContext_without_a_readable_areas_file_a_bead_is_printed_as_before(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		files map[string]string
	}{
		{"no file", map[string]string{}},
		{"not JSON", map[string]string{areasFile: "{"}},
		{"a list", map[string]string{areasFile: "[]"}},
		{"a list of areas", map[string]string{areasFile: `{"areas": []}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root, bin := contextRepo(t)
			giveBead(t, bin, "area:threads", "area:ui")
			replace(t, root, []string{areasFile}, tc.files)

			got := runContext(t, root, bin, beadID)

			want := contextRun{
				stdout: got.stdout,
				stderr: "script/context: cannot read " + areasFile + "; area labels not checked\n",
			}
			require.Equal(t, want, got, "expected success with the one warning and no Python error")
			require.Equal(t, []string{"━━ Dependencies", "━━ Decisions for:"}, headings(got.stdout), "expected nothing after the decisions")
		})
	}
}
