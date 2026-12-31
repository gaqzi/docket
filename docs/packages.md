# What each package is for

This page says what each Go package of docket is for, what does not
belong in it and where that goes instead, so that a change is put where
it belongs. A change that adds, moves or removes a package changes this
page too.

## Packages

One row for each package under `internal/`, by its path there, such as
`log` and `log/projection`. Only a package inside another's own
`internal/` folder has no row: it is part of that package. "May use" is
what the package's code imports today of docket's own packages, its
tests aside; `web` is the folder `web/` beside `internal/`, which holds
the page. A change that adds or drops such an import changes the cell
too, and stays within "Who may use whom" below. The commands in `cmd/`
put the packages to use, and no package uses a command. A Go test,
`internal/packages_test.go`, checks the last column against the imports.

| Package | In one sentence | What does not belong and where it goes | May use |
| -- | -- | -- | -- |
| `backlog` | The beads that are not closed, by project, and it decides the standing of each: its state with the reason. | Which project an id belongs to: `project`. Starting something: `backlog/scheduler`. Running bd: `server`, through `bd`. | nothing |
| `backlog/scheduler` | It keeps the slots filled with ready beads. | Opening the tab: `rex`, run by `server`. Whether the session is idle: `session`. | backlog, errout, log, log/projection, logline |
| `bd` | Runs bd in a project, and says what came of it. | Why it is run: `server`. | process |
| `change` | It takes a change once, however often it is sent. | What the change does: the thing. Reading the header it comes in: `request`. | log, log/projection, logline, logjson |
| `clock` | Reads the system clock and measures elapsed time, so that code under test can be handed both instead. | When something is due: the thing that is due. | nothing |
| `cmdline` | Parses docket's command line. | Doing what it asks for: `cmd/docket`. | nothing |
| `cost` | What the Claude Code transcripts say a bead took in time and tokens, and what each transcript did. | Running bd for the beads: `cmd/cost`, and `server` for its cost looks. Printing: `cmd/cost`. The files in `~/.claude/sessions`: `sessionfile`. | nothing |
| `direnv` | Runs direnv, to give a command a folder's environment. | Which command, and in which folder: `server`. | process |
| `errout` | Writes the lines docket puts on its stderr, and keeps a text on one of them. | What a line says: the code that writes it. | nothing |
| `feed` | What the owner is told that needs no answer. | Finding out that something went wrong: the thing it went wrong in, though what docket then tells, and when that needs nothing more, is here. Reading the request that posts an entry: `server`. Keeping the folder of a session that posts one: `session`. | log, log/projection, logline, richtext |
| `git` | Runs git in a folder, and says what came of it. | Why it is run: `server`. | process |
| `landbranches` | Runs land-branches for one branch, and says what came of it. | Why it is run: `server`. When, and for which branch: `merge`. Testing and merging the branch: `cmd/land-branches`. | process |
| `listen` | Chooses the addresses docket listens on, with the host names and the page address that go with them. | Opening them: `cmd/docket`. Refusing a request made to another host: `request`. | nothing |
| `log` | Docket's session log: one JSON line per action, in a new file for a new day. All that can be asked of it is to write a line, to read a stored one, to tell the lines again, and to be told each new one. | What a line means: the thing it is about. The state files: `log/projection`. | clock, logjson |
| `log/projection` | It tells each projection the lines it asked for, again when docket starts, keeps on disk what it knows, so that a start need not read everything, and starts a new log file once no projection needs the current one; its `Keeper` is what the log asks and tells. | What is in the file: the thing it belongs to. | log, logjson |
| `logline` | Every kind of line there is, what each holds, and the number in an id. | Rules about them: the things. Numbers, dates, files and the two kinds a log file starts with: `log`. | log, logjson |
| `logjson` | How `encoding/json/v2` writes the log and the state files. | What a line or a state file holds: the thing it is about. How lines are read: `log`. How state files are read: `log/projection`. How a request, a reply or another program's file is read or written: the code that does it. | nothing |
| `merge` | The branches handed to docket to land on main: which wait and in what order, the order of the steps that land them, and the texts a session is told. | No state of a session: `session` and `session/landing`. No running of a program: `server`, through `git` and `landbranches`. | errout, log, log/projection, logline |
| `metrics` | Counts how long docket takes to serve requests and to look for work, and exposes the counts in the Prometheus text format. | Timing the request or the look: `server`. | nothing |
| `notification` | Which phones and browsers to tell, and in what words. | Sending: `push`. Deciding that the owner must be told: the thing it is about. | log, log/projection, logline |
| `process` | Starts a program so that docket can end all of it, and picks out why it failed. | Which program: the package that runs it. | nothing |
| `project` | A folder of code that docket knows, and which beads are its. | The beads themselves: `backlog`. The units found in it: `work`. Running bd: `bd`. | nothing |
| `push` | Sends web push messages, encrypted for the receiving device and signed by the sender. | Whom to tell and in what words: `notification`. | nothing |
| `report` | What you file about docket itself. | Reading its bead: `bd`, run by `server`. How the page works inside: nowhere, it is kept as it came. Reading and storing an upload: `server`. | log, log/projection, logline |
| `request` | Who may call, how a request is read, how a no is said, and "nothing new since you last asked". | What is asked for: the thing. What decides from more than the request: `server`. The words that refuse a wrong content type: each handler in `server`. | errout, log |
| `rex` | Runs rex and says what came of it. | Why it is run: `server`, for a land, the request for its hand-off, its closes and its restart `session/landing`, or in the scheduler's round `backlog/scheduler`. | process |
| `richtext` | Turns text into a tree of blocks and coloured tokens that a page can draw without parsing anything itself, and says which paths of a text the page links to files. | Which text is shown: the thing it is part of. Drawing it: the page, in `web/`. | nothing |
| `server` | Docket's HTTP side and all that it does outside: it checks a request, writes its log line, changes the board and answers, and it runs rex, bd, git and land-branches, sends notifications, follows landings and starts the scheduler's runs. | Any rule about a thing: the package of that thing. | backlog, backlog/scheduler, bd, change, clock, cost, direnv, errout, feed, git, landbranches, log, log/projection, logline, merge, metrics, notification, process, project, push, report, request, rex, richtext, session, session/landing, sessionfile, things, thread, trend, web, work |
| `session` | One Claude Code session, from its start until nothing of it is left. | Its landing: `session/landing`. What Claude Code's own files say: `sessionfile`. Which bead it was started for: `backlog/scheduler`. Typing into the tab: `rex`, run by `session/landing`, `backlog/scheduler` and `server`. What it asks you, and your answers: `thread`. | log, log/projection, logline, richtext |
| `session/landing` | How a session finishes: from "I want to land" until its tab is closed or another session has taken over. | Running rex, to type and to close: `rex`, which `server` runs or hands in. Merging a branch to main: `merge`. | errout, log, log/projection, logline, session |
| `sessionfile` | What Claude Code's own files say about its sessions. | What docket makes of it: `session` and `server`. | smallfile |
| `smallfile` | Reads a file that another program owns, without getting stuck on it. | What it says: the package that asked. | nothing |
| `testsetup` | Holds what the tests of more than one package share. | What the tests of one package need: beside those tests. Anything that docket itself runs. | nothing |
| `things` | Every thing docket keeps, put together: who is told, in which order, and the page's parts joined. | Any rule: the thing it is about. Reading a file, running a program or answering a request: `server`. | backlog/scheduler, change, feed, log, log/projection, logline, merge, notification, report, richtext, session, session/landing, thread, trend, work |
| `thread` | What a session asks the owner, and what the owner answers. | Giving the text of the answers to the session, and a session coming alive again by asking: `session`. The phone note: `notification`. | log, log/projection, logline, richtext, logjson |
| `trend` | What docket keeps of how the work goes over time: what each closed bead took, which closed beads are due to be counted, what each transcript did, and what a session on no bead was for; and what the Trends section shows of it, with the metrics it follows, whether the work got worse, what that may come from, which stories stand out, which epics were built as one and which other projects got worse. | Reading what a bead took or a transcript did, and which transcripts are due: `cost`. Running bd, reading transcripts and the hourly cost look: `server`. | log, log/projection, logline |
| `work` | What sessions have written down about their pieces of work, read from their work---status records. | Which runs a unit ends: `backlog/scheduler`. What Claude Code's session files say: `sessionfile`. | errout, log, log/projection, logline, sessionfile, smallfile |

