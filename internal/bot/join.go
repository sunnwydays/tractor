package bot

import (
	"math"
	"math/rand/v2"

	"ffl/internal/game"
)

// Shows reports whether a play fills an open call, which puts the seat on the
// landlord's team. The 2nd ace played does and the 1st doesn't, when only the
// 2nd is called.
func Shows(v game.View, p *game.Play) bool {
	if v.IsLandlord() {
		return false
	}
	for i, call := range v.Calls() {
		if v.Slot(i) >= 0 {
			continue
		}
		k := 0
		for _, c := range p.Cards() {
			if c == call.Card {
				k++
			}
		}
		if k > 0 && v.Copies(i)+k >= int(call.Ordinal) {
			return true
		}
	}
	return false
}

// Dilemma returns the best play that shows the seat's called card and the best
// that keeps it. ok is false unless there is one of each, and once it is settled
// that the seat is on the landlord's team.
func (b *Rules) Dilemma(v game.View) (show, keep Option, ok bool) {
	if v.Phase() != game.PlayPhase || v.IsLandlord() {
		return
	}
	holds, hidden := false, v.Unseen()
	for i, call := range v.Calls() {
		mine := int(v.Hand()[call.Card])
		switch {
		case v.Slot(i) == v.Seat:
			return // has joined them
		case v.Slot(i) >= 0 || mine == 0:
		case hidden[call.Card] > 0:
			holds = true
		case v.Copies(i)+mine >= int(call.Ordinal):
			return // will join them, as nobody else can
		}
	}
	if !holds {
		return
	}
	show.Score, keep.Score = math.Inf(-1), math.Inf(-1)
	b.eachPlay(v, func(p *game.Play, score float64) {
		best := &keep
		if Shows(v, p) {
			best = &show
		}
		if score > best.Score {
			*best = Option{playing(*p), score}
		}
	})
	return show, keep, !math.IsInf(show.Score, -1) && !math.IsInf(keep.Score, -1)
}

// Lead is how many points more the landlord and the known friends have than
// everybody else, with those on the table for whoever is winning the trick. The
// points of the seat that asks are left out while it could still join either side.
func Lead(v game.View) int {
	known := v.Known()
	for i := range v.Calls() {
		if s := v.Slot(i); s >= 0 {
			known |= 1 << s // may have shown the card in this very trick
		}
	}
	sum := 0
	for p := int8(0); int(p) < v.Cfg().Players; p++ {
		if known>>p&1 == 1 {
			sum += v.PointsWon(p)
		} else if p != v.Seat {
			sum -= v.PointsWon(p)
		}
	}
	if v.TrickN() > 0 {
		if p, _ := v.Best(); known>>p&1 == 1 {
			sum += v.TrickPts()
		} else {
			sum -= v.TrickPts()
		}
	}
	return sum
}

// Mark is the lead from which showing a called card pays for the one who holds
// it, as measured with "ff report -only timing". With 8 players the landlord has
// three friends and wins most rounds, so there it is enough not to be behind.
func Mark(players int) int { return [...]int{7: 40, 8: 0, 9: 20}[players] }

// Joiner is the rule bot with a habit that the network came up with by itself.
// While its called card is open it looks at who is winning, shows the card once
// the landlord is ahead, and keeps it until then.
type Joiner struct {
	*Rules
	Ahead func(v game.View) bool
}

// JoinByCount goes by the points taken so far: the landlord is ahead with a lead
// of mark, which depends on the number of players.
func JoinByCount(w Weights, mark func(players int) int) *Joiner {
	return &Joiner{NewRules(w), func(v game.View) bool { return Lead(v) >= mark(v.Cfg().Players) }}
}

// JoinByTrial plays the round out on deals that fit what the seat knows: the
// landlord is ahead when that side wins at least half of them.
func JoinByTrial(w Weights, worlds int, seed uint64) *Joiner {
	b := NewRules(w)
	return &Joiner{b, func(v game.View) bool {
		win, _ := b.Forecast(v, worlds, 1, rand.New(rand.NewPCG(seed, uint64(v.TrickNo()))))
		return win >= 0.5
	}}
}

func (b *Joiner) Act(v game.View) game.Action {
	show, keep, ok := b.Dilemma(v)
	switch {
	case !ok:
		return b.Rules.Act(v)
	case b.Ahead(v):
		return show.Action
	}
	return keep.Action
}
