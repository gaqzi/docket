# land-branches

Puts a branch on main only when the checks pass on the two together, so
that main keeps working. It rebases the branch onto main in a worktree
of its own, runs `script/test` there and fast-forwards main to exactly
the commit that was tested. The branch and its worktree are left as they
are.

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
the main checkout. The command checks this only after the tests, right
before it moves main: with another branch or none checked out, it moves
no branch and ends with status 4, saying which.

The checks are `script/test` at the root of the branch, run with no
arguments, with `CI=1`, `PWD` set to that folder, no `OLDPWD`, an empty
stdin and none of git's `GIT_` variables. Any exit status but 0 fails
the branch, and so does a `script/test` that cannot be started.

## Logs

What `script/test` prints goes to a new file for each run, in

```
<cache folder>/land-branches/<main checkout's name>-<8 hex digits>/logs/
```

The cache folder is `$XDG_CACHE_HOME`, else `~/.cache` (on macOS
`~/Library/Caches`). The digits tell apart repositories of the same
name. The worktree, `tree`, is beside `logs` while a run lasts.

## Output

stdout has one line of JSON for the branch, or nothing:

```json
{"outcome":"landed","branch":"fonts","commit":"<id>","tests":1}
{"outcome":"failed","branch":"fonts","onto":"<id>","log":"<path>","tests":1}
```

`commit` is what main holds now and `onto` is the commit of main the
branch was tried on, both as full ids. `log` is an absolute path.
`tests` is how many times `script/test` was started.

## Exit status

| Status | Meaning |
| -- | -- |
| 0 | the branch landed |
| 1 | the checks failed; main has not moved |
| 2 | the command line was wrong; nothing was done |
| 4 | it could not go on, such as when a git command failed, the main checkout did not have main checked out or main did not end at the tested commit; the last line of stderr says why |

A branch that conflicts with main ends with status 4 for now.
