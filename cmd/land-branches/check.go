package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// stopGrace is how long what was told to end with SIGTERM has before it is
// killed.
const stopGrace = 5 * time.Second

// killWait is how long what was killed is waited for to be gone.
const killWait = 5 * time.Second

// errStillRunning is the identity of a process group that is still there
// killWait after it was killed.
var errStillRunning = errors.New("still there after SIGKILL")

// processControl is how a run looks at processes and signals process groups.
type processControl struct {
	look   lookFunc
	signal signalFunc
}

// signalFunc sends signal to the process group pgid and says whether there was
// such a group to send it to. Signal 0 only looks.
type signalFunc func(pgid int, signal syscall.Signal) (bool, error)

// psControl looks at processes with the ps on the PATH in env and signals their
// groups.
func psControl(env []string) processControl {
	return processControl{look: psLook(env), signal: signalGroup}
}

// heldScript is the shell that runs the script, $0, once it reads a line. At the
// end of its input, as when the command that started it was killed, it ends
// without running it.
const heldScript = `read -r land_branches_go || exit 125; exec "$0" </dev/null`

// scriptTest runs a tree's script/test with the environment env, and in it
// SCRIPT_TEST_LOG_DIR naming the check's folder of logs. What script/test prints
// goes to a new log there; files it writes in that folder itself are its own.
// script/test runs in a session and process group of its own, and nothing of
// that group is left running when the check returns. Before the script starts,
// the file group beside the tree names the group, with what procs sees of its
// leader, for a later run to end should this one be killed; when the group
// cannot be named the script is not started and the check returns an error and
// no verdict. A group that is still there after it was killed gives
// errStillRunning and no verdict, and stays named. A script that has not ended
// limit after it was let start is ended with its group, and fails the check,
// with the log saying so on its last line. Once ctx is done the check is
// stopped, also when the limit has passed: it returns errStopped and no verdict,
// and does not start script/test if it has not yet.
func scriptTest(ctx context.Context, env []string, procs processControl, limit time.Duration) checkFunc {
	return func(tree, logs string) (verdict, error) {
		if ctx.Err() != nil {
			return verdict{}, errStopped
		}
		log, err := newLog(logs)
		if err != nil {
			return verdict{}, err
		}
		// The last entry of a name wins, also over one that env has already.
		withLogs := append(slices.Clip(env), "SCRIPT_TEST_LOG_DIR="+logs)
		got, runErr := runScript(ctx, withLogs, procs, limit, tree, log)
		if err := log.Close(); err != nil {
			// runErr goes last, as a stop has to.
			return verdict{}, errors.Join(fmt.Errorf("close the log %s: %w", log.Name(), err), runErr)
		}
		return got, runErr
	}
}

// newLog makes a new log in the folder logs, open to be read and appended to.
func newLog(logs string) (*os.File, error) {
	if err := os.MkdirAll(logs, 0o700); err != nil {
		return nil, fmt.Errorf("make the folder of logs %s: %w", logs, err)
	}
	made, err := os.CreateTemp(logs, "*.log")
	if err != nil {
		return nil, fmt.Errorf("make a log in %s: %w", logs, err)
	}
	if err := made.Close(); err != nil {
		return nil, fmt.Errorf("close the new log %s: %w", made.Name(), err)
	}
	// os.CreateTemp cannot open for append.
	log, err := os.OpenFile(made.Name(), os.O_RDWR|os.O_APPEND, 0)
	if err != nil {
		return nil, fmt.Errorf("open the log %s for append: %w", made.Name(), err)
	}
	return log, nil
}

