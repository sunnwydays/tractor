package tutor

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

// move is one decision: the round before it, and what was done.
type move struct {
	game.State
	did game.Action
}

func (m *move) hand() *game.Hand { return &m.Hands[m.ToAct] }

// record is a whole round of the tuned bots, move by move.
type record struct {
	bids   []move
	tricks [][]move
	end    game.State
}

// after is the round when a trick is over.
func (r *record) after(t int) *game.State {
	if t+1 < len(r.tricks) {
		return &r.tricks[t+1][0].State
	}
	return &r.end
}

func recorded(cfg *game.Config, b *bot.Rules, seed uint64) *record {
	r := &record{}
	s := game.NewRound(cfg, seed, nil, 0, 0)
	for s.Phase != game.Done {
		m := move{*s, b.Act(s.View(s.ToAct))}
		switch {
		case m.did.Kind == game.Declare:
			r.bids = append(r.bids, m)
		case s.Phase == game.PlayPhase:
			if s.TrickN == 0 {
				r.tricks = append(r.tricks, nil)
			}
			t := &r.tricks[len(r.tricks)-1]
			*t = append(*t, m)
		}
		s.Do(&m.did)
	}
	r.end = *s
	return r
}

// scene is a place in a real round that shows what a lesson is about. marks says
// how well a trick does that, with 0 for not at all. If the bots change and a scene
// is gone, Scenes finds others.
type scene struct {
	seed  uint64
	trick int // from 0
	marks func(r *record, t int) float64
}

// marks adds up what is good about a scene.
type marks float64

func (m *marks) add(ok bool, x float64) {
	if ok {
		*m += marks(x)
	}
}

// Place is where a scene can be found.
type Place struct {
	Seed  uint64
	Trick int
	Marks float64
}

