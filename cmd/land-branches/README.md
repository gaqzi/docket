# land-branches

Puts a branch on main only when the checks pass on the two together, so
that main keeps working. It rebases the branch onto main in a worktree
of its own, runs `script/test` there and fast-forwards main to exactly
the commit that was tested. The branch and its worktree are left as they
are.

When somebody else moves main while the checks run, or right before the
command moves it, the branch is rebased onto the new main and tested
again, whether the checks passed or not. There is no limit to how often.

No commit is tested twice in a run. When main goes back to where the
branch was already tried, or moves so that the rebase makes a commit
that was already tested, such as by a fast-forward to what the branch is
built on, the result of that test stands: a commit that passed lands,
and one that failed is reported with the log of that run.

What lands is the branch as it was when the run began. A commit added
later is not landed, nor is anything uncommitted.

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
arguments, with `CI=1`, `PWD` set to that folder, no `OLDPWD`, an empty
stdin and none of git's `GIT_` variables. Any exit status but 0 fails
the branch, and so does a `script/test` that cannot be started.

## Refusals

A branch that cannot be tried is refused before anything is made or run,
with status 2, nothing on stdout and one of these as the last line of
stderr:

| Reason | When |
| -- | -- |
| `there is no branch <branch>` | the repository has no branch of that name |
| `main cannot be landed on main` | the branch given is main |
| `main has no script/test` | main has no file `script/test`, whatever the branch has |
| `<folder> is not in a git repository` | the folder of `--repo`, or the current one, is in none |
| `<main checkout> has <other> checked out, not main` | another branch is checked out there |
| `<main checkout> has no branch checked out` | a commit is checked out there |

## Uncommitted work

Uncommitted work in the main checkout stops the command, with status 4,
when landing the branch would overwrite it: a file the branch changes,
adds, removes or renames, a file where it needs a folder, or a file
below where it puts a file. A file that git ignores counts as
uncommitted when the branch changes it. The command looks before each
run of the checks and again before it moves main; when it is found then,
the checks are not run again. The last line of stderr names them all:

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

## Output

stdout has one line of JSON for the branch, or nothing:

```json
{"outcome":"landed","branch":"fonts","commit":"<id>","tests":1}
{"outcome":"failed","branch":"fonts","onto":"<id>","log":"<path>","tests":1}
{"outcome":"conflict","branch":"fonts","onto":"<id>","files":["a.txt"],"tests":0}
```

`commit` is what main holds now and `onto` is the commit of main the
branch was last tried on, both as full ids. `log` is the absolute path
of the log of the run that gave the result. `files` are the files in
conflict when the branch was rebased onto main: only those of the first
commit the rebase stops at, so later commits may have more. `tests` is
how many times `script/test` was started, over all runs, so a conflict
found after main moved has a count above 0.

## Exit status

| Status | Meaning |
| -- | -- |
| 0 | the branch landed |
| 1 | the branch conflicts with main or the checks failed; the command has not moved main |
| 2 | the command line was wrong or the branch was refused; nothing was done |
| 4 | it could not go on, such as when a git command failed, uncommitted work was in the way, the main checkout did not have main checked out or main did not end at the tested commit; the last line of stderr says why |
