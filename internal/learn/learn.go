// Package learn teaches the networks of the learned bot by self-play. For a
// decision met in play it tries every option, plays each one out on the same
// cards, and moves the network towards the options that did better.
package learn

import (
	"context"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"runtime"
	"strings"
	"sync"
	"time"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

// sample is one decision with how every option turned out, less their average.
type sample struct {
	state []float32
	acts  [][]float32
	gain  []float32
}

// course is one kind of decision being learned.
type course struct {
	net  *bot.Net
	keep []sample // the most recent decisions, in a ring
	at   int
	size int
	adam adam
	seen int
}

func (c *course) add(ss []sample) {
	c.seen += len(ss)
	for _, s := range ss {
		if len(c.keep) < c.size {
			c.keep = append(c.keep, s)
			continue
		}
		c.keep[c.at] = s
		c.at = (c.at + 1) % c.size
	}
}

// Point is a test along the way.
type Point struct {
	Minutes   float64 `json:"minutes"`
	Decisions int     `json:"decisions"` // studied so far
	Diff      float64 `json:"diff"`      // levels a round over the rule-based bot, one seat
	CI        float64 `json:"ci"`
}

// Learner trains networks by self-play.
type Learner struct {
	Nets  *bot.Nets // being trained, and played with
	Roll  bot.Bot   // plays the options out, unless there is a Mix
	Mix   []bot.Bot // others to share the table with: half the seats, who also play the options out
	Seed  uint64    // next unused training deal
	Rate  float64   // learning rate at the start
	Share float64   // share of the card plays that are studied
	Keep  int       // options tried per card play, besides random ones
	Extra int
	Memo  int // card plays kept to learn from
	Log   io.Writer
	Curve []Point
	Save  func() error // called after every test, may be nil

	course [4]*course // by phase: declare, bury, call, play
}

func (l *Learner) init() {
	if l.course[0] != nil {
		return
	}
	for i := range l.course {
		size := l.Memo / 4
		if i == int(game.PlayPhase) {
			size = l.Memo
		}
		l.course[i] = &course{net: l.Nets.For(game.Phase(i)), size: size}
	}
}

// study plays rounds and collects decisions, by phase.
func (l *Learner) study(rounds int) (out [4][]sample) {
	var mu sync.Mutex
	from := l.Seed
	l.Seed += uint64(rounds)
	mind := bot.NewLearned(l.Nets)
	lab.Parallel(context.Background(), rounds, 8, func(lo, hi int) {
		var mine [4][]sample
		var q bot.Ask
		var act, roll [game.MaxPlayers]bot.Bot
		for i := lo; i < hi; i++ {
			seed := from + uint64(i)
			r := rand.New(rand.NewPCG(seed, 71))
			st := lab.Deal(game.MustConfig([]int{7, 7, 8, 9}[r.IntN(4)]), seed)
			for p := range act {
				act[p], roll[p] = mind, l.Roll
				if len(l.Mix) > 0 {
					if roll[p] = mind; r.IntN(2) == 0 {
						act[p] = l.Mix[r.IntN(len(l.Mix))]
						roll[p] = act[p]
					}
				}
			}
			for st.Phase != game.Done {
				v := st.View(st.ToAct)
				a := act[st.ToAct].Act(v)
				if act[st.ToAct] != bot.Bot(mind) {
					st.Do(&a)
					continue
				}
				share := 1.0
				switch st.Phase {
				case game.Deal:
					share = 0.4
				case game.PlayPhase:
					share = l.Share
				}
				if l.course[st.Phase].net != nil && r.Float64() < share {
					q.Fill(mind.Rules, v, l.Keep, l.Extra, r)
					if len(q.Opts) > 1 {
						mine[st.Phase] = append(mine[st.Phase], tryAll(st, &q, &roll))
					}
					// Now and then go on with another option, to meet more situations.
					if r.IntN(4) == 0 {
						a = q.Opts[r.IntN(min(4, len(q.Opts)))].Action
					}
				}
				st.Do(&a)
			}
		}
		mu.Lock()
		for i := range out {
			out[i] = append(out[i], mine[i]...)
		}
		mu.Unlock()
	})
	return out
}

// tryAll plays every option out on the real cards, with a bot for every seat.
func tryAll(st *game.State, q *bot.Ask, table *[game.MaxPlayers]bot.Bot) sample {
	s := sample{state: append([]float32(nil), q.State...)}
	sum := float32(0)
	for i := range q.Opts {
		w := *st
		w.Do(&q.Opts[i].Action)
		for w.Phase != game.Done {
			a := table[w.ToAct].Act(w.View(w.ToAct))
			w.Do(&a)
		}
		x := float32(bot.Value(w.Cfg, w.Result, int(st.ToAct)))
		s.acts = append(s.acts, append([]float32(nil), q.Acts[i]...))
		s.gain = append(s.gain, x)
		sum += x
	}
	for i := range s.gain {
		s.gain[i] -= sum / float32(len(s.gain))
	}
	return s
}

// adam is the state of the Adam optimizer for one network.
type adam struct {
	m, v []float32
	t    int
}

func (a *adam) step(n, g *bot.Net, rate float64) {
	if a.m == nil {
		a.m, a.v = make([]float32, len(n.P)), make([]float32, len(n.P))
	}
	a.t++
	lr := float32(rate * math.Sqrt(1-math.Pow(0.999, float64(a.t))) / (1 - math.Pow(0.9, float64(a.t))))
	for i, d := range g.P {
		a.m[i] += 0.1 * (d - a.m[i])
		a.v[i] += 0.001 * (d*d - a.v[i])
		n.P[i] -= lr * a.m[i] / (float32(math.Sqrt(float64(a.v[i]))) + 1e-6)
	}
}

// teach runs batches over the kept decisions. It returns the share of the
// spread between options that the network explains.
func (c *course) teach(batches int, rate float64, rng *rand.Rand) float64 {
	const size = 512
	n := c.net
	workers := max(1, runtime.GOMAXPROCS(0)-1)
	grads := make([]*bot.Net, workers)
	for i := range grads {
		grads[i] = bot.NewNet(n.State, n.Action, n.H1, n.H2)
	}
	loss, base := make([]float64, workers), make([]float64, workers)
	pick := make([]int, size)
	for b := 0; b < batches; b++ {
		for i := range pick {
			pick[i] = rng.IntN(len(c.keep))
		}
		var wg sync.WaitGroup
		for w := range grads {
			wg.Add(1)
			go func() {
				defer wg.Done()
				g := grads[w]
				clear(g.P)
				var p bot.Pass
				var slope []float32
				for _, k := range pick[w*size/workers : (w+1)*size/workers] {
					s := &c.keep[k]
					out := n.Score(s.state, s.acts, &p)
					mean, m := float32(0), float32(len(out))
					for _, x := range out {
						mean += x / m
					}
					slope = slope[:0]
					for i, x := range out {
						e := x - mean - s.gain[i]
						loss[w] += float64(e * e / m)
						base[w] += float64(s.gain[i] * s.gain[i] / m)
						slope = append(slope, e/m/size)
					}
					n.Learn(s.state, s.acts, &p, slope, g)
				}
			}()
		}
		wg.Wait()
		for _, g := range grads[1:] {
			for i, x := range g.P {
				grads[0].P[i] += x
			}
		}
		c.adam.step(n, grads[0], rate)
	}
	a, d := 0.0, 0.0
	for w := range loss {
		a, d = a+loss[w], d+base[w]
	}
	return 1 - a/d
}

// Test measures networks in one role among rule-based bots, on deals that are
// never trained on.
func Test(nets *bot.Nets, players, deals int, scope lab.Scope, from uint64) lab.Comparison {
	rules, _ := lab.Parse("rules")
	learned := lab.Strategy{Name: "learned", Make: func(uint64) bot.Bot { return bot.NewLearned(nets) }}
	e := lab.Experiment{Cfg: game.MustConfig(players), Field: rules, Base: rules, Variant: learned, Scope: scope, From: from, N: deals}
	return e.Run(context.Background(), nil)
}

const testSeed = 700_000_000

// Run learns until the time is up, testing on deals games every few steps.
func (l *Learner) Run(rounds int, budget time.Duration, every, deals int) error {
	l.init()
	start := time.Now()
	rng := rand.New(rand.NewPCG(l.Seed, 5))
	for i := 1; ; i++ {
		done := time.Since(start).Seconds() / budget.Seconds()
		if done >= 1 {
			return nil
		}
		rate := l.Rate * (0.03 + 0.97*0.5*(1+math.Cos(math.Pi*done)))
		got := l.study(rounds)
		var line strings.Builder
		for p, c := range l.course {
			if c.net == nil {
				continue
			}
			c.add(got[p])
			if len(c.keep) > 0 {
				fmt.Fprintf(&line, "  %s %dk %.1f%%", game.Phase(p), c.seen/1000, 100*c.teach(len(c.keep)/512+10, rate, rng))
			}
		}
		at := time.Since(start)
		fmt.Fprintf(l.Log, "%5.0fs%s", at.Seconds(), line.String())
		if every > 0 && i%every == 0 {
			c := Test(l.Nets, 7, deals, lab.Seat, testSeed)
			seen := 0
			for _, c := range l.course {
				seen += c.seen
			}
			l.Curve = append(l.Curve, Point{at.Minutes(), seen, c.Diff.Mean(), c.Diff.CI()})
			fmt.Fprintf(l.Log, "  | %+.3f ±%.3f", c.Diff.Mean(), c.Diff.CI())
			if l.Save != nil {
				if err := l.Save(); err != nil {
					return err
				}
			}
		}
		fmt.Fprintln(l.Log)
	}
}
