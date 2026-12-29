package session

// Mode is the permission mode of a session docket starts on the operating
// system, when nobody picks another.
func Mode(goos string) string {
	if goos == "linux" {
		return "bypassPermissions"
	}
	return "auto"
}
