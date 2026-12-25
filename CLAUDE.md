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
- The Learn page only plays `web/data/learn.json`. After a change to the rule bot, its weights, the report or `internal/tutor`, run `go run ./cmd/ff lessons` (a test fails otherwise).
- Reasons on the Learn page come from the bot's own score: a sentence states a `claim`, and tests check it over 600 rounds. Never write one that the score doesn't bear out. `web/learn.js` knows no Shengji, so that Guandan can use it.
- The short lessons (`internal/tutor/short.go`) play real rounds from the seeds in `scenes`. If a bot change breaks one, a test or a `must` says so: take another seed from `ff lessons -scenes 60000`, and don't bend the text around a bad example. Read that lesson on the page afterwards, because tests can't tell whether a text makes sense.
- Notes about probability and game theory go through `idea()` in `web/odds.js`. They are hidden until somebody turns on The odds, so keep them out of the normal texts, and let them say only what the numbers next to them bear out.
- Compare strategies on the same deals (`ff compare`), and rotate seats when ranking several. Random seats once ranked them wrongly by pure noise.
- Look: a dark card room with a deep green table, crisp cards and small gold and red accents.

## Gotchas
- `go run ./cmd/ff serve -files web` shows page edits without a rebuild.
- In one shell, run Node before `go build`: the first Node process after a build hangs on exit.
- All pages share `web/style.css`, and short class names (`.go`, `.track`) occur on several of them. Start a rule for one page with that page's class, as in `.learn .go`.
- The app listens on 127.0.0.1 only, so a phone can't open it.
