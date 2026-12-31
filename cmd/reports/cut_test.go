// A page.json that holds a name twice or a byte that is not UTF-8 cannot be
// read, and the listing shows its report all the same.

package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRun_tells_the_connection_of_a_page_it_cannot_read(t *testing.T) {
	tests := []struct {
		name, page string
	}{
		{"one with a name twice", `{"model":{"tab":"a","tab":"b"},"connection":[]}`},
		{"one with half a character", `{"model":{"text":"cut \ud83d"},"connection":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := connectionListed(t, tt.page)

			require.Equal(t, "connection: cannot be read\n", got, "expected the connection told as unreadable")
		})
	}
}
