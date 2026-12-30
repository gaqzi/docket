# land-branches

Puts a branch on main only when the checks pass on the two together, so
that main keeps working. It rebases the branch onto main in a worktree
of its own, runs `script/test` there and fast-forwards main to exactly
the commit that was tested. The branch and its worktree are left as they
are. main only moves by fast-forward, and the command never puts a merge
commit on it. It does not go by the git settings
`branch.main.mergeOptions` and `pull.twohead`, which can have git leave
the changes staged, make a merge commit or drop the branch's commits. So
an option that only checks, such as `--verify-signatures` in the first,
does not reach this merge either. The setting `merge.verifySignatures`
does reach it.

When somebody else moves main while the checks run, or right before the
command moves it, the branch is rebased onto the new main and tested
again, whether the checks passed or not, unless the new main has the
branch's work already. There is no limit to how often.

No commit is tested twice in a run. When main goes back to where the
branch was already tried, or moves so that the rebase makes a commit
that was already tested, such as by a fast-forward to what the branch is
built on, the result of that test stands: a commit that passed lands,
and one that failed is reported with the log of that run.

What lands is the branch as it was when the run had its turn (see
"Taking turns"). A commit added later is not landed, nor is anything
uncommitted.

A merge driver at a relative path is looked for in the command's
worktree, so one that is not committed is not found, and the branch can
then come back as a conflict.

## A branch that main has already

A branch whose work main has already has landed: nothing is tested, main
stays where it is and the outcome is "landed" with main's commit. So a
run that was cut off after it had moved main can be run again. The
command reads this from the repository alone, when the run has its turn
and on each new main.

main has the work when merging the branch into it would change nothing,
or when rebasing the branch onto it leaves no commit. The merge is tried
for all the branch changed since it started, and again for what it
changed since each of its own commits, those main does not have. Each
time it has to give no conflict and change no file. A branch with no
commit of its own counts too.

So work is taken back in a new commit: a branch that removes or reverts
something it had landed is tested and landed again. Because the rebase
replays every commit, such a branch may come back as a conflict when its
commits change each other's lines. To get through it, replay only the
new commits:

```sh
git rebase --onto main <the branch's last landed commit>
```

A plain `git rebase main` can lose the new commit: when the same change
had been landed once before, git drops it as "previously applied", and
the command then says "landed" while main lacks the change.

When a landed commit is instead amended to leave something out, the
branch no longer shows that it was there, and the answer is still
"landed".

A change that main holds as other commits than the branch's, and then
reverted, does not count, and is landed again. A branch whose own
commits are on main, as after a fast-forward, counts as landed even
after a revert. To bring the reverted change back, make it again in new
commits, for example by reverting the revert: other new commits land
without it. Where main has since changed the same lines as the branch,
neither may show that main has the work, and the branch comes back as a
conflict.

## Install

It needs Go to build and git to run. From the root of this repository:

```sh
go install ./cmd/land-branches
```

## Run

```sh
land-branches [--repo <folder>] <branch>
```

`--repo` is any folder of the repository, the current one when left out.
main is the branch named `main`, and it has to be the one checked out in
the main checkout. With another branch or none checked out, the branch
is refused. The command looks again before each further try and before
it moves main: if that changed meanwhile, it moves no branch and ends
with status 4, saying which.

The command reads main once more right before it moves it, and tries
again if main moved. One moment is left, between that read and the
merge: a main reset to an older commit then is brought forward again by
the fast-forward.

The checks are `script/test` at the root of the branch, run with no
arguments, with `CI=1`, `PWD` set to that folder, no `OLDPWD`,
`SCRIPT_TEST_LOG_DIR` set to the folder of logs (see "Logs"), an empty
stdin and none of git's `GIT_` variables. Any exit status but 0 fails
the branch, and so does a `script/test` that cannot be started or does
not end within its limit.

## Taking turns

One run at a time works on a repository, whichever of its worktrees it
is asked for in. A second one writes this line to stderr, once, and
waits:

```
waiting for another landing in this repository
```

It has its turn once the first has ended, also when that one was killed.
There is no limit to the wait, and no order among several that wait. It
looks at the branch, at main and at the main checkout only when its turn
has come, so it takes the branch as it is then and tries it on main as
the run before left it. A branch refused for one of those is refused
then, after the wait. A call without exactly one branch, or for a folder
that is in no git repository, does not wait. Runs for different
repositories do not wait for each other.

