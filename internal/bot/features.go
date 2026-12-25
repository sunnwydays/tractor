package bot

import (
	"slices"

	"ffl/internal/game"
)

// vec collects the numbers a network reads, most of them scaled to about 0..1.
type vec []float32

func (f *vec) num(xs ...float64) {
	for _, x := range xs {
		*f = append(*f, float32(x))
	}
}

func (f *vec) flag(bs ...bool) {
	for _, b := range bs {
		if b {
			*f = append(*f, 1)
		} else {
			*f = append(*f, 0)
		}
	}
}

func (f *vec) hot(i, n int) {
	for k := 0; k < n; k++ {
		f.flag(k == i)
	}
}

// holding sums up my cards of one effective suit.
type holding struct {
	n, boss, pairs, triples, chain, pts int
	top, over                           int // my highest order, hidden cards above it
	unPts                               int
}

func (r *read) holding(g int) (h holding) {
	over, run := 0, 0
	for o := r.x.NLev[g] - 1; o >= 0; o-- {
		pair, at := false, 0
		for _, c := range r.x.Lev[g][o] {
			k := int(r.h[c])
			at += k
			h.pts += k * game.Points(c)
			h.unPts += int(r.un[c]) * game.Points(c)
			if k >= 2 {
				h.pairs++
				pair = true
			}
			if k == 3 {
				h.triples++
			}
		}
		if at > 0 {
			if h.n == 0 {
				h.top, h.over = o, over
			}
			h.n += at
			if over == 0 {
				h.boss += at
			}
		}
		if run++; !pair {
			run = 0
		}
		h.chain = max(h.chain, run)
		for _, c := range r.x.Lev[g][o] {
			over += int(r.un[c])
		}
	}
	return
}

// slots orders the off suits so that a network needn't care about their names:
// the called suit first, then the longest.
func (r *read) slots() (s [4]int) {
	called := -1
	if cs := r.v.Calls(); len(cs) > 0 {
		called = int(r.x.Group[cs[0].Card])
	}
	key := func(g int) int {
		k := r.cnt[g]
		if g == r.x.Suit {
			return -1 // no such off suit
		}
		if g == called {
			k += 100
		}
		return k
	}
	s = [4]int{0, 1, 2, 3}
	slices.SortStableFunc(s[:], func(a, b int) int { return key(b) - key(a) })
	return
}

// outs weighs the enemies and the allies known to be out of a suit.
func (r *read) outs(g int) (enemies, allies float64) {
	for p := 0; p < r.n; p++ {
		if p != int(r.me) && r.void(int8(p), g) {
			enemies += 1 - r.side[p]
			allies += r.side[p]
		}
	}
	return
}

// cand is an option on the way to the network.
type cand struct {
	play  game.Play
	score float64
	f     facts
}

// cands lists the scored plays without duplicates, best first.
func (r *read) cands() []cand {
	out := r.list
	r.plays(func(p *game.Play, score float64) {
		for i := range out {
			if out[i].play == *p {
				if score > out[i].score {
					out[i].score, out[i].f = score, r.f
				}
				return
			}
		}
		out = append(out, cand{*p, score, r.f})
	})
	slices.SortStableFunc(out, func(a, b cand) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})
	r.list = out
	return out
}

