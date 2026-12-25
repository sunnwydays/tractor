# Milestones 3–5 on Go: play with a coach, strategy lab, strong bots

Replaces the Python/FastAPI tech notes in `project-brief.md` for everything from here on. The Python engine stays as the reference that the Go engine is tested against.

## Decided with Sunny (2026-12-24)
- **Go core + local web UI**: one binary, standard library only, static files embedded, plain JS/HTML/CSS with no build step.
- **Play with a coach** is the main play mode: a normal game, plus an optional panel that rates your options, estimates win chance, counts cards and reviews mistakes after the round.
- **Look: modern card room.** Dark, deep green table, crisp cards, small gold or red accents. Lab pages share the style.
- **Alive calls:** the landlord's own copy doesn't count.
- Goal: find the best strategy, measure how different strategies perform, and tweak the simulation along the way.

## Done
- `internal/game`: cards, trump order, play rules, round state, scoring.
- `tools/export_traces.py` + `TestParity`: replays Python rounds in Go and compares every legality verdict, trick and score.
- Step 1 (`internal/bot`): `View`, hidden-hand sampler, `Greedy` port, weighted `Rules` bot, `Search` bot.
- Step 2 (`internal/lab`, `cmd/ff`): paired experiments, league, weight tuning, 17 measured ideas, rule balance.
- Step 3 (`internal/server`, `web`): Play with coach and review, Watch, Lab, Playbook.

What came out differently from the plan:
- The win-chance timeline is judged from the landlord's seat, since with all hands visible the outcome is nearly fixed.
- Only the 7-player table was tuned. 8 and 9 players use the same weights.
- Not measured: which rank to call beyond "aces and kings", when exactly to go solo, and saving trumps for the last trick on its own.
- The first tuning gains came from the calls: two different cards, alive, in the shortest suit. Later passes gave under 0.02 levels and partly failed on fresh seeds, so tuning stopped there.
- Building the bots exposed a rule bug in both engines: a throw of a tractor plus a triple could leave a follower with no legal play.

## Step 1: bots (`internal/bot`)
- Add a `View` (state + seat, unexported state field) so a bot can't read hidden cards. Test it: reshuffling hidden cards must not change a bot's move.
- One rule-based bot driven by a struct of named weights, so a "strategy" is just a set of numbers:
  - Declare: threshold on projected trump strength.
  - Bury: score plans that void 0–3 off suits; how willing it is to bury points.
  - Call: rank, own length in the suit, dead vs alive, same card twice, solo threshold.
  - Play: chance my team ends up with the trick × points, minus the value of the cards spent; bonuses for creating a void, drawing trump, fishing for friends, revealing.
  - Team beliefs: hard facts (void in the called suit means not that friend) plus evidence from who feeds or beats the landlord's side.
- Build candidate moves directly instead of listing every legal move.
- Search bot: deal the hidden cards at random in ways that fit what the player knows, play each candidate out with the rule-based bot, pick the best average. The coach uses the same search.

## Step 2: lab (`internal/lab`, `cmd/ff`)
- Experiments replay the same deals with one thing changed and report the paired difference with a 95% interval.
- League: random seat mixes of named strategies, scored by levels gained per round.
- Tune the weights by self-play. Confirm on fresh seeds, never the ones used for tuning.
- Questions: void a suit or not; bury points or not; dead vs alive; which card and suit to call; when a friend should reveal; draw trump early or cash winners; when to declare; when to go solo; risky throws (a failed throw only costs a forced small lead); reading who the friend is; saving big trumps for the last trick.
- Rule balance: which point threshold makes 7, 8 and 9 players a fair 50/50; what the kitty multipliers do.

## Step 3: app (`internal/server`, `web`, `ff serve`)
- **Play:** deal animation with declaring, bury, friend calls, tricks, scoring, match levels; coach panel, card counter, friend-suspicion panel, round review.
- **Watch:** all hands visible, step trick by trick, win-chance timeline.
- **Lab:** league, experiment results, run your own experiment live.
- **Playbook:** the principles, each with its measured effect.

## Done when
- You can play a full match against the bots in the browser with the coach on.
- The playbook lists principles with measured effects, and the best strategy beats the old `GreedyBot` port on fresh seeds with an interval that excludes zero.

## Notes
- Nobody willing to declare means endless redeals, so study the declare threshold separately from the other weights.
- `reports/round_stats.md` was generated under the old alive-call default (`waste`) and says so in its header. Regenerating it takes about 3.5 minutes.
