// Package git runs git in a folder, and says what came of it. What belongs here
// is how a run of git is made, a push included, and why a failed one failed, as
// far as that can be said from the run alone. Why git is run, what becomes of
// what it answers and what the page reads of a failure are for the package that
// runs it.
package git

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"docket/internal/process"
)

// Program is the git at Path.
type Program struct {
	Path string
	// Limit ends each run but a push.
	Limit time.Duration
	// PushLimit ends a push, which has a remote to wait for.
	PushLimit time.Duration
}

// Run runs git with an argument list in dir, under the time limit, and returns
// its stdout. It is started by process.Command, so what git started is killed
// with it. git gets the process's environment without what points it at
// another repository than the one dir is in, and is told to answer in English. A
// failure is an *Error.
func (p Program) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return p.run(ctx, dir, (*exec.Cmd).Run, args)
}

// run is Run with the command, once set up for every run, handed to start,
// which runs it.
func (p Program) run(ctx context.Context, dir string, start func(*exec.Cmd) error, args []string) ([]byte, error) {
	args = append([]string{"-c", "core.fsmonitor=false"}, args...)
	ctx, cancel := context.WithTimeout(ctx, p.Limit)
	defer cancel()
	cmd := process.Command(ctx, p.Path, args...)
	cmd.Dir = dir
	// NotRepository tells git's words apart, so they must not be translated.
	cmd.Env = append(ownRepositoryEnv(cmd.Environ()), "LANGUAGE=en")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := start(cmd); err != nil {
		if ctx.Err() != nil {
			return nil, &Error{Args: args, Stderr: "git did not answer in time", Cause: ctx.Err()}
		}
		return nil, &Error{Args: args, Stderr: stderr.String(), Cause: process.StartError(cmd, err)}
	}
	return stdout.Bytes(), nil
}

