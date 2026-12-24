package pageshell_test

import (
	"testing"

	"docket/internal/server/internal/pageshell"

	"github.com/stretchr/testify/require"
)

func TestBuildID(t *testing.T) {
	built := pageshell.BuildID("shell", "head", []byte("app"), []byte("style"))
	tests := []struct {
		name  string
		shell string
		head  string
		app   string
		style string
		want  bool
	}{
		{"the same content gives the same id", "shell", "head", "app", "style", true},
		{"another shell gives another id", "shell 2", "head", "app", "style", false},
		{"another board head gives another id", "shell", "head 2", "app", "style", false},
		{"another app gives another id", "shell", "head", "app 2", "style", false},
		{"another stylesheet gives another id", "shell", "head", "app", "style 2", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pageshell.BuildID(tt.shell, tt.head, []byte(tt.app), []byte(tt.style))

			require.Equal(t, tt.want, got == built, "expected the id of the page files to match only for the same content")
		})
	}
}
