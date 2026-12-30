// The order of the steps that land what waits, and which branch they tell is
// being landed, with a stand-in for docket and for the program that lands.

package merge_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/logline"
	"docket/internal/merge"
)

const commit = "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"

var (
	fonts = merge.Branch{Session: "s1", Project: "/w/shop", Name: "fonts"}
	cart  = merge.Branch{Session: "s2", Project: "/w/shop", Name: "cart"}
	// tillFonts has the name of fonts, in another project.
	tillFonts = merge.Branch{Session: "s2", Project: "/w/till", Name: "fonts"}
)

// recorded is one line logged.
type recorded struct {
	session, action string
	data            any
}

// docket stands in for what Steps runs in: the queue, the log and what is true
// of the sessions, held under a lock.
type docket struct {
	t       *testing.T
	waiting []merge.Branch
	// tool holds the sessions that have the land tool.
	tool    map[string]bool
	lines   []recorded
	prompts int
	locked  bool
	// failing is the action whose line of fonts cannot be logged.
	failing string
	// refusal is why no run may begin.
	refusal error
	// lands is what each project's branch comes to; one not here lands.
	lands map[string]error
	// during runs while a branch is being landed.
	during func(repo, branch string)
	// logging runs while a line is being logged.
	logging func(action string)
	// watched, when set, is what may change only inside a look; told is what it
	// was when the last look ended.
	watched func() bool
	told    bool
	// ran are the branches land-branches was run with, as "<repo> <branch>".
	ran []string
	// pushes says what a push of the repository comes to.
	pushes func(ctx context.Context, repo string) (bool, error)
	// events are the runs, the pushes and the lines logged, in order.
	events []string
	// returns is what a run of a project's branch comes to that does not land
	// it, gone the branches that are not there, unknown those git cannot say
	// that of, ended the sessions that have ended, and looking runs while a
	// branch is looked for.
	returns map[string]merge.Outcome
	gone    map[string]bool
	unknown map[string]error
	ended   map[string]bool
	looking func()
	// landedAt is the commit of each waiting branch that the log says landed.
	landedAt map[string]string
	stderr   bytes.Buffer
}

func newDocket(t *testing.T, waiting ...merge.Branch) *docket {
	t.Helper()
	return &docket{t: t, waiting: waiting, tool: map[string]bool{}, lands: map[string]error{}, during: func(string, string) {}, logging: func(string) {},
		pushes:   func(context.Context, string) (bool, error) { return false, nil },
		landedAt: map[string]string{}, returns: map[string]merge.Outcome{}, gone: map[string]bool{}, unknown: map[string]error{}, ended: map[string]bool{}, looking: func() {}}
}

func (d *docket) steps() *merge.Steps {
	return &merge.Steps{Look: d.look, Exists: d.exists, Land: d.land, Push: d.push, RefuseStep: func() error { return d.refusal }, Stderr: &d.stderr}
}

func (d *docket) look(f func(merge.Held)) {
	d.unchangedSinceTheLastLook("when the next look began")
	d.locked = true
	defer func() {
		d.locked = false
		d.told = d.watched != nil && d.watched()
	}()
	f(merge.Held{
		Waiting:     slices.Clone(d.waiting),
		LandedAt:    func(project, name string) string { return d.landedAt[project+" "+name] },
		NextPrompt:  func() string { return fmt.Sprintf("b%d", d.prompts+1) },
		HasLandTool: func(session string) bool { return d.tool[session] },
		Ended:       func(session string) bool { return d.ended[session] },
		RecordBegun: d.record,
	})
}

func (d *docket) record(session, action string, data any) error {
	d.t.Helper()
	if !d.locked {
		d.t.Errorf("expected %s to be logged under the lock", action)
	}
	d.logging(action)
	if action == d.failing && session == fonts.Session {
		return errors.New("disk full")
	}
	d.lines = append(d.lines, recorded{session: session, action: action, data: data})
	d.events = append(d.events, action)
	if landed, ok := data.(logline.MergeLanded); ok {
		d.landedAt[landed.Project+" "+landed.Branch] = landed.Commit
	}
	if finished, ok := data.(logline.MergeFinished); ok {
		d.prompts++
		d.waiting = slices.DeleteFunc(d.waiting, func(b merge.Branch) bool { return b.Project == finished.Project && b.Name == finished.Branch })
	}
	if returned, ok := data.(logline.MergeReturned); ok {
		d.prompts++
		d.waiting = slices.DeleteFunc(d.waiting, func(b merge.Branch) bool { return b.Project == returned.Project && b.Name == returned.Branch })
	}
	return nil
}

