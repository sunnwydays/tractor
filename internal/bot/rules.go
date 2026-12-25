package bot

import (
	"math"

	"ffl/internal/game"
)

// Rules is the rule-based bot. It scores a short list of candidates with its
// weights and takes the best; it never draws random numbers.
type Rules struct{ W Weights }

func NewRules(w Weights) *Rules { return &Rules{w} }

// Option is a candidate with the bot's score for it.
type Option struct {
	Action game.Action
	Score  float64
}

func (b *Rules) Act(v game.View) game.Action {
	switch v.Phase() {
	case game.Deal:
		return b.declare(v)
	case game.Bury:
		return top(b.Buries(v))
	case game.CallPhase:
		return top(b.Calls(v))
	}
	if p, ok := only(v); ok {
		return playing(p)
	}
	var best Option
	best.Score = math.Inf(-1)
	b.eachPlay(v, func(p *game.Play, score float64) {
		if score > best.Score {
			best = Option{playing(*p), score}
		}
	})
	return best.Action
}

// only returns the play when there is no choice: the last cards, or a single
// card type to follow with.
func only(v game.View) (p game.Play, ok bool) {
	h := v.Hand()
	if v.TrickN() == 0 {
		return p, false
	}
	l := v.Lead()
	if v.HandN(v.Seat) == int(l.N) {
		for c, k := range h {
			if k > 0 {
				p.Add(game.Card(c), int(k))
			}
		}
		return p, true
	}
	if l.N > 1 {
		return p, false
	}
	for _, c := range v.Ctx().Cards[l.Suit] {
		if h[c] > 0 {
			if p.N > 0 {
				return p, false
			}
			p.Add(c, 1)
		}
	}
	return p, p.N > 0
}

func top(opts []Option) game.Action {
	best := opts[0]
	for _, o := range opts {
		if o.Score > best.Score {
			best = o
		}
	}
	return best.Action
}

// Plays lists the scored candidates of a play decision, without duplicates.
func (b *Rules) Plays(v game.View) []Option {
	var out []Option
	at := map[game.Play]int{}
	b.eachPlay(v, func(p *game.Play, score float64) {
		if i, ok := at[*p]; ok {
			out[i].Score = max(out[i].Score, score)
			return
		}
		at[*p] = len(out)
		out = append(out, Option{playing(*p), score})
	})
	return out
}

// --- declaring -----------------------------------------------------------------

// trumpStrength counts trumps, with extra for the high ones and for pairs, plus
// a little for off-suit aces. suit < 0 is no-trump.
func trumpStrength(h *game.Hand, level, suit int) float64 {
	sum := 0.0
	for c, k := range h {
		if k == 0 {
			continue
		}
		card, n := game.Card(c), float64(k)
		r := game.Rank(card)
		v := 0.0
		switch {
		case card == game.BigJoker:
			v = 3
		case card == game.SmallJoker:
			v = 2.5
		case r == level:
			v = 1.7
		case r == 2:
			v = 1.3
		case game.PrintedSuit(card) == suit:
			v = 1 + float64(r)/40
		case r == 14:
			v = 0.5
		default:
			continue
		}
		sum += v * n
		if k >= 2 && v >= 1 {
			sum += 0.6 * (n - 1)
		}
	}
	return sum
}

func (b *Rules) declare(v game.View) game.Action {
	pass := game.Action{Kind: game.Pass}
	w := &b.W
	d := v.Decl()
	size := v.Cfg().HandSize()
	left := float64(size - v.HandN(v.Seat))
	best, bestScore := pass, math.Inf(-1)
	for _, a := range v.DeclareOptions() {
		suit, need := -1, w.DeclareAt
		if a.Card < game.SmallJoker {
			suit = game.PrintedSuit(a.Card)
		} else {
			need += w.DeclareNT
		}
		switch v.Level(v.Seat) {
		case 11:
			need += w.DeclareJ
		case 14:
			need += w.DeclareA
		}
		need *= float64(size) / 22
		s := trumpStrength(v.Hand(), v.Level(v.Seat), suit) + left*0.38
		switch {
		case d.Player == v.Seat:
			if a.Card != d.Card {
				need += w.DeclareOver
			}
		case d.Player >= 0:
			need += w.DeclareOver
		case v.Closing():
			need = w.DeclareLast
		}
		if s < need {
			continue
		}
		if s += w.DeclareCount * float64(a.Count); s > bestScore {
			best, bestScore = a, s
		}
	}
	return best
}

// --- burying -------------------------------------------------------------------

