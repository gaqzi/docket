package landing

import (
	"strings"

	"docket/internal/log"
	"docket/internal/logline"
)

// planWritten takes a session.state line, for a message the owner wrote since
// the land.
func (ls *Landings) planWritten(l log.Line) (func(), error) {
	var d logline.SessionStateLine
	if err := logline.Read(l, &d); err != nil {
		return nil, err
	}
	if ls.landingOf(l.Session).Land.Typed == 0 || d.SamePrompt || d.LastPrompt == "" || docketsOwn(l.Session, d.LastPrompt) {
		return nil, nil
	}
	return func() { ls.kept(l.Session).Land.Written = true }, nil
}

// docketsOwn reports whether the message is one docket typed into the session:
// the land message or the request for the hand-off, in this wording or an older
// one. Each is known by its opening words and the end of the hand-off's path.
func docketsOwn(session, message string) bool {
	opens := strings.HasPrefix(message, "land the plane.") || strings.HasPrefix(message, "Write your hand-off to ")
	return opens && strings.Contains(message, "/handovers/"+session+".md")
}