## Who may use whom

One log writes down what happened and tells whoever asked to be told.
Each thing docket is about listens in a package of its own, and none of
them knows another. `server` puts them together, with `things`, and does
what has to be done outside.

The things are `backlog`, `backlog/scheduler`, `feed`, `merge`,
`project`, `report`, `session`, `session/landing`, `thread`, `trend` and
`work`. `change` and `notification` help them. The edges are `bd`,
`cost`, `direnv`, `git`, `landbranches`, `request`, `rex` and
`sessionfile`.

To find where a rule goes, find the thing it is about: a rule that looks
at several things belongs to the one it says something of. The comment
of each package says what of its thing it holds, and that of `server`
what of each thing is in `server`.

This is the limit. What a package really uses of it is in its row under
`## Packages`.

- `log` may use `clock`; `logline` and `log/projection` may use `log`.
- `logjson` uses nothing of docket. What encodes a line's data, a line
  or a state file may use it: `log`, `logline`, `log/projection` and the
  things that do.
- A thing may use `log` (for what a line and a refusal are; only
  `server` holds the log itself), `logline`, `log/projection`,
  `richtext` and `errout`. It uses no other thing, and runs no program.
- A package inside another may use the one around it, never the other
  way: `session/landing` may use `session`, and `backlog/scheduler` may
  use `backlog`.
