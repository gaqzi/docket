// What docket puts on the feed itself, and in what words.

package feed

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
)

// The events docket puts an entry on the feed for.
const (
	restartFailed = "restart-failed"
	landingStuck  = "landing-stuck"
	tabOpen       = "tab-open"
	cutShort      = "landing-cut-short"
	deviceGone    = "device-gone"
)

// How many characters of a name and of a reason an entry of docket's holds.
const (
	maxName   = 100
	maxReason = 2000
)

// Known is what docket knows of a line beside its data: of the session it is
// about, the name, "" for none, the folder of its project and the path of its
// hand-off file.
type Known struct {
	Name, Project, HandOffPath string
	// Landing says that the session is landing with no finished hand-off, and
	// Device that notifications are on for the device the line names.
	Landing, Device bool
	// Removed says that the owner has removed the session, by this line or before it.
	Removed bool
}

// notice is what docket has to say in an entry of its own.
type notice struct {
	event, title, text string
}

// settledBy holds, by the action of a line, the events whose entry about the
// session the line is about needs nothing from the owner any more.
var settledBy = map[string][]string{
	logline.ActionHandOffComplete: {landingStuck},
	logline.ActionLandCalledOff:   {landingStuck},
	logline.ActionRestartFailed:   {landingStuck},
	logline.ActionEnded:           {landingStuck},
	logline.ActionLandTyped:       {cutShort},
	logline.ActionClosed:          {tabOpen},
	logline.ActionRemoved:         {restartFailed, landingStuck, cutShort, tabOpen},
}

// About returns the session a line of session with the data is about: the one a
// remove or the owner's close names, else the line's own.
func About(session string, data any) string {
	switch d := data.(type) {
	case logline.Removed:
		return d.Session
	case logline.Closed:
		return cmp.Or(d.Session, session)
	}
	return session
}

// After returns the lines that follow the line of the session, nil for none:
// first those that take off what the line settles, then that of the entry it
// puts on. known is of the session About names.
func (f *Feed) After(session, action string, data any, known Known) []log.Entry {
	known.Name = cut(known.Name, maxName)
	if d, ok := data.(logline.Forgotten); ok {
		if !known.Device {
			return nil
		}
		return []log.Entry{f.noted("", Known{Name: "docket"}, deviceIsGone(d.Endpoint))}
	}
	about := About(session, data)
	lines := f.settled(about, action, known)
	if n, ok := noticeOf(about, action, data, known); ok {
		lines = append(lines, f.noted(about, known, n))
	}
	return lines
}

// settled is the lines that take off the unread entries about the session that
// a line of the action settles.
func (f *Feed) settled(session, action string, known Known) []log.Entry {
	// A remove that leaves the session on the board settles nothing.
	if action == logline.ActionRemoved && !known.Removed {
		return nil
	}
	var lines []log.Entry
	for _, e := range f.file.Entries {
		if e.Session == session && slices.Contains(settledBy[action], e.Event) {
			lines = append(lines, log.Entry{Session: session, Action: logline.ActionFeedSettled, Data: logline.FeedSettled{ID: e.ID}})
		}
	}
	return lines
}

// noted is the line that puts the notice on the feed, about the session, "" for
// none.
func (f *Feed) noted(session string, known Known, n notice) log.Entry {
	return log.Entry{Session: session, Action: logline.ActionFeedNoted, Data: logline.FeedNoted{
		Event: n.event, ID: f.NextID(), Project: known.Project, Name: known.Name, Title: n.title, Text: n.text}}
}

// noticeOf returns what a line of the session needs the owner told, and whether
// it needs that.
func noticeOf(session, action string, data any, known Known) (notice, bool) {
	name := cmp.Or(known.Name, fmt.Sprintf("%.8s", session))
	if action == logline.ActionEnded {
		return notice{cutShort, name + " ended before its landing was finished",
			"It was landing when it ended, and it left no finished hand-off. Work you approved may not be on main, and what was left of its task is not written down. " +
				"To look, run claude --resume " + session + " in " + known.Project + "."}, known.Landing
	}
	switch d := data.(type) {
	case logline.RestartFailed:
		return notice{restartFailed, name + " was not restarted",
			paragraphs("Docket could not start the session that was to go on from its hand-off:", d.Error,
				"The rest of its task is in "+known.HandOffPath+". To go on with it, start a session in "+known.Project+" and tell it to read that file.")}, true
	case logline.AskFailed:
		return notice{landingStuck, name + " is stuck in its landing",
			paragraphs("It wrote no hand-off within 10 minutes, and docket could not ask it for one:", d.Error,
				"Go to its tab and tell it to finish its landing, or remove it on the Work tab.")}, true
	case logline.CloseFailed:
		return tabLeftOpen(name, d.Error), !known.Removed
	case logline.Replaced:
		return tabLeftOpen(name, d.CloseError), d.CloseError != "" && !known.Removed
	}
	return notice{}, false
}

// deviceIsGone is the notice of a device whose push service, at endpoint, no
// longer knows it. Of the address it names the host alone, as the rest is a
// secret of the device.
func deviceIsGone(endpoint string) notice {
	host := ""
	if address, err := url.Parse(endpoint); err == nil {
		host = address.Host
	}
	return notice{deviceGone, "A device no longer gets notifications",
		"The push service " + host + " no longer knows it, so docket sends it nothing more. To get notifications there again, open docket on that device and turn them on."}
}

// tabLeftOpen is the notice of a tab docket could not close, for reason.
func tabLeftOpen(name, reason string) notice {
	return notice{tabOpen, "The tab of " + name + " is still open",
		paragraphs("The session is done, but docket could not close its tab:", reason,
			`Press "Close tab" on its line on the Work tab, or close the tab yourself.`)}
}

// paragraphs is the text of an entry with a reason, which stands as a paragraph
// of its own between the other two.
func paragraphs(lead, reason, rest string) string {
	return lead + "\n\n" + cut(reason, maxReason) + "\n\n" + rest
}

// cut returns the first most characters of the text and "…", or the text when it
// has no more.
func cut(text string, most int) string {
	if characters := []rune(text); len(characters) > most {
		return string(characters[:most]) + "…"
	}
	return text
}