The turn is a lock on the file `lock` in the command's folder for the
repository (see "Logs"), which `script/test` does not inherit. A run
that finds, when it gets the lock, that the file was removed or made
anew meanwhile waits for the file that is there now. Do not remove the
file or the folder while a run goes on: a run started after that does
not wait for it. Runs that have different cache folders do not wait for
each other either.

A `script/test` that itself lands a branch of its own repository waits
for the run it is part of, until the limit on `script/test` ends it.

## Time limits

So that a landing that hangs does not hold up the next one for ever,
what does not end is given up. The limits cannot be set from the command
line.

| What | Limit |
| -- | -- |
| each run of `script/test`, from when it is let start | 30m |
| each git command | 5m |

Neither counts the time a run waits for its turn.

A `script/test` that has not ended within 30m is ended as a stop ends it
(see below), and the branch has failed: the outcome is "failed", the
status 1, and the last line of the log is the following, unless
something outside the group still writes there:

```
land-branches: ended script/test after 30m
```

A git command that has not ended within 5m is ended, with all that runs
in its process group, such as a hook: with SIGTERM, and with SIGKILL
what still runs 5 seconds later. The command then counts as one that
failed. Mostly the run ends with status 4 and a last line that names it,
such as `git worktree add did not end within 5m`.

The merge into main is the exception, as it may have done its work
before it was ended. The command looks at main and at the main checkout
as after any merge that failed (see below): the branch has landed when
main holds the tested commit, and the files are named when the merge may
have left the branch's changes in the main checkout.

What an ended git command leaves behind:

| Ended | Left |
| -- | -- |
| `git worktree add` | nothing: the command removes the worktree. One that had to be killed leaves the folder and a locked record of it, which the next run clears. |
| `git rebase` | nothing in your repository: the half-done rebase is in the command's worktree, which is removed, and the branch has not moved. |
| `git merge` | main moved, or the branch's changes in the main checkout, or neither. |
| `git worktree remove` | it can leave part of the worktree, which the next run removes. After a conflict or a failed check there is then no outcome line, and the status is 4. |
| any other | nothing in your main checkout: it reads, or writes in the command's worktree. A merge that only looks runs there too, and can leave objects in the repository that git later removes. |

A git that does not end at SIGTERM is killed, and can then leave a lock
file, such as `.git/index.lock`. git names the file the next time it
finds it: remove it once nothing runs that holds it. What a hook puts in
another process group or session gets no signal.

A stop does not shorten a git command's limit. When a run is stopped and
a limit then passes, the last line is `stopped`, with two exceptions for
the merge into main: one that had already moved main is "landed", and
one that may have left the branch's changes in the main checkout names
the files last.

A process that not even SIGKILL ends, such as one stuck on a dead
network mount, is waited for without a limit, and the run with it, as a
merge left so could still move main. `ps`, which the command asks about
processes, has no limit either.

## Stopping a run

SIGTERM, SIGINT (Ctrl-C) and SIGHUP (a closed terminal) stop a run; a
SIGHUP that the command was started ignoring, as with `nohup`, does not.
A run that is stopped before the branch is on main moves no branch,
removes its worktree and ends with status 4, nothing on stdout and
`stopped` as the last line of stderr. A run that is stopped while it
waits for its turn ends the same way, having read and touched nothing of
the run it waited for, which goes on. A stop that comes once main has
moved changes nothing: the "landed" line is written and the status is 0.
So is it in a run that has had its turn, for a branch that main has
already. A stop during a merge that then fails, leaves main where it was
and leaves the main checkout clean where the branch changes something
ends in the same way, with git's reason on a line of stderr before
`stopped`.

`script/test` runs in a session and process group of its own. A stop
sends that group SIGTERM, and SIGKILL to what still runs 5 seconds
later. What `script/test` started in its group and left running when it
ended by itself is ended the same way, before the outcome is written.
The command waits until the group is gone. A group that is still there 5
seconds after SIGKILL ends the run with status 4, and the next run finds
it as after a killed run. A process that `script/test` puts in another
group gets no signal from the command and ends only if `script/test`
ends it.

