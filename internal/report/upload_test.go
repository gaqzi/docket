package report_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/report"
)

const namesDiffer = "attachment names must differ and none may be log.jsonl, page.json or seq"

// heldNames is n distinct attachment names.
func heldNames(n int) []string {
	var names []string
	for i := range n {
		names = append(names, fmt.Sprintf("f%d.txt", i))
	}
	return names
}

func TestNameViolation_gives_the_first_of_the_refusals_that_apply(t *testing.T) {
	long := strings.Repeat("n", 201)
	tests := []struct {
		name, attachment string
		held             []string
		want             string
	}{
		{name: "empty", attachment: "", held: nil, want: namesDiffer},
		{name: "a dot", attachment: ".", held: nil, want: namesDiffer},
		{name: "a slash", attachment: "/", held: nil, want: namesDiffer},
		{name: "taken and too long", attachment: long, held: []string{long}, want: namesDiffer},
		{name: "too long with all held", attachment: long, held: heldNames(20), want: "an attachment name is at most 200 bytes"},
		{name: "reserved with all held", attachment: "seq", held: heldNames(20), want: namesDiffer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := report.NameViolation(tt.attachment, tt.held)

			require.Equal(t, tt.want, got, "expected the refusal of NameViolation for %q", tt.attachment)
		})
	}
}