// look describes the round as this seat sees it.
func (r *read) look(f *vec) {
	v, x, cfg := r.v, r.x, r.v.Cfg()
	f.hot(r.n-7, 3)
	f.flag(x.Suit == game.NoTrump, v.Solo())
	role := 3
	switch {
	case v.IsLandlord():
		role = 0
	case v.Friends()>>r.me&1 == 1:
		role = 1
	case r.ll:
		role = 2
	}
	f.hot(role, 4)
	left := v.HandN(r.me)
	f.num(r.late, float64(left)/22)
	f.flag(left == 1, left == 2, left == 3, left == 4)
	friends := 0
	for p := 0; p < r.n; p++ {
		friends += int(v.Friends() >> p & 1)
	}
	f.num(float64(r.nOpen)/3, float64(friends)/3)

	// Points so far and still to come.
	peasants, known := 0.0, 0.0
	for p := int8(0); int(p) < r.n; p++ {
		won := float64(v.PointsWon(p))
		ll := r.side[p]
		if !r.ll {
			ll = 1 - ll
		}
		peasants += won * (1 - ll)
		if v.Known()>>p&1 == 1 {
			known += won
		}
	}
	band := 0
	for i, min := range cfg.Rows {
		if peasants >= float64(min) {
			band = i
		}
	}
	even, step := float64(cfg.Rows[3]), float64(cfg.Rows[4]-cfg.Rows[3])
	f.hot(band, 7)
	f.num(peasants/even, known/even, float64(int(peasants)%int(step))/step)
	f.num(float64(r.un.Points()+r.h.Points()+v.TrickPts())/300, float64(r.h.Points())/60)
	kitty := 8.0
	if b := v.Buried(); b != nil {
		kitty = float64(b.Points())
	}
	f.num(kitty/40, kitty*r.late/40)

	// Trumps.
	t := r.holding(game.Trump)
	out, mates := r.outs(game.Trump)
	count := func(cs ...game.Card) (mine, hidden float64) {
		for _, c := range cs {
			mine += float64(r.h[c])
			hidden += float64(r.un[c])
		}
		return mine / 3, hidden / 3
	}
	f.num(float64(t.n)/10, float64(r.unIn[game.Trump])/40, float64(t.n)/float64(max(1, t.n+r.unIn[game.Trump])))
	f.num(float64(t.boss)/3, float64(t.pairs)/3, float64(t.triples)/2, float64(t.chain)/3, float64(t.over)/6, float64(t.pts)/30, out/3, mates/3)
	bj, unBJ := count(game.BigJoker)
	sj, unSJ := count(game.SmallJoker)
	var ranks, twos []game.Card
	for s := 0; s < 4; s++ {
		ranks, twos = append(ranks, game.MakeCard(s, x.Rank)), append(twos, game.MakeCard(s, 2))
	}
	rk, unRK := count(ranks...)
	tw, unTW := count(twos...)
	f.num(bj, unBJ, sj, unSJ, rk, unRK, tw, unTW)

	// Off suits.
	calls := v.Calls()
	for _, g := range r.slots() {
		if g == x.Suit {
			f.num(make([]float64, 15)...)
			continue
		}
		h := r.holding(g)
		out, mates := r.outs(g)
		f.flag(true, len(calls) > 0 && int(x.Group[calls[0].Card]) == g, h.n == 0)
		f.num(float64(h.n)/8, float64(h.boss)/3, float64(h.pairs)/3, float64(h.chain)/2, float64(h.pts)/20,
			float64(r.unIn[g])/30, float64(h.unPts)/50, float64(h.top)/11, float64(h.over)/6, out/3, mates/3,
			float64(h.n)/float64(max(1, h.n+r.unIn[g])))
	}

	// The others, in the order they act after me.
	n, lead := v.TrickN(), v.Lead()
	holder, best := v.Best()
	for k := 1; k < game.MaxPlayers; k++ {
		if k >= r.n {
			f.num(make([]float64, 10)...)
			continue
		}
		p := int8((int(r.me) + k) % r.n)
		acted := (int(p)-int(v.Leader())+r.n)%r.n < n
		outs := 0.0
		for g := 0; g < 4; g++ {
			if r.void(p, g) {
				outs++
			}
		}
		f.flag(true, p == v.Landlord(), v.Friends()>>p&1 == 1, r.void(p, game.Trump), n > 0 && r.void(p, int(lead.Suit)), n > 0 && !acted, n > 0 && holder == p)
		beats := 0.0
		if n > 0 && !acted {
			beats = r.beats(lead, int(p), best)
		}
		f.num(r.side[p], outs/3, beats)
	}
	for k := 1; k < game.MaxPlayers; k++ {
		won := 0.0
		if k < r.n {
			won = float64(v.PointsWon(int8((int(r.me)+k)%r.n))) / 60
		}
		f.num(won)
	}

	// The trick on the table.
	if f.flag(n > 0); n == 0 {
		f.num(make([]float64, 26)...)
		return
	}
	g, after := int(lead.Suit), r.n-n-1
	big := lead.G[0]
	f.num(float64(n)/8, float64(after)/8, float64(lead.N)/4)
	f.flag(g == game.Trump, len(calls) > 0 && g == int(x.Group[calls[0].Card]), big.W == 1, big.W == 2, big.W == 3, big.L > 1, lead.IsThrow())
	f.num(float64(v.TrickPts())/30, r.side[holder])
	f.flag(holder == v.Landlord(), best >= 100)
	strength := float64(best%100) / float64(x.NLev[g])
	if best >= 100 {
		strength = float64(best-100) / float64(x.NLev[game.Trump])
	}
	f.num(strength, float64(r.above(g, best%100))/10, float64(r.cnt[g])/8)
	f.flag(r.cnt[g] == 0, r.cnt[g] < int(lead.N))
	win, stands := r.outcome(lead, holder, best, after, float64(v.TrickPts()))
	f.num(win, stands)
	mates, foes := 0.0, 0.0
	for k := 1; k <= after; k++ {
		s := r.side[(int(r.me)+k)%r.n]
		mates += s
		foes += 1 - s
	}
	f.num(mates/4, foes/4)
	f.flag(after == 0, after == 1, after == 2)
}