A git command that is running is not stopped: the run stops once it
returns or its limit passes (see "Time limits"). A stop that falls
together with the limit on `script/test` ends the run as stopped. git
runs in a session of its own too, so a hook or a signing program that
asks at the terminal fails at once, and `script/test` has no terminal
either. git is told to start no maintenance and no file system monitor.
What a hook leaves running with git's output does not hold up the run: a
second after git has ended, the output is closed, and a git that ended
with status 0 has succeeded.

Once the command has started the merge that moves main, main holding the
tested commit means "landed", also when a commit was added on top of it
or git ended with an error. That error is then written to stderr as a
warning. When the merge succeeded and main does not hold the commit, or
when main cannot be read, the run ends with status 4 and that reason,
stop or no stop.

git writes the files and the index of the main checkout before it moves
main, so a merge that fails can leave the branch's changes there. After
a failed merge that left main without the tested commit, the command
looks again for uncommitted work where the branch changes something.
When there is none and main is still where it was, the run ends with
status 4 and git's reason, or after a stop with `stopped`; when main has
moved on, the branch is tried again, as after any move of main. When
there is some, or the command cannot look, the run ends with status 4,
stop or no stop, and one of these as the last line:

```
the merge did not move main, but may have left the branch's changes to <files> in <main checkout>
the merge did not move main, but may have left the branch's changes in <main checkout>
```

`<files>` are the names, joined with `, `. The command resets nothing:
see what `git status` and `git diff HEAD` show there before you discard
any of it. The look cannot tell what the merge left from an edit of
those files that you made after the look before the merge.

## A killed run

A killed run gives up its turn, and a run that waited for it goes on,
unless a git of the killed run still runs, as below.

A killed run can leave a git command running, such as a merge held by a
hook, and nothing then ends it at its limit. Each git holds a lock of
its own, `git.lock` in the command's folder for the repository, which
the command gives up once git returns. So what a hook left running after
its git had returned does not stop a later run. A git that still ran
when the run was killed keeps the lock, as does what it started that
still has the lock's file open, and the next run stops with status 4,
touching nothing, with this last line:

```
a killed run's git, or something it started, still holds <cache folder>/land-branches/<main checkout's name>-<8 hex digits>/git.lock
```

The command never ends the holder: wait, or end it yourself. To find the
processes that have the file open, on Linux run this with the last two
parts of the path in the message; it needs only `find` and `/proc`:

```sh
find /proc/*/fd -lname '*/<main checkout's name>-<8 hex digits>/git.lock' 2>/dev/null
```

Each line is `/proc/<process number>/fd/<n>`, and
`ps -p <process number> -o pid,lstart,args` says what the process is. It
finds your own processes, and those of other users only when run as
root. Where they are installed, `fuser` (in the psmisc package) or
`lsof` (in the lsof package), given the file, list the processes too. A
listed process holds the lock or merely has the file open, and the list
does not tell which, so check what each one is before you end it. Do not
remove the file: that would let a run start beside the git that still
runs.

A run that was killed, as with SIGKILL, leaves its worktree and can
leave its `script/test` running. The next run sends what is left of that
`script/test`'s process group SIGTERM, and SIGKILL to what still runs 5
seconds later, waits until it is gone, then removes the worktree folder
and goes on. To tell that the group is the one the killed run left, it
looks, with `ps`, that the process leading it started when the killed
run noted. `script/test` does not start before its group is noted.

When it cannot tell whose the group is, the command ends nothing and
stops with status 4 and the last line below. That is so when the group
has processes but no process of the noted number leads it, as when
`script/test` itself has ended, and when the process leading it started
at another time than noted but within 10 seconds of it, as the start
time `ps` gives can move when the clock is set. End the processes, or
remove the file when they are not from `script/test`:

```
the process group <number> still has processes and cannot be told to be a killed run's: end them or remove <cache folder>/land-branches/<main checkout's name>-<8 hex digits>/group
```

It stops in the same way, ending nothing, when that file cannot be read
or `ps` fails. The group is taken to be gone when it has no processes,
and when the process leading it started more than 10 seconds from the
noted time, as its number is then another group's: the file is removed
and nothing is ended. A clock set by more than that between the two runs
would leave the old `script/test` running.

## Refusals

