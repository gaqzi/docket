package datedname_test

import (
	"testing"
	"time"

	"docket/internal/log/internal/datedname"

	"github.com/stretchr/testify/require"
)

// parsedName is what Parse returns.
type parsedName struct {
	day    time.Time
	number int
	ok     bool
}

func parsed(file, name string) parsedName {
	day, number, ok := datedname.Parse(file, name)
	return parsedName{day, number, ok}
}

func TestFormat_puts_the_day_before_the_last_extension_and_Parse_reads_it_back(t *testing.T) {
	t.Parallel()
	tenth := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	ahead := time.FixedZone("", 2*60*60)
	behind := time.FixedZone("", -2*60*60)
	cases := []struct {
		name    string
		file    string
		day     time.Time
		zone    *time.Location
		number  int
		want    string
		wantDay time.Time
	}{
		{"a file with an extension", "log.jsonl", tenth, time.UTC, 1, "log-2026-03-10.jsonl", tenth},
		{"a second file of a day", "log.jsonl", tenth, time.UTC, 2, "log-2026-03-10-2.jsonl", tenth},
		{"another extension", "docket.log", tenth, time.UTC, 1, "docket-2026-03-10.log", tenth},
		{"no extension", "docket", tenth, time.UTC, 1, "docket-2026-03-10", tenth},
		{"a second file of a day with no extension", "docket", tenth, time.UTC, 12, "docket-2026-03-10-12", tenth},
		{"two extensions", "my.docket.log", tenth, time.UTC, 1, "my.docket-2026-03-10.log", tenth},
		{"a path, which gives a plain name", "/var/lib/docket/log.jsonl", tenth, time.UTC, 1, "log-2026-03-10.jsonl", tenth},
		{"a time whose day is later in a zone east of it", "log.jsonl", time.Date(2026, 3, 10, 22, 30, 0, 0, time.UTC), ahead, 1,
			"log-2026-03-11.jsonl", time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC)},
		{"a time whose day is earlier in a zone west of it", "log.jsonl", time.Date(2026, 3, 11, 0, 30, 0, 0, time.UTC), behind, 1,
			"log-2026-03-10.jsonl", tenth},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := datedname.Format(c.file, c.day, c.zone, c.number)

			require.Equal(t, c.want, got, "expected the name %s is closed under", c.file)
			require.Equal(t, parsedName{c.wantDay, c.number, true}, parsed(c.file, got), "expected Parse to read it back")
		})
	}
}

func TestParse_refuses_a_name_Format_never_returns_for_the_file(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		file string
		of   string
	}{
		{"the file itself", "log.jsonl", "log.jsonl"},
		{"a date there is not", "log.jsonl", "log-2026-13-40.jsonl"},
		{"a day the month does not have", "log.jsonl", "log-2026-02-30.jsonl"},
		{"a month with one digit", "log.jsonl", "log-2026-3-10.jsonl"},
		{"the number 1", "log.jsonl", "log-2026-03-10-1.jsonl"},
		{"the number 0", "log.jsonl", "log-2026-03-10-0.jsonl"},
		{"a number with a leading zero", "log.jsonl", "log-2026-03-10-02.jsonl"},
		{"a number with a sign", "log.jsonl", "log-2026-03-10-+2.jsonl"},
		{"text after the number", "log.jsonl", "log-2026-03-10-2x.jsonl"},
		{"a new file not yet whole", "log.jsonl", "log.jsonl.new"},
		{"an ending after the extension", "log.jsonl", "log-2026-03-10.jsonl.new"},
		{"another extension", "log.jsonl", "log-2026-03-10.log"},
		{"another file's name", "log.jsonl", "docket-2026-03-10.jsonl"},
		{"an extension the file has not", "docket", "docket-2026-03-10.log"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, ok := datedname.Parse(c.file, c.of)

			require.False(t, ok, "expected %s to be no closed name of %s", c.of, c.file)
		})
	}
}
