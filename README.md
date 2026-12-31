# docket

Docket is a local server with a web page, plus a small Claude Code mod
in each session. Sessions put their asks on the docket through a tool,
the owner works through them on the page, and each session gets its
answers back as one prompt.

## Development setup

1. Install Nix (https://nixos.org/download) with flakes enabled.
2. Install direnv, hook it into your shell, and run `direnv allow` in
   the repo, so `.envrc` loads the flake's dev shell (`flake.nix`): Go,
   Node.js, Python and the utilities the scripts call.
3. Run `script/bootstrap`. Outside the dev shell it re-runs itself
   inside it. It installs the npm packages (the Elm tools and
   Playwright) and Chromium for the browser test.

`script/test`, `script/server`, `script/dev`, `script/reports`,
`script/sniff` and `script/fmt` enter the dev shell themselves, so
direnv is optional for them. `script/context` and `script/decisions`
still need the dev shell, so run them where direnv has loaded it, and
start Claude Code sessions from there too; a session docket starts runs
in its project's direnv environment, which docket waits up to 5 minutes
to load, and docket refuses the start when the project's `.envrc` is not
allowed or does not load cleanly. To have a session fix such an
`.envrc`, open "Advanced" on the start form and tick "Start without
direnv": claude then starts without direnv, outside the project's
environment. git, bd, dolt, claude and rex are not in the flake: install
them system-wide, direnv too. The Go tests fail without rex, as they
start private servers of it, and without direnv, which they run with a
config of its own.

## Run it

After the development setup:

1. Start docket: `go run ./cmd/docket`. By default it listens on
   127.0.0.1 (port 4747) and prints one
   `docket on http://<address>:<port>/` line. Use `-tailnet` to also
   listen on this machine's Tailscale addresses (IPv4 in 100.64.0.0/10
   on an interface that is up). It also accepts this machine's `.ts.net`
   names on docket's port with a 3 in front (34747 for 4747), for an
   HTTPS `tailscale serve` mapping. Use `-listen HOST` (repeatable, a
   host without a port, `0.0.0.0` for every address) to listen on those
   addresses instead of 127.0.0.1, `-host NAME` (repeatable, a name
   without a port) to accept another name as the Host of a request,
   `-port N` to change the port (default 4747) and `-log FILE` to change
   the session log (default `$XDG_STATE_HOME/docket/log.jsonl`, else
   `~/.local/state/docket/log.jsonl`). A session docket starts runs in a
   Rex tab: `-rex PROGRAM` picks the rex program (default `rex` on PATH)
   `-direnv PROGRAM` the direnv that loads a project's environment
   (default `direnv` on PATH) and `-workspace DIR` the folder of
   projects (default `~/workspace`). The page is built into the server:
   run
   `cd web && ../node_modules/.bin/elm make src/Main.elm --optimize --output=app.js`
   first if `web/app.js` is missing. A session docket opens refuses what
   would need a permission prompt, and has no question dialog and no
   plan approval. The question whether to trust a new folder still waits
   for you.
2. Load the mod in a Claude Code session:
   `claude --plugin-dir <repo>/mod`.
3. Open the page at http://127.0.0.1:4747/.

A session with docket on refuses permission prompts. In one you started
by hand, `/docket off` brings them back; in a tab docket opened it does
not.

A device with notifications on is told of new asks, and of a session
that starts to wait for you in its terminal, at a question it asks there
for example. Notifications on a phone need the page opened over HTTPS,
which you set up, at a name docket was started with as `-host` or, with
`-tailnet`, at this machine's own `.ts.net` name, and on an iPhone
docket installed on the home screen.

While developing, `script/dev [docket flags]` starts docket (built as
`script/server` builds it, with `-tailnet`) and rebuilds and restarts it
when a source file is saved: a Go file that is not a test, `go.mod`,
`go.sum`, `web/src`, `web/elm.json`, `web/style`,
`web/manifest.webmanifest`, `web/sw.js` or `web/icon-*.png`. A build
that fails leaves the previous docket serving. An open page offers to
reload itself after a restart that changed the page files.

