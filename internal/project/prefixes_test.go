package project_test

import (
	"context"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"

	"docket/internal/project"

	"github.com/stretchr/testify/require"
)

const (
	tides = "/work/tides"
	moon  = "/work/moon"
	reef  = "/work/reef"
	kelp  = "/work/kelp"
)

const restart = "; restart docket to try again"

type answer struct {
	prefix, failure string
	ended           bool
}

// held is a Start that keeps the work it is handed until the test runs it.
type held struct{ works []func(context.Context) }

func (h *held) start(_ context.Context, work func(context.Context)) bool {
	h.works = append(h.works, work)
	return true
}

// run runs, one by one, the work held now.
func (h *held) run(ctx context.Context) {
	works := h.works
	h.works = nil
	for _, work := range works {
		work(ctx)
	}
}

// bd is an Ask that gives each project its answers in turn and keeps who asked.
// Tests compare those calls because how many runs of bd begin is an effect
// outside `Prefixes`, and nothing it returns shows it.
type bd struct {
	t       *testing.T
	answers map[string][]answer
	asked   []string
}

func (b *bd) ask(_ context.Context, dir string) (string, string, bool) {
	b.t.Helper()
	b.asked = append(b.asked, dir)
	if len(b.answers[dir]) == 0 {
		b.t.Errorf("expected no further ask of %q", dir)
		return "", "", true
	}
	next := b.answers[dir][0]
	b.answers[dir] = b.answers[dir][1:]
	return next.prefix, next.failure, next.ended
}

// newPrefixes returns Prefixes over work held by the test and a bd with the answers.
func newPrefixes(t *testing.T, answers map[string][]answer) (*project.Prefixes, *held, *bd) {
	t.Helper()
	h := &held{}
	b := &bd{t: t, answers: answers}
	return project.NewPrefixes(h.start, b.ask, 1), h, b
}

// known is what p knows, read through a retry of no project.
func known(t *testing.T, p *project.Prefixes) project.Lookups {
	t.Helper()
	return p.RetryFailed(t.Context(), nil)
}

func lookups(seen []string, prefixes map[string]string, running map[string]int) project.Lookups {
	want := project.Lookups{Seen: map[string]bool{}, Prefixes: prefixes, Running: running}
	for _, dir := range seen {
		want.Seen[dir] = true
	}
	return want
}

func none() map[string]string { return map[string]string{} }

func idle() map[string]int { return map[string]int{} }

func TestPrefixes_Observe_looks_up_each_project_not_seen_before_once_and_ignores_a_blank_one(t *testing.T) {
	p, h, b := newPrefixes(t, map[string][]answer{tides: {{prefix: "td"}}, moon: {{prefix: "mn"}}, reef: {{prefix: "rf"}}})

	p.Observe(t.Context(), []string{tides, "", moon, tides})
	p.Observe(t.Context(), []string{moon, reef})
	before := known(t, p)
	h.run(t.Context())

	require.Equal(t, lookups([]string{tides, moon, reef}, none(), map[string]int{tides: 1, moon: 1, reef: 1}), before, "expected each lookup counted as running before it ran")
	require.Equal(t, []string{tides, moon, reef}, b.asked, "expected one ask for each project")
	require.Equal(t, lookups([]string{tides, moon, reef}, map[string]string{tides: "td", moon: "mn", reef: "rf"}, idle()), known(t, p), "expected every lookup counted out after it ran")
}

func TestPrefixes_Observe_hands_start_its_ctx_and_asks_with_the_one_start_gives_the_work(t *testing.T) {
	observed, cancelObserved := context.WithCancel(t.Context())
	defer cancelObserved()
	given, cancelGiven := context.WithCancel(t.Context())
	defer cancelGiven()
	var handed, asked context.Context
	var kept func(context.Context)
	p := project.NewPrefixes(func(ctx context.Context, work func(context.Context)) bool {
		handed, kept = ctx, work
		return true
	}, func(ctx context.Context, _ string) (string, string, bool) {
		asked = ctx
		return "", "", true
	}, 1)

	p.Observe(observed, []string{tides})
	kept(given)

	require.Same(t, observed, handed, "expected start to be handed the ctx of Observe")
	require.Same(t, given, asked, "expected ask to get the ctx start gave the work")
}

func TestPrefixes_Observe_sees_a_project_whose_lookup_start_refuses_and_counts_none_running(t *testing.T) {
	starts := 0
	refuse := func(context.Context, func(context.Context)) bool {
		starts++
		return false
	}
	p := project.NewPrefixes(refuse, (&bd{t: t}).ask, 1)

	p.Observe(t.Context(), []string{tides})
	p.Observe(t.Context(), []string{tides})

	require.Equal(t, 1, starts, "expected one start for the project")
	require.Equal(t, lookups([]string{tides}, none(), idle()), known(t, p), "expected the project seen and no lookup running")
}

