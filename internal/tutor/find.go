package tutor

import (
	"cmp"
	"context"
	"math"
	"math/bits"
	"slices"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

// Found is a round with marks for how well it would do as somebody's first.
type Found struct {
	Seed  uint64
	Marks float64
	Facts
	Worst float64 // the biggest mistake in it, in levels, as far as a simulation can tell
}

// Facts are what matters about a round for that.
type Facts struct {
	Bids     int
	Pair     bool // a pair beat a single in the bidding
	Tricks   int
	Friends  []int // the tricks that a friend came out in
	Clean    int   // friends who came out by leading or taking the trick
	Ruffs    []int // the tricks that were trumped
	Pairs    int   // tricks led with a pair, and so on
	Tractors int   // only those that a beginner recognizes
	Throws   int
	Big      int // most cards led at once
	Points   int
	Kitty    int  // points buried
	Decided  bool // whoever took the last trick won the round with it
}

// facts plays a round and looks at it. ok is false for a round that would only
// confuse: no trump suit, a throw that fails, a friend who never shows up. The
// landlord has to sit in front, where there is room for the hand with the kitty.
func facts(cfg *game.Config, b *bot.Rules, seed uint64) (f Facts, ok bool) {
	s := game.NewRound(cfg, seed, nil, 0, 0)
	if s.Redeals > 0 {
		return f, false
	}
	for s.Phase != game.Done {
		who, n, no, best, friends, slots, bid := s.ToAct, s.TrickN, s.TrickNo, s.BestKey, s.Friends, s.Slots, s.Decl
		if s.Phase == game.Bury && who != 0 {
			return f, false
		}
		a := b.Act(s.View(who))
		s.Do(&a)
		switch a.Kind {
		case game.Declare:
			f.Bids++
			f.Pair = f.Pair || bid.Player >= 0 && bid.Player != who && a.Count > bid.Count
			if a.Card >= game.SmallJoker {
				return f, false
			}
		case game.PlayCards:
			if n == 0 {
				f.Big = max(f.Big, int(a.Play.N))
				if s.Attempted.N > 0 || no == 0 && (a.Play.N > 1 || s.Lead.Suit == game.Trump) {
					return f, false
				}
				switch l := game.MakeLead(&a.Play, s.Ctx); {
				case l.IsThrow():
					f.Throws++
				case l.G[0].L > 1:
					plain := l.G[0].L == 2
					for _, c := range a.Play.Cards() {
						plain = plain && c < game.SmallJoker && game.Rank(c) > 3
					}
					if plain {
						f.Tractors++
					}
				case l.N == 2:
					f.Pairs++
				}
			}
			if s.Slots != slots && s.BestSeat == who {
				f.Clean++
			}
			if n > 0 && best < 100 && s.BestKey >= 100 {
				f.Ruffs = append(f.Ruffs, int(no)+1)
			}
			if s.TrickNo == 1 && no == 0 && s.Void != [game.MaxPlayers]uint8{} {
				return f, false // somebody couldn't follow in the very first trick
			}
			for range bits.OnesCount16(s.Friends &^ friends) {
				f.Friends = append(f.Friends, int(s.TrickNo))
			}
		}
	}
	r, goal := s.Result, cfg.Rows[3]
	f.Tricks, f.Points, f.Kitty = int(s.TrickNo), r.Points, r.KittyPoints
	if at := int(s.TrickPts); r.KittyMult > 0 {
		f.Decided = !r.LandlordWon && r.Points-at-r.KittyPoints*r.KittyMult < goal
	} else {
		f.Decided = r.LandlordWon && r.Points+at+r.KittyPoints*cfg.KittySingle >= goal
	}
	return f, len(f.Friends) == cfg.Friends && r.KittyMult <= cfg.KittySingle
}

// marks says how good a first round it is: a bit of everything, not too much at
// once, and exciting to the end.
func (f *Facts) marks(cfg *game.Config) float64 {
	m := 0.0
	add := func(ok bool, x float64) {
		if ok {
			m += x
		}
	}
	add(f.Bids == 2, 1)
	add(f.Bids <= 3 && f.Pair, 2)
	add(f.Clean == 2, 3)
	add(f.Friends[0] >= 2 && f.Friends[0] <= 5, 2)
	add(f.Friends[1] > f.Friends[0]+1, 2)
	add(f.Friends[1] >= 5 && f.Friends[1] <= f.Tricks-2, 1)
	add(len(f.Ruffs) >= 2 && len(f.Ruffs) <= 5, 1)
	add(len(f.Ruffs) > 0 && f.Ruffs[0] <= 6 && f.Ruffs[0] >= 2, 1)
	add(f.Pairs >= 2, 2)
	add(f.Tractors > 0, 1.5)
	add(f.Throws == 1, 1.5)
	add(f.Throws > 2, -2)
	add(f.Big > 5, -2)
	add(f.Tricks >= 9 && f.Tricks <= 12, 2)
	add(f.Tricks == 13, 1)
	add(f.Tricks > 14, -2)
	add(f.Kitty > 0, 1.5)
	add(f.Decided, 2)
	return m + 3*max(0, 1-math.Abs(float64(f.Points-cfg.Rows[3]))/50)
}

// Find looks through n rounds for the best ones to begin with. It then plays the
// decisions of the most promising ones out, to leave out rounds with a blunder.
func Find(cfg *game.Config, from uint64, n, keep int) []Found {
	var mu sync.Mutex
	var out []Found
	b := bot.NewRules(bot.Default())
	lab.Parallel(context.Background(), n, 200, func(lo, hi int) {
		var mine []Found
		for i := lo; i < hi; i++ {
			seed := from + uint64(i)
			if f, ok := facts(cfg, b, seed); ok {
				if m := f.marks(cfg); m > 15 {
					mine = append(mine, Found{Seed: seed, Marks: m, Facts: f})
				}
			}
		}
		mu.Lock()
		out = append(out, mine...)
		mu.Unlock()
	})
	best := func(a, b Found) int {
		return cmp.Or(cmp.Compare(b.Marks, a.Marks), cmp.Compare(a.Seed, b.Seed))
	}
	slices.SortFunc(out, best)
	out = out[:min(8*keep, len(out))]
	lab.Parallel(context.Background(), len(out), 1, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			f := &out[i]
			f.Worst = worst(cfg, f.Seed)
			f.Marks -= 10 * max(0, f.Worst-0.15)
		}
	})
	slices.SortFunc(out, best)
	return out[:min(keep, len(out))]
}

// worst is the biggest mistake that somebody makes in a round. A blunder ends the
// search.
func worst(cfg *game.Config, seed uint64) (most float64) {
	b := bot.NewSearch(bot.Default(), 40, seed)
	for s := game.NewRound(cfg, seed, nil, 0, 0); s.Phase != game.Done && most < 0.3; {
		v := s.View(s.ToAct)
		a := b.Rules.Act(v)
		if opts := b.Options(v); s.Phase != game.Deal && len(opts) > 1 {
			for _, e := range b.Eval(v, opts[:min(5, len(opts))], false) {
				if e.Action == a {
					most = max(most, e.Behind-e.SE)
				}
			}
		}
		s.Do(&a)
	}
	return most
}
