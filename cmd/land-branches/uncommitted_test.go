package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInTheWay_takes_a_folder_of_a_changed_path_and_what_lies_below_one(t *testing.T) {
	for _, tc := range []struct {
		name        string
		uncommitted []string
		changed     []string
		want        []string
	}{
		{name: "a file where the branch needs a folder", uncommitted: []string{"lib"}, changed: []string{"lib/n.txt"}, want: []string{"lib"}},
		{name: "a file below where the branch adds a file", uncommitted: []string{"notes/my page.txt"}, changed: []string{"notes"}, want: []string{"notes/my page.txt"}},
		{name: "a name that begins with a changed path", uncommitted: []string{"a.txt.orig"}, changed: []string{"a.txt"}, want: nil},
		{name: "a name that only begins a changed path", uncommitted: []string{"note"}, changed: []string{"notes"}, want: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := inTheWay(tc.uncommitted, tc.changed)

			require.Equal(t, tc.want, got, "expected the paths in the way")
		})
	}
}
