package logline_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
)

// What a line written before docket used encoding/json/v2 can hold, or one
// changed by hand, is read as it was.
func TestRead_takes_of_an_older_line_what_it_took(t *testing.T) {
	answered := func(answer string) logline.Answered {
		return logline.Answered{Thread: "c1", Answer: answer}
	}
	tests := []struct {
		name, data string
		want       logline.Answered
	}{
		{"the last of a name that stands twice", `{"card":"c1","answer":"8080","answer":"9090"}`, answered("9090")},
		{"U+FFFD for a byte that is not UTF-8", "{\"card\":\"c1\",\"answer\":\"80\xff\"}", answered("80\ufffd")},
		{"the rest beside a name it does not know", `{"card":"c1","later":{"a":1},"answer":"8080"}`, answered("8080")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"p1","action":"card.answered","data":{}}` + "\n" +
				`{"seq":2,"at":"2026-12-17T10:00:00Z","session":"p1","action":"card.answered","data":` + tt.data + `}` + "\n"
			opened, err := log.New(nil, []byte(raw), time.Now, logline.Turn, func(int, int) {})
			require.NoError(t, err, "expected New to read the lines")

			var got logline.Answered
			err = logline.Read(opened.Lines()[1], &got)

			require.NoError(t, err, "expected Read to take the line")
			require.Equal(t, tt.want, got, "expected Read of the second line")
		})
	}
}
