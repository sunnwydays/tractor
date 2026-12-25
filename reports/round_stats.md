# Round statistics

- Rounds per player count and bot: 10,000
- Seed: 1
- Regenerate: `python -m stats.round_report --rounds 10000 --seed 1 --players 7 8 9 --bots random greedy --out reports/round_stats.md`
- Bots: random, greedy
- Each round comes from a match of up to 20 rounds with fresh bots, so levels and trump ranks vary.
- Everything below the Run time line is independent of the worker count.
- Run time: 110s

Config defaults (same for every player count unless the player table says otherwise):

- Start level 3, must-defend levels [10, 11, 14], J penalty True, win by defending A.
- Permanent trump ranks [2]; nobody declares -> redeal.
- Solo allowed True (x2 on a win); alive-call landlord copy: ignore; split triple to follow a pair: False.
- Kitty multiplier: single x2, pair x4, triple x4, tractor x4.
- Score table (peasant points -> result): [(0, 'landlord', 3), (5, 'landlord', 2), (60, 'landlord', 1), (120, 'peasants', 0), (180, 'peasants', 1), (240, 'peasants', 2), (300, 'peasants', 3)].

## 7 players (22 cards each, kitty 8, 2 friends)

Rounds: random 10,000, greedy 10,000

### Tricks and points

Each hand has 22 cards, so a round has at most 22 tricks; a pair, tractor or throw lead uses several cards per trick and shortens the round. The decks hold 300 points.

|  | random | greedy |
|---|---|---|
| tricks mean | 20.09 | 16.85 |
| tricks min | 13 | 10 |
| tricks max | 22 | 22 |
| failed throws per round | 6.769 | 0.000 |
| rounds with a failed throw | 100.0% | 0.0% |

Peasant points: from tricks alone, and the total after the kitty multiplier.

|  | random | greedy |
|---|---|---|
| trick points mean | 159.6 | 136.4 |
| trick points p5 | 80.0 | 50.0 |
| trick points p25 | 125.0 | 100.0 |
| trick points p50 | 160.0 | 135.0 |
| trick points p75 | 195.0 | 175.0 |
| trick points p95 | 240.0 | 220.0 |
| total mean | 177.3 | 136.4 |
| total p5 | 85.0 | 50.0 |
| total p25 | 135.0 | 100.0 |
| total p50 | 175.0 | 135.0 |
| total p75 | 220.0 | 175.0 |
| total p95 | 270.0 | 220.0 |

### Kitty

Buried = face value of the kitty the landlord buried. Won = what the peasants get from it (buried x multiplier, 0 if the landlord team takes the last trick). x2 / x4 = the peasants took the last trick with a single / a pair or bigger.

|  | random | greedy |
|---|---|---|
| buried points mean | 14.8 | 0.1 |
| won by peasants mean | 17.7 | 0.1 |
| x2 fires | 54.6% | 47.4% |
| x4 fires | 2.4% | 1.4% |

### Result

Score-table rows by peasant total; `gain` is the base levels before any solo bonus.

|  | random | greedy |
|---|---|---|
| 0+ pts: landlord win, gain 3 | 0.0% | 0.5% |
| 5+ pts: landlord win, gain 2 | 1.2% | 6.2% |
| 60+ pts: landlord win, gain 1 | 14.6% | 29.8% |
| 120+ pts: peasants win, gain 0 | 34.5% | 40.7% |
| 180+ pts: peasants win, gain 1 | 34.5% | 20.5% |
| 240+ pts: peasants win, gain 2 | 13.9% | 2.3% |
| 300+ pts: peasants win, gain 3 | 1.4% | 0.0% |
| **landlord team wins** | 15.8% | 36.4% |

### Friends

Reveal = the trick number in which the slot's card was played (wasted slots, where the landlord played the card, are left out). Solo rounds have no slots and are left out of everything except the mode table and team sizes.

|  | random | greedy |
|---|---|---|
| slot 1 reveal mean / median | 7.6 / 7.0 | 1.6 / 1.0 |
| slot 2 reveal mean / median | 9.7 / 9.0 | 3.1 / 3.0 |
| all slots reveal mean | 8.6 | 2.4 |
| all slots reveal p5 | 1.0 | 1.0 |
| all slots reveal p25 | 4.0 | 1.0 |
| all slots reveal p50 | 8.0 | 2.0 |
| all slots reveal p75 | 13.0 | 3.0 |
| all slots reveal p95 | 19.0 | 6.0 |

