# docket

Docket is a local server with a web page, plus a small Claude Code mod
in each session. Sessions put their asks on the docket through a tool,
the owner works through them on the page, and each session gets its
answers back as one prompt.

All work is tracked in bd (beads), prefix `dk`.

## WHO CAN REACH DOCKET

Docket listens only on localhost and the owner's tailnet, and every
caller that can reach its port is trusted. That a caller who reaches the
port can read or post anything is not a security finding. A change that
makes docket listen anywhere else (another interface, `-listen 0.0.0.0`,
a public address) needs a caller check first.

<!-- workflow:project-setup -->
## BEADS WITH DECISIONS

Start a bead with `script/context <id> --claim`; read an area's decisions before a bead exists with `script/context --area <area>`.
Areas and their directories are in `.beads/workflow-project-areas.json`; every bead and decision carries at least one `area:<area>` label.
After changing a decision, run `script/decisions` and include `docs/decisions.md` in that change.
<!-- /workflow:project-setup -->

## WHERE GO CODE GOES

Before changing Go code under internal/, read `docs/packages.md`: what
each package is for, what it may use, and what to do when something fits
nowhere.

## CHECKS

On each commit, run `script/test --target=<name>` for each language the
commit changes; the Go guards run with `go`. Run the full `script/test`
once before the work lands on main.

`script/test --target=guards` also runs all Go tests again, in three
time zones and with the race detector, which takes minutes. Run it once,
on the finished build before any review, only when the work changes:

- how days, dates or midnights are worked out, a local time zone, or
  times read or written without a zone; calling an existing helper does
  not count
- a goroutine, lock, channel or atomic, or data that goroutines or HTTP
  handlers share
- test setup that tests share: `TestMain`, package-level variables,
  `internal/testsetup`

## LANDING

After landing on main, always run `git push` and `bd dolt push`, without
asking.

Whenever you run `git push`, on any branch, run `bd dolt push` right
after it. Never ask about `bd dolt push` or propose it as a separate
step: this overrides the "only when the human asks" rule in
`.beads/PRIME.md`.
