// The day Trends is looked at for, as the address asks for it: yesterday, now,
// or a day written as 2006-01-02.

package trend

import (
	"fmt"
	"time"
)

// nowAsked asks for today, as far as it has come.
const nowAsked = "now"

// loggedWithin is how long after a day's end the cost of each of its stories is
// logged: a bead is counted settle after its closing, at the next hourly look.
const loggedWithin = settle + time.Hour

// dayAsked is the calendar day asked for at now, whose zone is that of the
// days. Calendar days are held at noon UTC, where each is 24 hours long.
func dayAsked(asked string, now time.Time) (time.Time, error) {
	switch asked {
	case "":
		return noonOf(now).AddDate(0, 0, -1), nil
	case nowAsked:
		return noonOf(now), nil
	}
	day, err := time.Parse(time.DateOnly, asked)
	if err != nil || noonOf(day).After(noonOf(now)) {
		return time.Time{}, fmt.Errorf("day must be now or a date up to today as 2006-01-02, got %q", asked)
	}
	return noonOf(day), nil
}

// noonOf is the calendar day of t in its zone, at noon UTC.
func noonOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
}

// ShownDay is the day shown, as the page names it and goes on from it.
type ShownDay struct {
	// Day is it, as 2006-01-02.
	Day string `json:"day"`
	// Relative is "today", "yesterday" or blank.
	Relative string `json:"relative,omitzero"`
	// Before and After ask for the days before and after it, as dayAsked reads
	// them: blank is yesterday, and nil is that there is none to go to.
	Before *string `json:"before,omitzero"`
	After  *string `json:"after,omitzero"`
	// Partial is set when the day ended too short a while ago for the costs of
	// all its stories to be logged.
	Partial bool `json:"partial,omitzero"`
}

// shownDayOf is what is said of the day shown at now, of a project whose first
// story closed on first, zero for one with none.
func shownDayOf(day, now, first time.Time) ShownDay {
	today := noonOf(now)
	yesterday := today.AddDate(0, 0, -1)
	askFor := func(d time.Time) *string {
		asked := d.Format(time.DateOnly)
		switch {
		case d.Equal(today):
			asked = nowAsked
		case d.Equal(yesterday):
			asked = ""
		}
		return &asked
	}
	y, m, d := day.Date()
	end := time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
	shown := ShownDay{Day: day.Format(time.DateOnly), Partial: now.Sub(end) < loggedWithin}
	switch {
	case day.Equal(today):
		shown.Relative = "today"
	case day.Equal(yesterday):
		shown.Relative = "yesterday"
	}
	if !first.IsZero() && day.After(noonOf(first)) {
		shown.Before = askFor(day.AddDate(0, 0, -1))
	}
	if day.Before(today) {
		shown.After = askFor(day.AddDate(0, 0, 1))
	}
	return shown
}
