// Package logline is every kind of line there is, but the two a log file
// starts with, which are in log.
package logline

// The actions of what a session asks the owner, and what the owner answers.
const (
	ActionPosted    = "asks.posted"
	ActionAnswered  = "card.answered"
	ActionLater     = "card.later"
	ActionUndone    = "card.undone"
	ActionSent      = "session.sent"
	ActionWithdrawn = "cards.withdrawn"
)
