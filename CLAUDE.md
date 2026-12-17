# docket

Docket is a local server with a web page, plus a small Claude Code mod in
each session. Sessions put their asks on the docket through a tool, the
owner works through them on the page, and each session gets its answers
back as one prompt.

All work is tracked in bd (beads), prefix `dk`.

<!-- workflow:project-setup -->
## BEADS WITH DECISIONS

Start a bead with `script/context <id> --claim`; read an area's decisions before a bead exists with `script/context --area <area>`.
Areas and their directories are in `.beads/workflow-project-areas.json`; every bead and decision carries at least one `area:<area>` label.
After changing a decision, run `script/decisions` and include `docs/decisions.md` in that change.
<!-- /workflow:project-setup -->
