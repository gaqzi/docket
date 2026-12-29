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
commit changes. Run the full `script/test` once before the work lands on
main. When the work changes Go code, also run
`nix develop --command go tool bs-guards-go ci ./...` twice: on the
finished build before any review, and after the full `script/test`,
never beside it.

## LANDING

After landing on main, always run `git push` and `bd dolt push`, without
asking.
