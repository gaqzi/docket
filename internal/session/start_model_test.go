package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/session"
)

func TestStartModel_is_the_model_asked_for_and_sonnet_when_none_is(t *testing.T) {
	const refused = "model must be fable, opus or sonnet"
	tests := []struct {
		name, asked, model, violation string
	}{
		{"fable", "fable", "fable", ""},
		{"opus", "opus", "opus", ""},
		{"sonnet", "sonnet", "sonnet", ""},
		{"none", "", "sonnet", ""},
		{"a model docket does not offer", "haiku", "", refused},
		{"a name in another case", "Sonnet", "", refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model, violation := session.StartModel(tt.asked)

			require.Equal(t, [2]string{tt.model, tt.violation}, [2]string{model, violation}, "expected the model and the violation of %q", tt.asked)
		})
	}
}
