package askcall_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server/internal/askcall"
)

// answered is what the file check gives for a path.
type answered struct {
	status int
	why    string
	err    error
}

// steps stands in for what a call is made of, and records the steps taken, in
// order. It is the call's lock too.
type steps struct{ taken []string }

func (s *steps) Lock()   { s.take("lock") }
func (s *steps) Unlock() { s.take("unlock") }

func (s *steps) take(step string) { s.taken = append(s.taken, step) }

// call is a call whose Log gives the reply to fresh asks that name the paths, and
// whose check gives each path its answer.
func (s *steps) call(paths []string, answers map[string]answered, set ...func(*askcall.Call)) askcall.Call {
	check := func(_ context.Context, path string) (int, string, error) {
		s.take("check " + path)
		a := answers[path]
		return a.status, a.why, a.err
	}
	c := askcall.Call{
		Lock:     s,
		Log:      s.log(true, true),
		Notify:   func(context.Context) { s.take("notify") },
		Unlocked: func() { s.take("unlocked") },
		Files: func() ([]string, askcall.Check) {
			s.take("files")
			return paths, check
		},
	}
	for _, change := range set {
		change(&c)
	}
	return c
}

// log is a Log that finds the asks fresh, or the call answered when not ok.
func (s *steps) log(fresh, ok bool) func() (map[string]any, bool, bool) {
	return func() (map[string]any, bool, bool) {
		s.take("log")
		if !ok {
			return nil, fresh, false
		}
		return map[string]any{"ids": []string{"c1"}}, fresh, true
	}
}

func requireReply(t *testing.T, want string, reply map[string]any) {
	t.Helper()
	got, err := json.Marshal(reply)
	require.NoError(t, err, "expected the reply to be JSON")
	require.JSONEq(t, want, string(got), "expected the reply to the call")
}

func TestCall_logs_and_notifies_holding_the_lock_and_tries_the_files_once_it_is_free(t *testing.T) {
	s := &steps{}
	c := s.call([]string{"web/gone.go", "web/flaky.go", "web/link.go"}, map[string]answered{
		"web/gone.go":  {status: 404, why: "not found"},
		"web/flaky.go": {err: errors.New("git failed")},
		"web/link.go":  {status: 403, why: "a link"},
	})

	reply, ok := c.Run(t.Context())

	require.True(t, ok, "expected a reply to write")
	requireReply(t, `{"ids":["c1"],"unopened":[{"path":"web/gone.go","why":"not found"},{"path":"web/link.go","why":"a link"}]}`, reply)
	require.Equal(t, []string{
		"lock", "log", "notify", "unlock", "unlocked",
		"files", "check web/gone.go", "check web/flaky.go", "check web/link.go",
	}, s.taken, "expected the steps of the call in order")
}

func TestCall_logged_before_is_not_notified_and_has_its_files_tried_anew(t *testing.T) {
	s := &steps{}
	c := s.call([]string{"web/gone.go"}, map[string]answered{"web/gone.go": {status: 404, why: "not found"}},
		func(c *askcall.Call) { c.Log = s.log(false, true) })

	reply, ok := c.Run(t.Context())

	require.True(t, ok, "expected a reply to write")
	requireReply(t, `{"ids":["c1"],"unopened":[{"path":"web/gone.go","why":"not found"}]}`, reply)
	require.Equal(t, []string{"lock", "log", "unlock", "unlocked", "files", "check web/gone.go"}, s.taken,
		"expected no notification")
}

func TestCall_that_Log_has_answered_tries_no_file(t *testing.T) {
	tests := []struct {
		name  string
		fresh bool
		want  []string
	}{
		{name: "nothing_logged", fresh: false, want: []string{"lock", "log", "unlock", "unlocked"}},
		{name: "asks_logged_are_still_notified", fresh: true, want: []string{"lock", "log", "notify", "unlock", "unlocked"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &steps{}
			c := s.call([]string{"web/gone.go"}, nil, func(c *askcall.Call) { c.Log = s.log(tt.fresh, false) })

			_, ok := c.Run(t.Context())

			require.False(t, ok, "expected no reply to write")
			require.Equal(t, tt.want, s.taken, "expected no file to be asked for")
		})
	}
}

func TestCall_names_only_a_file_known_not_to_open(t *testing.T) {
	const none = `{"ids":["c1"]}`
	const named = `{"ids":["c1"],"unopened":[{"path":"web/a.go","why":"refused"}]}`
	tests := []struct {
		name   string
		status int
		err    error
		want   string
	}{
		{name: "200", status: 200, err: nil, want: none},
		{name: "400", status: 400, err: nil, want: none},
		{name: "403", status: 403, err: nil, want: named},
		{name: "404", status: 404, err: nil, want: named},
		{name: "409", status: 409, err: nil, want: none},
		{name: "413", status: 413, err: nil, want: named},
		{name: "415", status: 415, err: nil, want: named},
		{name: "500", status: 500, err: nil, want: none},
		{name: "404_with_an_error", status: 404, err: errors.New("git failed"), want: none},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &steps{}
			c := s.call([]string{"web/a.go"}, map[string]answered{"web/a.go": {status: tt.status, why: "refused", err: tt.err}})

			reply, _ := c.Run(t.Context())

			requireReply(t, tt.want, reply)
		})
	}
}

func TestCall_stops_trying_files_after_3_seconds_and_names_those_found_by_then(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &steps{}
		// web/hung.go is answered only once its context ends.
		check := func(ctx context.Context, path string) (int, string, error) {
			s.take("check " + path)
			if path != "web/hung.go" {
				return 404, "not found", nil
			}
			<-ctx.Done()
			return 0, "", ctx.Err()
		}
		c := s.call(nil, nil, func(c *askcall.Call) {
			c.Files = func() ([]string, askcall.Check) {
				return []string{"web/gone.go", "web/hung.go", "web/after.go"}, check
			}
		})
		start := time.Now()

		reply, ok := c.Run(t.Context())

		require.Equal(t, 3*time.Second, time.Since(start), "expected the files to be tried for 3 seconds")
		require.True(t, ok, "expected a reply to write")
		requireReply(t, `{"ids":["c1"],"unopened":[{"path":"web/gone.go","why":"not found"}]}`, reply)
		require.Equal(t, []string{"lock", "log", "notify", "unlock", "unlocked", "check web/gone.go", "check web/hung.go"}, s.taken,
			"expected no file to be tried after the limit")
	})
}
