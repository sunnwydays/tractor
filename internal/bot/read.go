package bot

import (
	"math"

	"ffl/internal/game"
)

// read is what a seat works out from its view before choosing a play.
type read struct {
	v     game.View
	w     *Weights
	x     *game.Ctx
	h     *game.Hand
	me    int8
	n     int
	un    game.Hand // hidden cards by type
	cnt   [5]int    // my cards per suit
	unIn  [5]int    // hidden cards per suit
	side  [game.MaxPlayers]float64
	late  float64 // 0 at the first trick, 1 at the last
	ll    bool    // I am on the landlord team, as far as I know
	open  game.Hand
	nOpen int
	// Per suit, filled when needed: chance that a given hidden card of the suit
	// sits with a seat, and log(1 - that).
	have [5]bool
	p    [5][game.MaxPlayers]float64
	lnq  [5][game.MaxPlayers]float64
}

func newRead(v game.View, w *Weights) *read {
	r := &read{v: v, w: w, x: v.Ctx(), h: v.Hand(), me: v.Seat, n: v.Cfg().Players, un: v.Unseen()}
	for c := range r.un {
		g := r.x.Group[c]
		r.cnt[g] += int(r.h[c])
		r.unIn[g] += int(r.un[c])
	}
	r.late = 1 - float64(v.HandN(r.me))/float64(v.Cfg().HandSize())
	r.sides()
	return r
}

// sides estimates how likely each seat is on my team.
func (r *read) sides() {
	v := r.v
	known := v.Known()
	r.ll = known>>r.me&1 == 1
	var friend [game.MaxPlayers]float64
	calls := v.Calls()
	free := 0.0 // open calls somebody else will fill
	for i, c := range calls {
		if s := v.Slot(i); s >= 0 {
			friend[s] = 1
			r.ll = r.ll || s == r.me
			continue
		}
		need := int(c.Ordinal) - v.Copies(i)
		if int(r.h[c.Card])+int(r.un[c.Card]) < need {
			continue // can't be filled any more
		}
		r.open[c.Card]++
		r.nOpen++
		if !v.IsLandlord() && r.h[c.Card] > 0 {
			r.ll = true
			if int(r.h[c.Card]) >= need || r.un[c.Card] == 0 {
				continue
			}
		}
		if r.un[c.Card] > 0 {
			free++
		}
	}
	if free > 0 {
		FriendOdds(v, r.w, free, &friend)
	}
	for p := 0; p < r.n; p++ {
		f := friend[p]
		if known>>p&1 == 1 {
			f = 1
		}
		if !r.ll {
			f = 1 - f
		}
		r.side[p] = f
	}
	r.side[r.me] = 1
}

// FriendOdds spreads the open calls over the seats that could still fill them,
// tilted by who helped or hurt the landlord. Seats already set to 1 keep it.
func FriendOdds(v game.View, w *Weights, free float64, friend *[game.MaxPlayers]float64) {
	calls := v.Calls()
	suit := int(v.Ctx().Group[calls[0].Card])
	known := v.Known()
	var e [game.MaxPlayers]float64
	total := 0.0
	for p := int8(0); int(p) < v.Cfg().Players; p++ {
		if p == v.Seat || known>>p&1 == 1 || friend[p] == 1 || v.Void(p, suit) {
			continue
		}
		e[p] = math.Exp(w.Doubt*float64(v.Fed(p)-v.Beat(p)) - w.Pass*float64(v.Passed(p)))
		total += e[p]
	}
	left := free
	for round := 0; round < 3 && left > 1e-6 && total > 0; round++ {
		next, spill := 0.0, 0.0
		for p := range e {
			if e[p] == 0 {
				continue
			}
			f := friend[p] + left*e[p]/total
			if f >= 0.97 {
				spill += f - 0.97
				f, e[p] = 0.97, 0
			}
			friend[p] = f
			next += e[p]
		}
		left, total = spill, next
	}
}

func (r *read) spread(g int) {
	if r.have[g] {
		return
	}
	r.have[g] = true
	total := 0.0
	if r.v.Buried() == nil {
		k := float64(r.v.Cfg().Kitty)
		if g == game.Trump {
			k *= 0.1 // trumps rarely get buried
		} else {
			k *= 1.3
		}
		total = k
	}
	for p := int8(0); int(p) < r.n; p++ {
		if p != r.me && !r.v.Void(p, g) {
			r.p[g][p] = float64(r.v.HandN(p))
			total += r.p[g][p]
		}
	}
	for p := 0; p < r.n; p++ {
		if total > 0 {
			r.p[g][p] /= total
		}
		q := 1 - r.p[g][p]
		if q < 1e-6 {
			q = 1e-6
		}
		if r.p[g][p] > 0 {
			r.lnq[g][p] = math.Log(q)
		}
	}
}

