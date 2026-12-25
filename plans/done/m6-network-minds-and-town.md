# Milestone 6: a self-taught player, open minds, a town and training (done 2026-12-25)

Sunny's brief: go wild with the app, decide what would make it cooler, more fun or more insightful, and build it.

## What was built
- **A bot that taught itself** (`internal/bot/learned.go`, `internal/learn`): small networks choose among the moves the tuned rules suggest. For a decision met in play, training tries the options, plays each one out on the same cards and learns which end better. No libraries, about 40 minutes on this PC. In the app it is Ana the Professor.
- **The same network with time to think** (`NewThinker` in `internal/bot/search.go`, `think160` on the command line): it plays its six best ideas out on possible deals before it moves. This is the coach now, and the toughest opponent.
- **What the network knows, in two rules** (`internal/bot/join.go`, the `Cash` weight): show a called card once the landlord's side is winning, and cash lone aces first. `count:Cash=50` is the tuned bot with both. In the app it is Sun the Student.
- **Nine characters** (`internal/lab/characters.go`) with a style each, as opponents on the Play page and as strategies everywhere else.
- **Reading people**: the engine counts nine public clues per player. Their weights are fitted on simulated rounds (`ff tells`) and give every bot, the coach and the pages the chance that somebody is a hidden friend, with the reasons.
- **Play**: choose who sits where, role seals, chances and clues on every player, a scale with the landlord side's lead while your card is called, calls for a single later copy such as "2nd A♠" alone, and after each round the same cards played by the network, with a running average.
- **Train**: positions from simulated rounds with a clear answer, with ratings: best plays, hidden friends, and whether to show a called card or keep it.
- **Watch**: Minds shows who suspects whom at every step. What if changes any decision and plays the round out again, over the old line.
- **Matches**: thousands of whole matches with editable house rules.
- **Town**: 200 people copy whoever does well. Below it, a table of who gets in where.
- **Lab** compares any two styles at a table of any third one. The league gives everybody every hand once, as in duplicate bridge.
- **Playbook** opens with four cards to print for a real table, one per role, where each line leads to its evidence. Below them is what all this found.

## What came out
All numbers are from `web/data/report.json`, on deals never used for tuning or training. Levels are levels per round.

**The network and what it is made of**
- It is the strongest style so far: +0.20 for one seat among the tuned rules, and 37% of whole matches among seven characters, where an equal share is 14%. With 8 and 9 players, for which the rules were never tuned, it gains even more: +0.34 and +0.26.
- It is the best answer at all eight tables of another style, and nobody gains at a table full of networks. In the town it takes over within about ten days.
- It disagrees with the tuned rules 3.5 times a round. Playing both ways out each time gives every disagreement a price, and the prices add up to exactly what it gains. **79% of that is one question: show the called card now, or keep it?** Cashing lone aces is 6%, its calls 4%. The 2.7 other cards a round that it picks differently add 12% together. Its burying and declaring cost a little.
- In a league of seven strategies where everybody plays every hand once, each step up shows: simple −0.15, hand-set rules −0.13, tuned rules −0.06, tuned rules with the two habits below +0.02, tuned rules that play 40 deals out +0.05, network +0.11, network that plays 40 deals out +0.16, all ± 0.02.
- Time to think helps both. Playing ideas out on 160 possible deals before every move is worth +0.24 to the tuned rules and another +0.08 to the network. The network's instinct is about as good as the rules with 40 deals a move.

**Two habits to copy.** Added to the tuned rules they get 71% of the network's gain with 7 players, 91% with 8 and 84% with 9.
- *Join whoever is winning.* Showing a called card pays once the landlord's side leads by about 40 points with 7 players and 20 with 9. With 8, where the landlord has three friends, it only mustn't be behind. Leave out your own points, and count those on the table for whoever is winning the trick. The worth of showing grows almost in a straight line with the lead, whatever the trick.
- That is worth +0.25 in every round with a called card, as much as playing the round out 40 times before each decision. The network gets +0.31. It shows the card 1% of the time when the landlord's side is 60 points behind and 89% when it is 120 ahead; the tuned rules 23 to 35%, whatever the score.
- It hurts the landlord. If every friend does it, landlords win 47% of the rounds instead of 56%, and it still pays for each of them (+0.10).
- *Cash lone aces first.* An ace takes its trick 98% of the time while nobody has led its suit, 45% after one lead of the suit and 19% after two. For the landlord, leading it first is worth +0.07 each time, or +0.08 a round (wins 59% instead of 56%). It doesn't pay with two of the same ace, in the called suit, or for friends and peasants.

**The rest**
- As landlord the network is worth +0.19 to its side.
- Its favourite call is the 1st ace and the 2nd king. Everybody with a king then helps, though few become a friend. That is worth +0.07 while holders take the call for granted and nothing once they know the odds.
- It buries 7.4 points where the rules bury 2.2, and can afford to: it keeps more trumps for the end, and its side wins the last trick 60% of the time instead of 43%. Its bury alone gains the rules nothing. The parts of a strategy only work together.
- One copy in hand and one hidden makes you the friend about half the time; with two hidden, about a third.
- Showing the called card at once makes you the friend 78% of the time instead of 51%. It is worth +0.10 to you and costs the team 0.18. Hiding costs you 0.28.
- Going solo costs almost two levels with ordinary hands and breaks even only from about 19 trumps, one landlord hand in 300.
- Saving top trumps for the last trick makes no difference (−0.004 ± 0.006). Calling at least one 1st copy does (+0.23).
- Perfect memory (+0.01) and even knowing the friends (+0.00) are worth little to the tuned rules. Seeing every hand and trying every move is worth +0.85.
- 8 players are four against four, and landlords win 70% of the rounds. Calling two different cards and showing a called card matter more there. Points in the kitty hardly cost anything, solos on very strong trumps are no longer a mistake with 9, and playing for the landlord as soon as your card is called becomes one (−0.05 and −0.04).

## Learned along the way
- To learn from a black box, let it and the simple bot meet the same decisions and play both answers out. In under a minute that says where the edge sits. Comparing habits had pointed at the calls and the bury, which hardly matter.
- Two samples on the same seeds are one sample. The first test of the thinking network (+0.08 on 4,000 deals, +0.13 on 1,500 of the same ones) sat on a stretch where the plain network was unlucky; the next 2,000 deals said 0.00. So `ff report` now measures each depth against the same player without thinking, on more deals of its own. Blocks of 1,000 neighbouring seeds spread as chance says, so the intervals themselves are sound.
- A league with random seats is noisy. It once ranked the tuned rules below the hand-set ones, which lose to them at every single table. Rotating the seats fixed that.
- Idle cores can mean garbage collection. Simulations used only about half the processor, because Go kept clearing a tiny heap. Letting it grow and reusing the bots' working memory made rounds more than twice as fast. That is what makes a coach that plays 400 deals out per move feel instant.

## Not settled
- Everything is measured among bots, not people.
- The rules are tuned for 7 players only.
- The network only chooses among moves the tuned rules suggest, so it can't find ideas they never list.
