"""Export rounds played by the Python reference engine, for the Go parity test.

    python tools/export_traces.py --rounds 60 --out internal/game/testdata/traces.jsonl.gz

One JSON object per line: the setup, every action with some legal and illegal
probes, and what the state should be. TestParity in internal/game replays them.
"""

from __future__ import annotations

import argparse
import gzip
import json
import os
import random
import sys
from concurrent.futures import ProcessPoolExecutor
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from bots.greedy_bot import GreedyBot  # noqa: E402
from bots.random_bot import RandomBot  # noqa: E402
from engine.config import GameConfig  # noqa: E402
from engine.state import (  # noqa: E402
    BuryCard, CallFriends, Declare, FriendCall, GoSolo, Pass, Phase, Play,
    apply, is_legal, legal_actions, new_round,
)  # fmt: skip
from engine.view import make_view  # noqa: E402

PROBES = 5


def encode(a):
    if isinstance(a, Pass):
        return ["pass"]
    if isinstance(a, Declare):
        return ["declare", a.card, a.count]
    if isinstance(a, GoSolo):
        return ["solo"]
    if isinstance(a, CallFriends):
        return ["call", [[c.card, c.ordinal, c.alive] for c in a.calls]]
    return ["play", list(a.cards)]


def probes(st, legal, rng):
    """[action, is it legal?] pairs around the current decision."""
    acts = rng.sample(legal, min(PROBES, len(legal)))
    hand = st.hands[st.to_act]
    if st.phase is Phase.DEAL:
        level = st.levels[st.to_act]
        cards = [s * 13 + level - 2 for s in range(4)] + [52, 53, rng.randrange(54)]
        acts = [Declare(c, k) for c in cards for k in (1, 2, 3)]
    elif st.phase is Phase.CALL:
        for a in [a for a in acts if isinstance(a, CallFriends)]:
            calls = list(a.calls)
            i = rng.randrange(len(calls))
            c = calls[i]
            calls[i] = FriendCall(
                rng.choice([c.card, rng.randrange(54)]), rng.randint(0, 4), rng.random() < 0.5
            )
            acts.append(CallFriends(tuple(calls)))
            acts.append(CallFriends(a.calls[:-1]))
    elif st.phase is Phase.PLAY:
        for a in list(acts):
            cards = list(a.cards)
            cards[rng.randrange(len(cards))] = rng.choice(hand)
            acts.append(Play(tuple(sorted(cards))))
        n = st.lead.n if st.trick else rng.randint(1, min(4, len(hand)))
        acts += [Play(tuple(sorted(rng.sample(hand, min(n, len(hand)))))) for _ in range(PROBES)]
    return [[encode(a), is_legal(st, a)] for a in acts]


def one_round(seed: int) -> str:
    rng = random.Random(f"trace/{seed}")
    n = 7 + seed % 3
    options = {
        "alive_landlord_copy": rng.choice(["waste", "ignore"]),
        "split_triple_to_follow_pair": rng.random() < 0.3,
        "j_penalty": rng.random() < 0.8,
        "friends_pass_must_defend": rng.random() < 0.7,
    }
    cfg = GameConfig.for_players(n, **options)
    levels = tuple(rng.randint(2, 14) for _ in range(n)) if rng.random() < 0.8 else (3,) * n
    eligible = tuple(sorted(rng.sample(range(n), rng.randint(3, n))))
    first = rng.randrange(n)
    greedy = rng.random()  # share of greedy seats: random play throws, greedy play is sane
    bots = [GreedyBot(i) if rng.random() < greedy else RandomBot(rng.random()) for i in range(n)]
    st = new_round(cfg, f"trace-{seed}", levels=levels, eligible=eligible, first_seat=first)
    steps, redeals = [], st.redeals
    while st.phase is not Phase.DONE:
        legal = legal_actions(st)
        a = bots[st.to_act].choose(make_view(st, st.to_act), legal)
        step = {"seat": st.to_act, "phase": st.phase.value}
        if st.phase is Phase.BURY:
            while st.phase is Phase.BURY:
                st = apply(st, bots[st.to_act].choose(make_view(st, st.to_act), legal_actions(st)))
            step["act"] = ["bury", list(st.buried)]
            steps.append(step)
            continue
        step["act"] = encode(a)
        step["probes"] = probes(st, legal, rng)
        st = apply(st, a)
        if st.redeals != redeals:  # the round restarts with a new deck
            steps, redeals = [], st.redeals
            continue
        steps.append(step)
    r = st.result
    return json.dumps({
        "seed": seed, "players": n, "deck": list(st.deck), "levels": list(levels),
        "eligible": list(eligible), "first": first,
        "aliveWaste": options["alive_landlord_copy"] == "waste",
        "splitTriple": options["split_triple_to_follow_pair"],
        "jPenalty": options["j_penalty"],
        "friendsPass": options["friends_pass_must_defend"],
        "steps": steps,
        "tricks": [
            {"leader": t.leader, "winner": t.winner, "points": t.points,
             "attempted": list(t.attempted or ()), "plays": [[s, list(c)] for s, c in t.plays]}
            for t in st.tricks
        ],
        "slots": [-1 if s is None else s for s in st.slots],
        "slotAt": [t or 0 for t in st.slot_tricks],
        "friends": sorted(st.friends), "pointsWon": list(st.points_won),
        "result": {
            "trickPoints": r.trick_points, "kittyPoints": r.kitty_points,
            "kittyMult": r.kitty_multiplier, "points": r.peasant_points,
            "landlordWon": r.winner == "landlord", "baseGain": r.base_gain, "gain": r.gain,
            "newLevels": list(r.new_levels), "next": list(r.next_eligible),
            "gameWinner": -1 if r.game_winner is None else r.game_winner,
            "jPenalty": r.j_penalty_applied,
        },
    }, separators=(",", ":"))  # fmt: skip


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--rounds", type=int, default=60)
    ap.add_argument("--start", type=int, default=0, help="first seed")
    ap.add_argument("--workers", type=int, default=max(1, (os.cpu_count() or 2) - 2))
    ap.add_argument("--out", required=True)
    a = ap.parse_args()
    Path(a.out).parent.mkdir(parents=True, exist_ok=True)
    seeds = range(a.start, a.start + a.rounds)
    with ProcessPoolExecutor(a.workers) as pool, open(a.out, "wb") as raw:
        with gzip.GzipFile(fileobj=raw, mode="wb", mtime=0, filename="") as f:
            for line in pool.map(one_round, seeds, chunksize=8):
                f.write(line.encode() + b"\n")


if __name__ == "__main__":
    main()