// above counts the hidden cards of suit g over an order.
func (r *read) above(g, top int) int {
	k := 0
	for o := top + 1; o < r.x.NLev[g]; o++ {
		for _, c := range r.x.Lev[g][o] {
			k += int(r.un[c])
		}
	}
	return k
}

// holds is the chance that seat p has a structure of q's shape over top in suit g.
func (r *read) holds(p, g int, q game.Group, top int) float64 {
	pr := r.p[g][p]
	if pr == 0 {
		return 0
	}
	if q.W == 1 {
		return 1 - math.Exp(r.lnq[g][p]*float64(r.above(g, top)))
	}
	if r.v.NoPair(int8(p), g) || r.v.HandN(int8(p)) < q.Size() {
		return 0
	}
	at := func(o int) float64 {
		none := 1.0
		for _, c := range r.x.Lev[g][o] {
			if u := r.un[c]; u >= q.W {
				one := pr * pr
				if u == 3 {
					one *= 3 - 2*pr
				}
				if q.W == 3 {
					one = pr * pr * pr
				}
				none *= 1 - one
			}
		}
		return 1 - none
	}
	none := 1.0
	for t := max(top+1, int(q.L)-1); t < r.x.NLev[g]; t++ {
		all := 1.0
		for o := t - int(q.L) + 1; o <= t && all > 0; o++ {
			all *= at(o)
		}
		none *= 1 - all
	}
	return 1 - none
}

// outcome plays a trick out in expectation: it returns the chance that my side
// wins it and that the current holder's own play stands.
func (r *read) outcome(l *game.Lead, holder int8, key, left int, pts float64) (win, stands float64) {
	g := int(l.Suit)
	r.spread(g)
	r.spread(game.Trump)
	win, stands = r.side[holder], 1
	big := l.G[0]
	will := math.Min(1, r.w.WillTrump+pts/20)
	p := int(r.me)
	for ; left > 0; left-- {
		if p++; p == r.n {
			p = 0
		}
		b := 0.0
		if key < 100 && l.NG == 1 {
			b = r.holds(p, g, big, key) * r.w.WillBeat
		}
		if g != game.Trump {
			void := 1.0
			if !r.v.Void(int8(p), g) {
				void = math.Exp(r.lnq[g][p] * float64(r.unIn[g]))
			}
			if void > 0.01 {
				t := r.holds(p, game.Trump, big, max(key-100, -1))
				for i := 1; i < int(l.NG) && i < 3; i++ {
					t *= r.holds(p, game.Trump, l.G[i], -1)
				}
				b += void * t * will
			}
		}
		s := r.side[p]
		win = win*(1-(1-s)*b) + (1-win)*s*b*r.w.MateHelp
		stands *= 1 - b*(1-s)
	}
	return
}

// keeps values every card I hold.
func (r *read) keeps() *costs {
	var out costs
	w := r.w
	for g := 0; g < 5; g++ {
		if r.cnt[g] == 0 {
			continue
		}
		over := 0
		for o := r.x.NLev[g] - 1; o >= 0; o-- {
			f := float64(o) / float64(r.x.NLev[g]-1)
			for _, c := range r.x.Lev[g][o] {
				if r.h[c] == 0 {
					continue
				}
				var k float64
				switch {
				case g == game.Trump:
					k = w.KeepTrump + w.KeepTop*f*f*f*(1+w.KeepLate*r.late)
				case over == 0:
					k = w.KeepBoss
				default:
					k = w.KeepHigh * f * f
				}
				out[c] = k + w.KeepPoint*float64(game.Points(c))
			}
			for _, c := range r.x.Lev[g][o] {
				over += int(r.un[c])
			}
		}
	}
	return &out
}

// spend is what playing the cards costs me.
func (r *read) spend(p *game.Play, keep *costs) float64 {
	sum := 0.0
	for i := 0; i < int(p.N); {
		c := p.C[i]
		k := 1
		for i+k < int(p.N) && p.C[i+k] == c {
			k++
		}
		sum += float64(k) * keep[c]
		if have := int(r.h[c]); have >= 2 && k < have {
			sum += r.w.KeepPair
		}
		i += k
	}
	return sum
}

// Suspicion is the chance that each seat is on the landlord team, as the viewing
// seat sees it.
func Suspicion(v game.View, w *Weights) []float64 {
	r := newRead(v, w)
	out := make([]float64, r.n)
	for p := range out {
		out[p] = r.side[p]
		if !r.ll {
			out[p] = 1 - out[p]
		}
	}
	return out
}