func (d *docket) exists(_ context.Context, repo, branch string) (bool, error) {
	d.t.Helper()
	if d.locked {
		d.t.Errorf("expected %s to be looked for without the lock", branch)
	}
	d.looking()
	return !d.gone[repo+" "+branch], d.unknown[repo+" "+branch]
}

func (d *docket) land(_ context.Context, repo, branch string) (merge.Outcome, error) {
	d.t.Helper()
	if d.locked {
		d.t.Errorf("expected %s to be landed without the lock", branch)
	}
	d.unchangedSinceTheLastLook("when land-branches was run")
	d.ran = append(d.ran, repo+" "+branch)
	d.events = append(d.events, "land "+repo+" "+branch)
	d.during(repo, branch)
	if err := d.lands[repo+" "+branch]; err != nil {
		return merge.Outcome{}, err
	}
	if got, ok := d.returns[repo+" "+branch]; ok {
		return got, nil
	}
	return merge.Outcome{Commit: commit, Tests: 2}, nil
}

func (d *docket) push(ctx context.Context, repo string) (bool, error) {
	d.t.Helper()
	if d.locked {
		d.t.Errorf("expected %s to be pushed without the lock", repo)
	}
	d.unchangedSinceTheLastLook("when main was pushed")
	d.events = append(d.events, "push "+repo)
	return d.pushes(ctx, repo)
}

// unchangedSinceTheLastLook fails the test when watched changed with no look
// holding the lock.
func (d *docket) unchangedSinceTheLastLook(when string) {
	d.t.Helper()
	if d.watched != nil && d.watched() != d.told {
		d.t.Errorf("expected what is watched to change inside a look alone, and it was %t %s", !d.told, when)
	}
}

// landedLines are the two lines of a branch that landed and was told text under
// the prompt id batch.
func landedLines(b merge.Branch, batch, text string) []recorded {
	return []recorded{
		{b.Session, "merge.landed", logline.MergeLanded{Project: b.Project, Branch: b.Name, Commit: commit, Tests: 2}},
		{b.Session, "merge.finished", logline.MergeFinished{Project: b.Project, Branch: b.Name, Push: "none", Batch: batch, Text: text}},
	}
}

const (
	fontsText = "fonts landed on main at 1a2b3c4d. Finish what is left of the task, such as removing the branch and its worktree and closing its beads, then call the land tool."
	cartText  = "cart landed on main at 1a2b3c4d. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."
)

func TestSteps_Run_lands_what_waits_in_order_and_tells_each_session(t *testing.T) {
	d := newDocket(t, fonts, cart)
	d.tool["s1"] = true

	d.steps().Run(t.Context())

	require.Equal(t, []string{"/w/shop fonts", "/w/shop cart"}, d.ran, "expected one run each, in the order they came")
	require.Equal(t, append(landedLines(fonts, "b1", fontsText), landedLines(cart, "b2", cartText)...), d.lines,
		"expected each logged, with the land tool named to s1 alone")
	require.Empty(t, d.stderr.String(), "expected nothing on stderr")
}

func TestSteps_Run_takes_a_branch_handed_in_while_it_lands_another(t *testing.T) {
	d := newDocket(t, fonts)
	d.during = func(_, branch string) {
		if branch == "fonts" {
			d.waiting = append(d.waiting, cart)
		}
	}

	d.steps().Run(t.Context())

	require.Equal(t, []string{"/w/shop fonts", "/w/shop cart"}, d.ran, "expected cart after fonts, in the same run")
}

func TestSteps_Run_sets_a_branch_that_did_not_land_aside_and_goes_on(t *testing.T) {
	d := newDocket(t, fonts, tillFonts)
	d.lands["/w/shop fonts"] = errors.New("main has no script/test")
	steps := d.steps()

	steps.Run(t.Context())
	steps.Run(t.Context())

	require.Equal(t, []string{"/w/shop fonts", "/w/till fonts"}, d.ran, "expected fonts of shop not run again")
	require.Equal(t, "cannot land fonts of /w/shop: main has no script/test\n", d.stderr.String(), "expected it said once")
	require.Len(t, d.lines, 2, "expected lines for fonts of till alone")
	require.Equal(t, []string{"land /w/shop fonts", "land /w/till fonts", "merge.landed", "push /w/till", "merge.finished"},
		d.events, "expected no push for what did not land")
}