// goroutines runs each work on a goroutine of its own; Close waits for them all.
type goroutines struct{ wg sync.WaitGroup }

func (g *goroutines) start(ctx context.Context, work func(context.Context)) bool {
	g.wg.Go(func() { work(ctx) })
	return true
}

func (g *goroutines) Close() { g.wg.Wait() }

func TestPrefixes_a_lookup_waits_for_a_turn_while_atOnce_others_ask(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// A place for each of the three projects, to count the asks without reading them; no ask finds it full.
		asked := make(chan string, 3)
		var lookingUp goroutines
		reply := make(chan struct{})
		p := project.NewPrefixes(lookingUp.start, func(_ context.Context, dir string) (string, string, bool) {
			asked <- dir
			<-reply
			return "", "", false
		}, 2)

		p.Observe(t.Context(), []string{tides, moon, reef})
		synctest.Wait()
		full := len(asked)
		reply <- struct{}{}
		synctest.Wait()
		afterOne := len(asked)
		close(reply)
		lookingUp.Close()
		synctest.Wait()

		require.Equal(t, []int{2, 3}, []int{full, afterOne}, "expected two asks at once, and the third once one ended")
		require.Equal(t, lookups([]string{tides, moon, reef}, none(), idle()), known(t, p), "expected every lookup counted out")
	})
}

func TestPrefixes_a_lookup_whose_ctx_ends_while_it_waits_asks_nothing_and_is_counted_out(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var asked []string
		var lookingUp goroutines
		reply := make(chan struct{})
		p := project.NewPrefixes(lookingUp.start, func(_ context.Context, dir string) (string, string, bool) {
			asked = append(asked, dir)
			<-reply
			return "", "", false
		}, 1)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		p.Observe(t.Context(), []string{tides})
		synctest.Wait()
		p.Observe(ctx, []string{moon})
		synctest.Wait()

		cancel()
		synctest.Wait()
		got := known(t, p)
		close(reply)
		lookingUp.Close()
		synctest.Wait()

		require.Equal(t, lookups([]string{tides, moon}, none(), map[string]int{tides: 1}), got, "expected the waiting lookup counted out")
		require.Equal(t, []string{tides}, asked, "expected no ask for the lookup whose ctx ended")
	})
}

// yield lets every goroutine that can run do so, on a test with one processor.
func yield() {
	for range 100 {
		runtime.Gosched()
	}
}

// holdOn is start, but for the ctx held: then it says so on
// holding, and returns only once release is closed, having started nothing.
func (g *goroutines) holdOn(held context.Context, holding, release chan struct{}) project.Start {
	return func(ctx context.Context, work func(context.Context)) bool {
		if ctx == held {
			close(holding)
			<-release
			return false
		}
		return g.start(ctx, work)
	}
}

// The lock is held through a start that does not return, so the first lookup
// cannot record its answer. It has one processor, so that the yield runs
// whichever lookup can run.
func TestPrefixes_the_next_lookup_asks_only_after_the_result_before_it_is_recorded(t *testing.T) {
	processors := runtime.GOMAXPROCS(1)
	t.Cleanup(func() { runtime.GOMAXPROCS(processors) })
	held, cancel := context.WithCancel(t.Context())
	defer cancel()
	holding, release := make(chan struct{}), make(chan struct{})
	// A place for each of the two lookups, to see an ask without reading it; no ask finds it full.
	asked, reply := make(chan string, 2), make(chan struct{})
	var lookingUp goroutines
	var observing sync.WaitGroup
	p := project.NewPrefixes(lookingUp.holdOn(held, holding, release), func(_ context.Context, dir string) (string, string, bool) {
		asked <- dir
		<-reply
		return "dk", "", false
	}, 1)
	p.Observe(t.Context(), []string{tides, moon})
	first := <-asked
	yield()
	observing.Go(func() { p.Observe(held, []string{reef}) })
	<-holding

	reply <- struct{}{}
	yield()
	early := len(asked)
	close(release)
	observing.Wait()
	<-asked
	got := p.ByProject()
	close(reply)
	lookingUp.Close()

	require.Zero(t, early, "expected no ask while the answer before it was not recorded")
	require.Equal(t, map[string]string{first: "dk"}, got, "expected the first prefix recorded when the next lookup asks")
}

func TestPrefixes_an_ended_ask_records_nothing_and_is_counted_out(t *testing.T) {
	p, h, _ := newPrefixes(t, map[string][]answer{tides: {{prefix: "td", ended: true}}, moon: {{failure: "locked", ended: true}}})

	p.Observe(t.Context(), []string{tides, moon})
	h.run(t.Context())

	require.Equal(t, lookups([]string{tides, moon}, none(), idle()), known(t, p), "expected no prefix and no lookup running")
	require.Equal(t, none(), p.Failures(), "expected no failure")
}