// what describes one option. at is its place in the rule-based order, top the
// best score there.
func (r *read) what(f *vec, c *cand, at int, top float64, slots *[4]int) {
	v, x, p := r.v, r.x, &c.play
	n, pts, own := float64(p.N), c.f.pts/30, float64(p.Points())/20
	f.order(c.score, top, at)
	f.num(c.f.win, c.f.stands, pts, c.f.win*pts, (1-c.f.win)*pts, clip(c.f.spend/10), c.f.extras/4, c.f.safe)
	f.num(n/4, own, own*c.f.win, own*(1-c.f.win))

	var used [5]int
	called, race, waste := false, false, false
	pairs, triples, top2 := 0.0, 0.0, 0
	joker, small, rank, two := 0.0, 0.0, 0.0, 0.0
	for i, q := range p.Cards() {
		g := int(x.Group[q])
		used[g]++
		if g == game.Trump {
			top2 = max(top2, int(x.Order[q])+1)
		}
		switch {
		case q == game.BigJoker:
			joker++
		case q == game.SmallJoker:
			small++
		case game.Rank(q) == x.Rank:
			rank++
		case game.Rank(q) == 2:
			two++
		}
		if i > 0 && p.C[i-1] == q {
			continue
		}
		k := 1
		for i+k < int(p.N) && p.C[i+k] == q {
			k++
		}
		if have := int(r.h[q]); k < have {
			if have == 2 {
				pairs++
			} else {
				triples++
			}
		}
		if r.open[q] > 0 && r.me != v.Landlord() {
			if r.fills(p, i) {
				called = true
				race = race || r.un[q] >= r.open[q]
			} else {
				waste = true
			}
		}
	}
	f.num(float64(used[game.Trump])/3, float64(top2)/18, joker, small, rank/2, two/2)
	f.flag(called, race, waste)
	f.num(pairs/2, triples)
	empties := 0.0
	for _, g := range slots {
		f.num(float64(used[g]) / 3)
		if used[g] > 0 && used[g] == r.cnt[g] {
			empties++
		}
	}
	f.num(empties)
	f.flag(empties > 0 && r.cnt[game.Trump] > used[game.Trump])

	// The suit it is led in, or takes the trick with.
	lead := v.TrickN() == 0
	g := int(x.Group[p.C[0]])
	takes, above, order := lead, 0, 0
	var big game.Group
	throw := false
	if lead {
		l := game.MakeLead(p, x)
		big, throw = l.G[0], l.IsThrow()
		order = int(big.Top)
		above = r.above(g, order)
	} else {
		_, best := v.Best()
		if key := game.PlayKey(p, v.Lead(), x); key > best {
			takes, order = true, key%100
			above = r.above(g, order)
		} else {
			order = int(x.Order[p.C[p.N-1]])
		}
	}
	out, mates := r.outs(g)
	f.flag(lead, takes, takes && !lead && g == game.Trump && v.Lead().Suit != game.Trump, takes && above == 0)
	f.num(float64(order)/float64(x.NLev[g]), float64(above)/10)
	f.flag(lead && g == game.Trump, big.W == 2, big.W == 3, big.L > 1, throw)
	for _, s := range slots {
		f.flag(lead && g == s)
	}
	f.num(float64(r.cnt[g]-used[g])/8, float64(r.unIn[g])/30, out/3, mates/3, float64(r.cnt[game.Trump]-used[game.Trump])/10)
}

