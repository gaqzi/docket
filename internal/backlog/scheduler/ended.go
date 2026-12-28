package scheduler

// Ended reports whether the run has ended, its unit failed or its tab not
// open, and why.
func Ended(r UnfinishedRun, open func(tab string) bool) (why string, ended bool) {
	if r.Failed {
		return r.Why, true
	}
	if !open(r.Tab) {
		return "tab gone", true
	}
	return "", false
}
