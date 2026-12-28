package board

import (
	"slices"

	"docket/internal/board/internal/cardtext"
	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/richtext"
)

// CardFromLines returns the card with the id as the asks.posted line among
// lines asked it, with no status and no answer, and whether one of them did.
// lines are those of one log file. The card's quote is the one its line holds;
// without one it has the question of the card it follows and no answer, or is
// left out when lines do not hold that card. It fails, with a
// *log.RefusalError, for an asks.posted line it cannot read before it finds a
// card.
func CardFromLines(lines []log.Line, id string) (Card, bool, error) {
	d, i, found, err := findAsk(lines, id)
	if err != nil || !found {
		return Card{}, false, err
	}
	docs := cardtext.New(richtext.Markdown).Render(cardtext.Line{}, postedTexts(d))
	card := postedCard(d, d.Asks[i], docs.Briefing, docs.Asks[i])
	followed := d.Asks[i].Follows
	if followed == "" || card.Follows != nil {
		return card, true, nil
	}
	earlier, j, found, err := findAsk(lines, followed)
	if err != nil {
		return Card{}, false, err
	}
	if found {
		card.Follows = &CardQuote{Card: followed, Question: earlier.Asks[j].Question}
	}
	return card, true, nil
}

// findAsk returns the data of the asks.posted line that asked the card, the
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
