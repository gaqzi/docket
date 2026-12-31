// Which bead a session is on when its folder is not that of a bead's worktree:
// what its rows say.

package cost

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
)

// beadsLine starts the line of a prompt that names the beads of a session, as
// docket's start form writes it.
const beadsLine = "Beads:"

// sessionRow is what is decoded of a row to place its session.
type sessionRow struct {
	Type string `json:"type"`
	// Meta and Summary mark rows that Claude Code wrote itself.
	Meta    bool `json:"isMeta"`
	Summary bool `json:"isCompactSummary"`
	Origin  struct {
		Kind string `json:"kind"`
	} `json:"origin"`
	// Cwd is the folder the session was in.
	Cwd     string `json:"cwd"`
	Message struct {
		Content jsontext.Value `json:"content"`
	} `json:"message"`
}

// ofPerson reports whether the row is a message of the person: typed, or sent
// for the person by a plugin such as docket's.
func (s sessionRow) ofPerson() bool {
	kind := s.Origin.Kind
	return s.Type == "user" && !s.Meta && !s.Summary && (kind == "" || kind == "human" || kind == "plugin")
}

// text is what the message of the row says in words: its content, or the text
// blocks of it.
func (s sessionRow) text() string {
	var text string
	if json.Unmarshal(s.Message.Content, &text, asWritten) == nil {
		return text
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(s.Message.Content, &blocks, asWritten) != nil {
		return "" // content of another shape says nothing
	}
	var texts []string
	for _, block := range blocks {
		if block.Type == "text" {
			texts = append(texts, block.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// namedByPrompt is the bead that the row's prompt names on its last line.
// prompted is false when the row is no prompt with such a line.
func (s sessionRow) namedByPrompt(beads map[string]Bead) (bead string, prompted bool) {
	if !s.ofPerson() {
		return "", false
	}
	prompt := strings.TrimSpace(s.text())
	last := prompt[strings.LastIndexByte(prompt, '\n')+1:]
	rest, ok := strings.CutPrefix(last, beadsLine)
	if !ok {
		return "", false
	}
	return namedBead(rest, beads), true
}

// visits counts the rows that have a cwd, and among them those in the
// worktrees of each bead.
type visits struct {
	rows   int
	byBead map[string]int
}

func (v *visits) add(cwd, root string, beads map[string]Bead) {
	if cwd == "" {
		return
	}
	v.rows++
	below, ok := strings.CutPrefix(cwd, root+worktreesDir)
	if !ok {
		return
	}
	worktree, _, _ := strings.Cut(below, "/")
	if bead := beadOfWorktree(folderName(worktree), beads); bead != "" {
		v.byBead[bead]++
	}
}

// bead is the one bead whose worktrees hold half of the rows or more, or "".
func (v *visits) bead() string {
	var half []string
	for bead, rows := range v.byBead {
		if 2*rows >= v.rows {
			half = append(half, bead)
		}
	}
	if len(half) != 1 {
		return ""
	}
	return half[0]
}

// beadOfSession is the bead that the session of the transcript at path is on:
// the one that the first prompt ending in a line of beads names, when it names
// one, else the one whose worktrees under root the session was mostly in, else
// "".
func beadOfSession(path, root string, beads map[string]Bead) (bead string, err error) {
	named, prompted := "", false
	in := visits{byBead: map[string]int{}}
	err = eachRowOf(path, func(line []byte) {
		var row sessionRow
		// A row that cannot be decoded says nothing; its line reports it.
		if json.Unmarshal(line, &row, asWritten) != nil {
			return
		}
		in.add(row.Cwd, root, beads)
		if !prompted {
			named, prompted = row.namedByPrompt(beads)
		}
	})
	if err != nil {
		return "", fmt.Errorf("read the session %s: %w", path, err)
	}
	if named != "" {
		return named, nil
	}
	return in.bead(), nil
}

// eachRowOf is eachRow of the transcript at path, which openRegular opens.
func eachRowOf(path string, row func(line []byte)) (err error) {
	file, _, err := openRegular(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return eachRow(file, row)
}