|  | random | greedy |
|---|---|---|
| slot 1 never filled | 0.4% | 0.0% |
| slot 2 never filled | 2.7% | 0.0% |
| any slot never filled (per round) | 3.1% | 0.0% |
| slots never filled (per slot) | 1.6% | 0.0% |
| any slot wasted (landlord played it) | 0.0% | 0.0% |
| slots wasted (per slot) | 0.0% | 0.0% |
| one player fills two slots | 13.4% | 18.2% |

**Team size** (landlord + distinct friends)

|  | random | greedy |
|---|---|---|
| 1 players | 2.8% | 0.0% |
| 2 players | 15.9% | 18.2% |
| 3 players | 81.4% | 81.8% |

**Call mode** (dead = every call is dead, alive = every call alive, mixed = both)

|  | random | greedy |
|---|---|---|
| dead: share of rounds | 11.4% | 47.6% |
| dead: landlord win | 16.1% | 25.6% |
| alive: share of rounds | 79.7% | 52.3% |
| alive: landlord win | 16.3% | 46.3% |
| mixed: share of rounds | 6.3% | 0.0% |
| mixed: landlord win | 15.2% | 25.0% |
| solo: share of rounds | 2.6% | 0.0% |
| solo: landlord win | 0.4% | - |

### Declaring

|  | random | greedy |
|---|---|---|
| 无主 (joker declaration) | 24.1% | 11.3% |
| contested (2+ players declared) | 39.2% | 27.2% |
| reinforced (same player, same card, more copies) | 15.0% | 14.7% |
| declarations per round | 1.59 | 1.44 |
| redealt (nobody declared) | 1.8% | 1.7% |
| redeals per round | 0.019 | 0.017 |

### Landlord after the kitty swap

Off-suit lengths of the landlord's hand after burying. This depends on each table's bury policy (RandomBot buries at random), so the greedy column is the meaningful one.

|  | random | greedy |
|---|---|---|
| P(void in at least one off suit) | 2.4% | 24.0% |
| P(<= 2 cards in at least one off suit) | 46.1% | 93.4% |
| mean shortest off-suit length | 2.58 | 1.17 |

## 8 players (19 cards each, kitty 10, 3 friends)

Rounds: random 10,000, greedy 10,000

### Tricks and points

Each hand has 19 cards, so a round has at most 19 tricks; a pair, tractor or throw lead uses several cards per trick and shortens the round. The decks hold 300 points.

|  | random | greedy |
|---|---|---|
| tricks mean | 17.56 | 14.83 |
| tricks min | 11 | 9 |
| tricks max | 19 | 19 |
| failed throws per round | 5.762 | 0.000 |
| rounds with a failed throw | 99.9% | 0.0% |

Peasant points: from tricks alone, and the total after the kitty multiplier.

|  | random | greedy |
|---|---|---|
| trick points mean | 145.8 | 110.0 |
| trick points p5 | 65.0 | 30.0 |
| trick points p25 | 110.0 | 75.0 |
| trick points p50 | 145.0 | 110.0 |
| trick points p75 | 180.0 | 145.0 |
| trick points p95 | 230.0 | 200.0 |
| total mean | 165.9 | 110.6 |
| total p5 | 70.0 | 30.0 |
| total p25 | 120.0 | 75.0 |
| total p50 | 165.0 | 110.0 |
| total p75 | 210.0 | 145.0 |
| total p95 | 270.0 | 200.0 |

### Kitty

Buried = face value of the kitty the landlord buried. Won = what the peasants get from it (buried x multiplier, 0 if the landlord team takes the last trick). x2 / x4 = the peasants took the last trick with a single / a pair or bigger.

|  | random | greedy |
|---|---|---|
| buried points mean | 18.4 | 1.2 |
| won by peasants mean | 20.2 | 0.5 |
| x2 fires | 50.2% | 38.3% |
| x4 fires | 2.3% | 1.5% |

### Result

Score-table rows by peasant total; `gain` is the base levels before any solo bonus.

|  | random | greedy |
|---|---|---|
| 0+ pts: landlord win, gain 3 | 0.0% | 1.7% |
| 5+ pts: landlord win, gain 2 | 3.2% | 14.2% |
| 60+ pts: landlord win, gain 1 | 19.8% | 40.0% |
| 120+ pts: peasants win, gain 0 | 34.5% | 33.4% |
| 180+ pts: peasants win, gain 1 | 29.2% | 10.1% |
| 240+ pts: peasants win, gain 2 | 11.9% | 0.6% |
| 300+ pts: peasants win, gain 3 | 1.5% | 0.0% |
| **landlord team wins** | 23.0% | 55.9% |

