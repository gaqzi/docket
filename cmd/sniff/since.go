package main

import (
	"strconv"
	"strings"
	"time"
)

// readSince returns the instant that the value of --since names: midnight UTC
// of a date such as 2026-12-20, or, for a number of days such as 14d, of the
// day that many days before now's UTC day.
func readSince(value string, now time.Time) (time.Time, error) {
	if date, err := time.Parse(time.DateOnly, value); err == nil {
		return date, nil
	}
	if count, ok := strings.CutSuffix(value, "d"); ok {
		// 32 bits keep the day within what time.Time can hold.
		if days, err := strconv.ParseUint(count, 10, 32); err == nil {
			year, month, day := now.UTC().Date()
			return time.Date(year, month, day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -int(days)), nil
		}
	}
	msg := "--since takes a date such as 2026-12-20 or a number of days such as 14d, not " + quote(value)
	return time.Time{}, usageError{msg: msg + "\n" + usage}
}

// commitsSince returns the commits not before since, which is all of them for
// the zero time.
func commitsSince(commits []commit, since time.Time) []commit {
	var within []commit
	for _, c := range commits {
		if !c.at.Before(since) {
			within = append(within, c)
		}
	}
	return within
}