## How work is landed

A session with docket on has the merge tool, which hands docket a
finished branch of its repository; the call returns at once. Docket
lands one branch at a time over all projects, in the order they were
handed in, so that no two landings run their tests beside each other. It
runs `land-branches` ([what it does](cmd/land-branches/README.md)),
which rebases the branch on main in a worktree of its own, runs the
project's `script/test` there and moves main to exactly the commit that
was tested. Docket then pushes main to its upstream, if it has one, and
tells the session, in a message, that the branch has landed, also when
the push failed. A branch that conflicts with main, whose `script/test`
fails on top of it or that is gone goes back to its session with why. A
session that hands in a branch while it is being landed, or once it has
landed and before the session is told, is told to wait for the outcome,
then rebase it on main and hand it in again, and to write down why it
handed it in again.

While a branch of a session waits, docket does not mark the session idle
or nudge it, and does not type "land the plane" into it: the Land button
and the land tool are refused with which branches wait. A branch handed
in by a session that is landing calls that landing off.

A branch whose landing broke, as on a full disk, stays in the queue and
is tried again at the next hand-in in its project, also when its own
session hands it in again. A stop of docket ends the run or push under
way, and the next start tries every branch that waits, in order; one
that had already landed is only pushed, and its session told. With
`-no-merge` docket lands and pushes none of the branches that wait.

Docket takes the `land-branches` beside its own program, else the one on
PATH. `script/server` and `script/dev` build it beside docket; `go run`
leaves none there. What `script/test` printed in each run of a landing
is kept in
`<cache folder>/land-branches/<main checkout's name>-<8 hex digits>/logs/`,
where the cache folder is `$XDG_CACHE_HOME`, else `~/.cache` (on macOS
`~/Library/Caches`). A session whose branch failed is told the file.

## Report what is wrong with what you see

Press `~` outside a text field, or press the Report button, to open the
reporter on the page. Type what is wrong (a bug, or just your opinion of
the UX), attach screenshots or a recording with the file input, and
press Enter (Shift+Enter starts a new line, Esc closes the box and files
nothing; with a bead or the start form open, Esc closes those first, the
bead before the form). Attachments together may not pass 32 MiB, must
have different names and may not be named `log.jsonl`, `page.json` or
`seq`.

Filing empties the box at once, for the next report. Until docket has
filed it, a report is listed as "Not sent yet" and kept in the browser,
attachments included, to be sent again, also after a reload. One docket
refuses stays listed, to put back in the box or discard.

The report is filed as a `report.filed` line in the session log and as a
folder `reports/<id>/` beside the log file, holding the attachments, the
page as it stood (`page.json`: its model, the names of its last steps as
`messages`, and its scroll) and the number of the report's log line
(`seq`). The log line holds the server's commit and the commit of the
page the report was filed from, and `script/reports` shows both, saying
when they differ.

A report also carries when the last page loads happened and how their
checks for the board failed, which is read with `script/reports`; this
record holds no text of a card, an answer or a message.

## Reproduce a report

Closed log files lie beside the log, each named by the day of its first
line (`log-2026-03-10.jsonl`), with a number added when the name is
taken (`log-2026-03-10-2.jsonl`). A new file is started after a line
written on a later day than the file's first, in the server's timezone,
that leaves the board empty of cards.

What is still open is also in the folder `projection` beside the log,
one JSON file for each kind of thing:

- `reports.json`: reports not reviewed, and those in a bead that is not
  closed.
- `answers.json`: answers, messages and what came of handed-in branches,
  which no session has picked up.
- `sessions.json`: sessions, their names, tabs and earlier threads,
  those that left while removed, and the project folders.
- `units.json`: the last status of each piece of work.
- `notifications.json`: the devices signed up, and the key that signs
  notifications.
- `resends.json`: the ids that keep a request sent twice from counting
  twice, those of the current log file and of the one before it.