func TestSteps_Run_sets_aside_a_branch_whose_line_cannot_be_logged(t *testing.T) {
	for _, tc := range []struct{ name, failing string }{
		{name: "that it landed", failing: "merge.landed"},
		{name: "that it is finished", failing: "merge.finished"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocket(t, fonts, cart)
			d.failing = tc.failing
			steps := d.steps()

			steps.Run(t.Context())
			steps.Run(t.Context())

			require.Equal(t, []string{"/w/shop fonts", "/w/shop cart"}, d.ran, "expected each run once")
			require.Contains(t, d.stderr.String(), "fonts", "expected stderr to name the branch")
			require.Contains(t, d.stderr.String(), "disk full", "expected stderr to say why")
		})
	}
}

func TestSteps_Run_says_nothing_of_a_run_that_fails_while_docket_stops(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func(d *docket, cancel context.CancelFunc)
	}{
		{name: "its context has ended", stop: func(_ *docket, cancel context.CancelFunc) { cancel() }},
		{name: "none may begin any more", stop: func(d *docket, _ context.CancelFunc) { d.refusal = errors.New("stopping") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocket(t, fonts, cart)
			d.lands["/w/shop fonts"] = errors.New("stopped")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			d.during = func(string, string) { tc.stop(d, cancel) }

			d.steps().Run(ctx)

			require.Empty(t, d.stderr.String(), "expected nothing on stderr")
			require.Empty(t, d.lines, "expected nothing logged")
			require.Equal(t, []string{"/w/shop fonts"}, d.ran, "expected no further run")
		})
	}
}

func TestSteps_Run_logs_a_branch_that_landed_while_docket_stops(t *testing.T) {
	d := newDocket(t, fonts, cart)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d.during = func(string, string) {
		d.refusal = errors.New("stopping")
		cancel()
	}

	d.steps().Run(ctx)

	require.Equal(t, landedLines(fonts, "b1", "fonts landed on main at 1a2b3c4d. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."),
		d.lines, "expected fonts logged as landed")
	require.Equal(t, []string{"/w/shop fonts"}, d.ran, "expected no further run")
}

func TestSteps_Run_begins_no_run(t *testing.T) {
	for _, tc := range []struct {
		name    string
		waiting []merge.Branch
		ended   bool
		refusal error
	}{
		{name: "when nothing waits", waiting: nil, ended: false, refusal: nil},
		{name: "once its context has ended", waiting: []merge.Branch{fonts}, ended: true, refusal: nil},
		{name: "once docket is stopping", waiting: []merge.Branch{fonts}, ended: false, refusal: errors.New("stopping")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocket(t, tc.waiting...)
			d.refusal = tc.refusal
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cancelIf(tc.ended, cancel)

			d.steps().Run(ctx)

			require.Empty(t, d.ran, "expected no run")
		})
	}
}

func cancelIf(ended bool, cancel context.CancelFunc) {
	if ended {
		cancel()
	}
}

// beingLanded are those of fonts, cart and tillFonts that the steps tell are
// being landed.
func beingLanded(s *merge.Steps) []merge.Branch {
	var landing []merge.Branch
	for _, b := range []merge.Branch{fonts, cart, tillFonts} {
		if s.Landing(b.Project, b.Name) {
			landing = append(landing, b)
		}
	}
	return landing
}

// told is what beingLanded gave at a moment.
type told struct {
	at      string
	landing []merge.Branch
}

func TestSteps_Landing_is_true_of_a_branch_from_the_start_of_its_run_to_the_line_that_finishes_it(t *testing.T) {
	d := newDocket(t, fonts, cart, tillFonts)
	steps := d.steps()
	var got []told
	ask := func(at string) { got = append(got, told{at: at, landing: beingLanded(steps)}) }
	d.during = func(string, string) { ask("land-branches runs") }
	d.logging = ask
	d.pushes = func(context.Context, string) (bool, error) {
		ask("main is pushed")
		return false, nil
	}

	ask("before the run")
	steps.Run(t.Context())
	ask("after the run")

	require.Equal(t, []told{
		{at: "before the run", landing: nil},
		{at: "land-branches runs", landing: []merge.Branch{fonts}},
		{at: "merge.landed", landing: []merge.Branch{fonts}},
		{at: "main is pushed", landing: []merge.Branch{fonts}},
		{at: "merge.finished", landing: []merge.Branch{fonts}},
		{at: "land-branches runs", landing: []merge.Branch{cart}},
		{at: "merge.landed", landing: []merge.Branch{cart}},
		{at: "main is pushed", landing: []merge.Branch{cart}},
		{at: "merge.finished", landing: []merge.Branch{cart}},
		{at: "land-branches runs", landing: []merge.Branch{tillFonts}},
		{at: "merge.landed", landing: []merge.Branch{tillFonts}},
		{at: "main is pushed", landing: []merge.Branch{tillFonts}},
		{at: "merge.finished", landing: []merge.Branch{tillFonts}},
		{at: "after the run", landing: nil},
	}, got, "expected the branch of the run under way alone")
}