// Buries scores one plan per set of off suits to empty.
func (b *Rules) Buries(v game.View) []Option {
	w, x, h := &b.W, v.Ctx(), v.Hand()
	kitty := v.Cfg().Kitty
	var cost costs
	var cnt [5]int
	for c, k := range h {
		g := x.Group[c]
		cnt[g] += int(k)
		card := game.Card(c)
		f := float64(x.Order[c]) / float64(x.NLev[g]-1)
		switch {
		case g == game.Trump:
			cost[c] = 12 + 20*f
		case f == 1:
			cost[c] = w.BuryAce
		default:
			cost[c] = w.BuryHigh * f * f
		}
		cost[c] += w.BuryPoint * float64(game.Points(card))
		if k >= 2 {
			cost[c] += w.BuryPair
		}
	}
	var out []Option
	for mask := 0; mask < 16; mask++ {
		n := 0
		ok := true
		for g := 0; g < 4; g++ {
			if mask>>g&1 == 1 {
				n += cnt[g]
				ok = ok && cnt[g] > 0
			}
		}
		if !ok || n > kitty {
			continue
		}
		left := *h
		var p game.Play
		score := 0.0
		for g := 0; g < 4; g++ {
			if mask>>g&1 == 1 {
				for _, c := range x.Cards[g] {
					p.Add(c, int(left[c]))
					left[c] = 0
				}
			}
		}
		cheapest(&left, x, -1, kitty-n, &cost, &p)
		for _, c := range p.Cards() {
			score -= cost[c]
		}
		for g := 0; g < 4; g++ {
			empty := len(x.Cards[g]) > 0
			for _, c := range x.Cards[g] {
				empty = empty && left[c] == 0
			}
			if empty {
				score += w.BuryVoid
			}
		}
		out = append(out, Option{game.Action{Kind: game.BuryAll, Play: p}, score})
	}
	return out
}

// --- calling friends -------------------------------------------------------------

// Calls scores the friend calls worth considering, and going solo.
func (b *Rules) Calls(v game.View) []Option {
	w, x, h, cfg := &b.W, v.Ctx(), v.Hand(), v.Cfg()
	buried := v.Buried()
	var out []Option
	for suit := 0; suit < 4; suit++ {
		if suit == x.Suit {
			continue
		}
		cs := x.Cards[suit]
		length := 0
		for _, c := range cs {
			length += int(h[c])
		}
		base := w.CallLen * float64(length)
		var build func(i int, a game.Action, score float64)
		build = func(i int, a game.Action, score float64) {
			need := cfg.Friends - int(a.NCalls)
			if need == 0 {
				out = append(out, Option{a, score})
				return
			}
			if i > 3 || i >= len(cs) {
				return
			}
			c := cs[len(cs)-1-i]
			build(i+1, a, score)
			free := cfg.Decks - int(h[c]+buried[c])
			for m := 1; m <= min(need, free); m++ {
				q, s := a, score+w.CallRank*float64(-i*m)+w.CallHeld*float64(h[c])
				if m == free {
					s += w.CallDead * float64(m)
				}
				if m > 1 {
					s += w.CallSame * float64(m-1)
				}
				for o := 1; o <= m; o++ {
					q.Calls[q.NCalls] = game.Call{Card: c, Ordinal: uint8(o), Alive: m != free}
					q.NCalls++
				}
				build(i+1, q, s)
			}
			for o := 2; o <= free; o++ { // only a later copy
				q := a
				q.Calls[q.NCalls] = game.Call{Card: c, Ordinal: uint8(o), Alive: true}
				q.NCalls++
				build(i+1, q, score+w.CallRank*float64(-i)+w.CallHeld*float64(h[c])+w.CallLate*float64(o-1))
			}
		}
		build(0, game.Action{Kind: game.CallFriends}, base)
	}
	if cfg.AllowSolo {
		s := trumpStrength(h, x.Rank, x.Suit) - w.SoloAt
		if s >= 0 {
			s += 1000
		} else {
			s -= 100
		}
		out = append(out, Option{game.Action{Kind: game.GoSolo}, s})
	}
	return out
}

// --- playing ---------------------------------------------------------------------

func (b *Rules) eachPlay(v game.View, f func(p *game.Play, score float64)) {
	r := newRead(v, &b.W)
	defer r.done()
	r.plays(f)
}

func (r *read) plays(f func(p *game.Play, score float64)) {
	if r.v.TrickN() > 0 {
		r.follows(f)
	} else {
		r.leads(f)
	}
}

// facts is how the bot judged the candidate it is passing on.
type facts struct{ win, stands, pts, spend, extras, safe float64 }

