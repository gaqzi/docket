# Conventions

```text
- old-form: encoding/json v1
  packages: ./...
  why: docket's log is its only state and is replayed by v1's rules, and v2 changes what is written and accepted
  trigger: a change of the log's line format that touches every action
  review-by: 2027-06-23
- deviation: write-failure-dropped
  packages: internal/metrics
  why: a failed write to stdout, stderr or an HTTP response is ignored, because there is nobody left to tell and docket must go on as it does today
  trigger: docket gets a log of its own faults
  review-by: 2027-06-23

```
