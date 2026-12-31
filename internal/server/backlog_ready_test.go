package server_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// The cases of when a bead is ready beyond the labelled and listed one in
// backlog_test.go.
func TestBacklog_a_bead_is_ready_only_with_the_label_and_bd_ready_listing_it(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		issueType string
		status    string
		label     string
		readyList string
		want      bool
	}{
		{name: "labelled and not listed", issueType: "task", status: "open", label: "ready:dispatch", readyList: `[]`, want: false},
		{name: "listed without the label", issueType: "task", status: "open", label: "area:docket", readyList: `[{"id":"al-e"}]`, want: false},
		{name: "in progress and not listed", issueType: "task", status: "in_progress", label: "ready:dispatch", readyList: `[]`, want: false},
		{name: "a labelled and listed epic", issueType: "epic", status: "open", label: "ready:dispatch", readyList: `[{"id":"al-e"}]`, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := startBead(t, "")
			alpha := b.project("alpha", "al")
			b.write(alpha, ".list.json", fmt.Sprintf(`[{"id":"al-e","title":"Phone app","status":%q,"priority":2,"issue_type":%q,"labels":[%q]}]`, tc.status, tc.issueType, tc.label))
			b.write(alpha, ".ready.json", tc.readyList)
			b.ask("s1", alpha)
			b.awaitPrefixes("al")

			got := b.backlog()

			require.JSONEq(t, "["+projectWith(alpha, fmt.Sprintf(`{"id":"al-e","title":"Phone app","status":%q,"priority":2,"type":%q,"labels":[%q],"ready":%t}`,
				tc.status, tc.issueType, tc.label, tc.want))+"]", b.field("projects", got), "expected the bead as ready or not")
		})
	}
}
