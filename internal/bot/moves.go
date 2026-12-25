// Package bot holds the players: the ported GreedyBot, the weighted rule-based
// bot, and the search bot. Bots only see a game.View.
package bot

import (
	"fmt"
	"math"

	"ffl/internal/game"
)

// Bot picks an action for the seat of the view, when it is that seat's turn.
type Bot interface {
	Act(v game.View) game.Action
}

type costs = [game.NumTypes]float64

func playing(p game.Play) game.Action { return game.Action{Kind: game.PlayCards, Play: p} }

// cheapest moves n cards from the hand to the play, lowest cost first. suit < 0
// takes any card.
func cheapest(h *game.Hand, x *game.Ctx, suit, n int, cost *costs, out *game.Play) {
	for n > 0 {
		best, bc := -1, math.Inf(1)
		if suit >= 0 {
			for _, c := range x.Cards[suit] {
				if h[c] > 0 && cost[c] < bc {
					best, bc = int(c), cost[c]
				}
			}
		} else {
			for c, k := range h {
				if k > 0 && cost[c] < bc {
					best, bc = c, cost[c]
				}
			}
		}
		if best < 0 {
			return
		}
		h[best]--
		n--
		out.Add(game.Card(best), 1)
	}
}

// typeAt is the cheapest card type at an order held at least w times, or -1.
// Unless split, exactly three copies don't count as a pair.
func typeAt(h *game.Hand, x *game.Ctx, g, o int, w uint8, split bool, cost *costs) int {
	best := -1
	for _, c := range x.Lev[g][o] {
		if k := h[c]; k >= w && (w != 2 || split || k != 3) && (best < 0 || cost[c] < cost[best]) {
			best = int(c)
		}
	}
	return best
}

// follow builds the cheapest legal answer to a lead.
func follow(hand *game.Hand, l *game.Lead, x *game.Ctx, split bool, cost *costs) game.Play {
	h := *hand
	g, n := int(l.Suit), int(l.N)
	var out game.Play
	held := 0
	for _, c := range x.Cards[g] {
		held += int(h[c])
	}
	if held <= n {
		for _, c := range x.Cards[g] {
			out.Add(c, int(h[c]))
			h[c] = 0
		}
		cheapest(&h, x, -1, n-held, cost, &out)
		return out
	}
	if l.G[0].W > 1 {
		structure(&h, l, x, split, cost, &out)
	}
	cheapest(&h, x, g, n-int(out.N), cost, &out)
	if l.NG > 1 || l.G[0].L > 1 {
		if !game.LegalFollow(&out, hand, l, x, split) {
			return repair(hand, l, x, split, cost)
		}
	}
	return out
}

// structure takes the tractors, triples and pairs the lead asks for.
func structure(h *game.Hand, l *game.Lead, x *game.Ctx, split bool, cost *costs, out *game.Play) {
	g := int(l.Suit)
	take := func(c int, w uint8) {
		h[c] -= w
		out.Add(game.Card(c), int(w))
	}
	for _, q := range l.G[:l.NG] {
		if q.W == 1 {
			continue
		}
		units := int(q.L)
		if units > 1 {
			at, bc := -1, math.Inf(1)
			for lo := 0; lo+units <= x.NLev[g]; lo++ {
				sum := 0.0
				for o := lo; o < lo+units; o++ {
					c := typeAt(h, x, g, o, q.W, split, cost)
					if c < 0 {
						sum = math.Inf(1)
						break
					}
					sum += cost[c]
				}
				if sum < bc {
					at, bc = lo, sum
				}
			}
			if at >= 0 {
				for o := at; o < at+units; o++ {
					take(typeAt(h, x, g, o, q.W, split, cost), q.W)
				}
				continue
			}
		}
		for ; units > 0; units-- {
			best := -1
			if q.W == 3 {
				for _, c := range x.Cards[g] {
					if h[c] >= 3 && (best < 0 || cost[c] < cost[best]) {
						best = int(c)
					}
				}
				if best >= 0 {
					take(best, 3)
					continue
				}
			}
			for _, c := range x.Cards[g] {
				k := h[c]
				if k < 2 || !split && k == 3 {
					continue
				}
				if best < 0 || k < h[best] || k == h[best] && cost[c] < cost[best] {
					best = int(c)
				}
			}
			if best >= 0 {
				take(best, 2)
			}
		}
	}
}

