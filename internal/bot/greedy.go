package bot

import "ffl/internal/game"

// Greedy is a port of bots/greedy_bot.py: greedy on points, no memory beyond
// the cards seen. It is the baseline every strategy is measured against.
type Greedy struct{}

func plain(c game.Card) bool { return game.Points(c) == 0 }

func (Greedy) Act(v game.View) game.Action {
	switch v.Phase() {
	case game.Deal:
		return greedyDeclare(v)
	case game.Bury:
		return greedyBury(v)
	case game.CallPhase:
		return greedyCall(v)
	}
	if v.TrickN() > 0 {
		return playing(greedyFollow(v))
	}
	return playing(greedyLead(v))
}

func greedyDeclare(v game.View) game.Action {
	opts := v.DeclareOptions()
	pass := game.Action{Kind: game.Pass}
	if len(opts) == 0 {
		return pass
	}
	if v.Decl().Player == v.Seat {
		best := opts[0]
		for _, a := range opts {
			if a.Count > best.Count {
				best = a
			}
		}
		return best
	}
	h, level, size := v.Hand(), v.Level(v.Seat), v.HandN(v.Seat)
	base, suits := 0, [4]int{}
	for c, k := range h {
		r := game.Rank(game.Card(c))
		if r == 0 || r == level || r == 2 {
			base += int(k)
		} else {
			suits[game.PrintedSuit(game.Card(c))] += int(k)
		}
	}
	must := v.Closing() && v.Decl().Player < 0
	best, bestKey := pass, -1
	for _, a := range opts {
		t, share := base, 0.30
		if a.Card < game.SmallJoker {
			t, share = base+suits[game.PrintedSuit(a.Card)], 0.36
		}
		if !must && (size < 6 || float64(t) < share*float64(size)) {
			continue
		}
		if key := t<<2 | int(a.Count); key > bestKey {
			best, bestKey = a, key
		}
	}
	return best
}

func greedyBury(v game.View) game.Action {
	h, x := *v.Hand(), v.Ctx()
	var out game.Play
	for int(out.N) < v.Cfg().Kitty {
		var n [5]int
		for c, k := range h {
			n[x.Group[c]] += int(k)
		}
		best, bestKey := -1, 1<<30
		for c, k := range h {
			if k == 0 {
				continue
			}
			card := game.Card(c)
			key := n[x.Group[c]]<<8 | int(x.Order[c])
			if x.IsTrump(card) {
				key |= 1 << 20
			}
			if !plain(card) {
				key |= 1 << 19
			}
			if k >= 2 || game.Rank(card) == 14 {
				key |= 1 << 18
			}
			if key < bestKey {
				best, bestKey = c, key
			}
		}
		h[best]--
		out.Add(game.Card(best), 1)
	}
	return game.Action{Kind: game.BuryAll, Play: out}
}

func greedyCall(v game.View) game.Action {
	x, cfg, h, buried := v.Ctx(), v.Cfg(), v.Hand(), v.Buried()
	var best game.Action
	bestKey := -1
	for suit := 0; suit < 4; suit++ {
		if suit == x.Suit {
			continue
		}
		a := game.Action{Kind: game.CallFriends}
		sum, long := 0, 0
		for _, c := range x.Cards[suit] {
			long += int(h[c])
		}
		for r := 14; r > 2 && int(a.NCalls) < cfg.Friends; r-- {
			if r == x.Rank {
				continue
			}
			c := game.MakeCard(suit, r)
			free := cfg.Decks - int(h[c]+buried[c])
			m := min(free, cfg.Friends-int(a.NCalls))
			for o := 1; o <= m; o++ {
				a.Calls[a.NCalls] = game.Call{Card: c, Ordinal: uint8(o), Alive: m != free}
				a.NCalls++
				sum += r
			}
		}
		if key := sum<<8 | long; key > bestKey {
			best, bestKey = a, key
		}
	}
	return best
}

