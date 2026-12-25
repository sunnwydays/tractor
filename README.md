# Finding Friends lab

A tool to play, watch and analyze our house version of Finding Friends (找朋友), a Tractor / Shengji variant with 3 decks and 7–9 players.

Learn the game from short lessons and a round that explains itself, play a match against nine characters with a coach that rates your options, solve positions, watch rounds with every hand and every mind open, and test strategy ideas on thousands of replayed deals. One of the characters is a neural network that taught itself, and it is the strongest player so far.

```
go run ./cmd/ff serve -open
```

This needs Go 1.23+ and nothing else. It opens http://127.0.0.1:8377, which only your own computer can reach.

| Page | What it is for |
|---|---|
| Play | A full match on the house rules against characters with a style each. You choose who sits where. The coach is the strongest bot, the network with time to think. It shows your win chance, rates each option, counts cards and guesses who the friends are, with the clues behind each guess. Switch it off and you see the Playbook's advice for your role instead. After a round it reviews your mistakes and shows what the network would have made of your cards. |
| Learn | For people who have never played: nine short lessons on tricks from real rounds, each with a few questions, and then a whole round step by step. Turn any hand face up, and ask why somebody made a move. The reasons are the bot's own. All rules and the Chinese terms can be looked up at any time. If you want, it also asks you about the chances behind a move. |
| Train | Positions with a clear answer: find the best play or the hidden friend, or decide whether to show your called card or keep it. You and the positions have ratings, as in chess. |
| Watch | Step through a round trick by trick, with the landlord team's win chance over time. Minds shows who suspects whom. What if changes any decision and plays the round out again. |
| Matches | Thousands of whole matches from level 3 to A: who wins, how long it takes, and what a level is worth. House rules can be changed. |
| Town | 200 people who copy whoever does well. See which style takes over, and which ones can break in. |
| Lab | Change how someone plays and see what it is worth on the same deals. Also a strategy league in which everybody plays every hand once, how the network learned, and rule balance. |
| Playbook | All of it in short on four cards to print for a real table, then what the lab found, and strategy ideas with their measured effect at 7, 8 and 9 players. |

**The odds** in the top bar turns on short notes about probability, statistics and game theory, next to the numbers they explain: Bayes' rule at the coach's guesses, confidence intervals in the Lab, the Nash equilibrium in the Town. They stay hidden until you want them.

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
| `go run ./cmd/ff serve` | The app. `-port` changes the port, `-files web` serves the pages from the folder so that edits show at once. |
| `go run ./cmd/ff compare -scope landlord rules:CallLen=3` | Plays the same deals with and without a change and prints the difference in levels per round. `-scope` is `seat`, `landlord`, `friend` or `peasant`. |
| `go run ./cmd/ff tune -time 4m` | Improves the weights by self-play and prints them. |
| `go run ./cmd/ff learn -out DIR` | Teaches the networks by self-play. See [internal/bot/nets/README.txt](internal/bot/nets/README.txt). |
| `go run ./cmd/ff tells` | Fits what gives a hidden friend away. |
| `go run ./cmd/ff habits rules learned` | Lists what strategies do differently. |
| `go run ./cmd/ff match learned` | Plays whole matches with one such player among the tuned rules. |
| `go run ./cmd/ff evolve rules learned greedy` | A town in the terminal. |
| `go run ./cmd/ff puzzles` | Looks for new positions for the Train page. |
| `go run ./cmd/ff lessons` | Writes the Learn page: the lessons, the rules and the words. `-seed` takes another whole round, and `-find 3000000` looks for good ones (about a minute). `-scenes 60000` looks for the tricks that the short lessons show (a few seconds). |
| `go run ./cmd/ff report` | Measures everything on the Lab, Playbook and Town pages. `-only findings` redoes one part, `-h` lists them. |
| `go test ./...` | Runs the Go tests. |

A strategy is written like this:

| Strategy | Who it is |
|---|---|
| `greedy` | The old simple bot |
| `rules` | The tuned bot |
| `rules:Weight=value,...` | The tuned bot with changes. [internal/bot/weights.go](internal/bot/weights.go) describes the weights. |
| `count` | The tuned bot, but it shows a called card only once the landlord's side leads by enough for the number of players. `count50` waits for 50 points instead. |
| `count:Cash=50` | `count` that also cashes lone aces first. These two habits are most of what the network does better. |
| `join40` | The tuned bot, but it shows a called card once the landlord's side wins at least half of 40 possible deals. |
| `search40` | The tuned bot, but it plays its options out on 40 possible deals before every move. |
| `learned` | The network. `learned:call+bury` uses it for some decisions only. |
| `think40` | The network, but it plays its best ideas out on 40 possible deals before every move. |
| `learned@friend` | The network while its card is called, and the tuned bot otherwise. `@landlord` and `@peasant` work too, with any strategy. |
| `told`, `allseeing` | They cheat: they know the friends, or every hand. |

The characters are in [internal/lab/characters.go](internal/lab/characters.go).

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
| `internal/bot/` | The bots: `Greedy`, the weighted `Rules`, `Search`, and `Learned` with its networks |
| `internal/learn/` | Self-play training for the networks |
| `internal/lab/` | Paired experiments, tuning, matches, the town, puzzles and the studies behind the Playbook |
| `internal/tutor/` | Writes the Learn page: a whole round and the short lessons, with captions, reasons, questions and chances, and the rules and words to look up |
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