// Scenes looks through n rounds for the best places for every scene.
func Scenes(cfg *game.Config, from uint64, n, keep int) map[string][]Place {
	var mu sync.Mutex
	out := map[string][]Place{}
	b := bot.NewRules(bot.Default())
	lab.Parallel(context.Background(), n, 100, func(lo, hi int) {
		mine := map[string][]Place{}
		for i := lo; i < hi; i++ {
			r := recorded(cfg, b, from+uint64(i))
			if r.end.Ctx.Suit == game.NoTrump || r.end.Solo {
				continue
			}
			for t := range r.tricks {
				for name, sc := range scenes {
					if m := sc.marks(r, t); m > 0 {
						mine[name] = append(mine[name], Place{from + uint64(i), t, m})
					}
				}
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for name, ps := range mine {
			ps = append(out[name], ps...)
			slices.SortFunc(ps, func(a, b Place) int {
				return cmp.Or(cmp.Compare(b.Marks, a.Marks), cmp.Compare(a.Seed, b.Seed), cmp.Compare(a.Trick, b.Trick))
			})
			out[name] = ps[:min(keep, len(ps))]
		}
	})
	return out
}

// --- what makes a good scene -------------------------------------------------------------

// quiet reports whether no friend comes out in a trick, which would distract from
// everything else.
func quiet(r *record, t int) bool { return r.tricks[t][0].Slots == r.after(t).Slots }

// small prefers hands that are easy to look through.
func small(ms []move) float64 {
	switch n := int(ms[0].HandN[ms[0].ToAct]); {
	case n < 5:
		return 0
	case n <= 13:
		return 2
	case n <= 17:
		return 1
	}
	return 0
}

// suited counts the cards of a hand that belong to a suit.
func suited(h *game.Hand, x *game.Ctx, g uint8) (n int) {
	for _, c := range x.Cards[g] {
		n += int(h[c])
	}
	return
}

// sets counts the pairs and the triples of a suit in a hand.
func sets(h *game.Hand, x *game.Ctx, g uint8) (pairs, triples int) {
	for _, c := range x.Cards[g] {
		switch h[c] {
		case 2:
			pairs++
		case 3:
			triples++
		}
	}
	return
}

// takers counts how often the lead of a trick changes hands, and reports how often
// somebody plays the very card that is winning already.
func takers(ms []move) (n, equal int) {
	for i := range ms[1:] {
		m := &ms[i+1]
		p := &m.did.Play
		if game.PlayKey(p, &m.Lead, m.Ctx) > m.BestKey {
			n++
		} else if best := m.Trick[m.BestSeat]; best == *p {
			equal++
		}
	}
	return
}

// one trick of a single suit with all three kinds of cards that are worth points.
func marksPoints(r *record, t int) float64 {
	ms, x := r.tricks[t], r.end.Ctx
	after := r.after(t)
	l := &ms[1].Lead
	if l.N > 1 || l.Suit == game.Trump || !quiet(r, t) || len(friends(&r.end)) < r.end.Cfg.Friends {
		return 0
	}
	var kinds [15]int
	for i := range ms {
		c := ms[i].did.Play.C[0]
		if x.Group[c] != l.Suit || game.Rank(c) < 4 {
			return 0
		}
		kinds[game.Rank(c)]++
	}
	if kinds[5]*kinds[10]*kinds[13] == 0 {
		return 0
	}
	_, equal := takers(ms)
	m := marks(1)
	m.add(kinds[5]+kinds[10]+kinds[13] <= 4, 2)
	m.add(equal == 0, 2)
	m.add(after.BestSeat != ms[0].ToAct, 1)
	return float64(m)
}

// friends lists the seats that played with the landlord in a round that is over.
func friends(s *game.State) (out []int) {
	for p := range s.Cfg.Players {
		if p != int(s.Landlord) && s.Result.OnTeam(p) {
			out = append(out, p)
		}
	}
	return
}

// one trick in which everybody follows suit and the lead gets beaten.
func marksTrick(r *record, t int) float64 {
	ms, x := r.tricks[t], r.end.Ctx
	after := r.after(t)
	l := &ms[1].Lead
	if l.N > 1 || l.Suit == game.Trump || !quiet(r, t) {
		return 0
	}
	for i := range ms[1:] {
		h := ms[i+1].hand()
		if suited(h, x, l.Suit) == 0 || h[game.MakeCard(int(l.Suit), 2)]+h[game.MakeCard(int(l.Suit), 3)] > 0 {
			return 0 // trumps come in a later lesson
		}
	}
	n, equal := takers(ms)
	if n == 0 {
		return 0
	}
	m, pts := marks(1+small(ms)), int(after.TrickPts)
	m.add(n == 2, 2)
	m.add(equal == 1, 3)
	m.add(pts >= 10 && pts <= 30, 1)
	m.add(after.BestSeat != ms[len(ms)-1].ToAct, 1)
	m.add(after.BestSeat != ms[1].ToAct, 1)
	k := suited(ms[1].hand(), x, l.Suit)
	m.add(k >= 2 && k <= 4, 1) // a choice for the first to follow
	return float64(m)
}

// a trick that gets trumped, and then trumped higher.
func marksRuff(r *record, t int) float64 {
	ms, x := r.tricks[t], r.end.Ctx
	l := &ms[1].Lead
	if l.N > 1 || l.Suit == game.Trump || !quiet(r, t) {
		return 0
	}
	follow, ruffs, over, away, high := 0, 0, 0, 0, false
	for i := range ms[1:] {
		m := &ms[i+1]
		c := m.did.Play.C[0]
		switch g := x.Group[c]; {
		case g == l.Suit:
			follow++
		case g != game.Trump:
			away++
			high = high || game.Rank(c) >= 13
		case game.PlayKey(&m.did.Play, l, x) > m.BestKey:
			if m.BestKey >= 100 {
				over++
			}
			ruffs++
		default:
			return 0
		}
	}
	if ruffs != 2 || over != 1 {
		return 0
	}
	m := marks(1 + small(ms))
	m.add(away == 1, 2)
	m.add(high, 2)
	m.add(follow >= 2, 2)
	m.add(r.after(t).TrickPts >= 15, 1)
	m.add(game.Rank(ms[0].did.Play.C[0]) == 14, 1)
	return float64(m)
}

// a pair is led: somebody beats it, somebody has none, and somebody has three of a
// kind and keeps them together.
func marksPair(r *record, t int) float64 {
	ms, x := r.tricks[t], r.end.Ctx
	l := &ms[1].Lead
	if l.N != 2 || l.IsThrow() || l.Suit == game.Trump || !quiet(r, t) {
		return 0
	}
	none, whole, odd, ruff := false, false, false, false
	for i := range ms[1:] {
		m := &ms[i+1]
		p, k := &m.did.Play, suited(m.hand(), x, l.Suit)
		pairs, triples := sets(m.hand(), x, l.Suit)
		same := p.C[0] == p.C[1]
		none = none || k > 2 && pairs+triples == 0
		whole = whole || k > 4 && pairs == 0 && triples == 1 && !same
		odd = odd || k == 0 && !same && x.IsTrump(p.C[0]) && x.IsTrump(p.C[1])
		ruff = ruff || k == 0 && same && x.IsTrump(p.C[0]) && game.PlayKey(p, l, x) > m.BestKey
	}
	n, _ := takers(ms)
	if n == 0 || !none || !whole {
		return 0
	}
	m := marks(1 + small(ms))
	m.add(n == 1 && !ruff, 2)
	m.add(n == 2 && ruff, 3)
	m.add(odd, 1)
	return float64(m)
}

// three of a kind are led, and somebody has only a pair to go with them.
func marksTriple(r *record, t int) float64 {
	ms, x := r.tricks[t], r.end.Ctx
	l := &ms[1].Lead
	if l.N != 3 || l.IsThrow() || l.Suit == game.Trump || !quiet(r, t) {
		return 0
	}
	some, none, three := 0, false, false
	for i := range ms[1:] {
		m := &ms[i+1]
		k := suited(m.hand(), x, l.Suit)
		pairs, triples := sets(m.hand(), x, l.Suit)
		if k > 3 && pairs == 1 && triples == 0 {
			some++
		}
		none = none || k > 3 && pairs+triples == 0
		three = three || k > 3 && triples > 0
	}
	if some == 0 {
		return 0
	}
	m := marks(1 + small(ms))
	m.add(none, 1)
	m.add(three, 2)
	n, _ := takers(ms)
	m.add(n == 1, 1)
	return float64(m)
}

// a tractor of plain cards is led, and somebody has to answer it with a pair.
func marksTractor(r *record, t int) float64 {
	ms, x := r.tricks[t], r.end.Ctx
	l := &ms[1].Lead
	if l.N != 4 || l.IsThrow() || l.G[0].L != 2 || l.Suit == game.Trump || !quiet(r, t) {
		return 0
	}
	one, two, none := false, false, false
	for i := range ms[1:] {
		m := &ms[i+1]
		k := suited(m.hand(), x, l.Suit)
		pairs, triples := sets(m.hand(), x, l.Suit)
		one = one || k > 4 && pairs == 1 && triples == 0
		two = two || k > 4 && pairs == 2 && triples == 0
		none = none || k > 4 && pairs+triples == 0
	}
	n, _ := takers(ms)
	if !one && !two {
		return 0
	}
	m := marks(1 + small(ms))
	m.add(one, 2)
	m.add(two, 2)
	m.add(none, 1)
	m.add(n == 1, 3)
	return float64(m)
}

// several cards at once that nobody can beat.
func marksThrow(r *record, t int) float64 {
	ms, x := r.tricks[t], r.end.Ctx
	l := &ms[1].Lead
	if !l.IsThrow() || l.Suit == game.Trump || ms[1].Attempted.N > 0 || l.N > 4 || !quiet(r, t) {
		return 0
	}
	n, _ := takers(ms)
	if n > 0 || l.G[0].W != 2 || l.G[0].L > 1 || t+1 == len(r.tricks) {
		return 0
	}
	m := marks(1 + small(ms))
	m.add(l.N == 3, 3)
	m.add(game.Rank(ms[0].did.Play.C[l.N-1]) == 14, 1)
	have := 0
	for i := range ms[1:] {
		if suited(ms[i+1].hand(), x, l.Suit) >= int(l.N) {
			have++
		}
	}
	m.add(have >= 2, 2)
	return float64(m)
}

// several cards at once, but somebody beats one of them.
func marksFail(r *record, t int) float64 {
	ms := r.tricks[t]
	l := &ms[1].Lead
	if ms[1].Attempted.N == 0 || ms[1].Attempted.N > 4 || l.Suit == game.Trump || !quiet(r, t) {
		return 0
	}
	n, _ := takers(ms)
	m := marks(1 + small(ms))
	m.add(ms[1].Attempted.N <= 3, 2)
	m.add(l.N == 1, 1)
	m.add(n == 1, 3)
	after := r.after(t)
	m.add(after.Ctx.Group[after.Trick[after.BestSeat].C[0]] == l.Suit, 2)
	return float64(m)
}

// the bids and the kitty: a pair beats a single card and gets a third one.
func marksBids(r *record, t int) float64 {
	if t > 0 || r.end.Redeals > 0 || r.end.Landlord != 0 {
		return 0
	}
	over, more := 0, 0
	for _, b := range r.bids {
		switch {
		case b.Decl.Player == b.ToAct:
			more++
		case b.Decl.Player >= 0:
			over++
		}
	}
	if over != 1 || len(r.bids) > 4 {
		return 0
	}
	m := marks(1)
	m.add(more == 1, 3)
	m.add(len(r.bids) == 3, 1)
	pts := r.end.Buried.Points()
	m.add(pts > 0 && pts <= 15, 2)
	gone := 0
	for g := range uint8(game.Trump) {
		if int(g) != r.end.Ctx.Suit && suited(r.tricks[0][0].hand(), r.end.Ctx, g) == 0 {
			gone++
		}
	}
	m.add(gone == 1, 2)
	return float64(m)
}

// a friend comes out, and somebody else plays the same card too late.
func marksFriend(r *record, t int) float64 {
	ms := r.tricks[t]
	start, after := &ms[0].State, r.after(t)
	if t > 3 || start.Landlord != 0 || start.Friends != 0 {
		return 0
	}
	who, card := -1, game.Card(0)
	for i := range start.NCalls {
		if start.Slots[i] < 0 && after.Slots[i] >= 0 {
			if who >= 0 {
				return 0
			}
			who, card = int(after.Slots[i]), start.Calls[i].Card
		}
	}
	if who < 0 || start.Calls[0].Card == start.Calls[1].Card {
		return 0
	}
	late := false
	for p := range start.Cfg.Players {
		if p != who && p != 0 && slices.Contains(after.Trick[p].Cards(), card) {
			late = true
		}
	}
	if !late {
		return 0
	}
	m := marks(10 - 2*t)
	m.add(ms[1].Lead.N == 1, 3)
	m.add(start.PointsWon[who] > 0, 2)
	m.add(int(after.BestSeat) == who, 2)
	return float64(m)
}

// the last trick decides the round, and the buried points with it.
func marksEnd(r *record, t int) float64 {
	s, res := &r.end, r.end.Result
	if t+1 < len(r.tricks) || res.LandlordWon || res.KittyMult == 0 || res.KittyPoints == 0 {
		return 0
	}
	goal := s.Cfg.Rows[3]
	if res.Points-int(s.TrickPts)-res.KittyPoints*res.KittyMult >= goal || res.Points-res.KittyPoints*res.KittyMult >= goal {
		return 0 // they would have won without the kitty
	}
	m := marks(1)
	m.add(res.KittyMult == 4, 3)
	m.add(res.KittyPoints <= 15, 1)
	m.add(s.Lead.N <= 2, 2)
	m.add(res.Gain == 0, 1)
	m.add(len(res.Team) == 1+s.Cfg.Friends, 2)
	return float64(m)
}

// scenes are the places that the lessons show.
var scenes = map[string]scene{
	"points":  {26, 5, marksPoints},
	"trick":   {22518, 8, marksTrick},
	"ruff":    {5295, 10, marksRuff},
	"pair":    {34950, 6, marksPair},
	"triple":  {51954, 2, marksTriple},
	"tractor": {16086, 3, marksTractor},
	"throw":   {157, 7, marksThrow},
	"fail":    {45043, 10, marksFail},
	"bids":    {17578, 0, marksBids},
	"friend":  {29853, 2, marksFriend},
	"end":     {6046, 12, marksEnd},
}
