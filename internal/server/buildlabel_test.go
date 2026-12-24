package server_test

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

func settings(kv ...string) *debug.BuildInfo {
	info := &debug.BuildInfo{}
	for i := 0; i < len(kv); i += 2 {
		info.Settings = append(info.Settings, debug.BuildSetting{Key: kv[i], Value: kv[i+1]})
	}
	return info
}

func TestBuildLabel(t *testing.T) {
	tests := []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"no build info", nil, false, "unknown"},
		{"build info that is not ok", settings("vcs.revision", "abc123"), false, "unknown"},
		{"no revision setting", settings("vcs.modified", "true"), true, "unknown"},
		{"an empty revision", settings("vcs.revision", ""), true, "unknown"},
		{"a revision", settings("vcs.revision", "abc123", "vcs.modified", "false"), true, "abc123"},
		{"a modified revision", settings("vcs.revision", "abc123", "vcs.modified", "true"), true, "abc123-modified"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := server.BuildLabel(tt.info, tt.ok)

			require.Equal(t, tt.want, got, "expected the build label")
		})
	}
}