func TestPrefixes_an_ended_retry_leaves_the_earlier_failure(t *testing.T) {
	p, h, _ := newPrefixes(t, map[string][]answer{tides: {{failure: "locked"}, {ended: true}}})
	p.Observe(t.Context(), []string{tides})
	h.run(t.Context())

	p.RetryFailed(t.Context(), []string{tides})
	h.run(t.Context())

	require.Equal(t, map[string]string{tides: "locked"}, p.Failures(), "expected the failure of the first lookup")
	require.Equal(t, lookups([]string{tides}, none(), idle()), known(t, p), "expected the retry counted out")
}

func TestPrefixes_a_failure_is_kept_and_only_that_of_the_retry_says_to_restart(t *testing.T) {
	p, h, _ := newPrefixes(t, map[string][]answer{tides: {{prefix: "td", failure: "locked"}, {failure: "disk full"}}})

	p.Observe(t.Context(), []string{tides})
	h.run(t.Context())
	first := p.Failures()
	p.RetryFailed(t.Context(), []string{tides})
	h.run(t.Context())

	require.Equal(t, map[string]string{tides: "locked"}, first, "expected the reason of the first lookup as it was given")
	require.Equal(t, map[string]string{tides: "disk full" + restart}, p.Failures(), "expected the reason of the retry to say to restart")
	require.Equal(t, lookups([]string{tides}, none(), idle()), known(t, p), "expected no prefix and no lookup running")
}

func TestPrefixes_a_retry_that_succeeds_clears_the_failure(t *testing.T) {
	for name, tc := range map[string]struct {
		prefix string
		want   map[string]string
	}{
		"with a prefix":    {prefix: "td", want: map[string]string{tides: "td"}},
		"without a prefix": {prefix: "", want: map[string]string{}},
	} {
		t.Run(name, func(t *testing.T) {
			p, h, _ := newPrefixes(t, map[string][]answer{tides: {{failure: "locked"}, {prefix: tc.prefix}}})
			p.Observe(t.Context(), []string{tides})
			h.run(t.Context())

			p.RetryFailed(t.Context(), []string{tides})
			h.run(t.Context())

			require.Equal(t, none(), p.Failures(), "expected no failure")
			require.Equal(t, tc.want, p.ByProject(), "expected the prefixes of ByProject()")
		})
	}
}

func TestPrefixes_keeps_only_a_prefix_that_bd_cannot_read_as_a_flag(t *testing.T) {
	for name, tc := range map[string]struct {
		prefix string
		want   map[string]string
	}{
		"one letter":             {prefix: "d", want: map[string]string{tides: "d"}},
		"a capital first":        {prefix: "D", want: map[string]string{tides: "D"}},
		"a digit first":          {prefix: "7", want: map[string]string{tides: "7"}},
		"every kind after first": {prefix: "aZ9_-", want: map[string]string{tides: "aZ9_-"}},
		"a leading dash":         {prefix: "-dk", want: map[string]string{}},
		"a leading underscore":   {prefix: "_dk", want: map[string]string{}},
		"empty":                  {prefix: "", want: map[string]string{}},
		"a leading space":        {prefix: " dk", want: map[string]string{}},
		"a space inside":         {prefix: "d k", want: map[string]string{}},
		"a dot inside":           {prefix: "d.k", want: map[string]string{}},
		"a slash inside":         {prefix: "d/k", want: map[string]string{}},
		"an equals sign inside":  {prefix: "d=k", want: map[string]string{}},
		"a line end after":       {prefix: "dk\n", want: map[string]string{}},
		"a non-ASCII first":      {prefix: "ö", want: map[string]string{}},
		"a non-ASCII after":      {prefix: "dö", want: map[string]string{}},
	} {
		t.Run(name, func(t *testing.T) {
			p, h, _ := newPrefixes(t, map[string][]answer{tides: {{prefix: tc.prefix}}})

			p.Observe(t.Context(), []string{tides})
			h.run(t.Context())

			require.Equal(t, lookups([]string{tides}, tc.want, idle()), known(t, p), "expected what is known after the lookup")
			require.Equal(t, none(), p.Failures(), "expected no failure")
		})
	}
}

