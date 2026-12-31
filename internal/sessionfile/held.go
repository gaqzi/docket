package sessionfile

import (
	"encoding/json/v2"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"docket/internal/sessionfile/internal/procstat"
	"docket/internal/smallfile"
)

// Held returns the ids, current and former, that the session files of
// sessionsDir give to running processes, and whether the files could tell.
// They cannot when the folder cannot be listed, a .json file's name is not a
// process id, or the file of a running process gives no session id; an id
// missing from the result may then still be held. It leaves out the file of a
// process that has ended. It also hands back sessionsDir if it could not be
// listed, as Read does.
func Held(sessionsDir string) (map[string]bool, bool, []*fs.PathError) {
	held := map[string]bool{}
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		return held, false, smallfile.Unlisted(err)
	}
	told := true
	for _, e := range entries {
		name, isJSON := strings.CutSuffix(e.Name(), ".json")
		if !isJSON {
			continue
		}
		ids, fileTold := idsHeldBy(sessionsDir, name)
		told = told && fileTold
		for _, id := range ids {
			held[id] = true
		}
	}
	return held, told, nil
}

// idsHeldBy returns the session ids that the session file name.json gives to a
// running process, and whether it could tell.
func idsHeldBy(sessionsDir, name string) ([]string, bool) {
	pid, err := strconv.Atoi(name)
	if err != nil || pid <= 0 {
		return nil, false
	}
	if !pidRuns(pid) {
		return nil, true
	}
	data, err := smallfile.Read(filepath.Join(sessionsDir, name+".json"))
	if err != nil {
		return nil, false
	}
	var file struct {
		idFields

		ProcStart any `json:"procStart"`
	}
	if err := json.Unmarshal(data, &file, asWritten); err != nil {
		return nil, false
	}
	if procStart, _ := file.ProcStart.(string); isPidReused(pid, procStart) {
		return nil, true
	}
	if file.SessionID == "" {
		return nil, false
	}
	return slices.DeleteFunc(file.ids(), func(id string) bool { return id == "" }), true
}

// isPidReused reports whether the process now running as pid started at another
// time than procStart. It is false when either start time is unknown.
func isPidReused(pid int, procStart string) bool {
	stat, err := smallfile.Read(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	return procstat.OtherStart(procStart, stat, err)
}
