package thread

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"docket/internal/logline"
)

// TextOf is the prompt for the answers: one "<id>: <answer>" line per answer. An
// answer equal to one of the card's options is sent as that option's letter, a for
// the first; a typed answer that is one of those letters is sent in double quotes.
func TextOf(answers []logline.SentAnswer) string {
	var text strings.Builder
	for _, a := range answers {
		fmt.Fprintf(&text, "%s: %s\n", a.Card, a.Reply)
	}
	return text.String()
}

// Reply is the card's answer as the session receives it: the letter of
// the option the answer equals, a for the first; else the typed words, in
// double quotes when they are one of the options' letters.
func Reply(c Card) string {
	if i := slices.Index(c.Options, c.Answer); i >= 0 {
		return optionLetter(i)
	}
	for i := range c.Options {
		if c.Answer == optionLetter(i) {
			return strconv.Quote(c.Answer)
		}
	}
	return indentContinuations(c.Answer)
}

// optionLetter is the letter of the option at index i: a for 0, b for 1.
func optionLetter(i int) string {
	return string(rune('a' + i))
}

// lineBreaks turns every line-break character into "\n".
var lineBreaks = strings.NewReplacer(
	"\r\n", "\n", "\r", "\n", "\v", "\n", "\f", "\n",
	"\u0085", "\n", "\u2028", "\n", "\u2029", "\n",
)

// indentContinuations turns every line break of answer into "\n", then indents
// every line after the first by two spaces, so no answer line can open like a
// "<id>: " line of the batch.
func indentContinuations(answer string) string {
	return strings.ReplaceAll(lineBreaks.Replace(answer), "\n", "\n  ")
}
