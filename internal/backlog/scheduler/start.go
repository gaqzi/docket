package scheduler

// Mode is the permission mode of a scheduled session on the operating system.
func Mode(goos string) string {
	if goos == "linux" {
		return "bypassPermissions"
	}
	return "auto"
}

// Prompt is the first prompt of the run of the bead. The dispatch skill looks
// for the grant on a line of its own.
func Prompt(bead string) string {
	return "/bjornstack:dispatch " + bead + "\n\nGrant: unattended\n\nI approve landing " + bead +
		" on main, pushing it and then pushing the beads tracker with bd dolt push, once its reviews are clean " +
		"and its checks pass. Do it without asking me, " +
		"also where the project's instructions want my yes. Ask me only if it would change a story's acceptance, " +
		"the text of a decision, a permission or a hook, if a serious review finding stays open, " +
		"or if the checks cannot be made to pass. After the landing, put the calls I might want changed on the feed."
}

// UnattendedEnding ends the first prompt of the session that replaces one of
// the run of the bead. The dispatch skill does not keep the grant between
// sessions, so the ending holds it again.
func UnattendedEnding(bead string) string {
	return "\n\nGrant: unattended\n\nMy yes to landing " + bead + " on main, pushing it and then pushing the beads tracker with bd dolt push, " +
		"all without asking, still holds."
}