- `scheduler.json`: whether the scheduler is on, the number of slots you
  set, each bead whose build it has ever started, each whose stories it
  has ever had written, and its runs, with when and why a run ended,
  also a story run that the build of its bead has taken the place of. A
  run writes the stories of a bead or builds it. One that writes stories
  is done once its bead no longer has `ready:define`, and the bead can
  then be built. A run that is not yet done ends when its work has
  failed or its tab is gone. Switched on, the scheduler fills its free
  slots with both by priority: it has the stories written of a bead
  labelled `ready:define` that `bd ready` lists, and builds one labelled
  `ready:dispatch`. A slot is a place for one run not yet done. You set
  how many there are, from 0 to the machine's cores; until you do, there
  are half as many as cores, rounded down and at least one.
- `feed.json`: the unread entries of the owner's feed, and the number of
  the last entry.
- `merge.json`: the branches that wait to land on main.

A line of the log puts an entry in and a later line takes it out;
nothing else changes them, so the same lines always give the same files.
A file with no entries means that nothing is open. Docket starts from
these files and the current log file. Beside the log, `log.from-41`
holds the same files as they were when the log file whose first line has
seq 41 was started.

You can delete `projection`, or any file in it: at its next start docket
builds them again from the newest log file whose `log.from-` folder is
whole, or from one that starts at seq 1, and says so on stderr. A file
that is empty (zero bytes) counts as missing. Do not delete the
`log.from-` folders: without them docket has to read every log file to
build `projection` again. Keep each log in a folder of its own, as
`projection` and `reports` belong to one log.

Docket keeps every log file, and the `log.from-` folder of each. (A log
file from before `projection` points to rows of older files in its first
line, so it can only be read beside them.)

1. Run the block below with `sh` or `bash` (in fish, start `bash`
   first). In a new folder that only you can enter, it copies the
   report's folder to where docket looks for it (without its `reviewed`
   file, as docket lets go of a reviewed report) and, beside it, cuts
   the file that holds the report's line at that line, as `log.jsonl`,
   and copies the state files from the start of that log file, or the
   files its first line points to, leaving out the key that signs
   notifications (the copy still holds the addresses and keys of the
   devices they are on for). Where `/tmp/r1` already exists this stops
   and writes nothing: remove it, or use another name throughout.

   ```sh
   (
     set -e
     mkdir -m 700 /tmp/r1
     mkdir /tmp/r1/reports
     cp -r ~/.local/state/docket/reports/r1 /tmp/r1/reports/r1
     rm -f /tmp/r1/reports/r1/reviewed
     seq=$(cat /tmp/r1/reports/r1/seq)
     cd ~/.local/state/docket
     # A line starts with its seq, after "v" where it has a version.
    start='^{\("v":[23],\)\{0,1\}"seq":'
    # The report's file starts at the highest seq that is not past its line.
     file=$(for f in log.jsonl log-????-??-??*.jsonl; do
         [ -f "$f" ] && echo "$(head -n 1 "$f" | sed "s/$start\([0-9]*\).*/\2/") $f"
       done | awk -v seq="$seq" '$1 <= seq' | sort -rn | head -n 1 | cut -d ' ' -f 2)
     nokey='s/"private":"[^"]*"/"private":"left-out"/'
     sed "/$start$seq,/q" "$file" | sed "$nokey" > /tmp/r1/log.jsonl
     from=log.from-$(head -n 1 /tmp/r1/log.jsonl | sed "s/$start\([0-9]*\).*/\2/")
     if [ -d "$from" ]; then
       mkdir "/tmp/r1/$from"
       (cd "$from" && for kind in *.json; do sed "$nokey" "$kind" > "/tmp/r1/$from/$kind"; done)
     fi
     head -n 1 /tmp/r1/log.jsonl | grep '"action":"log.started"' |
       grep -o '"file":"[^"]*"' | cut -d '"' -f 4 | sort -u |
       while read -r named; do sed "$nokey" "$named" > "/tmp/r1/$named"; done
   )
   ```

