package bot

import (
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"

	"ffl/internal/game"
)

// Search picks plays by simulation: it deals the hidden cards in ways that fit
// what its seat knows, plays every candidate out on the same deals with the
// rule-based bot, and keeps the best average.
type Search struct {
	Rules   *Rules
	Worlds  int     // deals per decision
	Keep    int     // candidates taken from the rule-based bot
	Margin  float64 // standard errors a candidate must gain to replace the rule-based choice
	Workers int     // goroutines per decision
	rng     *rand.Rand
}

func NewSearch(w Weights, worlds int, seed uint64) *Search {
	return &Search{NewRules(w), worlds, 8, 1, 1, rand.New(rand.NewPCG(seed, 5))}
}

// Eval is a candidate with what the simulations say about it, seen from the
// seat to act.
type Eval struct {
	Action game.Action
	Rule   float64 // the rule-based bot's score
	N      int     // deals played out
	Value  float64 // levels, smoothed by points
	Swing  float64 // levels
	Win    float64 // chance that my side wins the round
	Points float64 // expected peasant points
	Behind float64 // Value lost against the best candidate, on the same deals
	SE     float64 // standard error of Behind
	vals   []float64
}

// Candidates lists the options of a decision with their rule-based scores,
// best first.
func (b *Rules) Candidates(v game.View) []Option {
	var out []Option
	switch v.Phase() {
	case game.Deal:
		mine := b.Act(v)
		for _, a := range append(v.DeclareOptions(), game.Action{Kind: game.Pass}) {
			s := 0.0
			if a == mine {
				s = 1
			}
			out = append(out, Option{a, s})
		}
	case game.Bury:
		out = b.Buries(v)
	case game.CallPhase:
		out = b.Calls(v)
	default:
		out = b.Plays(v)
	}
	slices.SortStableFunc(out, func(x, y Option) int {
		switch {
		case x.Score > y.Score:
			return -1
		case x.Score < y.Score:
			return 1
		}
		return 0
	})
	return out
}

func (b *Search) Act(v game.View) game.Action {
	if v.Phase() == game.PlayPhase {
		if p, ok := only(v); ok {
			return playing(p)
		}
	}
	opts := b.Rules.Candidates(v)
	if len(opts) > b.Keep {
		opts = opts[:b.Keep]
	}
	if len(opts) == 1 {
		return opts[0].Action
	}
	evals := b.Eval(v, opts, true)
	best := &evals[0]
	for i := range evals {
		if e := &evals[i]; e.Action == opts[0].Action && e.Behind <= b.Margin*e.SE {
			return e.Action
		}
	}
	return best.Action
}

// Eval plays the options out and returns them best first. With halving, weak
// options drop out early and end up with fewer deals.
func (b *Search) Eval(v game.View, opts []Option, halving bool) []Eval {
	evals := make([]Eval, len(opts))
	for i, o := range opts {
		evals[i] = Eval{Action: o.Action, Rule: o.Score, vals: make([]float64, b.Worlds)}
	}
	prior := NewPrior(v, &b.Rules.W)
	live := make([]*Eval, len(evals))
	for i := range evals {
		live[i] = &evals[i]
	}
	stages := 1
	if halving && len(opts) > 2 && b.Worlds >= 16 {
		stages = 3
	}
	done := 0
	for st := 1; st <= stages; st++ {
		to := b.Worlds * st * st / (stages * stages)
		if st == stages {
			to = b.Worlds
		}
		b.stage(v, live, &prior, done, to)
		done = to
		for _, e := range live {
			e.Value = mean(e.vals[:e.N])
		}
		slices.SortStableFunc(live, func(x, y *Eval) int {
			if x.Value > y.Value {
				return -1
			} else if x.Value < y.Value {
				return 1
			}
			return 0
		})
		if st < stages {
			live = live[:max(2, (len(live)+1)/2)]
		}
	}
	best := live[0]
	for i := range evals {
		e := &evals[i]
		e.Swing /= float64(e.N)
		e.Win /= float64(e.N)
		e.Points /= float64(e.N)
		var sum, sq float64
		for k, x := range e.vals[:e.N] {
			d := best.vals[k] - x
			sum += d
			sq += d * d
		}
		n := float64(e.N)
		e.Behind = sum / n
		if n > 1 {
			e.SE = math.Sqrt(max(sq/n-e.Behind*e.Behind, 0) / (n - 1))
		}
	}
	// Options that got further come first, then by value.
	slices.SortStableFunc(evals, func(x, y Eval) int {
		if x.N != y.N {
			return y.N - x.N
		}
		if x.Value > y.Value {
			return -1
		} else if x.Value < y.Value {
			return 1
		}
		return 0
	})
	return evals
}

