# Finding Friends lab

Rules: `game_rules.md` (lines marked `[?]` are open, don't treat them as settled). Pages, commands and layout: `README.md`. Findings and lessons per milestone: `plans/done/`.

## Checks before a commit
- `go vet ./...` and `go test ./...`
- `py -3.10 -m pytest -q` (about 50 s) after changes to `engine/`, `bots/`, `stats/` or the rules
- After changes in `web/`: open the affected pages and look at the browser console. No page may scroll sideways at 390 or 360 px.

## Keep it this way
- The Go engine (`internal/game`) and the Python one (`engine/`) must agree. The parity test replays Python rounds in Go, so a rule change goes into both, and into `game_rules.md`.
- Bots decide from a `game.View` only, never from the full state. `told` and `allseeing` are the deliberate exceptions.
- Go standard library only. Plain JS and CSS, no build step, no packages.
- Numbers on the pages are measured. After changing a bot, redo the parts it affects with `ff report -only <part>`; don't edit the results by hand.
- Compare strategies on the same deals (`ff compare`), and rotate seats when ranking several. Random seats once ranked them wrongly by pure noise.
- Look: a dark card room with a deep green table, crisp cards and small gold and red accents.

## Gotchas
- `go run ./cmd/ff serve -files web` shows page edits without a rebuild.
- In one shell, run Node before `go build`: the first Node process after a build hangs on exit.
- The app listens on 127.0.0.1 only, so a phone can't open it.
