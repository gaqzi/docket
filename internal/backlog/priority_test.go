package backlog_test

import (
	"testing"

	"docket/internal/backlog"

	"github.com/stretchr/testify/require"
)

// read is what ReadPriority answers.
type read struct {
	priority  int
	violation string
}

func TestReadPriority(t *testing.T) {
	refused := read{violation: "priority must be 0 to 4"}
	for name, tc := range map[string]struct {
		text string
		want read
	}{
		"takes 0":                 {text: "0", want: read{priority: 0}},
		"takes 4":                 {text: "4", want: read{priority: 4}},
		"takes minus zero as 0":   {text: "-0", want: read{priority: 0}},
		"takes plus zero as 0":    {text: "+0", want: read{priority: 0}},
		"refuses -1":              {text: "-1", want: refused},
		"refuses 5":               {text: "5", want: refused},
		"refuses a number quoted": {text: `"2"`, want: refused},
		"refuses a decimal point": {text: "2.0", want: refused},
		"refuses an exponent":     {text: "1e0", want: refused},
		"refuses null":            {text: "null", want: refused},
		"refuses nothing at all":  {text: "", want: refused},
	} {
		t.Run(name, func(t *testing.T) {
			priority, violation := backlog.ReadPriority(tc.text)

			require.Equal(t, tc.want, read{priority: priority, violation: violation}, "expected the answer of ReadPriority()")
		})
	}
}
