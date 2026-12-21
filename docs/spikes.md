# The two spikes docket grows out of

Docket starts from two throwaway experiments, built on 2026-12-15 in the
owner's `skills--private` repository. Both let Claude put a question to
the owner (an "ask") without waiting for the answer in chat; the owner
answers later and the session gets all the answers back as one prompt.
The first does it inside one Claude Code session; the second moves the
asks of every session to one local web page.

Neither spike's code is in this repository. Whether it is carried over
or rebuilt is not decided. This file is what a rebuild would start from.

The spikes' history, in the owner's words, lives on two beads in
`/home/ba/workspace/skills--private` (run `bd show <id>` there):

- `wf-v1hg`: the cards mod (spike 1)
- `wf-e48n`: the asks web server (spike 2), including what the Claude
  Code docs say about other ways to deliver an answer into a session

Both spikes are unmerged and unpushed.

## The ask, shared by both spikes

Both spikes register the same tool with the same fields, so a skill that
raises asks does not depend on which front end shows them. The tool is
named `ask`; Claude sees it as `mcp__cards__ask` in spike 1 and
`mcp__asks__ask` in spike 2.

One call carries every ask one source of work has right now:

- `source` (required): where the asks come from, such as an epic, a
  story or an agent.
- `blocks` (required): what waits on the answers and what carries on
  meanwhile.
- `asks` (required, at least one), each with:
  - `question` (required): one line.
  - `options` (required, two to nine short labels): the first is the one
    Claude suggests, and is shown marked "(suggested)".
  - `recommendation` (required): the suggested choice in one line.
  - `why` (required by the schema): two or three lines on why it beats
    the others.
  - `details` (optional, up to eight): titled sections of further
    context, each with `title` and `body`, shown collapsed.

A call without a source, without asks, with an ask missing its question
or recommendation, or with fewer than two options is refused with a
message that says how to fix it. A call that is accepted returns at once
with the new card ids (`c1`, `c2`, ...) and tells Claude the answers
will arrive later as one user message naming each id, and not to ask
again in chat.

### The answer batch

When the owner sends, the session receives one prompt: one line per
answered card, `<id>: <answer>`, in the order the asks arrived, and
nothing else. An answer is either an option pressed, sent as its letter
in that ask's options, a for the first, or the text the owner typed, in
double quotes when it is one of those letters. For example:

```
c1: a
c3: no, drop it
```

Cards still open and cards set aside ("later") are left out; a card
comes back in a later batch once it is answered. The spikes first built
a longer prompt (a header, answers grouped by source with the question
text, and a "Not answered yet" tail); dk-5lb.19 replaced it with the
form above.

## Spike 1: the cards mod

**From the owner's side.** Inside one Claude Code session, new asks show
as a toast ("2 new asks: /cards") and as a count in the row above the
prompt ("Asks: 2 open, 1 to send") with an Open button. `/cards` or Open
gives the whole window to a card stack. Each card shows its id, its
position, its source and what it blocks, then the question, the
suggestion and why, then the options. The owner answers by pressing an
option's number key or by typing in the "Other" field, opens detail
sections with `a` to `h`, moves with `p` and `n`, sets a card aside with
`l`, and sends every answer as one prompt with `s`. Esc closes the stack
and loses nothing.

**Where the code is.** Repository `/home/ba/workspace/skills--private`,
branch `wf-v1hg-cards-spike`, worktree
`.claude/worktrees/wf-v1hg-cards-spike`, folder `cards/`. Commits
`502366e` (the mod) and `97b2a4a` (mark the suggested option; it stands
alone and can be dropped).

**How to run it.** Start a session with
`claude --plugin-dir <worktree>/cards`. Checks, from the worktree:
`claude plugin validate cards` and `claude plugin test cards`.

**How it works.** It is a Claude Code mod (a plugin hooks module,
`hooks/register.tsx`). It keeps the stack in the session's own plugin
state, draws the card in a pane with `placement: "full"`, and sends the
batch with `$.prompt.submit({ asUser: true })`. There is no server.

