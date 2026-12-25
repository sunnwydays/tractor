package bot

import (
	"math"
	"sync"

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
	late  float64   // 0 at the first trick, 1 at the last
	ll    bool      // I am on the landlord team, as far as I know
	open  game.Hand // open calls by card
	need  game.Hand // copies still missing to fill the next of them
	nOpen int
	// Per suit, filled when needed: chance that a given hidden card of the suit
	// sits with a seat, and log(1 - that).
	have [5]bool
	p    [5][game.MaxPlayers]float64
	lnq  [5][game.MaxPlayers]float64
	keep costs  // what the cards I hold are worth to me
	f    facts  // about the candidate being scored
	list []cand // room for the candidates
}

// reads keeps used ones, since simulations need millions.
var reads = sync.Pool{New: func() any { return new(read) }}

func newRead(v game.View, w *Weights) *read {
	r := reads.Get().(*read)
	*r = read{v: v, w: w, x: v.Ctx(), h: v.Hand(), me: v.Seat, n: v.Cfg().Players, un: v.Unseen(), list: r.list[:0]}
	if w.MemTrump == 0 || w.MemHigh == 0 || w.MemLow == 0 {
		r.forget()
	}
	for c := range r.un {
		g := r.x.Group[c]
		r.cnt[g] += int(r.h[c])
		r.unIn[g] += int(r.un[c])
	}
	r.late = 1 - float64(v.HandN(r.me))/float64(v.Cfg().HandSize())
	r.sides()
	return r
}

// done gives r back; nothing that points into it may be used after.
func (r *read) done() { reads.Put(r) }

// forget puts the played cards this player doesn't keep track of back among the
// hidden ones, except those of the trick on the table.
func (r *read) forget() {
	gone := *r.v.Seen()
	if n := r.v.TrickN(); n > 0 {
		for p, i := r.v.Leader(), 0; i < n; i++ {
			for _, c := range r.v.Played(p).Cards() {
				gone[c]--
			}
			if p++; int(p) == r.n {
				p = 0
			}
		}
	}
	for c := range gone {
		mem := r.w.MemLow
		if card := game.Card(c); r.x.IsTrump(card) {
			mem = r.w.MemTrump
		} else if game.Rank(card) >= 12 {
			mem = r.w.MemHigh
		}
		if mem == 0 {
			r.un[c] += gone[c]
		}
	}
}

// void and noPair are what the player remembers about a seat.
func (r *read) void(p int8, g int) bool   { return r.w.MemVoid != 0 && r.v.Void(p, g) }
func (r *read) noPair(p int8, g int) bool { return r.w.MemVoid != 0 && r.v.NoPair(p, g) }

// sides estimates how likely each seat is on my team.
func (r *read) sides() {
	v := r.v
	known := v.Known()
	r.ll = known>>r.me&1 == 1
	var friend [game.MaxPlayers]float64
	free, held := 0, 0 // open calls somebody else will fill, and those I could
	miss := 1.0        // chance that others beat me to all of mine
	for i, c := range v.Calls() {
		if s := v.Slot(i); s >= 0 {
			friend[s] = 1
			r.ll = r.ll || s == r.me
			continue
		}
		need := int(c.Ordinal) - v.Copies(i)
		if int(r.h[c.Card])+int(r.un[c.Card]) < need {
			continue // can't be filled any more
		}
		if r.open[c.Card]++; r.need[c.Card] == 0 || need < int(r.need[c.Card]) {
			r.need[c.Card] = uint8(need)
		}
		r.nOpen++
		if !v.IsLandlord() && r.h[c.Card] > 0 {
			miss *= 1 - Mine(r.h[c.Card], r.un[c.Card])
			if int(r.h[c.Card]) >= need || r.un[c.Card] == 0 {
				held++
				continue
			}
		}
		if r.un[c.Card] > 0 {
			free++
		}
	}
	in := 0.0 // chance that I am on the landlord team
	if r.ll {
		in = 1
	} else if miss < 1 {
		in = 1 - r.w.Hedge*miss
	}
	r.ll = in > 0
	other := friend // the same if I am not
	if t := v.Truth(); t != nil {
		told(t, &friend)
		if r.ll {
			in = 1
		}
	} else if free > 0 {
		FriendOdds(v, r.w, free, &friend)
	}
	if in == 0 {
		other = friend
	} else if in < 1 {
		FriendOdds(v, r.w, free+held, &other)
	}
	for p := 0; p < r.n; p++ {
		f, o := friend[p], other[p]
		if known>>p&1 == 1 {
			f, o = 1, 1
		}
		r.side[p] = in*f + (1-in)*(1-o)
	}
	r.side[r.me] = 1
}