### Friends

Reveal = the trick number in which the slot's card was played (wasted slots, where the landlord played the card, are left out). Solo rounds have no slots and are left out of everything except the mode table and team sizes.

|  | random | greedy |
|---|---|---|
| slot 1 reveal mean / median | 6.6 / 6.0 | 2.1 / 2.0 |
| slot 2 reveal mean / median | 8.7 / 8.0 | 3.6 / 3.0 |
| slot 3 reveal mean / median | 9.3 / 9.0 | 5.8 / 5.0 |
| all slots reveal mean | 8.2 | 3.8 |
| all slots reveal p5 | 1.0 | 1.0 |
| all slots reveal p25 | 4.0 | 2.0 |
| all slots reveal p50 | 8.0 | 3.0 |
| all slots reveal p75 | 12.0 | 5.0 |
| all slots reveal p95 | 17.0 | 10.0 |

|  | random | greedy |
|---|---|---|
| slot 1 never filled | 0.4% | 0.0% |
| slot 2 never filled | 2.8% | 0.0% |
| slot 3 never filled | 8.2% | 0.0% |
| any slot never filled (per round) | 10.2% | 0.0% |
| slots never filled (per slot) | 3.8% | 0.0% |
| any slot wasted (landlord played it) | 0.0% | 0.0% |
| slots wasted (per slot) | 0.0% | 0.0% |
| one player fills two slots | 31.9% | 37.8% |

**Team size** (landlord + distinct friends)

|  | random | greedy |
|---|---|---|
| 1 players | 1.3% | 0.0% |
| 2 players | 3.4% | 1.7% |
| 3 players | 37.0% | 36.1% |
| 4 players | 58.4% | 62.2% |

**Call mode** (dead = every call is dead, alive = every call alive, mixed = both)

|  | random | greedy |
|---|---|---|
| dead: share of rounds | 9.3% | 94.3% |
| dead: landlord win | 26.6% | 56.9% |
| alive: share of rounds | 70.3% | 0.0% |
| alive: landlord win | 22.5% | - |
| mixed: share of rounds | 19.3% | 5.7% |
| mixed: landlord win | 24.5% | 38.1% |
| solo: share of rounds | 1.2% | 0.0% |
| solo: landlord win | 0.0% | - |

### Declaring

|  | random | greedy |
|---|---|---|
| 无主 (joker declaration) | 20.5% | 10.8% |
| contested (2+ players declared) | 33.9% | 24.1% |
| reinforced (same player, same card, more copies) | 12.8% | 11.3% |
| declarations per round | 1.50 | 1.38 |
| redealt (nobody declared) | 4.9% | 4.7% |
| redeals per round | 0.052 | 0.050 |

### Landlord after the kitty swap

Off-suit lengths of the landlord's hand after burying. This depends on each table's bury policy (RandomBot buries at random), so the greedy column is the meaningful one.

|  | random | greedy |
|---|---|---|
| P(void in at least one off suit) | 5.2% | 43.2% |
| P(<= 2 cards in at least one off suit) | 66.4% | 99.1% |
| mean shortest off-suit length | 2.07 | 0.72 |

## 9 players (17 cards each, kitty 9, 3 friends)

Rounds: random 10,000, greedy 10,000

### Tricks and points

Each hand has 17 cards, so a round has at most 17 tricks; a pair, tractor or throw lead uses several cards per trick and shortens the round. The decks hold 300 points.

|  | random | greedy |
|---|---|---|
| tricks mean | 15.86 | 13.65 |
| tricks min | 10 | 8 |
| tricks max | 17 | 17 |
| failed throws per round | 5.055 | 0.000 |
| rounds with a failed throw | 99.7% | 0.0% |

Peasant points: from tricks alone, and the total after the kitty multiplier.

|  | random | greedy |
|---|---|---|
| trick points mean | 158.4 | 119.4 |
| trick points p5 | 75.0 | 35.0 |
| trick points p25 | 125.0 | 85.0 |
| trick points p50 | 160.0 | 120.0 |
| trick points p75 | 195.0 | 155.0 |
| trick points p95 | 240.0 | 205.0 |
| total mean | 178.4 | 120.3 |
| total p5 | 80.0 | 35.0 |
| total p25 | 135.0 | 85.0 |
| total p50 | 180.0 | 120.0 |
| total p75 | 220.0 | 155.0 |
| total p95 | 275.0 | 205.0 |

