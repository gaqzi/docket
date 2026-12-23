# Conventions

```text
- old-form: encoding/json v1
  packages: ./...
  why: docket's log is its only state and is replayed by v1's rules, and v2 changes what is written and accepted
  trigger: a change of the log's line format that touches every action
  review-by: 2027-06-23

```