// told marks the seats that hold an open called card.
func told(s *game.State, friend *[game.MaxPlayers]float64) {
	for i, c := range s.Calls[:s.NCalls] {
		if s.Slots[i] >= 0 {
			continue
		}
		who, n := s.Holders(c.Card), 0.0
		for p := 0; p < s.Cfg.Players; p++ {
			n += float64(who >> p & 1)
		}
		for p := range friend {
			if who>>p&1 == 1 {
				friend[p] = max(friend[p], 1/n)
			}
		}
	}
}

// Again is how readily a known friend also fills the next call, against 1 for a
// seat that has shown nothing. Fitted on simulated rounds.
const Again = 0.6

// FriendOdds gives each seat its chance to fill one of the open calls, tilted by
// its tells. Seats already set to 1 are the known friends and keep it.
func FriendOdds(v game.View, w *Weights, open int, friend *[game.MaxPlayers]float64) {
	suit := int(v.Ctx().Group[v.Calls()[0].Card])
	known := v.Known()
	tw := w.Tells()
	var e [game.MaxPlayers]float64
	others := 0.0
	for p := int8(0); int(p) < v.Cfg().Players; p++ {
		switch {
		case p == v.Seat || p == v.Landlord() || v.Void(p, suit):
		case known>>p&1 == 1 || friend[p] == 1:
			others += Again
		default:
			e[p] = math.Exp(Evidence(v.Tells(p), &tw))
		}
	}
	Spread(open, others, &e, friend)
}

// Evidence is the log odds that a seat's tells add up to.
func Evidence(t *game.Tells, w *[game.NumTells]float64) float64 {
	sum := 0.0
	for k, x := range t {
		sum += w[k] * float64(x)
	}
	return sum
}

// Spread turns evidence into chances: each open call goes to one seat, in
// proportion to e, and the same seat can fill several.
func Spread(open int, others float64, e, friend *[game.MaxPlayers]float64) {
	total := others
	for _, x := range e {
		total += x
	}
	if total == 0 {
		return
	}
	for p, x := range e {
		if x > 0 {
			miss := 1.0
			for i := 0; i < open; i++ {
				miss *= 1 - x/total
			}
			friend[p] = 1 - miss
		}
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
		if p != r.me && !r.void(p, g) {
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
	if r.noPair(int8(p), g) || r.v.HandN(int8(p)) < q.Size() {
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
			if !r.void(int8(p), g) {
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

// beats is the chance that a seat still to act could take the trick over.
func (r *read) beats(l *game.Lead, p, key int) float64 {
	g, big, b := int(l.Suit), l.G[0], 0.0
	r.spread(g)
	r.spread(game.Trump)
	if key < 100 && l.NG == 1 {
		b = r.holds(p, g, big, key)
	}
	if g != game.Trump {
		out := 1.0
		if !r.void(int8(p), g) {
			out = math.Exp(r.lnq[g][p] * float64(r.unIn[g]))
		}
		b += out * r.holds(p, game.Trump, big, max(key-100, -1))
	}
	return min(1, b)
}

// keeps values every card I hold.
func (r *read) keeps() *costs {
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
				r.keep[c] = k + w.KeepPoint*float64(game.Points(c))
			}
			for _, c := range r.x.Lev[g][o] {
				over += int(r.un[c])
			}
		}
	}
	return &r.keep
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

// Mine is the chance that somebody with h copies of an open called card fills the
// call when un copies are hidden. Every copy is as good as another: in simulated
// rounds it is 37% with 1 of 3, 50% with 1 of 2 and 66% with 2 of 3.
func Mine(h, un uint8) float64 { return float64(h) / float64(h+un) }

// Suspicion is the chance that each seat is on the landlord team, as the viewing
// seat sees it. It counts on others beating the viewer to a called card, while
// newRead takes for granted that the viewer's own copy will do.
func Suspicion(v game.View, w *Weights) []float64 {
	out := make([]float64, v.Cfg().Players)
	known, h, un := v.Known(), v.Hand(), v.Unseen()
	var one [game.MaxPlayers]float64 // chance to fill a call, if somebody else does
	for i := range v.Calls() {
		if s := v.Slot(i); s >= 0 {
			known |= 1 << s
			one[s] = 1
		}
	}
	if len(v.Calls()) > 0 {
		FriendOdds(v, w, 1, &one)
	}
	for i, c := range v.Calls() {
		if v.Slot(i) >= 0 || int(h[c.Card])+int(un[c.Card]) < int(c.Ordinal)-v.Copies(i) {
			continue
		}
		mine := 0.0
		if !v.IsLandlord() && h[c.Card] > 0 {
			mine = Mine(h[c.Card], un[c.Card])
		}
		for p := range out {
			q := (1 - mine) * one[p]
			if p == int(v.Seat) {
				q = mine
			}
			out[p] = 1 - (1-out[p])*(1-q)
		}
	}
	for p := range out {
		if known>>p&1 == 1 {
			out[p] = 1
		}
	}
	return out
}
