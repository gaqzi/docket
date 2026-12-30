package scheduler

import "docket/internal/logline"

// Prompt is the first prompt of the run that builds the bead. The dispatch skill looks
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
// the run that builds the bead. The dispatch skill does not keep the grant between
// sessions, so the ending holds it again.
func UnattendedEnding(bead string) string {
	return "\n\nGrant: unattended\n\nMy yes to landing " + bead + " on main, pushing it and then pushing the beads tracker with bd dolt push, " +
		"all without asking, still holds."
}

// StoryPrompt is the first prompt of the run that writes the stories of the
// bead.
func StoryPrompt(bead string) string {
	return "/bjornstack:story-definition " + bead + "\n\nI am not here while you work. Put what only I can decide on the docket, " +
		"and the calls I might want changed on the feed. Write the stories only: build nothing and land nothing. " +
		"Do not claim " + bead + ": docket builds it only while its status is open."
}

// StoriesEnding ends the first prompt of the session that replaces one of the
// run that writes the stories of the bead.
func StoriesEnding(bead string) string {
	return "\n\nI am not here while you work. This is still only to write the stories of " + bead +
		": build nothing and land nothing. Do not claim " + bead + ": docket builds it only while its status is open."
}

// SuccessorEnding is what ends the first prompt of the session that replaces the
// one in the tab of tabLabel: what its run holds it to, "" for a tab of no run.
func (rs *Runs) SuccessorEnding(tabLabel string) string {
	r := rs.kept.heldOrTakenOut(hasTab(tabLabel))
	switch {
	case r == nil:
		return ""
	case r.For == logline.ForStories:
		return StoriesEnding(r.Bead)
	}
	return UnattendedEnding(r.Bead)
}