// runScript runs the tree's script/test once, for at most limit. Every end but
// status 0 is a failed check, and so are a script that cannot be started and one
// that is ended at its limit.
func runScript(ctx context.Context, env []string, procs processControl, limit time.Duration, tree string, log *os.File) (verdict, error) {
	script := filepath.Join(tree, "script", "test")
	// The shell that holds the script back would run one with no interpreter.
	if err := startable(script, tree); err != nil {
		return notStarted(log, err)
	}
	// A stop ends the whole group, which exec.Cmd would not.
	cmd := exec.CommandContext(context.WithoutCancel(ctx), "/bin/sh", "-c", heldScript, script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Dir = tree
	cmd.Env = envIn(env, tree)
	cmd.Stdout = log
	cmd.Stderr = log
	gate, err := cmd.StdinPipe()
	if err != nil {
		return verdict{}, fmt.Errorf("make the pipe that holds back %s: %w", script, err)
	}
	if err := cmd.Start(); err != nil {
		return notStarted(log, err)
	}
	group := groupPath(tree)
	// Named before anything waits for cmd, so that its id is still its own.
	if err := letStart(ctx, procs.look, group, cmd.Process.Pid, gate); err != nil {
		return verdict{}, errors.Join(endUnstarted(ctx, procs.signal, cmd, group), fmt.Errorf("start %s: %w", script, err))
	}
	return ranVerdict(ctx, procs.signal, limit, cmd, script, group, log)
}

// letStart names in the file at group the process group of the held script,
// which pid leads, and then, unless ctx is done, writes to gate the line that
// lets the script start. It closes gate, so that a script that got no line is
// never started.
func letStart(ctx context.Context, look lookFunc, group string, pid int, gate io.WriteCloser) error {
	err := nameGroup(look, group, pid)
	if err != nil {
		err = fmt.Errorf("name the process group %d: %w", pid, err)
	} else if ctx.Err() == nil {
		if _, failed := io.WriteString(gate, "\n"); failed != nil {
			err = fmt.Errorf("tell the process %d to go on: %w", pid, failed)
		}
	}
	return errors.Join(err, gate.Close())
}

// endUnstarted ends at once the group of a script that could not be let start,
// and removes the file at group, when it was written.
func endUnstarted(ctx context.Context, signal signalFunc, cmd *exec.Cmd, group string) error {
	atOnce, end := context.WithCancel(ctx)
	end()
	waited, _, left := waitAndEnd(atOnce, signal, cmd)
	// How a script that was ended here ended is not news.
	if _, ended := errors.AsType[*exec.ExitError](waited); ended {
		waited = nil
	}
	if left != nil {
		return errors.Join(waited, left)
	}
	if err := removeGroupFile(group); !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(waited, err)
	}
	return waited
}

// ranVerdict waits for the script just let start, for at most limit, ends what
// is left of its group and gives the verdict of how it ended, with the log named.
func ranVerdict(ctx context.Context, signal signalFunc, limit time.Duration, cmd *exec.Cmd, script, group string, log *os.File) (verdict, error) {
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	waited, cut, left := waitAndEnd(limited, signal, cmd)
	failed := forgetGroup(script, group, left)
	if ctx.Err() != nil {
		return verdict{}, errors.Join(failed, errStopped)
	}
	if failed != nil {
		return verdict{}, failed
	}
	// Not stopped, so it was the limit that cut the script off.
	if cut {
		if err := sayEnded(log, limit); err != nil {
			return verdict{}, err
		}
		return verdict{passed: false, log: log.Name(), runs: 1}, nil
	}
	if _, ended := errors.AsType[*exec.ExitError](waited); ended {
		return verdict{passed: false, log: log.Name(), runs: 1}, nil
	}
	if waited != nil {
		return verdict{}, fmt.Errorf("wait for %s: %w", script, waited)
	}
	return verdict{passed: true, log: log.Name(), runs: 1}, nil
}

// sayEnded writes to the log, on a line of its own, that script/test was ended
// after limit. The log is open for append, so the line goes after all that the
// log holds, also what a script wrote through an offset of its own by opening the
// log anew, and what is still written through log goes after the line.
func sayEnded(log *os.File, limit time.Duration) error {
	said := "land-branches: ended script/test after " + spelled(limit) + "\n"
	info, err := log.Stat()
	if err != nil {
		return fmt.Errorf("find the end of the log %s: %w", log.Name(), err)
	}
	if end := info.Size(); end > 0 {
		last := make([]byte, 1)
		if _, err := log.ReadAt(last, end-1); err != nil {
			return fmt.Errorf("read the end of the log %s: %w", log.Name(), err)
		}
		if last[0] != '\n' {
			said = "\n" + said
		}
	}
	if _, err := io.WriteString(log, said); err != nil {
		return fmt.Errorf("write %q to the log %s: %w", said, log.Name(), err)
	}
	return nil
}

// spelled is d without its parts of zero at the end: 30m and not 30m0s.
func spelled(d time.Duration) string {
	text := d.String()
	if short, cut := strings.CutSuffix(text, "m0s"); cut {
		text = short + "m"
	}
	if short, cut := strings.CutSuffix(text, "h0m"); cut {
		text = short + "h"
	}
	return text
}

// forgetGroup removes the file at group once the group of the script has ended.
// left is why it could not be ended, and then the group stays named.
func forgetGroup(script, group string, left error) error {
	if left != nil {
		return fmt.Errorf("end what %s left running: %w", script, left)
	}
	return removeGroupFile(group)
}

// startable says why the system cannot start the program at path from the folder
// dir, without starting it: it is missing or may not be run, its #! line names
// an interpreter that cannot be, or it has no such line and is no binary.
func startable(path, dir string) error {
	if _, err := exec.LookPath(path); err != nil {
		return err
	}
	head, err := startOfFile(path)
	if err != nil {
		return err
	}
	if isBinary(head) {
		return nil
	}
	interpreter, found := interpreterOf(head)
	if !found {
		return &fs.PathError{Op: "exec", Path: path, Err: syscall.ENOEXEC}
	}
	if !filepath.IsAbs(interpreter) {
		interpreter = filepath.Join(dir, interpreter)
	}
	if _, err := exec.LookPath(interpreter); err != nil {
		return fmt.Errorf("the interpreter of %s: %w", path, err)
	}
	return nil
}

