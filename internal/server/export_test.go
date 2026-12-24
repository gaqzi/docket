package server

import (
	"sync"
	"time"
)

// statHooks holds the function to run for a file name, once readText has
// looked at that file.
var statHooks sync.Map

func init() {
	afterStat = func(name string) {
		if hook, ok := statHooks.Load(name); ok {
			hook.(func())()
		}
	}
}

// OnFileStat runs hook when the file route has looked at the file named rel
// and not yet read it. Use a name no other test uses.
func OnFileStat(rel string, hook func()) {
	statHooks.Store(rel, hook)
}

// openHooks holds the function to run for a file name, once readText is about
// to open that file.
var openHooks sync.Map

func init() {
	beforeOpen = func(rel string) {
		if hook, ok := openHooks.Load(rel); ok {
			hook.(func())()
		}
	}
}

// BeforeFileOpen runs hook when the file route has looked at the file named rel
// with Lstat and not yet opened it. Use a name no other test uses.
func BeforeFileOpen(rel string, hook func()) {
	openHooks.Store(rel, hook)
}

// lookHooks holds the function to run for a file name, just before the file
// route looks at the last part of that file's path.
var lookHooks sync.Map

func init() {
	beforeLook = func(rel string) {
		if hook, ok := lookHooks.Load(rel); ok {
			hook.(func())()
		}
	}
}

// BeforeFileLook runs hook when the file route is about to look at the last
// part of the path rel, after it has looked at the folders above. Use a name no
// other test uses.
func BeforeFileLook(rel string, hook func()) {
	lookHooks.Store(rel, hook)
}

// folderOpenHooks holds the function to run for a file name, for each folder of
// its path just before that folder is opened.
var folderOpenHooks sync.Map

// folderOpenedHooks holds the function to run for a file name, for each folder
// of its path just after that folder is opened and checked.
var folderOpenedHooks sync.Map

func init() {
	beforeFolderOpen = func(rel string) {
		if hook, ok := folderOpenHooks.Load(rel); ok {
			hook.(func())()
		}
	}
	afterFolderOpen = func(rel string) {
		if hook, ok := folderOpenedHooks.Load(rel); ok {
			hook.(func())()
		}
	}
}

// BeforeFolderOpen runs hook for each folder of the path rel, after the file
// route has looked at that folder with Lstat and before it opens it. The hook
// runs once per folder; count the calls to pick one. Use a name no other test
// uses.
func BeforeFolderOpen(rel string, hook func()) {
	folderOpenHooks.Store(rel, hook)
}

// AfterFolderOpen runs hook for each folder of the path rel, after the file
// route has opened and checked that folder and before it looks at it again.
// Use a name no other test uses.
func AfterFolderOpen(rel string, hook func()) {
	folderOpenedHooks.Store(rel, hook)
}

// GitListsOnly is gitListsOnly, the reading of git's ls-files -z output.
func GitListsOnly(output []byte, rel string) bool {
	return gitListsOnly(output, rel)
}

// ResolvedBdTimeout is the limit a server built with Options.BdTimeout of d
// puts on each bd run.
func ResolvedBdTimeout(d time.Duration) time.Duration {
	return newPrefixBook("", d).timeout
}

// FilePlan and FileRefusal name the unexported results of PlanFilePath for the
// tests' wanted values.
type (
	FilePlan    = filePlan
	FileRefusal = fileRefusal
)

// PlanFilePath is planFilePath, the pure path and area rules of the file route.
func PlanFilePath(project, path string) (FilePlan, *FileRefusal) {
	return planFilePath(project, path)
}

// PageBuild is pageBuild, the id of the page files that the shell and each
// board reply carry.
func PageBuild(shell, head string, app, style []byte) string {
	return pageBuild(shell, head, app, style)
}

// Shell and BoardHead are the template and the links that the board shell is
// written from.
const (
	Shell     = shell
	BoardHead = boardHead
)
