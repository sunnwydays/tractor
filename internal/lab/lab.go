// Package lab measures strategies: it replays the same deals with one thing
// changed and reports the paired difference.
package lab

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// Strategy makes a fresh bot for one round.
type Strategy struct {
	Name string
	Make func(seed uint64) bot.Bot
}

func fixed(name string, b bot.Bot) Strategy {
	return Strategy{name, func(uint64) bot.Bot { return b }}
}

// Named holds more strategies for Parse, such as networks still being trained.
var Named = map[string]Strategy{}

// Parse reads "greedy", "rules" or "rules:BuryVoid=0,Tempo=3", and "search" or
// "search40:BuryVoid=0", where 40 is the number of dealt worlds per decision.
// "learned" uses its networks for everything, "learned:call+bury" only for those.
// "think40" is the learned bot that also plays its best ideas out on 40 worlds.
// "count" follows the rules, but shows a called card only once the landlord's
// side is far enough ahead, "count50" once it leads by 50 points, and "join40"
// once it wins at least half of 40 worlds.
// "learned@friend" is learned while its card is called, or in another role of
// Scope, and the tuned rules otherwise.
// "told" and "allseeing" cheat: they know the friends, or every hand.
func Parse(spec string) (Strategy, error) {
	if s, ok := Named[spec]; ok {
		return s, nil
	}
	if rest, role, ok := strings.Cut(spec, "@"); ok {
		s, err := Parse(rest)
		if err == nil && !slices.Contains(Scopes[1:], Scope(role)) {
			err = fmt.Errorf("unknown role %q", role)
		}
		return Strategy{spec, func(seed uint64) bot.Bot { return only{Scope(role), s.Make(seed), bot.NewRules(bot.Default())} }}, err
	}
	name, changes, _ := strings.Cut(spec, ":")
	switch name {
	case "greedy":
		return fixed(spec, bot.Greedy{}), nil
	case "rules":
		w, err := bot.Default().With(changes)
		return fixed(spec, bot.NewRules(w)), err
	case "learned":
		nets, err := bot.Trained().Only(changes)
		return fixed(spec, bot.NewLearned(nets)), err
	case "told", "allseeing":
		w, err := bot.Default().With(changes)
		return fixed(spec, &bot.Oracle{Rules: bot.NewRules(w), Hands: name == "allseeing"}), err
	}
	kind := strings.TrimRight(name, "0123456789")
	worlds, num := 40, name[len(kind):]
	if num != "" {
		if _, err := fmt.Sscan(num, &worlds); err != nil || worlds < 1 && kind != "count" {
			return Strategy{}, fmt.Errorf("bad strategy %q", name)
		}
	}
	switch kind {
	case "search":
		w, err := bot.Default().With(changes)
		return Strategy{spec, func(seed uint64) bot.Bot { return bot.NewSearch(w, worlds, seed) }}, err
	case "join":
		w, err := bot.Default().With(changes)
		return Strategy{spec, func(seed uint64) bot.Bot { return bot.JoinByTrial(w, worlds, seed) }}, err
	case "count":
		w, err := bot.Default().With(changes)
		mark := bot.Mark
		if num != "" {
			mark = func(int) int { return worlds }
		}
		return fixed(spec, bot.JoinByCount(w, mark)), err
	case "think":
		nets, err := bot.Trained().Only(changes)
		return Strategy{spec, func(seed uint64) bot.Bot { return bot.NewThinker(nets, worlds, seed) }}, err
	}
	return Strategy{}, fmt.Errorf("unknown strategy %q", name)
}

// only plays one way in a role and another way outside of it.
type only struct {
	role      Scope
	in, other bot.Bot
}

func (b only) now(v game.View) bot.Bot {
	if b.role.covers(v, v.Seat) {
		return b.in
	}
	return b.other
}

func (b only) Act(v game.View) game.Action { return b.now(v).Act(v) }

// Scope says who plays the changed strategy.
type Scope string

const (
	Seat     Scope = "seat"     // one random seat, all round
	Landlord Scope = "landlord" // whoever is landlord, from the bury on
	Friend   Scope = "friend"   // players holding a called card
	Peasant  Scope = "peasant"  // everyone else
)

var Scopes = []Scope{Seat, Landlord, Friend, Peasant}

func (sc Scope) covers(v game.View, focal int8) bool {
	if sc == Seat {
		return v.Seat == focal
	}
	if v.Phase() == game.Deal {
		return false
	}
	switch role := RoleOf(v); sc {
	case Landlord:
		return role == Landlord
	case Friend:
		return role == Friend
	default:
		return role == Peasant
	}
}

// RoleOf is the side a seat believes it is on once play starts.
func RoleOf(v game.View) Scope {
	if v.IsLandlord() {
		return Landlord
	}
	if v.Friends()>>v.Seat&1 == 1 {
		return Friend
	}
	for i, c := range v.Calls() {
		if v.Slot(i) == v.Seat || v.Slot(i) < 0 && v.Hand()[c.Card] > 0 {
			return Friend
		}
	}
	return Peasant
}