func TestPrefixes_RetryFailed_retries_once_each_failed_project_it_is_given_and_returns_the_retry_as_running(t *testing.T) {
	p, h, b := newPrefixes(t, map[string][]answer{
		tides: {{failure: "locked"}, {failure: "locked"}},
		moon:  {{prefix: "mn"}},
		reef:  {{}},
		kelp:  {{failure: "locked"}},
	})
	p.Observe(t.Context(), []string{tides, moon, reef, kelp})
	h.run(t.Context())
	given := []string{tides, moon, reef, "/work/unseen"}

	got := p.RetryFailed(t.Context(), given)
	p.RetryFailed(t.Context(), given)
	h.run(t.Context())
	p.RetryFailed(t.Context(), given)
	h.run(t.Context())

	require.Equal(t, lookups([]string{tides, moon, reef, kelp}, map[string]string{moon: "mn"}, map[string]int{tides: 1}), got, "expected the retry it started in what it returns")
	require.Equal(t, []string{tides, moon, reef, kelp, tides}, b.asked, "expected one retry, of the failed project given")
}

// firstOnly is a Start that takes the first work handed to it, refuses the rest
// and counts both.
type firstOnly struct {
	starts int
	work   func(context.Context)
}

func (f *firstOnly) start(_ context.Context, work func(context.Context)) bool {
	f.starts++
	if f.starts > 1 {
		return false
	}
	f.work = work
	return true
}

func TestPrefixes_RetryFailed_does_not_try_again_a_retry_that_start_refused(t *testing.T) {
	f := &firstOnly{}
	p := project.NewPrefixes(f.start, (&bd{t: t, answers: map[string][]answer{tides: {{failure: "locked"}}}}).ask, 1)
	p.Observe(t.Context(), []string{tides})
	f.work(t.Context())

	got := p.RetryFailed(t.Context(), []string{tides})
	p.RetryFailed(t.Context(), []string{tides})

	require.Equal(t, 2, f.starts, "expected one start for the lookup and one for the retry")
	require.Equal(t, lookups([]string{tides}, none(), idle()), got, "expected no lookup counted as running")
}

func TestPrefixes_what_it_returns_is_a_copy(t *testing.T) {
	p, h, _ := newPrefixes(t, map[string][]answer{tides: {{prefix: "td"}}, moon: {{failure: "locked"}}})
	p.Observe(t.Context(), []string{tides, moon})
	h.run(t.Context())
	p.Observe(t.Context(), []string{reef})
	got := known(t, p)

	got.Seen[kelp] = true
	got.Prefixes[kelp] = "kp"
	got.Running[kelp] = 1
	p.ByProject()[kelp] = "kp"
	p.Failures()[kelp] = "gone"

	require.Equal(t, lookups([]string{tides, moon, reef}, map[string]string{tides: "td"}, map[string]int{reef: 1}), known(t, p), "expected what is known unchanged")
	require.Equal(t, map[string]string{tides: "td"}, p.ByProject(), "expected ByProject() unchanged")
	require.Equal(t, map[string]string{moon: "locked"}, p.Failures(), "expected Failures() unchanged")
}

// doneAndRunning observes many projects one by one, each looked up on a
// goroutine of its own, and after every 200th reads until no lookup runs. It
// returns each project a read showed with its result and still running. A read
// can fall between a result and its count only by chance, so it takes many.
func doneAndRunning(t *testing.T, answered answer, read func(*project.Prefixes) (done map[string]string, running map[string]int)) []string {
	t.Helper()
	var lookingUp goroutines
	p := project.NewPrefixes(lookingUp.start, func(context.Context, string) (string, string, bool) {
		return answered.prefix, answered.failure, answered.ended
	}, 4)
	defer lookingUp.Close()
	var both []string
	for i := range 2000 {
		p.Observe(t.Context(), []string{"/work/" + strconv.Itoa(i)})
		if i%200 != 0 {
			continue
		}
		for {
			done, running := read(p)
			for dir := range running {
				if done[dir] != "" {
					both = append(both, dir)
				}
			}
			if len(running) == 0 {
				break
			}
		}
	}
	return both
}

func TestPrefixes_a_prefix_is_never_seen_while_its_lookup_still_counts_as_running(t *testing.T) {
	read := func(p *project.Prefixes) (map[string]string, map[string]int) {
		got := known(t, p)
		return got.Prefixes, got.Running
	}

	both := doneAndRunning(t, answer{prefix: "dk"}, read)

	require.Empty(t, both, "expected no project with a prefix among those running")
}

func TestPrefixes_a_failure_is_never_seen_while_its_lookup_still_counts_as_running(t *testing.T) {
	read := func(p *project.Prefixes) (map[string]string, map[string]int) {
		// The failures first: a lookup counted out since then is no longer running.
		failed := p.Failures()
		return failed, known(t, p).Running
	}

	both := doneAndRunning(t, answer{failure: "locked"}, read)

	require.Empty(t, both, "expected no project with a failure among those running")
}