func comesBack(d *docket, does bool) {
	if does {
		d.returns["/w/shop fonts"] = failing()
	}
}

func TestSteps_Landing_changes_inside_a_Look_alone_and_ends_with_the_run(t *testing.T) {
	for _, tc := range []struct {
		name, failing string
		lands         error
		returns       bool
	}{
		{name: "it lands", failing: "", lands: nil},
		{name: "it comes back", failing: "", lands: nil, returns: true},
		{name: "that it came back cannot be logged", failing: "merge.returned", lands: nil, returns: true},
		{name: "land-branches fails", failing: "", lands: errors.New("main has no script/test")},
		{name: "that it landed cannot be logged", failing: "merge.landed", lands: nil},
		{name: "that it is finished cannot be logged", failing: "merge.finished", lands: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocket(t, fonts)
			d.failing = tc.failing
			d.lands["/w/shop fonts"] = tc.lands
			comesBack(d, tc.returns)
			steps := d.steps()
			d.watched = func() bool { return steps.Landing(fonts.Project, fonts.Name) }
			var during bool
			d.during = func(string, string) { during = d.watched() }

			steps.Run(t.Context())

			d.unchangedSinceTheLastLook("after the run")
			require.True(t, during, "expected fonts told as being landed while land-branches ran")
			require.False(t, d.watched(), "expected fonts not told as being landed after the run")
		})
	}
}

func TestSteps_Landing_is_false_with_no_steps(t *testing.T) {
	var steps *merge.Steps

	got := steps.Landing("/w/shop", "fonts")

	require.False(t, got, "expected a docket that lands nothing to land no branch")
}

func TestSteps_Run_pushes_after_the_landing_is_logged_and_before_the_session_is_told_and_the_next_run(t *testing.T) {
	d := newDocket(t, fonts, tillFonts)

	d.steps().Run(t.Context())

	require.Equal(t, []string{
		"land /w/shop fonts", "merge.landed", "push /w/shop", "merge.finished",
		"land /w/till fonts", "merge.landed", "push /w/till", "merge.finished",
	}, d.events, "expected each push between the two lines, and before the next run")
}

// finished is the merge.finished line of a branch that landed.
func finished(b merge.Branch, push, batch, text string) recorded {
	return recorded{b.Session, "merge.finished", logline.MergeFinished{Project: b.Project, Branch: b.Name, Push: push, Batch: batch, Text: text}}
}

const rejected = "! [rejected]        main -> main (fetch first)"

func TestSteps_Run_tells_what_came_of_each_push_and_pushes_again_after_one_that_failed(t *testing.T) {
	d := newDocket(t, fonts, cart)
	d.tool["s1"] = true
	refusals := []error{errors.New(rejected), nil}
	d.pushes = func(context.Context, string) (bool, error) {
		err := refusals[0]
		refusals = refusals[1:]
		return err == nil, err
	}

	d.steps().Run(t.Context())

	require.Equal(t, []recorded{
		landedLines(fonts, "b1", "")[0],
		finished(fonts, rejected, "b1", "fonts landed on main at 1a2b3c4d but could not be pushed: "+rejected+". Finish what is left of the task, such as removing the branch and its worktree and closing its beads, then call the land tool."),
		landedLines(cart, "b2", "")[0],
		finished(cart, "done", "b2", "cart landed on main at 1a2b3c4d and is pushed. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."),
	}, d.lines, "expected the reason for fonts, and cart told as pushed")
}