- `work` may also use `sessionfile` and `smallfile`: it reads files, as
  it always has.
- `project` hears no line: it learns a folder's prefix from a function
  it is handed, and looks at the disk itself to see which folders are
  there.
- `backlog` hears no line: what it shows is handed to it, and `server`
  tells its reasons of a bead, and its missing beads (`Missing`), with a
  plain call.
- `change` and `notification` may use `log`, `logline` and
  `log/projection`, and no thing.
- The edges use none of the things. `request` may use `log`, to know a
  refusal, and `errout`; `rex`, `bd`, `git`, `direnv` and `landbranches`
  may use `process`, and `sessionfile` may use `smallfile`. `cost` uses
  nothing of docket.
- Only `server` may use all of them, and nothing but the command uses
  `server`. `things` may use every thing, `change`, `notification`,
  `log`, `logline`, `log/projection` and `richtext`, to put them
  together, and only `server` uses it.

What changes a thing reaches it as a line. What it must look at to
decide is handed to it. There is no third way, with three exceptions.
What `project` holds changes with what the function it is handed
answers, and it looks at the disk itself, as said above. And the parts
of one state file (`File` in `log/projection`) may ask each other while
a line is being looked at, before anything changes, and never in a
change. They have always come equally far, so each replay gives the same
answer. And the reasons of `backlog` (`Reasons`) and its missing beads
(`Missing`) change with a plain call from `server`, when bd could not
read a bead or said it does not have it; no line tells of them.

## Words

The words the server's code needs, each for one meaning. One marked
"suggested" has no yes from the owner yet and may still change. "Today
in the code" says where another word, or none, stands for it now.

| Word | What it is | Whose | Today in the code |
| -- | -- | -- | -- |
| line | Something that happened, written down for good. | `log` | the same; a line not written yet is an `Entry` |
| kind | What sort of thing a line says happened. | `logline` | action; `log.RefusalKind` is why a line was refused |
| projection | What one thing knows, made from lines alone. | `log/projection` | the same |
| refuse | To say no to a line before it is written. | the thing | the same |
| prompt | A text waiting for a session: the owner's answers, a message, or what came of a branch it handed in. | `session` | answers |
| hand---off | What a landing session writes for the one that goes on. | `session/landing` | the same |
| cost | What a bead took in time and tokens, read from the transcripts. | `cost` | the same |
| transcript | What one session, or one agent it started, did, as Claude Code keeps it; it has one role and one bead or none. | `cost` | the same |
| trend | What docket keeps of how the work goes over time. | `trend` | the same |
| purpose | What a session on no bead was for, worked out from what it did: define, build, both or other. | `trend` | the same; the `purposes` of a bead.cost line are the agents' descriptions |
| record | The file a session keeps about one unit. | `work` | the same |
| session file | The file Claude Code keeps about one session. | `sessionfile` | the same |
| prefix | What the ids of a project's beads start with. | `project` | the same |
| slot | A place for one run. The owner sets how many there are; it is half the cores until then. | `backlog/scheduler` | the same; `Runs.Slots` is how many there are, and `MaxRuns` half the cores |
| tab | A session's place in Rex. | `session` | tab; `rex.Window` as Rex lists it; a block is one part of a split tab |
| tab label | The label docket gives a Rex tab it opens, the same for every try of one start. | `session` | the same |
| project | A folder of code that docket knows; the package owns the rules about it. | `project` | the same |
| change | Something the owner does on the page or a session sends, with an id so that it is taken once. | `change` | the same; a pick or a park that can be undone is an `undoStep` in `thread` |

These name a rule. A rule belongs with the thing it is about.