**Verified, and how.** At the first commit the mod passed
`claude plugin validate` (warnings only) and `claude plugin test` (5 of
5); the second commit added the test for the suggested mark. The tests
drive the terminal surface: an ask becomes a card, bad calls are
refused, the first option is marked suggested, an option press and a
typed answer are recorded, send submits one prompt and keeps the
set-aside card, and the row above the prompt counts the cards. Facts
about the mod API were read from its types:

- A pane cannot float over the chat; the full-window seat is entered
  only by the person's own command or press. Once they leave it, only
  they can re-enter it.
- Option hotkeys do not work while the "Other" field has focus; Esc
  gives the keys back.
- Sent answers run as a plugin's turn with the "plugin sent a message"
  frame removed (`asUser`). That is not the person's own consent.

**Unchecked or known broken.** Not tested: prev, next, the detail
toggles, the `/cards` command, and how the card draws in a real session.
On first use the owner read the card on a phone through a terminal, did
not see the whole card and misread it; the layout has only been checked
in terminal tests, never on a narrow screen. Whether the "(suggested)"
marker is needed next to the "Suggest:" line is still to be judged on a
full screen.

**Size.** 451 lines of production code (`hooks/register.tsx` 419,
`types/index.d.ts` 32) and 204 lines of tests
(`hooks/register.test.tsx`, 7 tests). Counted with `wc -l`, blank lines
and comments included; the generated type files under
`.claude-plugin/types/` are not committed and not counted.

## Spike 2: the asks web server

**From the owner's side.** One local server collects the asks of every
session. Its page groups them by project, then session, then source, and
shows each source's "Blocks" line. Each card shows its id and status,
the question, the suggestion and why, the options with the suggested one
marked, a free-text field, a "later" button and collapsed detail
sections. Answers are held: each session has a "Send N answers" button,
and nothing reaches the session until the owner presses it. Within a few
seconds the session gets the batch as one prompt. The page picks up new
asks without a reload. Inside each session, the row above the prompt
shows "Asks: 2 open, 1 to send · <server address>".

**Where the code is.** Repository `/home/ba/workspace/skills--private`,
branch `wf-e48n-asks-web-spike`, worktree
`.claude/worktrees/wf-e48n-asks-web-spike`, folder `asks-web/`. Commits
`73d92c9` (the Go server) and `6fbde10` (the mod and the README). The
worktree holds one uncommitted edit by the owner in
`server/cmd/asks-web/main.go`: it listens on `0.0.0.0` instead of
`127.0.0.1`.

The parts:

- `server/`: Go module `asksweb`, Go 1.27, standard library only (tests
  too). `cmd/asks-web/main.go` starts it; `internal/asks/` holds the
  board (`board.go`), the grouping for the page (`view.go`), the HTTP
  routes and the state file (`server.go`), and the page (`page.go`: an
  `html/template` with its CSS and a small plain-JavaScript script).
- `mod/`: the Claude Code mod named `asks`, `hooks/register.tsx`.
- `README.md`: how to run it.

**How to run it.**

```sh
cd asks-web/server
go run ./cmd/asks-web        # -port N (default 4747), -state FILE
```

State is kept in `~/.config/asks-web/state.json` by default. Open
`http://127.0.0.1:4747/`. Start each session with
`claude --plugin-dir <worktree>/asks-web/mod`; for another port, set
`ASKS_WEB_URL=http://127.0.0.1:N/` when starting the session. Checks:
`go test ./...` in `server/`, and `claude plugin validate asks-web/mod`
and `claude plugin test asks-web/mod`.

### The contract between mod and server

The mod talks JSON over HTTP to `ASKS_WEB_URL` (default
`http://127.0.0.1:4747/`):