// kittyPts is what the last trick is expected to add for the peasants.
func (r *read) kittyPts(q game.Group) float64 {
	c := r.v.Cfg()
	m := c.KittySingle
	if q.L > 1 {
		m = c.KittyTractor
	} else if q.W == 2 {
		m = c.KittyPair
	} else if q.W == 3 {
		m = c.KittyTriple
	}
	pts := 8.0
	if b := r.v.Buried(); b != nil {
		pts = float64(b.Points())
	}
	return pts * float64(m)
}

// extras are the bonuses of a play beyond the trick itself.
func (r *read) extras(p *game.Play) float64 {
	sum := 0.0
	if r.nOpen > 0 && r.me != r.v.Landlord() {
		for i, c := range p.Cards() {
			if r.open[c] > 0 && (i == 0 || p.C[i-1] != c) {
				if !r.fills(p, i) {
					sum -= r.w.Reveal + r.w.RevealRace // spends the card for nothing
					continue
				}
				sum += r.w.Reveal
				if r.un[c] >= r.open[c] {
					sum += r.w.RevealRace
				}
			}
		}
	}
	if r.cnt[game.Trump] > 0 {
		var used [5]int
		for _, c := range p.Cards() {
			used[r.x.Group[c]]++
		}
		for g := 0; g < 4; g++ {
			if used[g] > 0 && used[g] == r.cnt[g] && r.unIn[g] > 0 {
				sum += r.w.VoidGain
			}
		}
	}
	return sum
}

// fills reports whether the copies of card i in a play are enough to fill an open
// call: the 2nd ace played counts, the 1st doesn't, when only the 2nd is called.
func (r *read) fills(p *game.Play, i int) bool {
	k := 0
	for _, c := range p.Cards() {
		if c == p.C[i] {
			k++
		}
	}
	return k >= int(r.need[p.C[i]])
}

func (r *read) follows(f func(p *game.Play, score float64)) {
	v, x, l, w := r.v, r.x, r.v.Lead(), r.w
	split := v.Cfg().SplitTriple
	keep := r.keeps()
	holder, best := v.Best()
	left := r.n - v.TrickN() - 1
	last := v.HandN(r.me) == int(l.N)
	try := func(p game.Play) {
		who, key := holder, game.PlayKey(&p, l, x)
		if key > best {
			who = r.me
		} else {
			key = best
		}
		pts := float64(v.TrickPts()+p.Points()) + w.Expect*float64(left*int(l.N))
		if last {
			pts += r.kittyPts(l.G[0])
		}
		win, stands := r.outcome(l, who, key, left, pts)
		r.f = facts{win, stands, pts, r.spend(&p, keep), r.extras(&p), 1}
		score := win*pts - r.f.spend
		if who == r.me && !last {
			score += w.Tempo * stands
		}
		f(&p, score+r.f.extras)
	}
	if last {
		var p game.Play
		for c, k := range r.h {
			p.Add(game.Card(c), int(k))
		}
		try(p)
		return
	}
	g, held := int(l.Suit), r.cnt[l.Suit]
	n := int(l.N)
	if n == 1 && held > 0 {
		for _, c := range x.Cards[g] {
			if r.h[c] > 0 {
				try(game.PlayOf(c))
			}
		}
		return
	}
	// Dump the least useful cards, or feed the most points.
	dump, feed := *keep, *keep
	for c, k := range r.h {
		if k == 0 {
			continue
		}
		if k >= 2 && l.G[0].W == 1 {
			dump[c] += w.KeepPair
			feed[c] += w.KeepPair
		}
		if r.x.Group[c] < game.Trump && int(k) == r.cnt[x.Group[c]] && int(k) <= n && r.cnt[game.Trump] > 0 {
			dump[c] -= w.VoidGain / float64(k)
		}
		feed[c] -= 20 * float64(game.Points(game.Card(c)))
	}
	try(follow(r.h, l, x, split, &dump))
	try(follow(r.h, l, x, split, &feed))
	if r.nOpen > 0 && r.me != v.Landlord() {
		called := dump
		mine := false
		for c, k := range r.open {
			if k > 0 && r.h[c] > 0 {
				called[c] -= 1000
				mine = true
			}
		}
		if mine {
			try(follow(r.h, l, x, split, &called))
		}
	}
	suit, minTop := g, best
	switch {
	case held == 0 && g != game.Trump:
		suit, minTop = game.Trump, max(best-100, -1)
	case best >= 100 || held < n:
		return
	}
	eachWinner(r.h, l, x, suit, minTop, keep, func(p game.Play, _ int) { try(p) })
}

