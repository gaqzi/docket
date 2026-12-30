// Package cost reads from the transcripts what a bead took in time and tokens,
// and what each session and agent did.
package cost

import "time"

// Bead is what cost needs to know of a bead.
type Bead struct {
	ID, Title, Type, Parent  string
	Created, Started, Closed time.Time // zero Closed: not closed; zero Started: never started
}

// Tokens is what a model took.
type Tokens struct {
	OutputTokens      int64 `json:"outputTokens"`
	FreshInputTokens  int64 `json:"freshInputTokens"`
	CachedInputTokens int64 `json:"cachedInputTokens"`
	// WrittenInputTokens are those of FreshInputTokens that were written to the
	// cache.
	WrittenInputTokens int64 `json:"writtenInputTokens"`
}

// Role is what the agents of one role took.
type Role struct {
	Role           string            `json:"role"`
	Runs           int               `json:"runs"`
	WorkingMinutes int               `json:"workingMinutes"`
	Purposes       []string          `json:"purposes"`
	Models         map[string]Tokens `json:"models"`
}

// Line is what a bead took.
type Line struct {
	Bead            string            `json:"bead"`
	Title           *string           `json:"title"`
	Type            *string           `json:"type"`
	ClosedAt        *time.Time        `json:"closedAt"`
	DeliveryMinutes *int              `json:"deliveryMinutes"`
	WorkingMinutes  int               `json:"workingMinutes"`
	Models          map[string]Tokens `json:"models"`
	Roles           []Role            `json:"roles"`
}

// Skipped is a file with rows that are not JSON.
type Skipped struct {
	File string
	Rows int
}
