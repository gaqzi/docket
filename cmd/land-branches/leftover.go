package main

// A run holds the lock of its folder for as long as it goes on, and hands it to
// no program. Each git it runs holds git's own lock, also after the run is
// killed, so a run starts only when both are free. Before the script/test of a
// run starts, the run names its process group beside its worktree. So a run that
// holds the lock of the run knows that a group named there, and a worktree
// folder, are what a killed run left.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// errRunning is why a run ends that finds another one holding the lock.
var errRunning = errors.New("another land-branches is running")

// errGitHeld is why a run ends that finds git's lock held while the lock of the
// run is free: by the git of a killed run, or by something that git started. The
// path of the lock follows it.
var errGitHeld = errors.New("a killed run's git, or something it started, still holds")

// errUnproven is the identity of a group file whose group cannot be told to be
// the one a killed run left, so that nothing is ended.
var errUnproven = errors.New("cannot be told to be a killed run's")

// groupPath is the file that names the process group of the script/test that
// runs in the worktree tree.
func groupPath(tree string) string {
	return filepath.Join(filepath.Dir(tree), "group")
}

// workLock is the lock of a run's folder. Its zero value is not taken.
type workLock struct {
	file *os.File // nil unless taken
	git  gitLock  // armed while file is taken
}

// gitLock is the lock of git's own file in a run's folder, which each git holds
// while it runs. Its zero value is not armed, and git is then handed nothing.
type gitLock struct {
	path string // empty unless armed
}

// take locks git's file for one git and returns it, to be handed to that git and
// then released, or nil when the lock is not armed. The file is opened anew each
// time, so that what an earlier git left running with it does not hold the lock
// again. It does not wait: with the lock held it returns errGitHeld.
func (l *gitLock) take() (*os.File, error) {
	if l.path == "" {
		return nil, nil
	}
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open git's lock: %w", err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			err = fmt.Errorf("%w %s", errGitHeld, l.path)
		} else {
			err = fmt.Errorf("lock %s: %w", l.path, err)
		}
		return nil, errors.Join(file.Close(), err)
	}
	return file, nil
}

// release gives up the lock of file, also for the programs that still have the
// file, and closes it.
func release(file *os.File) error {
	return errors.Join(syscall.Flock(int(file.Fd()), syscall.LOCK_UN), file.Close())
}

// lockWork takes into lock the lock of the run's folder, which it makes when
// needed, and arms git's lock in it. The lock is held until unlock gives it up,
// or the process has ended. It does not wait: with the lock held by another run
// it returns errRunning, and with git's lock held errGitHeld.
func lockWork(lock *workLock, at places) error {
	work := filepath.Dir(at.tree)
	if err := os.MkdirAll(work, 0o700); err != nil {
		return fmt.Errorf("make the folder of the run %s: %w", work, err)
	}
	file, err := os.OpenFile(filepath.Join(work, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open the lock of the run: %w", err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.Join(file.Close(), lockFailure(at.main, file.Name(), err))
	}
	git := gitLock{path: filepath.Join(work, "git.lock")}
	if err := checkFree(git); err != nil {
		return errors.Join(release(file), err)
	}
	lock.file = file
	lock.git = git
	return nil
}

// checkFree takes git's lock and gives it up at once, to see that nothing holds
// it.
func checkFree(git gitLock) error {
	held, err := git.take()
	if err != nil {
		return err
	}
	if err := release(held); err != nil {
		return fmt.Errorf("give up git's lock: %w", err)
	}
	return nil
}

// lockFailure is why the lock of the file at path was not taken for the main
// checkout.
func lockFailure(checkout, path string, failed error) error {
	if errors.Is(failed, syscall.EWOULDBLOCK) {
		return fmt.Errorf("%w for %s", errRunning, checkout)
	}
	return fmt.Errorf("lock %s: %w", path, failed)
}

// clearLeft ends the script/test a killed run left running and removes the
// folder of its worktree. Only the holder of the lock may call it.
func clearLeft(procs processControl, at places) error {
	if err := endLeftGroup(procs, groupPath(at.tree)); err != nil {
		return err
	}
	if err := os.RemoveAll(at.tree); err != nil {
		return fmt.Errorf("remove the folder a run left at %s: %w", at.tree, err)
	}
	return nil
}

// endLeftGroup ends the process group the file at path names, when there is such
// a file and the group is the one it was written for, and removes the file.
func endLeftGroup(procs processControl, path string) error {
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read which process group a run left: %w", err)
	}
	pgid, start, err := parseGroup(string(content))
	if err != nil {
		return identifiedError{fmt.Errorf("%w: end what a killed run left running, then remove %s", err, path), errUnproven}
	}
	if err := endIfLeft(procs, path, pgid, start); err != nil {
		return err
	}
	return removeGroupFile(path)
}

// parseGroup reads a group file: the group's id, which is its leader's process
// id, and when the leader started. An id of 1 or less would signal more than one
// group.
func parseGroup(content string) (pgid int, start string, err error) {
	id, rest, _ := strings.Cut(content, "\n")
	start = strings.TrimSpace(rest)
	pgid, err = strconv.Atoi(id)
	if err != nil || pgid <= 1 || start == "" {
		return 0, "", fmt.Errorf("expected a process id above 1 and a start time, got %q", content)
	}
	return pgid, start, nil
}