func mean(xs []float64) float64 {
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// stage plays worlds from..to for the live options.
func (b *Search) stage(v game.View, live []*Eval, prior *game.Prior, from, to int) {
	base := b.rng.Uint64()
	var mu sync.Mutex
	var next atomic.Int64
	next.Store(int64(from))
	work := func() {
		sum := make([]Eval, len(live))
		for {
			k := int(next.Add(1)) - 1
			if k >= to {
				break
			}
			r := rand.New(rand.NewPCG(base, uint64(k)))
			world := v.Sample(r, prior)
			for i, e := range live {
				s := world
				s.Do(&e.Action)
				res := Finish(&s, b.Rules)
				e.vals[k] = Value(s.Cfg, res, int(v.Seat))
				sum[i].N++
				sw := res.SwingFor(int(v.Seat))
				sum[i].Swing += sw
				if sw > 0 {
					sum[i].Win++
				}
				sum[i].Points += float64(res.Points)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for i, e := range live {
			e.N += sum[i].N
			e.Swing += sum[i].Swing
			e.Win += sum[i].Win
			e.Points += sum[i].Points
		}
	}
	if b.Workers <= 1 {
		work()
		return
	}
	var wg sync.WaitGroup
	for i := 0; i < b.Workers; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); work() }()
	}
	wg.Wait()
}

// Oracle knows more than a player can: who the friends are or, with Hands, every
// card. It then plays each option out as things really are. Only the lab uses it,
// to measure what information is worth.
type Oracle struct {
	Rules *Rules
	Hands bool
}

func (b *Oracle) Act(v game.View) game.Action {
	s := v.Truth()
	if !b.Hands || s == nil {
		return b.Rules.Act(v)
	}
	var best game.Action
	most := math.Inf(-1)
	for i, o := range b.Rules.Candidates(v) {
		if i == 12 {
			break
		}
		w := *s
		w.Do(&o.Action)
		if x := Value(s.Cfg, Finish(&w, b.Rules), int(v.Seat)); x > most {
			best, most = o.Action, x
		}
	}
	return best
}

// Finish plays a round to the end with one bot in every seat.
func Finish(s *game.State, b Bot) *game.Result {
	for s.Phase != game.Done {
		a := b.Act(s.View(s.ToAct))
		s.Do(&a)
	}
	return s.Result
}

// Value is the swing for a seat, half of it smoothed over the peasant points so
// that a few points matter even far from a score band.
func Value(c *game.Config, r *game.Result, seat int) float64 {
	step := float64(c.Rows[4] - c.Rows[3])
	even := float64(c.Rows[3])
	line := 0.25 + (even-float64(r.Points))/step
	line = min(3, max(-3, line))
	if !r.OnTeam(seat) {
		line = -line
	}
	return 0.5*r.SwingFor(seat) + 0.5*line
}

// NewPrior is what a seat assumes about the hidden cards: landlords rarely bury
// trumps, aces or points, and helpful players tend to hold the called cards.
func NewPrior(v game.View, w *Weights) game.Prior {
	var pr game.Prior
	if v.Phase() != game.PlayPhase {
		return pr
	}
	x := v.Ctx()
	var k [game.NumTypes]float64
	for c := range k {
		card := game.Card(c)
		f := float64(x.Order[c]) / float64(x.NLev[x.Group[c]]-1)
		k[c] = 1 - 0.6*f
		if game.Points(card) > 0 {
			k[c] *= 0.5
		}
		if f == 1 {
			k[c] = 0.05
		}
		if x.IsTrump(card) {
			k[c] = 0.02
		}
	}
	pr.Kitty = &k
	if len(v.Calls()) > 0 {
		pr.Tilt = true
		FriendOdds(v, w, 1, &pr.Friend)
	}
	return pr
}

// Forecast plays a position out from what one seat knows. It returns how often
// the landlord team wins and the mean peasant points.
func (b *Rules) Forecast(v game.View, worlds, workers int, rng *rand.Rand) (win, points float64) {
	prior := NewPrior(v, &b.W)
	base := rng.Uint64()
	var mu sync.Mutex
	var next atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < max(1, workers); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w, p := 0.0, 0.0
			for {
				k := next.Add(1) - 1
				if int(k) >= worlds {
					break
				}
				s := v.Sample(rand.New(rand.NewPCG(base, uint64(k))), &prior)
				r := Finish(&s, b)
				if r.LandlordWon {
					w++
				}
				p += float64(r.Points)
			}
			mu.Lock()
			win += w
			points += p
			mu.Unlock()
		}()
	}
	wg.Wait()
	return win / float64(worlds), points / float64(worlds)
}