// repair handles leads where taking the cheapest structure first broke a bigger
// one: retry without costs, then keep whatever is legal.
func repair(hand *game.Hand, l *game.Lead, x *game.Ctx, split bool, cost *costs) game.Play {
	for try := 0; try < 4; try++ {
		h := *hand
		var flat costs
		for c := range flat {
			o := float64(x.Order[c])
			flat[c] = [4]float64{o, -o, -cost[c], -float64(hand[c])*100 + o}[try]
		}
		var out game.Play
		structure(&h, l, x, split, &flat, &out)
		cheapest(&h, x, int(l.Suit), int(l.N)-int(out.N), cost, &out)
		if game.LegalFollow(&out, hand, l, x, split) {
			return out
		}
	}
	// Search all choices from the suit; only odd throws of several tractors get here.
	var out game.Play
	var try func(i, left int, p game.Play) bool
	cs := x.Cards[l.Suit]
	try = func(i, left int, p game.Play) bool {
		if left == 0 {
			if game.LegalFollow(&p, hand, l, x, split) {
				out = p
				return true
			}
			return false
		}
		if i == len(cs) {
			return false
		}
		for k := min(left, int(hand[cs[i]])); k >= 0; k-- {
			q := p
			q.Add(cs[i], k)
			if try(i+1, left-k, q) {
				return true
			}
		}
		return false
	}
	if !try(0, int(l.N), game.Play{}) {
		panic(fmt.Sprintf("no legal follow: rank %d suit %d lead %v hand %v", x.Rank, x.Suit, l.G[:l.NG], game.PlayOf(suitCards(hand, x, int(l.Suit))...)))
	}
	return out
}

// eachWinner calls f for every one-structure answer from suit g that tops
// minTop, lowest first. A throw only gets its single best answer.
func eachWinner(h *game.Hand, l *game.Lead, x *game.Ctx, g, minTop int, cost *costs, f func(p game.Play, top int)) {
	if l.NG > 1 {
		if p, top, ok := game.MatchHighest(h, l, x, uint8(g)); ok && top > minTop {
			f(p, top)
		}
		return
	}
	q := l.G[0]
	for top := max(minTop+1, int(q.L)-1); top < x.NLev[g]; top++ {
		var p game.Play
		for o := top - int(q.L) + 1; o <= top; o++ {
			c := typeAt(h, x, g, o, q.W, true, cost)
			if c < 0 {
				p.N = 0
				break
			}
			p.Add(game.Card(c), int(q.W))
		}
		if p.N > 0 {
			f(p, top)
		}
	}
}

// eachGroup calls f for every structure (no throws) held in suit g.
func eachGroup(h *game.Hand, x *game.Ctx, g int, f func(q game.Group, p game.Play)) {
	for o := 0; o < x.NLev[g]; o++ {
		for _, c := range x.Lev[g][o] {
			for w := uint8(1); w <= h[c]; w++ {
				var p game.Play
				p.Add(c, int(w))
				f(game.Group{W: w, L: 1, Top: uint8(o)}, p)
			}
		}
		for w := uint8(2); w <= 3; w++ {
			var p game.Play
			for lo := o; lo >= 0 && o-lo < 8; lo-- {
				c := -1
				for _, t := range x.Lev[g][lo] {
					if h[t] >= w && (c < 0 || h[t] < h[c]) {
						c = int(t)
					}
				}
				if c < 0 {
					break
				}
				p.Add(game.Card(c), int(w))
				if lo < o {
					f(game.Group{W: w, L: uint8(o - lo + 1), Top: uint8(o)}, p)
				}
			}
		}
	}
}

// suitCards lists the cards held in an effective suit, low to high.
func suitCards(h *game.Hand, x *game.Ctx, g int) (out []game.Card) {
	for _, c := range x.Cards[g] {
		for k := h[c]; k > 0; k-- {
			out = append(out, c)
		}
	}
	return
}