// place in the rule-based order, the same for every kind of decision.
func (f *vec) order(score, top float64, at int) {
	f.num(clip(score/10), clip((score-top)/10), 1/float64(1+at))
	f.flag(at == 0)
}

// whatBury describes a set of cards to bury by the hand it leaves.
func (r *read) whatBury(f *vec, o *Option, at int, top float64, slots *[4]int) {
	p := &o.Action.Play
	f.order(o.Score, top, at)
	after := *r.h
	aces, kings, trumps, split := 0.0, 0.0, 0.0, 0.0
	for i, c := range p.Cards() {
		after[c]--
		switch {
		case r.x.IsTrump(c):
			trumps++
		case int(r.x.Order[c]) == r.x.NLev[r.x.Group[c]]-1:
			aces++
		case int(r.x.Order[c]) == r.x.NLev[r.x.Group[c]]-2:
			kings++
		}
		if i == 0 || p.C[i-1] != c {
			if k := r.h[c]; k >= 2 && after[c] > 0 {
				split++
			}
		}
	}
	f.num(float64(p.Points())/30, aces/2, kings/2, trumps/2, split/2)
	left := *r
	left.h = &after
	left.f = facts{}
	left.leftovers(f, slots)
}

// leftovers sums up the off suits of a hand.
func (r *read) leftovers(f *vec, slots *[4]int) {
	voids, singles, boss, n := 0.0, 0.0, 0.0, 0.0
	for _, g := range slots {
		h := r.holding(g)
		if g != r.x.Suit {
			switch h.n {
			case 0:
				voids++
			case 1:
				singles++
			}
		}
		boss += float64(h.boss)
		n += float64(h.n)
		f.num(float64(h.n)/8, float64(h.boss)/3, float64(h.pairs)/2, float64(h.pts)/20)
	}
	f.num(voids/2, singles/2, boss/4, (n-boss)/12)
}

// whatCall describes a set of friend calls, or going solo.
func (r *read) whatCall(f *vec, o *Option, at int, top float64, slots *[4]int) {
	a := &o.Action
	f.order(o.Score, top, at)
	f.flag(a.Kind == game.GoSolo)
	suit := -1
	for i := 0; i < 3; i++ {
		if i >= int(a.NCalls) {
			f.num(make([]float64, 9)...)
			continue
		}
		c := a.Calls[i]
		suit = int(r.x.Group[c.Card])
		below := r.x.NLev[suit] - 1 - int(r.x.Order[c.Card])
		f.flag(true, below == 0, below == 1, below == 2)
		f.num(float64(below) / 4)
		f.flag(c.Alive)
		f.num(float64(c.Ordinal-1), float64(r.h[c.Card])/2, float64(r.un[c.Card])/3)
	}
	f.flag(a.NCalls >= 2 && a.Calls[0].Card == a.Calls[1].Card, a.NCalls == 3 && a.Calls[1].Card == a.Calls[2].Card)
	for _, g := range slots {
		f.flag(g == suit)
	}
	if suit < 0 {
		f.num(make([]float64, 7)...)
		return
	}
	h := r.holding(suit)
	f.flag(h.n == 0, h.n == 1)
	f.num(float64(h.n)/8, float64(h.boss)/3, float64(h.pairs)/2, float64(h.pts)/20, float64(r.unIn[suit])/30)
}

