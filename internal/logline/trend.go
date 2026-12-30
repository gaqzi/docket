package logline

import "time"

// ActionBeadCost is docket logging what a closed bead took in time and tokens.
const ActionBeadCost = "bead.cost"

// CostRule is the rule by which docket counts what a bead took now. A bead.cost
// line without it was counted by an older one.
const CostRule = 2

// BeadCost is the data of a bead.cost line: the project's folder and what the
// bead took. ClosedAt is when the closing counted happened, and DeliveryMinutes
// is nil for a bead never started.
type BeadCost struct {
	Bead            string                 `json:"bead"`
	Title           string                 `json:"title"`
	Type            string                 `json:"type"`
	ClosedAt        time.Time              `json:"closedAt"`
	DeliveryMinutes *int                   `json:"deliveryMinutes"`
	WorkingMinutes  int                    `json:"workingMinutes"`
	Models          map[string]ModelTokens `json:"models"`
	Roles           []RoleCost             `json:"roles"`
	Project         string                 `json:"project"`
	Rule            int                    `json:"rule,omitempty"`
	// Parent is nil for a bead without one.
	Parent *ParentBead `json:"parent,omitempty"`
	// None is read of a BeadNone.
	None bool `json:"none,omitempty"`
}

// BeadNone is the data of the bead.cost line of a closed bead with no
// transcript. It is read as a BeadCost.
type BeadNone struct {
	Project  string    `json:"project"`
	Bead     string    `json:"bead"`
	Title    string    `json:"title"`
	Type     string    `json:"type"`
	ClosedAt time.Time `json:"closedAt"`
	Rule     int       `json:"rule"`
	None     bool      `json:"none"`
}

// ParentBead is the parent of a bead.
type ParentBead struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// RoleCost is what the agents of one role took for a bead.
type RoleCost struct {
	Role           string                 `json:"role"`
	Runs           int                    `json:"runs"`
	WorkingMinutes int                    `json:"workingMinutes"`
	Purposes       []string               `json:"purposes"`
	Models         map[string]ModelTokens `json:"models"`
}

// ModelTokens is what a model took.
type ModelTokens struct {
	OutputTokens      int64 `json:"outputTokens"`
	FreshInputTokens  int64 `json:"freshInputTokens"`
	CachedInputTokens int64 `json:"cachedInputTokens"`
	// WrittenInputTokens are those of FreshInputTokens that were written to the
	// cache; lines of a docket from before it lack it.
	WrittenInputTokens int64 `json:"writtenInputTokens"`
}

// ActionTranscriptsCost is docket logging what sessions and agents took.
const ActionTranscriptsCost = "transcripts.cost"

// TranscriptsCost is the data of a transcripts.cost line: all that one look
// found new in a project's transcripts.
type TranscriptsCost struct {
	Project     string       `json:"project"`
	Transcripts []Transcript `json:"transcripts"`
}

// Transcript is what one session, or one agent it started, did. ID is its own
// and Session that of its session, the same for a session.
type Transcript struct {
	ID      string `json:"id"`
	Session string `json:"session"`
	// Bead is "" for none, and Description is "" for a session.
	Bead           string    `json:"bead"`
	Role           string    `json:"role"`
	Description    string    `json:"description"`
	StartedAt      time.Time `json:"startedAt"`
	EndedAt        time.Time `json:"endedAt"`
	Turns          int       `json:"turns"`
	WorkingMinutes int       `json:"workingMinutes"`
	// Size is that of its file, in bytes.
	Size int64           `json:"size"`
	Days []TranscriptDay `json:"days"`
	// Purpose is what a session on no bead was for: define, build, both or
	// other. An agent and a session on a bead have none, nor have lines of a
	// docket from before it.
	Purpose string `json:"purpose,omitempty"`
}

// TranscriptDay is what a transcript took on one day of docket's time zone.
type TranscriptDay struct {
	Day string `json:"day"`
	// NewInput was sent without the cache, WrittenInput written to it and
	// CachedInput read from it.
	NewInput     int64 `json:"newInput"`
	WrittenInput int64 `json:"writtenInput"`
	CachedInput  int64 `json:"cachedInput"`
	Output       int64 `json:"output"`
}
