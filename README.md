# docket

Docket is a local server with a web page, plus a small Claude Code mod
in each session. Sessions put their asks on the docket through a tool,
the owner works through them on the page, and each session gets its
answers back as one prompt.

## Run it

Install the toolchain and dependencies once with `script/bootstrap`.
Then:

1. Start docket: `go run ./cmd/docket`. It listens on 127.0.0.1. Use
   `-port N` to change the port (default 4747) and `-log FILE` to change
   the session log (default `$XDG_STATE_HOME/docket/log.jsonl`, else
   `~/.local/state/docket/log.jsonl`). The page is built into the
   server: run
   `cd web && ../node_modules/.bin/elm make src/Main.elm --optimize --output=app.js`
   first if `web/app.js` is missing.
2. Load the mod in a Claude Code session:
   `claude --plugin-dir <repo>/mod`.
3. Open the page at http://127.0.0.1:4747/.

## Checks

`script/test` runs every check: formatting, the Elm compile, `go vet`,
`go test`, `elm-test`, the mod's tests and the browser test. It runs all
of them and exits non-zero if any fails.