A branch that cannot be tried is refused before a worktree is made or
`script/test` is run, with status 2, nothing on stdout and one of these
as the last line of stderr. Only the command's folder for the repository
and its lock files may have been made. All but a wrong command line and
a folder in no repository are looked at when the run has its turn:

| Reason | When |
| -- | -- |
| `there is no branch <branch>` | the repository has no branch of that name |
| `main cannot be landed on main` | the branch given is main |
| `main has no script/test` | main has no file `script/test`, whatever the branch has |
| `<branch> has a merge commit, <8 digits>. Rebase it on main without losing what that commit changed` | the branch has a merge commit that main does not have, whether or not the merge changed anything itself; with several, the newest is named |
| `<folder> is not in a git repository` | the folder of `--repo`, or the current one, is in none |
| `<main checkout> has <other> checked out, not main` | another branch is checked out there |
| `<main checkout> has no branch checked out` | a commit is checked out there |

A merge commit can also be found during a run: the command looks for one
again on each new main before it tries again, as main may have been
moved back past one that it and the branch both had. It then stops with
status 4, with the same reason, and moves no branch.

## Uncommitted work

Uncommitted work in the main checkout stops the command, with status 4,
when landing the branch would overwrite it: a file the branch changes,
adds, removes or renames, a file where it needs a folder, or a file
below where it puts a file. A branch that main has already is landed
whatever is uncommitted. A file that git ignores counts as uncommitted
when the branch changes it. The command looks before each run of the
checks and again before it moves main; when it is found then, the checks
are not run again. The last line of stderr names them all:

```
<file> has uncommitted changes in <main checkout>
<file>, <file> have uncommitted changes in <main checkout>
```

Other uncommitted work stays as it is and does not stop the branch. What
the look cannot see, or what is done between the last look and the move
of main, is left to git, which refuses to overwrite it, with status 4.
The exception is a submodule that the branch replaces with a file: files
ignored inside it, which the look does not see, and work done in it
between the last look and the move can be deleted. The largest loss is a
submodule with its `.git` folder inside it: the whole repository is then
deleted, including commits on branches never pushed.

## Logs

What `script/test` prints goes to a new file for each run of it, in

```
<cache folder>/land-branches/<main checkout's name>-<8 hex digits>/logs/
```

The cache folder is `$XDG_CACHE_HOME`, else `~/.cache` (on macOS
`~/Library/Caches`). The digits tell apart repositories of the same
name. The worktree, `tree`, is beside `logs` until the command ends.
Every run of the checks is in that worktree. Before a further run, all
that the earlier one left there is removed but the files git ignores.
Submodules are an exception: what an earlier run changed inside them is
still there.

The command's own files in `logs` are named `<digits>.log`, one for each
run of `script/test`, so they can be told from what a `script/test` puts
there. `script/test` is given the folder's absolute path in
`SCRIPT_TEST_LOG_DIR`, also when the caller had set that variable to
something else, and what it writes there stays too.

## Output

stdout has one line of JSON for the branch, or nothing:

```json
{"outcome":"landed","branch":"fonts","commit":"<id>","tests":1}
{"outcome":"failed","branch":"fonts","onto":"<id>","log":"<path>","tests":1}
{"outcome":"conflict","branch":"fonts","onto":"<id>","files":["a.txt"],"tests":0}
```

`commit` is what main holds now, which is the tested commit, or main's
own for a branch that main had already. `onto` is the commit of main the
branch was last tried on. Both are full ids. `log` is the absolute path
of the log of the run that gave the result. `files` are the files in
conflict when the branch was rebased onto main: only those of the first
commit the rebase stops at, so later commits may have more. `tests` is
how many times `script/test` was started, over all runs, so a conflict
found after main moved has a count above 0, and a branch that main had
when the run had its turn lands with 0.

## Exit status

| Status | Meaning |
| -- | -- |
| 0 | the branch landed |
| 1 | the branch conflicts with main or the checks failed; the command has not moved main |
| 2 | the command line was wrong or the branch was refused; nothing was tried and no branch moved (see "Refusals" for what may be left) |
| 4 | it was stopped before the branch landed, or it could not go on, such as when a git command failed, uncommitted work was in the way, the main checkout did not have main checked out or main did not hold the tested commit after the merge; the last line of stderr says why |
