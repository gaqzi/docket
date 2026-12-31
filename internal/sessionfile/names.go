package sessionfile

import (
	"encoding/json/v2"
	"io/fs"
	"strings"
	"time"
)

// Names holds, by session id, the name the session files give each session that
// has one.
type Names map[string]Name

// Name is what the session files call a session.
type Name struct {
	Text string
	// FormerUntil is when the session stopped being called Text, in UTC, if it
	// is a former name, and zero if the session's own file gives it.
	FormerUntil time.Time
}

// ReadNames returns the names the session files of sessionsDir give. A file that
// cannot be read is skipped, and a missing sessionsDir names nothing. It also
// hands back sessionsDir if it could not be listed, as Read does.
func ReadNames(sessionsDir string) (Names, []*fs.PathError) {
	files, unreadable := Read(sessionsDir)
	return files.Names(), unreadable
}

type namingFile struct {
	SessionID       string  `json:"sessionId"`
	Name            string  `json:"name"`
	StatusUpdatedAt float64 `json:"statusUpdatedAt"`
	FormerNames     []struct {
		SessionID string  `json:"sessionId"`
		Name      string  `json:"name"`
		Until     float64 `json:"until"`
	} `json:"formerNames"`
}

type datedName struct {
	name string
	at   float64
}

// Names names each session by the file of its id, the later statusUpdatedAt
// when two hold it, or failing such a file by its former name of the latest
// until. A blank name is none.
func (f Files) Names() Names {
	current, former := map[string]datedName{}, map[string]datedName{}
	for _, data := range f.contents {
		var file namingFile
		if json.Unmarshal(data, &file, asWritten) != nil {
			continue
		}
		keepLater(current, file.SessionID, datedName{file.Name, file.StatusUpdatedAt})
		for _, was := range file.FormerNames {
			keepLater(former, was.SessionID, datedName{was.Name, was.Until})
		}
	}
	names := Names{}
	setNames(names, former, func(d datedName) Name {
		return Name{Text: d.name, FormerUntil: time.UnixMilli(int64(d.at)).UTC()}
	})
	setNames(names, current, func(d datedName) Name { return Name{Text: d.name} })
	return names
}

// setNames names each session of dated in names, as nameOf makes its name. A
// blank name leaves what names already holds for the session.
func setNames(names Names, dated map[string]datedName, nameOf func(datedName) Name) {
	for id, d := range dated {
		if strings.TrimSpace(d.name) != "" {
			names[id] = nameOf(d)
		}
	}
}

// keepLater sets the session's name in kept unless it holds a later one.
func keepLater(kept map[string]datedName, id string, d datedName) {
	if held, ok := kept[id]; !ok || d.at > held.at {
		kept[id] = d
	}
}
