package notification_test

import (
	"testing"

	"docket/internal/notification"

	"github.com/stretchr/testify/require"
)

func TestForAsks_titles_one_ask_as_a_thread_and_more_as_threads(t *testing.T) {
	for _, tc := range []struct {
		name  string
		count int
		want  string
	}{
		{name: "one ask", count: 1, want: `{"body":"Which port?","title":"1 thread from review-reports"}` + "\n"},
		{name: "two asks", count: 2, want: `{"body":"Which port?","title":"2 threads from review-reports"}` + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := notification.ForAsks("review-reports", tc.count, "Which port?")

			require.NoError(t, err, "expected ForAsks to encode the message")
			require.Equal(t, tc.want, string(got), "expected the message of ForAsks")
		})
	}
}
