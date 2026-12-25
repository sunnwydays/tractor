package bot

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"

	"ffl/internal/game"
)

// Nets are the networks of the learned bot, one per kind of decision. A missing
// one leaves those decisions to the rule-based bot.
type Nets struct{ Declare, Bury, Call, Play *Net }

func (n *Nets) For(p game.Phase) *Net { return *n.at(p) }

// NewNets makes untrained networks for the given phases that know nothing yet.
func NewNets(h1, h2 int, rng *rand.Rand, phases ...game.Phase) *Nets {
	out := &Nets{}
	b := NewRules(Default())
	for seed := uint64(0); ; seed++ { // walk rounds until every kind has come up
		s := game.NewRound(game.MustConfig(7), seed, nil, 0, 0)
		for s.Phase != game.Done {
			v := s.View(s.ToAct)
			if slices.Contains(phases, s.Phase) && out.For(s.Phase) == nil {
				var q Ask
				q.Fill(b, v, 2, 0, nil)
				if len(q.Acts) > 0 {
					n := NewNet(len(q.State), len(q.Acts[0]), h1, h2)
					n.Init(rng.NormFloat64)
					*out.at(s.Phase) = n
				}
			}
			a := b.Act(v)
			s.Do(&a)
		}
		missing := false
		for _, p := range phases {
			missing = missing || out.For(p) == nil
		}
		if !missing {
			return out
		}
	}
}

// Only keeps the networks named in a list like "call+bury"; "" keeps all.
func (n *Nets) Only(names string) (*Nets, error) {
	if names == "" {
		return n, nil
	}
	out := &Nets{}
	for _, name := range strings.Split(names, "+") {
		i := slices.Index(NetNames[:], name)
		if i < 0 {
			return nil, fmt.Errorf("no network for %q: use declare, bury, call or play", name)
		}
		*out.at(game.Phase(i)) = n.For(game.Phase(i))
	}
	return out, nil
}

func (n *Nets) at(p game.Phase) **Net {
	return [...]**Net{&n.Declare, &n.Bury, &n.Call, &n.Play}[p]
}

// Learned takes the options the rule-based bot considers and lets a network,
// taught by self-play, choose among them.
type Learned struct {
	Rules *Rules
	Nets  *Nets
	Keep  int // options looked at
}

func NewLearned(nets *Nets) *Learned { return &Learned{NewRules(Default()), nets, 10} }

// Ask is a decision written out for a network.
type Ask struct {
	State vec
	Acts  [][]float32
	Opts  []Option // in the rule-based bot's order
	pass  Pass
	buf   vec
	at    []int
}

// Fill writes out the decision of a view: its keep best options and, if rng is
// given, a few random others to learn from.
func (q *Ask) Fill(b *Rules, v game.View, keep, extra int, rng *rand.Rand) {
	q.State, q.Acts, q.Opts, q.buf = q.State[:0], q.Acts[:0], q.Opts[:0], q.buf[:0]
	switch v.Phase() {
	case game.Deal:
		declaring(&q.State, v)
		for _, o := range b.Candidates(v) {
			if o.Action.Kind == game.Pass && v.Closing() && v.Decl().Player < 0 {
				continue // somebody has to
			}
			q.add(o, func(f *vec) { whatDeclare(f, v, &o) })
		}
		return
	case game.PlayPhase:
		r := newRead(v, &b.W)
		defer r.done()
		cs := r.cands()
		r.look(&q.State)
		slots := r.slots()
		for _, i := range q.pick(len(cs), keep, extra, rng) {
			c := &cs[i]
			q.add(Option{playing(c.play), c.score}, func(f *vec) { r.what(f, c, i, cs[0].score, &slots) })
		}
		return
	}
	r := newRead(v, &b.W)
	defer r.done()
	what, opts := (*read).whatCall, []Option(nil)
	if v.Phase() == game.Bury {
		what, opts = (*read).whatBury, b.manyBuries(v)
	} else {
		opts = b.Candidates(v)
	}
	r.look(&q.State)
	slots := r.slots()
	for _, i := range q.pick(len(opts), 2*keep, 2*extra, rng) {
		q.add(opts[i], func(f *vec) { what(r, f, &opts[i], i, opts[0].Score, &slots) })
	}
}