// PushMain pushes the branch main of the repository that dir is in, and nothing
// else, to the branch that is its upstream, without forcing it. It is false,
// with no error, when main has no upstream on a remote.
//
// ctx ends the push, not the look for the upstream before it, so that a main
// with none is found so also once ctx has ended. The push is ended with what it
// started at PushLimit, and can ask nobody for a password. What a
// push that succeeded left running is neither waited for nor ended. A failure is
// an *Error, whose PushReason says why.
func (p Program) PushMain(ctx context.Context, dir string) (bool, error) {
	remote, ref, err := p.mainUpstream(context.WithoutCancel(ctx), dir)
	// "." is the repository itself.
	if err != nil || remote == "" || remote == "." || ref == "" {
		return false, err
	}
	// The refspec and the options keep the owner's settings from sending more
	// than main: push.default, remote.<name>.push and mirror, push.followTags.
	// Nothing is colored, as PushReason reads the lines.
	p.Limit = p.PushLimit
	_, err = p.run(ctx, dir, runUnattended, []string{
		"-c", "color.push=false", "-c", "color.remote=false", "-c", "color.transport=false",
		"-c", "remote." + remote + ".mirror=false",
		"push", "--no-follow-tags", "--no-recurse-submodules",
		"--", remote, "refs/heads/main:" + ref,
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

// mainUpstream returns the remote of main's upstream, a name or an address, and
// the branch there, one of them or both "" when main has no upstream. It reads
// the settings, as %(upstream) of for-each-ref is empty also for an upstream of
// which no remote-tracking branch is kept. A failure is an *Error.
func (p Program) mainUpstream(ctx context.Context, dir string) (remote, ref string, err error) {
	out, err := p.Run(ctx, dir, "config", "--null", "--get-regexp", `^branch\.main\.(remote|merge)$`)
	// git config ends with status 1 when no setting matches.
	if exited, ok := errors.AsType[*exec.ExitError](err); ok && exited.ExitCode() == 1 {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	remote, ref = upstreamOfMain(string(out))
	return remote, ref, nil
}

// upstreamOfMain is the upstream of main in settings, a key, a line break and a
// value each, ended by a NUL. As git takes them: the last remote counts, and the
// first branch to merge.
func upstreamOfMain(settings string) (remote, ref string) {
	for setting := range strings.SplitSeq(settings, "\x00") {
		switch key, value, _ := strings.Cut(setting, "\n"); key {
		case "branch.main.remote":
			remote = value
		case "branch.main.merge":
			ref = cmp.Or(ref, value)
		}
	}
	return remote, ref
}

// runUnattended runs cmd so that neither git nor ssh can ask for a password:
// with no program to ask with, and in a session of its own, which has no
// terminal to ask at. The session also leads a process group, which is what is
// killed when the command's context ends. A program that succeeded is no
// failure when what it left running still holds its output.
func runUnattended(cmd *exec.Cmd) error {
	// Setpgid beside Setsid fails the start.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS_REQUIRE=never")
	if err := cmd.Run(); !errors.Is(err, exec.ErrWaitDelay) {
		return err
	}
	return nil
}

// ownRepositoryEnv is env without what points git at another repository than
// the one in the folder it runs in, as a hook's or a shell alias's environment
// does, or lets it count another's objects as this one's. It changes env.
func ownRepositoryEnv(env []string) []string {
	return slices.DeleteFunc(env, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_NAMESPACE",
			"GIT_ALTERNATE_OBJECT_DIRECTORIES":
			return true
		}
		return false
	})
}

// MainCheckout returns the folder of the main checkout of the repository that
// dir is in, which is the same from every worktree of it. It is false when dir
// is in no git repository, also when dir does not exist or is no folder. A
// failure is an *Error.
func (p Program) MainCheckout(ctx context.Context, dir string) (string, bool, error) {
	// git cannot be run in what is no folder, which would read as its failure.
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || err == nil && !info.IsDir() {
		return "", false, nil
	}
	args := []string{"worktree", "list", "--porcelain", "-z"}
	out, err := p.Run(ctx, dir, args...)
	if failed, ok := errors.AsType[*Error](err); ok && failed.NotRepository() {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	// The main checkout is listed first, and each attribute ends with a NUL.
	first, _, _ := strings.Cut(string(out), "\x00")
	main, ok := strings.CutPrefix(first, "worktree ")
	if !ok {
		return "", false, &Error{Args: args, Stderr: "git listed no worktree", Cause: fmt.Errorf("unexpected worktree list in %s: %q", dir, first)}
	}
	return main, true, nil
}

// BranchCommit returns the full id of the commit of the branch, in the
// repository that dir is in. The branch is the name of refs/heads/<branch>
// exactly: no revision syntax is read. It is false when there is no such
// branch. A failure is an *Error.
func (p Program) BranchCommit(ctx context.Context, dir, branch string) (string, bool, error) {
	// No ref has a NUL byte, and no program can be given one.
	if strings.ContainsRune(branch, 0) {
		return "", false, nil
	}
	ref := "refs/heads/" + branch
	out, err := p.Run(ctx, dir, "for-each-ref", "--format=%(objectname) %(refname)", ref)
	if err != nil {
		return "", false, err
	}
	commit, found := commitOf(string(out), ref)
	return commit, found, nil
}

// commitOf is the commit of ref in lines of a commit and a ref each.
// for-each-ref also lists the refs below a name, and those a pattern matches.
func commitOf(list, ref string) (string, bool) {
	for line := range strings.Lines(list) {
		commit, name, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		if name == ref {
			return commit, true
		}
	}
	return "", false
}

// MainHasScript reports whether the commit of the branch main has a file
// script/test, in the repository that dir is in. It is false when there is no
// branch main. A failure is an *Error.
func (p Program) MainHasScript(ctx context.Context, dir string) (bool, error) {
	commit, found, err := p.BranchCommit(ctx, dir, "main")
	if err != nil || !found {
		return false, err
	}
	out, err := p.Run(ctx, dir, "ls-tree", "--full-tree", "--format=%(objecttype)", commit, "--", "script/test")
	if err != nil {
		return false, err
	}
	return strings.TrimSuffix(string(out), "\n") == "blob", nil
}

// MergeCommit returns the full id of the newest merge commit that commit has and
// the branch main does not, in the repository that dir is in, or "" when there
// is none. A failure, one for no branch main included, is an *Error.
func (p Program) MergeCommit(ctx context.Context, dir, commit string) (string, error) {
	out, err := p.Run(ctx, dir, "rev-list", "--merges", "--date-order", "--max-count=1", commit, "^refs/heads/main")
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(string(out), "\n"), nil
}

// Error is a failed run of git: the arguments git was given, what it wrote to
// stderr, and what ended the run. Of a run that its context ended, Stderr says
// that git did not answer in time.
type Error struct {
	Args   []string
	Stderr string
	Cause  error
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s failed: %v: %s", strings.Join(e.Args, " "), e.Cause, e.Stderr)
}

// Unwrap returns what ended the run.
func (e *Error) Unwrap() error { return e.Cause }

// quotedUser is what of an address git quotes stands before its last "@": up to
// there it can hold a password, whatever it looks like.
var quotedUser = regexp.MustCompile(`('[a-zA-Z][a-zA-Z0-9+.-]*://)[^\s']*@`)

// userInAddress is an address with a scheme up to its host, when it holds a
// name, a password or a token there. A password can hold a "/" that was not
// encoded, which git then prints as it is: it is told from a port by not being
// digits alone before the "/".
var userInAddress = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)(?:[^/\s]*@|[^/\s':@]*:\d*[^\d/\s'@][^\s']*@)`)

// PushReason is why a push failed, in one line of what git wrote: its own
// reason, else the remote's, else its first line, trimmed, and "git push failed"
// when git wrote nothing. The user, password or token of an address with a
// scheme is left out, as Error does not.
func (e *Error) PushReason() string {
	why := quotedUser.ReplaceAllString(cmp.Or(whyLine(e.Stderr), "git push failed"), "$1")
	return userInAddress.ReplaceAllString(why, "$1")
}

// whyLine is the line of s that says why a push failed, trimmed: the first of
// git's own, which begins with "!", "error:" or "fatal:", else the first of the
// remote's that has words, else the first that is not blank.
func whyLine(s string) string {
	first, remote := "", ""
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if slices.ContainsFunc([]string{"!", "error:", "fatal:"}, func(mark string) bool { return strings.HasPrefix(line, mark) }) {
			return line
		}
		if words, ok := strings.CutPrefix(line, "remote:"); ok && words != "" {
			remote = cmp.Or(remote, line)
		}
		first = cmp.Or(first, line)
	}
	return cmp.Or(remote, first)
}

// NotRepository tells that git exited non-zero because the folder is in no
// work tree.
func (e *Error) NotRepository() bool {
	var exited *exec.ExitError
	return errors.As(e.Cause, &exited) && strings.Contains(e.Stderr, "not a git repository")
}
