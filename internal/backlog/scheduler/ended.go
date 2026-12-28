package scheduler

// Ended reports whether the run has ended, its unit failed or its window not
// open, and why.
func Ended(r UnfinishedRun, open func(window string) bool) (why string, ended bool) {
	if r.Failed {
		return r.Why, true
	}
	if !open(r.Window) {
		return "tab gone", true
	}
	return "", false
}