### Kitty

Buried = face value of the kitty the landlord buried. Won = what the peasants get from it (buried x multiplier, 0 if the landlord team takes the last trick). x2 / x4 = the peasants took the last trick with a single / a pair or bigger.

|  | random | greedy |
|---|---|---|
| buried points mean | 16.6 | 1.5 |
| won by peasants mean | 20.0 | 0.9 |
| x2 fires | 56.2% | 45.0% |
| x4 fires | 2.2% | 1.7% |

### Result

Score-table rows by peasant total; `gain` is the base levels before any solo bonus.

|  | random | greedy |
|---|---|---|
| 0+ pts: landlord win, gain 3 | 0.0% | 1.5% |
| 5+ pts: landlord win, gain 2 | 1.8% | 10.6% |
| 60+ pts: landlord win, gain 1 | 15.0% | 35.7% |
| 120+ pts: peasants win, gain 0 | 32.3% | 37.8% |
| 180+ pts: peasants win, gain 1 | 33.8% | 13.4% |
| 240+ pts: peasants win, gain 2 | 15.1% | 1.0% |
| 300+ pts: peasants win, gain 3 | 2.0% | 0.0% |
| **landlord team wins** | 16.8% | 47.9% |

### Friends

Reveal = the trick number in which the slot's card was played (wasted slots, where the landlord played the card, are left out). Solo rounds have no slots and are left out of everything except the mode table and team sizes.

|  | random | greedy |
|---|---|---|
| slot 1 reveal mean / median | 6.0 / 5.0 | 2.0 / 2.0 |
| slot 2 reveal mean / median | 7.8 / 8.0 | 3.6 / 3.0 |
| slot 3 reveal mean / median | 8.4 / 8.0 | 5.7 / 5.0 |
| all slots reveal mean | 7.4 | 3.8 |
| all slots reveal p5 | 1.0 | 1.0 |
| all slots reveal p25 | 3.0 | 2.0 |
| all slots reveal p50 | 7.0 | 3.0 |
| all slots reveal p75 | 11.0 | 5.0 |
| all slots reveal p95 | 15.0 | 10.0 |

|  | random | greedy |
|---|---|---|
| slot 1 never filled | 0.2% | 0.0% |
| slot 2 never filled | 2.5% | 0.0% |
| slot 3 never filled | 7.4% | 0.0% |
| any slot never filled (per round) | 8.9% | 0.0% |
| slots never filled (per slot) | 3.4% | 0.0% |
| any slot wasted (landlord played it) | 0.0% | 0.0% |
| slots wasted (per slot) | 0.0% | 0.0% |
| one player fills two slots | 27.4% | 33.4% |

**Team size** (landlord + distinct friends)

|  | random | greedy |
|---|---|---|
| 1 players | 1.0% | 0.0% |
| 2 players | 2.9% | 1.1% |
| 3 players | 32.2% | 32.3% |
| 4 players | 63.9% | 66.6% |

**Call mode** (dead = every call is dead, alive = every call alive, mixed = both)

|  | random | greedy |
|---|---|---|
| dead: share of rounds | 9.8% | 95.3% |
| dead: landlord win | 14.5% | 48.5% |
| alive: share of rounds | 72.2% | 0.0% |
| alive: landlord win | 16.7% | - |
| mixed: share of rounds | 17.1% | 4.7% |
| mixed: landlord win | 19.2% | 34.8% |
| solo: share of rounds | 0.9% | 0.0% |
| solo: landlord win | 0.0% | - |

### Declaring

|  | random | greedy |
|---|---|---|
| 无主 (joker declaration) | 19.9% | 11.2% |
| contested (2+ players declared) | 34.5% | 22.6% |
| reinforced (same player, same card, more copies) | 11.3% | 9.7% |
| declarations per round | 1.49 | 1.34 |
| redealt (nobody declared) | 9.6% | 10.2% |
| redeals per round | 0.105 | 0.115 |

### Landlord after the kitty swap

Off-suit lengths of the landlord's hand after burying. This depends on each table's bury policy (RandomBot buries at random), so the greedy column is the meaningful one.

|  | random | greedy |
|---|---|---|
| P(void in at least one off suit) | 7.8% | 51.5% |
| P(<= 2 cards in at least one off suit) | 78.9% | 99.6% |
| mean shortest off-suit length | 1.77 | 0.58 |

