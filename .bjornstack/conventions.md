# Conventions

```text
- old-form: encoding/json v1
  packages: ./...
  why: docket's log is its only state and is replayed by v1's rules, and v2 changes what is written and accepted
  trigger: a change of the log's line format that touches every action
  review-by: 2027-06-23
- deviation: write-failure-dropped
  packages: internal/errout, internal/metrics, internal/server, cmd/reports
  why: a failed write to stdout, stderr or an HTTP response is ignored, because there is nobody left to tell and docket must go on as it does today
  trigger: docket gets a log of its own faults
  review-by: 2027-06-23
- deviation: lexer-panic-shows-plain
  packages: internal/richtext/internal/highlight
  why: a panic inside a third-party lexer is recovered and the code is shown plain, because one bad code block must not take the board down
  trigger: chroma promises that its lexers return an error instead
  review-by: 2027-06-23
- deviation: unreadable-folder-skipped
  packages: internal/work
  why: a sessions or work-status folder that cannot be read counts as holding what could be read of it, because the scan promises to skip it
  trigger: a unit goes missing from the page because its folder could not be read
  review-by: 2027-06-23
- deviation: cleanup-failure-dropped
  packages: internal/server, cmd/docket, cmd/reports
  why: a failure to remove a temporary folder, or to kill or wait for a process that may be gone, is ignored, because the work it follows is already done
  trigger: a left-over folder or process is found to cause a fault
  review-by: 2027-06-23

```
