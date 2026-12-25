// Package datedname writes and reads the dated names that log files are closed
// under.
package datedname

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Format returns the plain name that file, a name or a path, is closed
// under: its base name with the date it is in zone at the instant at, before
// the last extension, or at the end when it has none. A number above 1 is added
// after the date as "-<number>".
func Format(file string, at time.Time, zone *time.Location, number int) string {
	stem, extension := splitName(file)
	name := stem + "-" + at.In(zone).Format(time.DateOnly)
	if number > 1 {
		name += "-" + strconv.Itoa(number)
	}
	return name + extension
}

// Parse returns the date, as midnight UTC, and the number that name
// was closed under. ok is false for a name Format never returns for file.
func Parse(file, name string) (day time.Time, number int, ok bool) {
	stem, extension := splitName(file)
	dated := strings.TrimSuffix(strings.TrimPrefix(name, stem+"-"), extension)
	if len(dated) < len(time.DateOnly) {
		return time.Time{}, 0, false
	}
	day, err := time.Parse(time.DateOnly, dated[:len(time.DateOnly)])
	if err != nil {
		return time.Time{}, 0, false
	}
	number = 1
	if numbered := dated[len(time.DateOnly):]; numbered != "" {
		if number, err = strconv.Atoi(strings.TrimPrefix(numbered, "-")); err != nil {
			return time.Time{}, 0, false
		}
	}
	// What was read leniently above is a closed name only as Format writes it.
	if Format(file, day, time.UTC, number) != name {
		return time.Time{}, 0, false
	}
	return day, number, true
}

// splitName splits the base name of file before its last extension.
func splitName(file string) (stem, extension string) {
	base := filepath.Base(file)
	extension = filepath.Ext(base)
	return strings.TrimSuffix(base, extension), extension
}