func greedyLead(v game.View) game.Play {
	h, x, un := v.Hand(), v.Ctx(), v.Unseen()
	type cand struct {
		p    game.Play
		q    game.Group
		suit int
	}
	cat := func(q game.Group) int {
		if q.L > 1 {
			return 3
		}
		return int(q.W) - 1
	}
	var off, trumps []cand
	longest, most := 0, -1
	for g := 0; g < 5; g++ {
		n := 0
		for _, c := range x.Cards[g] {
			n += int(h[c])
		}
		if g < game.Trump && n > most {
			longest, most = g, n
		}
		eachGroup(h, x, g, func(q game.Group, p game.Play) {
			if g == game.Trump {
				trumps = append(trumps, cand{p, q, g})
			} else {
				off = append(off, cand{p, q, g})
			}
		})
	}
	pick := func(cs []cand, key func(c cand) int) (best game.Play) {
		bk := -1 << 60
		for _, c := range cs {
			if k := key(c); k > bk {
				best, bk = c.p, k
			}
		}
		return
	}
	const no = -1 << 60
	// A structure nobody can beat.
	if p := pick(off, func(c cand) int {
		w := c.q.W
		if c.q.L > 1 {
			w = 2
		}
		for o := int(c.q.Top) + 1; o < x.NLev[c.suit]; o++ {
			for _, t := range x.Lev[c.suit][o] {
				if un[t] >= w {
					return no
				}
			}
		}
		return cat(c.q)<<16 | c.q.Size()<<10 | c.p.Points()
	}); p.N > 0 {
		return p
	}
	// The landlord fishes for the friends with a low card of the called suit.
	if calls := v.Calls(); v.IsLandlord() && len(calls) > 0 {
		open := false
		for i := range calls {
			open = open || v.Slot(i) < 0
		}
		suit := game.PrintedSuit(calls[0].Card)
		if open {
			if p := pick(off, func(c cand) int {
				t := c.p.C[0]
				if c.p.N > 1 || c.suit != suit || !plain(t) {
					return no
				}
				for _, k := range calls {
					if k.Card == t {
						return no
					}
				}
				return -int(c.q.Top)
			}); p.N > 0 {
				return p
			}
		}
	}
	if len(off) > 0 {
		if p := pick(off, func(c cand) int {
			if c.suit != longest || c.p.N == 1 {
				return no
			}
			return cat(c.q)<<16 | c.q.Size()<<10 | int(c.q.Top)
		}); p.N > 0 {
			return p
		}
		return pick(off, func(c cand) int {
			if c.suit != longest || c.p.N > 1 {
				return no
			}
			return -int(c.q.Top) - c.p.Points()*100
		})
	}
	return pick(trumps, func(c cand) int {
		if c.p.N > 1 {
			return cat(c.q)<<10 - int(c.q.Top)
		}
		return -int(c.q.Top) - 1000
	})
}

func greedyFollow(v game.View) game.Play {
	h, x, l, me := v.Hand(), v.Ctx(), v.Lead(), v.Seat
	split := v.Cfg().SplitTriple
	holder, bestKey := v.Best()
	known := v.Known()
	calls := v.Calls()
	open := game.Hand{}
	friend := known>>me&1 == 1
	for i, c := range calls {
		if v.Slot(i) < 0 {
			open[c.Card] = 1
			friend = friend || h[c.Card] > 0
		} else if v.Slot(i) == me {
			friend = true
		}
	}
	trumpLed := l.Suit == game.Trump
	landlordHolds := known>>holder&1 == 1
	// lexicographic costs as big weights: spent trumps, points, order
	mk := func(trump, points, called float64) *costs {
		var out costs
		for c := range out {
			out[c] = float64(x.Order[c]) + points*float64(game.Points(game.Card(c)))*100
			if !trumpLed && x.Group[c] == game.Trump {
				out[c] += trump
			}
			if open[c] > 0 {
				out[c] += called
			}
		}
		return &out
	}
	if known>>me&1 == 0 {
		p := follow(h, l, x, split, mk(0, 0, -1e9))
		for _, c := range p.Cards() {
			if open[c] > 0 && (landlordHolds || game.PlayKey(&p, l, x) > bestKey) {
				return p
			}
		}
	}
	if landlordHolds == friend {
		return follow(h, l, x, split, mk(1e7, -1, 0))
	}
	suit, minTop, held := int(l.Suit), bestKey, 0
	for _, c := range x.Cards[suit] {
		held += int(h[c])
	}
	if held == 0 {
		suit = game.Trump
		if !trumpLed {
			minTop -= 100
		}
	} else if bestKey >= 100 {
		minTop = 100
	}
	var win game.Play
	eachWinner(h, l, x, suit, max(minTop, -1), mk(0, 1, 0), func(p game.Play, top int) {
		if win.N > 0 || held > 0 && held < int(l.N) {
			return
		}
		if v.TrickPts()+p.Points() >= 5 || trumpLed || suit != game.Trump {
			win = p
		}
	})
	if win.N > 0 {
		return win
	}
	return follow(h, l, x, split, mk(1000, 1, 0))
}