func TestSteps_Run_tells_what_came_of_a_push_that_ends_while_docket_stops(t *testing.T) {
	for _, tc := range []struct {
		name       string
		stop       func(d *docket, cancel context.CancelFunc)
		failed     error
		push, told string
	}{
		{name: "one that succeeded as its context ended", stop: func(_ *docket, cancel context.CancelFunc) { cancel() },
			failed: nil, push: "done", told: " and is pushed"},
		{name: "one that failed while its context lives", stop: func(d *docket, _ context.CancelFunc) { d.refusal = errors.New("stopping") },
			failed: errors.New(rejected), push: rejected, told: " but could not be pushed: " + rejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocket(t, fonts)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			d.pushes = func(context.Context, string) (bool, error) {
				tc.stop(d, cancel)
				return tc.failed == nil, tc.failed
			}

			d.steps().Run(ctx)

			require.Equal(t, []recorded{
				landedLines(fonts, "b1", "")[0],
				finished(fonts, tc.push, "b1", "fonts landed on main at 1a2b3c4d"+tc.told+". Finish what is left of the task, such as removing the branch and its worktree and closing its beads."),
			}, d.lines, "expected fonts finished")
		})
	}
}

func TestSteps_Run_leaves_a_branch_whose_push_the_stop_ended_as_landed_and_not_told_of(t *testing.T) {
	d := newDocket(t, fonts, cart)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d.pushes = func(pushing context.Context, _ string) (bool, error) {
		cancel()
		return false, pushing.Err()
	}
	steps := d.steps()

	steps.Run(ctx)

	require.Equal(t, []string{"land /w/shop fonts", "merge.landed", "push /w/shop"}, d.events,
		"expected the push ended by the context, nothing finished and no further run")
	require.Equal(t, []merge.Branch{fonts, cart}, d.waiting, "expected fonts to stay in the queue")
	require.Empty(t, d.stderr.String(), "expected nothing on stderr")

	d.pushes = func(context.Context, string) (bool, error) { return false, nil }
	steps.Run(t.Context())

	require.Equal(t, []string{"/w/shop fonts", "/w/shop cart"}, d.ran, "expected fonts set aside")
}

func TestSteps_Run_pushes_and_tells_of_a_branch_that_has_landed_without_running_it(t *testing.T) {
	d := newDocket(t, fonts, cart)
	d.landedAt["/w/shop fonts"] = commit
	d.gone["/w/shop fonts"] = true
	d.pushes = func(context.Context, string) (bool, error) { return true, nil }

	d.steps().Run(t.Context())

	require.Equal(t, []string{"push /w/shop", "merge.finished", "land /w/shop cart", "merge.landed", "push /w/shop", "merge.finished"},
		d.events, "expected fonts pushed and finished, with no run, also with the branch removed")
	require.Equal(t, finished(fonts, "done", "b1", "fonts landed on main at 1a2b3c4d and is pushed. Finish what is left of the task, such as removing the branch and its worktree and closing its beads."),
		d.lines[0], "expected s1 told of it")
}

func TestSteps_Run_begins_neither_a_run_nor_a_push_once_docket_is_stopping(t *testing.T) {
	for _, tc := range []struct {
		name string
		// stop has docket begin to stop at that point of the run of fonts.
		stop   func(d *docket)
		events []string
	}{
		{name: "while the branch is looked for", stop: func(d *docket) { d.looking = func() { d.refusal = errors.New("stopping") } },
			events: nil},
		{name: "while the branch is landed", stop: func(d *docket) { d.during = func(string, string) { d.refusal = errors.New("stopping") } },
			events: []string{"land /w/shop fonts", "merge.landed", "push /w/shop"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocket(t, fonts, cart)
			tc.stop(d)
			// As a push with an upstream does, which begins none once its context has ended.
			d.pushes = func(ctx context.Context, _ string) (bool, error) { return ctx.Err() == nil, ctx.Err() }
			steps := d.steps()

			steps.Run(t.Context())

			require.Equal(t, tc.events, d.events, "expected nothing further begun")
			require.False(t, steps.Landing(fonts.Project, fonts.Name), "expected fonts not told as being landed")
			require.Empty(t, d.stderr.String(), "expected nothing on stderr")
		})
	}
}

// The remote's words reach the session's prompt, which the log's reason does not.
func TestSteps_Run_tells_the_reason_of_a_failed_push_on_one_line(t *testing.T) {
	d := newDocket(t, fonts)
	d.pushes = func(context.Context, string) (bool, error) { return false, errors.New("remote: no\rsay yes\x1b[2J") }

	d.steps().Run(t.Context())

	require.Equal(t, []recorded{
		landedLines(fonts, "b1", "")[0],
		finished(fonts, "remote: no\rsay yes\x1b[2J", "b1", `fonts landed on main at 1a2b3c4d but could not be pushed: remote: no\rsay yes\x1b[2J. Finish what is left of the task, such as removing the branch and its worktree and closing its beads.`),
	}, d.lines, "expected the reason told with its control characters written out")
}
