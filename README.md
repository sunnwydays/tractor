# Finding Friends lab

A tool to play, watch and analyze our house version of Finding Friends (找朋友), a Tractor / Shengji variant with 3 decks and 7–9 players.

Play a match against bots with a coach that rates your options, watch rounds with every hand open, and test strategy ideas on thousands of replayed deals.

```
go run ./cmd/ff serve -open
```

This needs Go 1.23+ and nothing else. It opens http://127.0.0.1:8377, which only your own computer can reach.

| Page | What it is for |
|---|---|
| Play | A full match on the house rules. The coach shows your win chance, rates each option, counts cards and guesses who the friends are. After a round it reviews your mistakes. |
| Watch | Step through a round trick by trick, with the landlord team's win chance over time. |
| Lab | Change how someone plays and see what it is worth on the same deals. Also the strategy league and rule balance. |
| Playbook | Strategy ideas, each with its measured effect. |

- Rules: [game_rules.md](game_rules.md)
- Goals and roadmap: [plans/project-brief.md](plans/project-brief.md)
- What each milestone built: [plans/done/](plans/done/)

## Python reference engine

The original engine, which the Go one is tested against. Python 3.10+. The only dependency is pytest.

```
pip install pytest
```

| Command | What it does |
|---|---|
| `python -m pytest -q` | Runs the tests (about 50 s). |
| `python -m stats.report` | Deal statistics → [reports/deal_stats.md](reports/deal_stats.md) |
| `python -m stats.round_report` | Round statistics from simulated games → [reports/round_stats.md](reports/round_stats.md) |

Both reports overwrite the committed file unless you pass `--out`.

**Deal stats** answer questions about the deal alone: how often a player holds a tractor, a triple or a joker pair, how often they are void or short in a suit, how many points sit in the kitty, and how friend calls land. Flags: `--deals`, `--seed`, `--trump-rank`, `--trump-suit S|H|C|D|none`, `--players`, `--out`.

**Round stats** play whole rounds with bots and report tricks per round, peasant points, kitty multipliers, level changes, the landlord team's win rate, when friends are revealed, dead vs alive calls, and how often 无主 is declared. Flags: `--rounds` (default 10000), `--seed`, `--players 7 8 9`, `--bots random greedy`, `--workers`, `--out`. The full default run takes about 3.5 minutes on all cores; `--rounds 1000` is a quick look.

## Go commands

| Command | What it does |
|---|---|
| `go run ./cmd/ff serve` | The app. `-port` changes the port. |
| `go run ./cmd/ff compare -scope landlord rules:CallLen=3` | Plays the same deals with and without a change and prints the difference in levels per round. `-scope` is `seat`, `landlord`, `friend` or `peasant`. |
| `go run ./cmd/ff tune -time 4m` | Improves the weights by self-play and prints them. |
| `go run ./cmd/ff report` | Measures everything on the Lab and Playbook pages. `-only findings` (or `versus`, `league`, `balance`) redoes one part. |
| `go test ./...` | Runs the Go tests. |

Strategies are written as `greedy` (the old simple bot), `rules` (the tuned bot), `rules:Weight=value,...` (the tuned bot with changes) or `search40` (deals 40 possible worlds per move and plays them out). The weights are described in [internal/bot/weights.go](internal/bot/weights.go).

"Levels per round" is the levels a side gains, or minus the levels the other side gains. A peasant win without levels counts as half a level, because they take over the deal.

The tests replay rounds exported from the Python engine and compare every legality verdict, trick and score. For a bigger check, export more rounds and point the test at them with an absolute path:

```
python tools/export_traces.py --rounds 1500 --start 1000 --out traces.jsonl.gz
FFL_TRACES=/absolute/path/traces.jsonl.gz go test ./internal/game -run TestParity -v
```

## Play a round in Python

```python
from engine.config import GameConfig
from engine.runner import play_round
from bots.greedy_bot import GreedyBot

cfg = GameConfig.for_players(7)
final = play_round(cfg, [GreedyBot(seed=i) for i in range(7)], seed=42)

print(final.result)     # points, winner, new levels
print(final.tricks[0])  # every trick is recorded
```

`play_match` in `engine/runner.py` plays several rounds in a row and carries the levels and the next declaring team.

## Trying a house-rule variant

Every rule that varies between groups is an option on `GameConfig`, including the open questions marked `[?]` in the rules:

```python
cfg = GameConfig.for_players(7, alive_landlord_copy="waste", j_penalty=False)
```

The report commands always use the defaults. To compare variants, call `stats.rounds.simulate(config, bot_factory, rounds, seed)` and `stats.rounds.aggregate(rows)` yourself.

## Layout

| Folder | Contents |
|---|---|
| `internal/game/` | The Go engine, what each player may know, and random deals that fit it |
| `internal/bot/` | The bots: `Greedy`, the weighted `Rules`, and `Search` |
| `internal/lab/` | Paired experiments, tuning, the league and the playbook's ideas |
| `internal/server/`, `web/` | The app |
| `cmd/ff/` | The command line |
| `tools/` | Trace exporter for the Go tests |
| `engine/` | Cards, config, dealing, hand analysis, play rules, scoring, round state, player view, runner |
| `bots/` | `RandomBot` and `GreedyBot`. A bot is anything with `choose(view, legal_actions) -> action` |
| `stats/` | Deal stats (exact + Monte Carlo) and round stats |
| `reports/` | Generated reports |
| `tests/` | pytest suite |
| `plans/` | Project brief and done notes |

The engine is pure functions over an immutable round state: `new_round`, `legal_actions(state)`, `is_legal(state, action)`, `apply(state, action)`. Each player only sees a `PlayerView`, so bots, and later humans and the UI, share one interface.
