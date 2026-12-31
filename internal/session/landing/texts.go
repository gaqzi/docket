// The texts of a landing: what docket types into the tab, the hand-off's file
// and the first prompt of the session that goes on from it.

package landing

import (
	"path/filepath"
	"strings"
	"unicode"
)

// maxPromptBytes is the longest first prompt that holds a hand-off: rex is
// given it as one argument, and Linux takes at most 128 KiB in one.
const maxPromptBytes = 102_400

// The lines a hand-off file is read by.
const (
	handOffEnd    = "END OF HANDOVER"
	nothingToHand = "NOTHING TO HAND OVER"
)

// handOffRules ends each request for a hand-off, after the file's path.
const handOffRules = " with the Write tool: only work the next session can start on without me, or the single line " + nothingToHand +
	" when there is none. Before that, keep any notes worth having where the project keeps its work, " +
	"and put what only I can do on my feed. Make the file's last line exactly: " + handOffEnd

// HandOffPath is the file a session is told to write its hand-off in.
func HandOffPath(logDir, session string) string {
	return filepath.Join(logDir, "handovers", session+".md")
}

// LandMessage is what docket types into the tab of a landing session, whose
// hand-off goes in the handovers folder of logDir.
func LandMessage(logDir, session string) string {
	return "land the plane. This approves only the landings and pushes I have said yes to, and their cleanup; " +
		"a yes to landing on main covers its push unless I said no. When the landing is finished, write your hand-off to " +
		HandOffPath(logDir, session) + handOffRules
}

// HandOffRequest is what docket types into the tab of a landing session whose
// hand-off is missing, to ask for it.
func HandOffRequest(logDir, session string) string {
	return "Write your hand-off to " + HandOffPath(logDir, session) + handOffRules
}

// ParseHandOff returns the hand-off of a file's content, "" when it says there
// is nothing to hand over. complete is false unless the last line that is not
// blank is handOffEnd and something comes before it.
func ParseHandOff(content string) (handOff string, complete bool) {
	lines := trimBlankEnd(strings.Split(content, "\n"))
	if len(lines) == 0 || lines[len(lines)-1] != handOffEnd {
		return "", false
	}
	lines = trimBlankEnd(lines[:len(lines)-1])
	if len(lines) == 0 {
		return "", false
	}
	if text := strings.Join(lines, "\n"); strings.TrimSpace(text) != nothingToHand {
		return text, true
	}
	return "", true
}

// trimBlankEnd returns lines without the blank ones at its end.
func trimBlankEnd(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// SuccessorPrompt is the first prompt of the session that replaces one started
// with first: the hand-off, after the slash command first begins with, if any.
// With no such command, a hand-off that begins with a slash gets a lead-in, so
// that it runs no command of its own. It ends with ending. When that is over
// maxPromptBytes, a request to read file, which holds the hand-off, stands in
// the hand-off's place.
func SuccessorPrompt(first, handOff, file, ending string) string {
	command := ""
	words := strings.FieldsFunc(first, isJavaScriptSpace)
	if len(words) > 0 && strings.HasPrefix(words[0], "/") && words[0] != "/" {
		command = words[0] + " "
	}
	lead := command
	if command == "" && strings.HasPrefix(strings.TrimLeftFunc(handOff, isJavaScriptSpace), "/") {
		lead = "First prompt: "
	}
	if len(lead)+len(handOff)+len(ending) > maxPromptBytes {
		return command + "Your hand-off is in " + file + ". Read it and carry on from it." + ending
	}
	return lead + handOff + ending
}

// isJavaScriptSpace reports whether r is a space to JavaScript's \s and
// trimStart, by which the mod finds a command in a first prompt.
func isJavaScriptSpace(r rune) bool {
	return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r)
}
