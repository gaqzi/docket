// Package procstat reads what a /proc/<pid>/stat file says of a process.
package procstat

import "strings"

// OtherStart reports whether the process started at another time than
// procStart, given what reading its stat file returned. It is false when either
// start time is unknown: procStart is empty, the read failed or the line has no
// start time.
func OtherStart(procStart string, stat []byte, err error) bool {
	if procStart == "" || err != nil {
		return false
	}
	start := startTimeIn(string(stat))
	return start != "" && start != procStart
}

// startTimeIn returns field 22 of a process's stat line, or "" when it has
// none. Field 2, the command name, may hold spaces and parentheses, so the
// fields are counted from its last ")".
func startTimeIn(stat string) string {
	fields := strings.Fields(stat[strings.LastIndex(stat, ")")+1:])
	if len(fields) < 20 {
		return ""
	}
	return fields[19]
}