func (q *Ask) add(o Option, write func(f *vec)) {
	from := len(q.buf)
	write(&q.buf)
	q.Acts = append(q.Acts, q.buf[from:len(q.buf):len(q.buf)])
	q.Opts = append(q.Opts, o)
}

// pick returns the first keep places of n and extra different ones after them.
func (q *Ask) pick(n, keep, extra int, rng *rand.Rand) []int {
	q.at = q.at[:0]
	for i := 0; i < min(n, keep); i++ {
		q.at = append(q.at, i)
	}
	for i := 0; i < extra && n > keep; i++ {
		if j := keep + rng.IntN(n-keep); !slices.Contains(q.at, j) {
			q.at = append(q.at, j)
		}
	}
	return q.at
}

// manyBuries adds plans that hide points, and plans that avoid them, to the ones
// the rule-based bot considers.
func (b *Rules) manyBuries(v game.View) []Option {
	out := b.Candidates(v)
	for _, pts := range []float64{-0.5, 3} {
		other := *b
		other.W.BuryPoint = pts
		for _, o := range other.Buries(v) {
			if !slices.ContainsFunc(out, func(p Option) bool { return p.Action == o.Action }) {
				o.Score = out[len(out)-1].Score - 1
				out = append(out, o)
			}
		}
	}
	return out
}

// Rate scores the options with a network.
func (q *Ask) Rate(n *Net) []float32 { return n.Score(q.State, q.Acts, &q.pass) }

var asks = sync.Pool{New: func() any { return new(Ask) }}

func (b *Learned) Act(v game.View) game.Action {
	net := b.Nets.For(v.Phase())
	if net == nil {
		return b.Rules.Act(v)
	}
	if v.Phase() == game.PlayPhase {
		if p, ok := only(v); ok {
			return playing(p)
		}
	}
	q := asks.Get().(*Ask)
	defer asks.Put(q)
	q.Fill(b.Rules, v, b.Keep, 0, nil)
	best := 0
	if len(q.Opts) > 1 {
		out := q.Rate(net)
		for i, x := range out {
			if x > out[best] {
				best = i
			}
		}
	}
	return q.Opts[best].Action
}

// Candidates lists the options of a decision with the levels the network thinks
// they are worth against each other, best first.
func (b *Learned) Candidates(v game.View) []Option {
	net := b.Nets.For(v.Phase())
	if net == nil {
		out := b.Rules.Candidates(v)
		for i := range out {
			out[i].Score = Unrated // the rules don't score in levels
		}
		return out
	}
	q := asks.Get().(*Ask)
	defer asks.Put(q)
	q.Fill(b.Rules, v, b.Keep, 0, nil)
	out := slices.Clone(q.Opts)
	for i, x := range q.Rate(net) {
		out[i].Score = float64(x)
	}
	slices.SortStableFunc(out, func(x, y Option) int { return cmp.Compare(y.Score, x.Score) })
	return out
}

//go:embed nets
var netFiles embed.FS

// Trained returns the networks that "ff learn" made.
var Trained = sync.OnceValue(func() *Nets {
	dir, err := fs.Sub(netFiles, "nets")
	if err != nil {
		panic(err)
	}
	n, err := LoadNets(dir)
	if err != nil {
		panic(err)
	}
	return n
})

// NetNames are the network files by phase.
var NetNames = [...]string{"declare", "bury", "call", "play"}

// LoadNets reads the networks in a folder. Files that aren't there are left out.
func LoadNets(dir fs.FS) (*Nets, error) {
	out := &Nets{}
	for i, name := range NetNames {
		b, err := fs.ReadFile(dir, name+".net")
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		if *out.at(game.Phase(i)), err = ReadNet(b); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return out, nil
}

// LearningCurve is how the networks did while they learned, as "ff learn" wrote
// it down in JSON.
func LearningCurve() []byte {
	b, err := netFiles.ReadFile("nets/curve.json")
	if err != nil {
		return []byte("[]")
	}
	return b
}