| Word | What it says | Whose | Today in the code |
| -- | -- | -- | -- |
| idle | A session last said that it has nothing to do, and nothing of it is open: no unsettled thread, no landing, no branch that waits to land, and docket is not turned off in it. | `session` | `IdleSince` |
| waiting | A session last said that it asks the owner something in its tab. | `session` | `IsWaiting` |
| off limits | Docket may not type into a tab: the owner turned docket off in it, or its session is waiting. That neither holds is not enough to type: the session must also still be the one in that tab, neither ended nor removed. Check this before the paste and again before Enter. What is typed must also still be due. | `session` | `OffLimitsInLanding` before a landing's text, where off counts since the last landing asked for; `Steps.typeIntoSession` in `session/landing` asks `LandStoppedSince` before it. `OffLimits` before a nudge, where off counts since the session last said what it does; `HeldBack` in `session/landing`, which `server` asks for the `Round` in `backlog/scheduler`, asks it and also looks at a landing and at `IsLinked`, which tells an ended session but not a removed one. `nudgeStillDue` in `backlog/scheduler` adds whether the nudge is due, which it is not for a removed session. It is asked before the paste, and before Enter when an earlier pass left the text pasted. Right after a paste only `HeldBack` is, so a session removed in between still gets the Enter today |
| reachable | Docket takes a message or a new name for a session: it has asked or said something, and has not been removed or replaced, nor ended since. | `session` | `Reachable`, which does not look at whether docket is turned off |
| removed | The owner took a session off the page; its open threads were withdrawn with it. | `session` | the same |
| docket on | Docket runs in a session. | `session` | `DocketUse` in `session`, over what the last claim said and when the session was found running, which `docketUse` in `server` keeps, and two marks of off in `session` |
| may land | Docket may type "land the plane" now. It is not "ready to land", which is a unit that is done. | `session/landing` | `MayLand` |
| called off | A new ask came, or a branch was handed in, while the session was landing. | `session/landing` | the same |
| stopped | While the session was landing, it ended with no finished hand---off, or the owner asked to remove it, even when a thread not named in that remove kept it on the page. | `session/landing` | the same; in `work` it is a unit whose session no longer runs |
| closable | The owner may close the tab of a session that has landed or been replaced. | `session/landing` | the same, and `MayClose` |
| due to close | Docket closes the tab itself now. | `session/landing` | `Due` |
| stalled | A run's session is idle, and nothing is on its way that would move the run on. | `backlog/scheduler` | `Runs.Stalled`, and `StalledRun` |
| next | The bead that is started when a slot is free. | `backlog/scheduler` | `Runs.Next` |
| taken | Someone works on this bead already: it has a unit that has not landed. | `backlog` | `Taken`, over the standings of the units `server` found |
| missing | A bead bd once said it does not have; docket does not ask for it again. | `backlog` | `Missing` |
| closed | A report whose bead is closed. | `report` | `Reports.Closed` |
| blocked | A unit that cannot go on until what it waits for is there; what it waits for counts only then. | `work` | `Unit.BlockedOn` |
| settled | A thread is answered and sent, or withdrawn. | `thread` | the same |
| known | Docket has met this folder as a project and reads its beads. | `project` | `Projects`, `Known` and `knownProjects` |
| trusted | A work record in the folder names it as its project, so docket looks there also when no session runs in it. | `project` | the same |
| changes | What is new on the page since it last asked. Each thing says what of its own changed, and `server` joins the parts; `request` only answers that nothing is new. | `server` | `ChangedSince` in `session`, for the sessions, and in `thread`, for their threads; `ChangedSince` in `things` joins them, and `snapshotBody` in `server` adds the rest whole |
| over | Nothing is left to do with it, for docket or the owner, so it may leave the state files. | each thing, for its own | left, gone, over and ended; an ended session can still have open threads |
| notifiable | A device turned on at a name that notifies now, which is also the only place where notifications can be turned on. | `notification` | `Names.Notifies`, `Names.Violation` and `Devices.Notifiable` |
| as seen | A thread with the status and answers a page showed; one already sent or withdrawn keeps its own answer. | `thread` | `AsSeen` |
| last change | The latest pick or park that can still be undone, what an undo naming no thread takes back. | `thread` | `LastChange`, and `ToUndo` for an undo |
| unlinked | A session that reported in and still has to be tied to its tab; tied only if it has not ended since. | `session` | `Unlinked` |
| news | A state that differs from the session's last in more than its project, or the first after docket was turned off in it. | `session` | `News` |
| next in line | The one prompt or rename a session gets now: the oldest waiting prompt, a rename only when no prompt waits. | `session` | `NextInLine` |
| running | A process holds the session, or it wrote the latest line and that line is not its end. | `session` | `Running` |
| prefix pending | Docket may yet learn the project's prefix: a lookup runs, or the first units scan has not ended. | `project` | `Lookups.PrefixPending` |
| remembered | A folder docket trusts after a restart, as it still holds a record of a unit logged for it. | `project` | `Remembered` |
| readable | A file or folder of a project the page may read: never of /, and only for a session that runs there now. | `server` | `Readable` in `internal/server/internal/projectfile` |
| landing now | A land is running or was typed, and its landing has not stopped, been called off or gone with its session. | `session/landing` | `Now` |
| held back | Docket types no nudge into the session for now: it is off limits, landing, or no longer the one in its tab. | `session/landing` | `HeldBack` |

## When something fits nowhere

When code fits none of the sentences, leave it where it is and say what
you found: the rule in one sentence, the thing it is about, the nearest
word and why it does not fit, and one word you suggest with its meaning.
Do not pick a package for now, do not stretch a sentence, and make no
`util` or `common`. A story that ends with such a finding is finished.
The owner picks the word, and it goes under Words with the bead that
found it.