func (r *read) leads(f func(p *game.Play, score float64)) {
	v, x, w := r.v, r.x, r.w
	keep := r.keeps()
	calls := v.Calls()
	fish := -1
	if v.IsLandlord() && r.nOpen > 0 {
		fish = int(x.Group[calls[0].Card])
	}
	all := v.HandN(r.me)
	score := func(l *game.Lead, p *game.Play, g int) float64 {
		n := int(p.N)
		pts := float64(p.Points()) + w.Expect*float64((r.n-1)*n)
		if n == all {
			pts += r.kittyPts(l.G[0])
		}
		win, stands := r.outcome(l, r.me, int(l.G[0].Top), r.n-1, pts)
		r.f = facts{win, stands, pts, r.spend(p, keep), r.extras(p), 1}
		s := win*pts - r.f.spend + r.f.extras + w.LeadMany*float64(n-1)
		if n < all {
			s += w.Tempo * stands
		}
		switch {
		case g == game.Trump && r.ll:
			s += w.DrawLL * float64(n)
		case g == game.Trump:
			s += w.DrawP * float64(n)
		default:
			s += w.LeadLong * float64(r.cnt[g])
			if w.Cash != 0 && n == 1 && r.cashes(p.C[0], g) {
				s += w.Cash
			}
			if g == fish && r.open[p.C[0]] == 0 {
				s += w.Fish
			}
		}
		return s
	}
	type piece struct {
		p    game.Play
		safe float64
	}
	for g := 0; g < 5; g++ {
		if r.cnt[g] == 0 {
			continue
		}
		r.spread(g)
		eachGroup(r.h, x, g, func(q game.Group, p game.Play) {
			l := game.Lead{Suit: uint8(g), N: p.N, NG: 1}
			l.G[0] = q
			f(&p, score(&l, &p, g))
		})
		if r.cnt[g] < 2 {
			continue
		}
		// Throws: add the safest structures one at a time.
		var mine game.Play
		for _, c := range x.Cards[g] {
			mine.Add(c, int(r.h[c]))
		}
		qs, ps := game.SplitGroups(&mine, x)
		pieces := make([]piece, 0, len(qs))
		for i, q := range qs {
			if s := r.safe(g, q); s >= w.Throw {
				pieces = append(pieces, piece{ps[i], s})
			}
		}
		if len(pieces) < 2 {
			continue
		}
		for i := range pieces { // safest first
			for j := i; j > 0 && pieces[j].safe > pieces[j-1].safe; j-- {
				pieces[j], pieces[j-1] = pieces[j-1], pieces[j]
			}
		}
		sum, ok := pieces[0].p, pieces[0].safe
		for _, q := range pieces[1:] {
			if ok *= q.safe; ok < w.Throw {
				break
			}
			for _, c := range q.p.Cards() {
				sum.Add(c, 1)
			}
			l := game.MakeLead(&sum, x)
			s := ok * score(&l, &sum, g)
			r.f.safe = ok
			f(&sum, s)
		}
	}
}

// Cashes reports whether leading the single off-suit card c takes a trick that
// will get less certain: nobody can beat it, it has no second copy to make a pair
// with, and nobody has led its suit yet. The called suit has better uses.
func Cashes(v game.View, c game.Card) bool {
	w := Default()
	r := newRead(v, &w)
	defer r.done()
	g := int(r.x.Group[c])
	return g != game.Trump && r.cashes(c, g)
}

func (r *read) cashes(c game.Card, g int) bool {
	if r.h[c] != 1 || r.above(g, int(r.x.Order[c])) > 0 {
		return false
	}
	gone, seen := 0, r.v.Seen()
	for _, o := range r.x.Cards[g] {
		if r.open[o] > 0 {
			return false
		}
		gone += int(seen[o])
	}
	// Once a suit is led, everybody plays a card of it or shows to have none.
	for p := int8(0); int(p) < r.n; p++ {
		if r.v.Void(p, g) {
			return false
		}
	}
	return gone < r.n
}

// safe is the chance that nobody can beat a structure within its suit.
func (r *read) safe(g int, q game.Group) float64 {
	if q.W == 1 {
		k := r.above(g, int(q.Top))
		if k == 0 {
			return 1
		}
		rest := 1.0 // the part of the suit that could be buried
		for p := 0; p < r.n; p++ {
			rest -= r.p[g][p]
		}
		return math.Pow(max(rest, 0), float64(k))
	}
	s := 1.0
	for p := 0; p < r.n; p++ {
		s *= 1 - r.holds(p, g, q, int(q.Top))
	}
	return s
}
