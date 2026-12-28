package thread

import (
	"slices"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/thread/internal/cardtext"
)

// FromLines returns the thread with the id as the asks.posted line among
// lines asked it, with no status and no answer, and whether one of them did.
// lines are those of one log file. The thread's quote is the one its line holds;
// without one it has the question of the thread it follows and no answer, or is
// left out when lines do not hold that thread. It fails, with a
// *log.RefusalError, for an asks.posted line it cannot read before it finds a
// thread.
func FromLines(lines []log.Line, id string) (View, bool, error) {
	d, i, found, err := findAsk(lines, id)
	if err != nil || !found {
		return View{}, false, err
	}
	docs := newRenderer().Render(cardtext.Line{}, postedTexts(d))
	view := postedView(d, d.Asks[i], docs.Briefing, docs.Asks[i])
	followed := d.Asks[i].Follows
	if followed == "" || view.Follows != nil {
		return view, true, nil
	}
	earlier, j, found, err := findAsk(lines, followed)
	if err != nil {
		return View{}, false, err
	}
	if found {
		view.Follows = &Quote{Thread: followed, Question: earlier.Asks[j].Question}
	}
	return view, true, nil
}

// findAsk returns the data of the asks.posted line that asked the thread, the
// index of its ask, and whether there is one.
func findAsk(lines []log.Line, id string) (logline.Posted, int, bool, error) {
	for _, l := range lines {
		if l.Action != logline.ActionPosted {
			continue
		}
		d, err := logline.ReadPosted(l)
		if err != nil {
			return logline.Posted{}, 0, false, err
		}
		if i := slices.IndexFunc(d.Asks, func(a logline.Ask) bool { return a.ID == id }); i >= 0 {
			return d, i, true, nil
		}
	}
	return logline.Posted{}, 0, false, nil
}