// Deal starts a round for a seed: random levels, and a random half of the table
// may declare, as after a round won by the other side.
func Deal(cfg *game.Config, seed uint64) *game.State {
	r := rand.New(rand.NewPCG(seed, 99))
	levels := make([]int, cfg.Players)
	for i := range levels {
		levels[i] = 3 + r.IntN(12)
	}
	eligible := uint16(0)
	for _, p := range r.Perm(cfg.Players)[:cfg.Players/2+1] {
		eligible |= 1 << p
	}
	return game.NewRound(cfg, seed, levels, eligible, r.IntN(cfg.Players))
}

// Play finishes a round, asking pick for the bot of each decision.
func Play(s *game.State, pick func(v game.View) bot.Bot) {
	for s.Phase != game.Done {
		v := s.View(s.ToAct)
		b := pick(v)
		if o, ok := b.(only); ok {
			b = o.now(v)
		}
		if _, ok := b.(*bot.Oracle); ok {
			v = s.OpenView(s.ToAct)
		}
		a := b.Act(v)
		if err := s.Apply(&a); err != nil {
			panic(fmt.Sprintf("seed %d %v: illegal %+v", s.Seed, s.Phase, a))
		}
	}
}

// Stat is a running mean.
type Stat struct{ N, Sum, Sq float64 }

func (s *Stat) Add(x float64) { s.N++; s.Sum += x; s.Sq += x * x }
func (s *Stat) Merge(o Stat)  { s.N += o.N; s.Sum += o.Sum; s.Sq += o.Sq }
func (s Stat) Mean() float64 {
	if s.N == 0 {
		return 0
	}
	return s.Sum / s.N
}

// CI is the half width of the 95% interval.
func (s Stat) CI() float64 {
	if s.N < 2 {
		return 0
	}
	m := s.Mean()
	return 1.96 * math.Sqrt(math.Max(s.Sq/s.N-m*m, 0)/(s.N-1))
}

// Comparison is the outcome of a paired experiment, from the side of whoever
// played the changed strategy.
type Comparison struct {
	Diff     Stat // variant minus base, same deals
	Base     Stat
	Variant  Stat
	BaseWin  Stat
	VarWin   Stat
	BasePts  Stat // peasant points
	VarPts   Stat
	WinDelta Stat
}

func (c *Comparison) merge(o *Comparison) {
	c.Diff.Merge(o.Diff)
	c.Base.Merge(o.Base)
	c.Variant.Merge(o.Variant)
	c.BaseWin.Merge(o.BaseWin)
	c.VarWin.Merge(o.VarWin)
	c.BasePts.Merge(o.BasePts)
	c.VarPts.Merge(o.VarPts)
	c.WinDelta.Merge(o.WinDelta)
}

// Experiment changes base to variant for the players in scope; everyone else
// plays Field.
type Experiment struct {
	Cfg                  *game.Config
	Field, Base, Variant Strategy
	Scope                Scope
	From                 uint64 // first seed
	N                    int
}

func (e *Experiment) one(seed uint64, s Strategy) (float64, *game.Result) {
	st := Deal(e.Cfg, seed)
	n := e.Cfg.Players
	focal := int8(seed % uint64(n))
	field := make([]bot.Bot, n)
	mine := make([]bot.Bot, n)
	for i := range field {
		field[i] = e.Field.Make(seed*64 + uint64(i))
		mine[i] = s.Make(seed*64 + uint64(i))
	}
	Play(st, func(v game.View) bot.Bot {
		if e.Scope.covers(v, focal) {
			return mine[v.Seat]
		}
		return field[v.Seat]
	})
	switch e.Scope {
	case Seat:
		return st.Result.SwingFor(int(focal)), st.Result
	case Peasant:
		return -st.Result.Swing(), st.Result
	}
	return st.Result.Swing(), st.Result
}

// Run plays the experiment on every core. progress may be nil.
func (e *Experiment) Run(ctx context.Context, progress func(done int, c Comparison)) Comparison {
	var total Comparison
	var mu sync.Mutex
	done := 0
	Parallel(ctx, e.N, 0, func(lo, hi int) {
		var c Comparison
		b2f := func(b bool) float64 {
			if b {
				return 1
			}
			return 0
		}
		for i := lo; i < hi; i++ {
			seed := e.From + uint64(i)
			b, br := e.one(seed, e.Base)
			v, vr := e.one(seed, e.Variant)
			c.Diff.Add(v - b)
			c.Base.Add(b)
			c.Variant.Add(v)
			c.BaseWin.Add(b2f(b > 0))
			c.VarWin.Add(b2f(v > 0))
			c.WinDelta.Add(b2f(v > 0) - b2f(b > 0))
			c.BasePts.Add(float64(br.Points))
			c.VarPts.Add(float64(vr.Points))
		}
		mu.Lock()
		defer mu.Unlock()
		total.merge(&c)
		done += hi - lo
		if progress != nil {
			progress(done, total)
		}
	})
	return total
}

// Parallel splits 0..n into chunks over the cores, leaving one free. size 0
// picks a chunk size.
func Parallel(ctx context.Context, n, size int, f func(lo, hi int)) {
	workers := max(1, runtime.GOMAXPROCS(0)-1)
	if size == 0 {
		size = min(256, max(1, n/(workers*8)))
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				lo := int(next.Add(int64(size))) - size
				if lo >= n {
					return
				}
				f(lo, min(n, lo+size))
			}
		}()
	}
	wg.Wait()
}