| Route                              | Who calls it          | What it does                                                                                                                            |
| ---------------------------------- | --------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /`                            | browser               | the page                                                                                                                                |
| `GET /board`                       | page script           | the board as an HTML fragment, to swap in                                                                                               |
| `GET /api/board`                   | page script, mod      | `{version, projects}`: every project's sessions with their counts (open, ready, later, sending, delivered) and their cards not yet sent |
| `POST /api/asks`                   | mod, on an `ask` call | body: `session`, `project`, `source`, `blocks`, `asks`; returns `{ids, url}`                                                            |
| `POST /api/cards/{id}/answer`      | page                  | body `{answer}`; holds the answer until send                                                                                            |
| `POST /api/cards/{id}/later`       | page                  | sets the card aside and drops its answer                                                                                                |
| `POST /api/sessions/{id}/send`     | page                  | turns the session's answered cards into one batch                                                                                       |
| `GET /api/sessions/{id}/batch`     | mod                   | the session's oldest batch not yet delivered, `{id, session, text, cards, delivered}`, or 204                                           |
| `POST /api/batches/{id}/delivered` | mod                   | records the batch as delivered, once                                                                                                    |

Errors come back as `{error}` with 400 (invalid), 404 (unknown card or
batch) or 409 (card already sent, nothing to send, batch already
delivered).

A card moves open, then answered or later, then sent once its session is
sent, then delivered once the mod reports the prompt submitted. Card ids
(`c1`...) and batch ids (`b1`...) are global across the server. Every
change bumps the board's `version`; the page polls `/api/board` every
1.5 s and re-renders when the version moves, keeping open details, and
skips the refresh while a free-text answer is being typed.

The mod takes the session id and project folder from `$.session.id()`
and `$.session.root()`. It polls `GET /api/board` every 3 s with
`$.clock.every`, updates the count above the prompt, and fetches the
batch only when its session has one sending. It submits the batch text
with `$.prompt.submit({ asUser: true })`, then posts `delivered`. It
remembers the batch ids it has submitted, so a failed `delivered` post
is retried without submitting the prompt twice. If the server cannot be
reached, the `ask` call is refused with how to start it.

The whole state is one JSON file. The server writes a copy and renames
it into place on every change, keeps the change only once it is saved,
refuses to start against a file it cannot parse, and starts against any
state file given with `-state`.

**Verified, and how.** Seen in real interactive sessions run in
bypass-permissions mode: `$.http.fetch` reaches the local server;
`$.session.id()` and `$.session.root()` give session and project; the
poll timer keeps running while the session is idle; `$.prompt.submit`
from the timer starts a turn in an idle session. With two sessions in
two project folders, a send for one was delivered only to that one, each
once, and Claude replied to each answer. The page was checked in
headless Chromium: grouping, the suggested mark, details opening and
staying open across refresh, answering by option and by text, later,
per-session send, a new ask showing without reload, and no horizontal
overflow at 390 px or 1280 px. Go tests cover the board (raise, answer,
send, deliver, view) and the HTTP flow end to end, a restart from the
state file, and that the served page contains a card's question, the
suggested mark and a disabled send button. Mod tests cover the `ask`
call, refusals, the server being down, and a batch submitted once when
its first acknowledgement fails.

**Unchecked or known broken.**

- A session that restarts after submitting a batch but before the server
  records it delivered gets the batch again: the memory of submitted
  batches lives only in the running mod.
- Unchecked whether a hot reload of the mod leaves the old poll timer
  running.
- Answers arrive labelled "Prompt from the asks plugin", even with
  `asUser: true`.
- Not tried: the page in a real phone browser, or by the owner; more
  than two sessions; long-running use.
- No login. The committed code listens on `127.0.0.1` only; the owner's
  uncommitted edit listens on every address.
- For reproducing what the owner sees: the page cannot be rendered from
  a given state value in a test, and nothing checks how it renders; open
  detail sections, unsent typed answers and scroll position live only in
  the browser; nothing identifies the build.

**Size.** 776 lines of Go production code (`board.go` 290, `server.go`
182, `page.go` 177 of which most is the page's HTML, CSS and script,
`view.go` 84, `main.go` 43) and 454 lines of Go tests (`board_test.go`
306, `server_test.go` 148; 8 test functions). The mod is 228 lines of
production code (`hooks/register.tsx` 214, `types/index.d.ts` 14) and
166 lines of tests (`hooks/register.test.tsx`, 4 tests). Counted with
`wc -l`, blank lines and comments included; generated type files are not
committed and not counted.