// endIfLeft ends the group pgid when it can be told to be the one noted when its
// leader started at noted, does nothing when that one is gone, and returns
// errUnproven when it cannot tell. path is the group file, to name it.
func endIfLeft(procs processControl, path string, pgid int, noted string) error {
	now, err := procs.look(pgid)
	if err != nil {
		return fmt.Errorf("tell whether %s names what a killed run left: %w", path, err)
	}
	processes, err := hasProcesses(procs.signal, pgid)
	if err != nil {
		return fmt.Errorf("look for the process group %s names: %w", path, err)
	}
	switch judgeGroup(noted, pgid, now, processes) {
	case groupOurs:
		if err := endGroup(procs.signal, pgid); err != nil {
			return fmt.Errorf("end the process group %s names: %w", path, err)
		}
	case groupUnknown:
		return identifiedError{fmt.Errorf("the process group %d still has processes and cannot be told to be a killed run's: end them or remove %s", pgid, path), errUnproven}
	case groupGone:
	}
	return nil
}

// hasProcesses says whether the process group pgid has processes, also ones that
// may not be signalled.
func hasProcesses(signal signalFunc, pgid int) (bool, error) {
	found, err := signal(pgid, 0)
	if errors.Is(err, syscall.EPERM) {
		return true, nil
	}
	return found, err
}

// groupVerdict is what can be told of the group a group file names.
type groupVerdict int

const (
	groupOurs    groupVerdict = iota + 1 // the group noted
	groupGone                            // nothing is left of the group noted
	groupUnknown                         // it may or may not be the group noted
)

// judgeGroup tells whether the process group pgid is the one noted when its
// leader started at noted. now is what is seen of the process pgid, and
// processes whether the group has any.
func judgeGroup(noted string, pgid int, now processLook, processes bool) groupVerdict {
	leads := now.running && now.group == pgid
	switch {
	case leads && now.start == noted:
		return groupOurs
	case leads && farApart(noted, now.start):
		return groupGone
	case leads:
		return groupUnknown
	case processes:
		return groupUnknown
	}
	return groupGone
}

// startForm is how ps writes when a process started.
const startForm = "Mon Jan _2 15:04:05 2006"

// startSlack is how far apart two start times of one process may be read, as
// after the wall clock was stepped.
const startSlack = 10 * time.Second

// farApart says whether the start times a and b can both be read and are more
// than startSlack apart.
func farApart(a, b string) bool {
	one, errOne := time.Parse(startForm, a)
	other, errOther := time.Parse(startForm, b)
	return errOne == nil && errOther == nil && one.Sub(other).Abs() > startSlack
}

// processLook is what is seen of a process: whether it is there, the process
// group it is in and when it started, in UTC.
type processLook struct {
	running bool
	group   int
	start   string
}

// lookFunc looks at the process pid.
type lookFunc func(pid int) (processLook, error)

// psLook looks at a process with the ps on the PATH in env, run with env.
func psLook(env []string) lookFunc {
	return func(pid int) (processLook, error) {
		ps, err := programIn(env, "ps")
		if err != nil {
			return processLook{}, err
		}
		var stdout, stderr bytes.Buffer
		cmd := exec.Command(ps, "-o", "pgid=", "-o", "lstart=", "-p", strconv.Itoa(pid))
		// A Ctrl-C is not to reach it.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Env = append(slices.Clone(env), "LC_ALL=C", "TZ=UTC0")
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err = cmd.Run()
		if saysNoProcess(err, stdout.Len()+stderr.Len()) {
			return processLook{}, nil
		}
		if err != nil {
			return processLook{}, fmt.Errorf("ask ps about process %d, which wrote %q: %w", pid, strings.TrimSpace(stderr.String()), err)
		}
		return parseLook(pid, stdout.String())
	}
}

// parseLook reads what ps wrote of the process pid: its group and its start.
func parseLook(pid int, written string) (processLook, error) {
	id, start, _ := strings.Cut(strings.TrimSpace(written), " ")
	start = strings.TrimSpace(start)
	group, err := strconv.Atoi(id)
	if err != nil || start == "" {
		return processLook{}, fmt.Errorf("expected a group and a start time of process %d from ps, got %q", pid, written)
	}
	return processLook{running: true, group: group, start: start}, nil
}

// programIn is the path of the program name on the PATH in env. Folders there
// that are no full path are passed over.
func programIn(env []string, name string) (string, error) {
	path := ""
	for _, entry := range env {
		if set, found := strings.CutPrefix(entry, "PATH="); found {
			path = set
		}
	}
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			continue
		}
		if found, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return found, nil
		}
	}
	return "", fmt.Errorf("find %s on the PATH %q: %w", name, path, exec.ErrNotFound)
}

// saysNoProcess says whether a ps that ended with ended, having written that
// many bytes, found no process: status 1 and not a word.
func saysNoProcess(ended error, written int) bool {
	exit, ok := errors.AsType[*exec.ExitError](ended)
	return ok && exit.ExitCode() == 1 && written == 0
}

// nameGroup writes to the file at path, all at once, the process group that the
// running process pid leads.
func nameGroup(look lookFunc, path string, pid int) error {
	now, err := look(pid)
	if err != nil {
		return err
	}
	if !now.running {
		return fmt.Errorf("ps finds no process %d", pid)
	}
	written := path + ".tmp"
	if err := os.WriteFile(written, []byte(strconv.Itoa(pid)+"\n"+now.start+"\n"), 0o600); err != nil {
		return fmt.Errorf("write the group %d: %w", pid, err)
	}
	if err := os.Rename(written, path); err != nil {
		return fmt.Errorf("name the group %d in %s: %w", pid, path, err)
	}
	return nil
}

func removeGroupFile(path string) error {
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove the group file: %w", err)
	}
	return nil
}

// unlock gives the taken lock up and disarms git's lock.
func unlock(lock *workLock, warn io.Writer) {
	file := lock.file
	lock.file = nil
	lock.git = gitLock{}
	if err := release(file); err != nil {
		writeWarning(warn, fmt.Errorf("give up the lock of the run: %w", err))
	}
}
