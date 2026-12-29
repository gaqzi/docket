package main

import (
	"strconv"
	"strings"
	"time"
)

// command is what the command line asks for.
type command struct {
	ids []string
	// since is the instant before which closed beads are left out, and zero
	// when --since is not given.
	since time.Time
}

// parseArgs reads the command line, counting a number of days back from now.
func parseArgs(args []string, now time.Time) (command, error) {
	var asked command
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case arg == "--since":
			if !asked.since.IsZero() {
				return command{}, usageError{msg: "--since given twice"}
			}
			if len(args) == 0 {
				return command{}, usageError{msg: "--since needs a value"}
			}
			since, err := readSince(args[0], now)
			if err != nil {
				return command{}, err
			}
			asked.since, args = since, args[1:]
		case strings.HasPrefix(arg, "-"):
			return command{}, usageError{msg: "unknown flag " + strconv.Quote(arg)}
		default:
			asked.ids = append(asked.ids, arg)
		}
	}
	return asked, nil
}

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
	msg := "--since takes a date such as 2026-12-20 or a number of days such as 14d, not " + strconv.Quote(value)
	return time.Time{}, usageError{msg: msg}
}