2. Start docket on that log:
   `go run ./cmd/docket -rex false -no-merge -log /tmp/r1/log.jsonl`.
   `-rex false` keeps this docket off your real tabs, which it would
   otherwise type into, open and close for the landings in the copied
   log, and would open unattended agents on your real epics if that log
   has the scheduler switched on. `-no-merge` keeps it from landing and
   pushing the branches that wait in the copy, which are those of your
   real repositories. It says that it built its state files again, as
   the copy has no `projection`.

3. Open `/?report=r1`. The page is restored from the state the report
   saved, sends no request but the report fetch, and scrolls to the
   recorded position. The report's messages only name the last steps
   taken. A report that saved no state is too old to open, and the page
   says so and shows the present board. Work on the copy only: it is a
   disposable folder, and the page then works as normal against it.

A report filed before the folder format has a `log.jsonl` in its folder
instead of `page.json` and `seq`. Copy the folder to `/tmp/r1` and start
docket with `-rex false -no-merge -log /tmp/r1/log.jsonl`.

## Finding the code to reshape

`docs/packages.md` says what each Go package is for, what it may use and
where a rule goes that does not belong in it, so read it before you add
or move code.

`script/sniff` is for finding the code that new work keeps having to
change. It shows how much each folder holds and how often it changes,
then the 10 code files changed by the most commits, its hotspots;
`script/sniff hot` lists them all. Last come the files, and the folders,
that keep changing in the same commits, 10 of each; `script/sniff pairs`
lists them all. Name a folder to see only what is under it, and the
pairs with a side under it. What it lists are places to look, not
problems. `script/sniff -h` says what is counted and when a pair is
listed. To learn why two sides of a pair change together,
`script/sniff commits A B` lists the commits they share, newest first.
To see whether code you reshaped now stays unchanged, add
`--since 2026-12-20` or `--since 14d` to count only the commits from
that day, or from that many days ago, in UTC.

## Checks

`script/test` runs every check: the format of all files, the Elm
compile, `go vet`, `go test`, `elm-test`, the tests of docket's own
elm-review rules, the mod's tests, the node tests, the browser test and
last the Go guards that do not run the tests again
(`go tool bs-guards-go check ./...`). It runs all of them and exits
non-zero if any fails. It prints one line per check and a last line
naming any failed check; the full output goes to a log under
`tmp/test/`, or in the folder the environment variable
`SCRIPT_TEST_LOG_DIR` names, a relative one taken from the repository's
root. The log's path is in the first and last line.

`go test` also checks which package under `internal/` may use which, by
the table under `## Packages` in `docs/packages.md`.

The format step is `script/fmt`, which runs bjornstack's shared checks
and the formatters in `script/fmt.d/`. It fixes what it can in your
files; with `CI` set it only checks them. The full run gives it `--all`;
a target runs it on the changed files.

One of those formatters, `script/fmt.d/elm-review`, runs elm-review over
the Elm page (`web/src` and `web/tests`, all of it, whenever an Elm file
is among those `script/fmt` takes) with the rules in
`web/review/src/ReviewConfig.elm`. It fixes what it can and fails on the
rest; with `CI` set it only checks. No suppression file of recorded
findings is kept: a finding is fixed, not recorded. It also checks which
folder of `web/src` may use which, by the list in
`.beads/workflow-project-areas.json`.

While developing, `script/test --target=<name>` runs one language's
checks, or all the Go guards alone. Every target starts with the format
step and the Elm compile, then runs:

- `elm`: `elm-test`, of the page and of docket's own elm-review rules
- `go`: `go vet`, the same Go guards
  (`go tool bs-guards-go check ./...`) and `go test`
- `guards`: all the Go guards (`go tool bs-guards-go ci ./...`), and no
  other check. It adds the two that run the tests again: in three time
  zones, and twice in random order with the race detector
- `node`: the mod's tests and the node tests
- `browser`: the browser test

The tests of the scripts in `script/` are in `test/script/`, except
those of the own behaviour of `script/reports` and `script/sniff`, which
are with their commands in `cmd/reports/` and `cmd/sniff/`. Those in Go
run with the `go` target; those of the TypeScript helpers in
`script/lib/` are among the node tests.