// declaring describes the bidding while cards are dealt, before trumps exist.
func declaring(f *vec, v game.View) {
	cfg, d := v.Cfg(), v.Decl()
	f.hot(cfg.Players-7, 3)
	f.num(float64(v.HandN(v.Seat)) / float64(cfg.HandSize()))
	others := 0.0
	for p := 0; p < cfg.Players; p++ {
		if p != int(v.Seat) {
			others += float64(v.Eligible() >> p & 1)
		}
	}
	lv := v.Level(v.Seat)
	f.num(others/8, float64(lv)/14)
	f.flag(v.Closing(), lv == 10, lv == 11, lv == 14, d.Player >= 0, d.Player == v.Seat, d.Player >= 0 && d.Card >= game.SmallJoker)
	f.num(float64(d.Count) / 3)
}

// whatDeclare describes a declaration by the trumps it would give me, and
// passing by the trumps I would have as things stand.
func whatDeclare(f *vec, v game.View, o *Option) {
	a, d := &o.Action, v.Decl()
	pass := a.Kind == game.Pass
	f.flag(pass, o.Score > 0)
	card, count, rank := a.Card, a.Count, v.Level(v.Seat)
	if pass {
		card, count = d.Card, 0
		if d.Player >= 0 {
			rank = v.Level(d.Player)
		}
	}
	f.flag(!pass && d.Player == v.Seat, !pass && d.Player >= 0 && d.Player != v.Seat)
	f.num(float64(count) / 3)
	if pass && d.Player < 0 {
		f.num(make([]float64, 21)...)
		return
	}
	suit := game.NoTrump
	if card < game.SmallJoker {
		suit = game.PrintedSuit(card)
	}
	x, h := game.GetCtx(rank, suit), v.Hand()
	var n [5]float64
	pairs, high, aces, kings, pts := 0.0, 0.0, 0.0, 0.0, 0.0
	for c, k := range h {
		if k == 0 {
			continue
		}
		q, g := game.Card(c), x.Group[c]
		n[g] += float64(k)
		below := x.NLev[g] - 1 - int(x.Order[c])
		switch {
		case g == game.Trump:
			if k >= 2 {
				pairs++
			}
			if below < 6 {
				high += float64(k)
			}
		case below == 0:
			aces += float64(k)
		case below == 1:
			kings += float64(k)
		}
		pts += float64(k) * float64(game.Points(q))
	}
	size := float64(max(1, v.HandN(v.Seat)))
	f.flag(true, suit == game.NoTrump)
	f.num(n[game.Trump]/12, n[game.Trump]/size, high/6, pairs/4, float64(h[game.BigJoker])/3, float64(h[game.SmallJoker])/3)
	strength := trumpStrength(h, rank, suit)
	f.num(strength/20, strength/size, aces/4, kings/4, pts/60)
	var off []float64
	voids, short := 0.0, 0.0
	for g := 0; g < 4; g++ {
		if g == suit {
			continue
		}
		off = append(off, n[g])
		if n[g] == 0 {
			voids++
		}
		if n[g] <= 2 {
			short++
		}
	}
	slices.Sort(off)
	off = append(off, 0)
	f.num(voids/2, short/2, off[0]/8, off[1]/8, off[2]/8, off[3]/8, 0, 0)
}

func clip(x float64) float64 { return min(3, max(-3, x)) }