// startOfFile is as much of the start of the file at path as the system reads to
// tell how to start it.
func startOfFile(path string) (head string, err error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	read, err := io.ReadAll(io.LimitReader(file, 256))
	if err != nil {
		return "", fmt.Errorf("read the start of %s: %w", path, err)
	}
	return string(read), nil
}

// isBinary says whether head begins as an ELF or Mach-O program does.
func isBinary(head string) bool {
	for _, magic := range []string{"\x7fELF", "\xfe\xed\xfa\xce", "\xfe\xed\xfa\xcf", "\xce\xfa\xed\xfe", "\xcf\xfa\xed\xfe", "\xca\xfe\xba\xbe"} {
		if strings.HasPrefix(head, magic) {
			return true
		}
	}
	return false
}

// interpreterOf is the program the #! line that head begins with names.
func interpreterOf(head string) (string, bool) {
	line, _, _ := strings.Cut(head, "\n")
	named, found := strings.CutPrefix(line, "#!")
	if !found {
		return "", false
	}
	words := strings.FieldsFunc(named, func(r rune) bool { return r == ' ' || r == '\t' })
	if len(words) == 0 {
		return "", false
	}
	return words[0], true
}

// waitAndEnd waits for the started cmd, which leads a process group, and ends
// that group as soon as cmd has ended or ctx is done. It returns what cmd.Wait
// returned, whether ctx was done before cmd had ended, and why the group could
// not be ended.
func waitAndEnd(ctx context.Context, signal signalFunc, cmd *exec.Cmd) (waited error, cut bool, left error) {
	var waiting sync.WaitGroup
	exited := make(chan struct{})
	waiting.Go(func() {
		waited = cmd.Wait()
		close(exited)
	})
	select {
	case <-exited:
	case <-ctx.Done():
		cut = true
	}
	left = endGroup(signal, cmd.Process.Pid)
	waiting.Wait()
	return waited, cut, left
}

// endGroup ends what runs of the process group pgid: with SIGTERM, and with
// SIGKILL what still runs stopGrace later. It returns once the group is gone, at
// once when there is none, and errStillRunning when it is still there killWait
// after it was killed.
func endGroup(signal signalFunc, pgid int) error {
	found, err := signal(pgid, syscall.SIGTERM)
	if !found {
		return err
	}
	gone, err := goneWithin(signal, pgid, stopGrace)
	if err != nil || gone {
		return err
	}
	found, err = signal(pgid, syscall.SIGKILL)
	if !found {
		return err
	}
	gone, err = goneWithin(signal, pgid, killWait)
	if err != nil || gone {
		return err
	}
	return fmt.Errorf("end the process group %d, killed %s ago: %w", pgid, killWait, errStillRunning)
}

// goneWithin looks for the process group pgid until it is gone, which it says,
// or limit has passed.
func goneWithin(signal signalFunc, pgid int, limit time.Duration) (bool, error) {
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	look := time.NewTicker(10 * time.Millisecond)
	defer look.Stop()
	for {
		select {
		case <-deadline.C:
			return false, nil
		case <-look.C:
			if found, err := signal(pgid, 0); !found {
				return err == nil, err
			}
		}
	}
}

// signalGroup is the signalFunc that signals the process group.
func signalGroup(pgid int, signal syscall.Signal) (bool, error) {
	err := syscall.Kill(-pgid, signal)
	if errors.Is(err, syscall.ESRCH) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("send signal %d to the process group %d: %w", signal, pgid, err)
	}
	return true, nil
}

// envIn is env for a program run in the folder dir: PWD names dir, and there is
// no OLDPWD. exec.Cmd sets PWD itself only when it is given no environment.
func envIn(env []string, dir string) []string {
	kept := slices.DeleteFunc(slices.Clone(env), func(entry string) bool {
		return strings.HasPrefix(entry, "PWD=") || strings.HasPrefix(entry, "OLDPWD=")
	})
	return append(kept, "PWD="+dir)
}

// notStarted writes to the log why script/test could not be started.
func notStarted(log *os.File, reason error) (verdict, error) {
	if _, err := io.WriteString(log, reason.Error()+"\n"); err != nil {
		return verdict{}, fmt.Errorf("write %q to the log %s: %w", reason, log.Name(), err)
	}
	return verdict{passed: false, log: log.Name(), runs: 0}, nil
}

// scriptEnv is what script/test is given of env: all but git's variables, and
// CI=1. envIn then sets PWD and drops OLDPWD for the folder it runs in, and
// scriptTest names the folder of logs.
func scriptEnv(env []string) []string {
	kept := slices.DeleteFunc(slices.Clone(env), func(entry string) bool {
		return strings.HasPrefix(entry, "GIT_") || strings.HasPrefix(entry, "CI=")
	})
	return append(kept, "CI=1")
}
