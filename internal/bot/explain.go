package bot

import (
	"slices"

	"ffl/internal/game"
)

// Part is one of the things that a play's score is made of.
type Part int

const (
	PartTrick  Part = iota // points my side can expect from the trick
	PartHand               // minus what the cards are worth in hand
	PartPair               // minus breaking up a pair or triple
	PartLead               // holding the lead for the next trick
	PartShow               // playing a called card
	PartVoid               // running out of a suit while holding trumps
	PartTrumps             // leading trumps
	PartLong               // leading from a long suit
	PartMany               // leading several cards at once
	PartFish               // the landlord leading the called suit
	PartCash               // leading a lone ace early
	NumParts
)

// Weighed is a play with all that the bot held for and against it.
type Weighed struct {
	Play   game.Play
	Score  float64           // the highest one is played
	Parts  [NumParts]float64 // add up to Score
	Win    float64           // chance that my side wins the trick
	Stands float64           // chance that no enemy still to act takes the trick
	Stake  float64           // points expected in the trick
	Safe   float64           // chance that nobody can beat a part of a throw, 1 for other plays
}

// Mind is what the bot made of a play decision.
type Mind struct {
	Plays []Weighed // best first
	With  bool      // it plays for the landlord's side
	Side  []float64 // chance that each seat is on its own side
}

// Explain weighs a play decision as Act does and keeps all the parts. Plays is
// empty when there was nothing to decide.
func (b *Rules) Explain(v game.View) Mind {
	r := newRead(v, &b.W)
	defer r.done()
	m := Mind{With: r.ll, Side: slices.Clone(r.side[:r.n])}
	if _, ok := only(v); ok {
		return m
	}
	for _, c := range r.cands() {
		m.Plays = append(m.Plays, r.parts(&c))
	}
	return m
}

// parts takes the score of a candidate apart.
func (r *read) parts(c *cand) Weighed {
	w, p, f := r.w, &c.play, &c.f
	out := Weighed{Play: *p, Score: c.score, Win: f.win, Stands: f.stands, Stake: f.pts, Safe: f.safe}
	s := &out.Parts
	s[PartTrick] = f.win * f.pts
	for i, q := range p.Cards() {
		s[PartHand] -= r.keep[q]
		k := 0
		for _, o := range p.Cards() {
			if o == q {
				k++
			}
		}
		if have := int(r.h[q]); have >= 2 && k < have && (i == 0 || p.C[i-1] != q) {
			s[PartPair] -= w.KeepPair
		}
	}
	void := *w
	void.Reveal, void.RevealRace = 0, 0
	r.w = &void
	s[PartVoid] = r.extras(p)
	r.w = w
	s[PartShow] = f.extras - s[PartVoid]

	n, all := int(p.N), r.v.HandN(r.me)
	if r.v.TrickN() > 0 {
		if _, best := r.v.Best(); n < all && game.PlayKey(p, r.v.Lead(), r.x) > best {
			s[PartLead] = w.Tempo * f.stands
		}
		return out
	}
	if n < all {
		s[PartLead] = w.Tempo * f.stands
	}
	s[PartMany] = w.LeadMany * float64(n-1)
	g := int(r.x.Group[p.C[0]])
	switch {
	case g == game.Trump && r.ll:
		s[PartTrumps] = w.DrawLL * float64(n)
	case g == game.Trump:
		s[PartTrumps] = w.DrawP * float64(n)
	default:
		s[PartLong] = w.LeadLong * float64(r.cnt[g])
		if w.Cash != 0 && n == 1 && r.cashes(p.C[0], g) {
			s[PartCash] = w.Cash
		}
		if calls := r.v.Calls(); r.v.IsLandlord() && r.nOpen > 0 && g == int(r.x.Group[calls[0].Card]) && r.open[p.C[0]] == 0 {
			s[PartFish] = w.Fish
		}
	}
	for i := range s { // a throw counts as far as it is likely to stand
		s[i] *= f.safe
	}
	return out
}
