// An older report whose id is filed anew while the server goes through the older
// reports. The other cases of the older reports are in reports_list_test.go. The
// stand-in bd is in beads_test.go.

package server_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The log knows of no r1, so the report filed gets that id while bd show holds
// the pass, and the folder that named a bead is moved aside.
func TestServer_puts_no_older_report_in_its_bead_when_its_id_is_filed_anew_meanwhile(t *testing.T) {
	t.Parallel()
	root, al := beadRoot(t)
	b := serveBead(t, root, "", nil, heldBdLimit)
	b.reviewedFile("r1", "al-1\n")
	b.bead(b.project("al", "al"), "al-1", "Ship the cart")
	b.ask("s1", al)
	b.awaitPrefixes("al")
	b.write(al, ".block", "")
	b.reportBeads()
	awaitCount(t, 1, "bd show runs", func() (int, error) {
		calls, err := b.tryCalls()
		return len(callsOfKind(calls, showCall)), err
	})

	filed := b.fileReport(text("The tab is blank"), page(pageJSON))
	b.write(al, ".release", "")
	b.awaitLines("reports.recovered", 1)

	require.Equal(t, 200, filed.status, "expected the report filed, got body %s", filed.body)
	require.Contains(t, b.dataOf("report.filed"), `"id":"r1"`, "expected it filed under the older report's id")
	require.Equal(t, []string{"reports.recovered"}, b.recoveryActions(), "expected no line that puts r1 in the older report's bead")
	require.NotContains(t, b.listedReports(), "al-1", "expected r1 listed in no bead")
}
