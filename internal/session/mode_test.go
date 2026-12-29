package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/session"
)

func TestMode_gives_the_permission_mode_of_the_operating_system(t *testing.T) {
	tests := []struct {
		name string
		goos string
		want string
	}{
		{"Linux", "linux", "bypassPermissions"},
		{"macOS", "darwin", "auto"},
		{"a system that is neither", "freebsd", "auto"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := session.Mode(tt.goos)

			require.Equal(t, tt.want, got, "expected Mode to give the mode of the system")
		})
	}
}
