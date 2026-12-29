package backlog_test

import (
	"testing"

	"docket/internal/backlog"

	"github.com/stretchr/testify/require"
)

// asking is what calls of Ask gave, and how often they called ask.
type asking struct {
	given []backlog.Found
	asked int
}

// askTwice asks missing for the bead twice, with an ask that answers the same
// each time.
func askTwice(missing *backlog.Missing, id string, found backlog.Found, gone bool) asking {
	var got asking
	ask := func() (backlog.Found, bool) {
		got.asked++
		return found, gone
	}
	for range 2 {
		got.given = append(got.given, missing.Ask(id, ask))
	}
	return got
}

func TestMissing_Ask(t *testing.T) {
	notFound := backlog.Found{ID: "dk-a1", Error: backlog.NotFound}
	unread := backlog.Found{ID: "dk-a1", Error: backlog.Unread}
	for name, tc := range map[string]struct {
		found   backlog.Found
		missing bool
		want    asking
	}{
		"gives a bead bd does not have as not found, and does not ask again": {
			found:   backlog.Found{},
			missing: true,
			want:    asking{given: []backlog.Found{notFound, notFound}, asked: 1},
		},
		"asks again for a bead that could not be read": {
			found:   unread,
			missing: false,
			want:    asking{given: []backlog.Found{unread, unread}, asked: 2},
		},
		"asks again after an answer that was not of the bead": {
			found:   notFound,
			missing: false,
			want:    asking{given: []backlog.Found{notFound, notFound}, asked: 2},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var missing backlog.Missing

			got := askTwice(&missing, "dk-a1", tc.found, tc.missing)

			require.Equal(t, tc.want, got, "expected what Ask() gave and how often it called ask")
		})
	}
}
