package lab

import (
	"context"
	"math"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// guess is one moment when a peasant wonders who the hidden friends are.
type guess struct {
	round  int
	trick  int
	open   int     // calls still open
	others float64 // weight of the known friends, who can fill a call too
	n      int     // seats that could be a hidden friend
	seat   [game.MaxPlayers]int8
	tells  [game.MaxPlayers]game.Tells
	is     [game.MaxPlayers]bool
}

// collect plays rounds and notes one guess per trick, by the next peasant to act.
func collect(cfg *game.Config, b bot.Bot, from uint64, rounds int) []guess {
	var out []guess
	var mu sync.Mutex
	Parallel(context.Background(), rounds, 0, func(lo, hi int) {
		var mine []guess
		for i := lo; i < hi; i++ {
			st := Deal(cfg, from+uint64(i))
			first, done := len(mine), -1
			for st.Phase != game.Done {
				v := st.View(st.ToAct)
				if st.Phase == game.PlayPhase && !st.Solo && int(st.TrickNo) != done && RoleOf(v) == Peasant {
					if g, ok := guessOf(v); ok {
						mine = append(mine, g)
						done = int(st.TrickNo)
					}
				}
				a := b.Act(v)
				st.Do(&a)
			}
			for k := first; k < len(mine); k++ {
				g := &mine[k]
				g.round = i
				for j := 0; j < g.n; j++ {
					g.is[j] = st.Result.OnTeam(int(g.seat[j]))
				}
			}
		}
		mu.Lock()
		out = append(out, mine...)
		mu.Unlock()
	})
	return out
}

func guessOf(v game.View) (g guess, ok bool) {
	calls := v.Calls()
	un := v.Unseen()
	shown := v.Known() // plus whoever filled a call in the trick still going on
	for i, c := range calls {
		if s := v.Slot(i); s >= 0 {
			shown |= 1 << s
		} else if un[c.Card] > 0 {
			g.open++
		}
	}
	if g.open == 0 {
		return g, false
	}
	suit := int(v.Ctx().Group[calls[0].Card])
	g.trick = v.TrickNo()
	for p := int8(0); int(p) < v.Cfg().Players; p++ {
		switch {
		case p == v.Seat || p == v.Landlord() || v.Void(p, suit):
		case shown>>p&1 == 1:
			g.others += bot.Again
		default:
			g.seat[g.n], g.tells[g.n] = p, *v.Tells(p)
			g.n++
		}
	}
	return g, g.n > 1
}

// odds are the chances for the seats of a guess, as bot.FriendOdds gives them.
func (g *guess) odds(w *[game.NumTells]float64) (p [game.MaxPlayers]float64) {
	var e [game.MaxPlayers]float64
	for j := 0; j < g.n; j++ {
		e[j] = math.Exp(bot.Evidence(&g.tells[j], w))
	}
	bot.Spread(g.open, g.others, &e, &p)
	return
}

// fitTells finds the weights that make the real friends most likely, by Newton's
// method on the softmax over the seats.
func fitTells(gs []guess, use []game.Tell) (w [game.NumTells]float64) {
	n := len(use)
	for step := 0; step < 12; step++ {
		grad, hess := make([]float64, n), make([][]float64, n)
		for i := range hess {
			hess[i] = make([]float64, n)
			hess[i][i] = 1 // a touch of ridge
		}
		for i, t := range use {
			grad[i] = -w[t]
		}
		var mu sync.Mutex
		Parallel(context.Background(), len(gs), 4096, func(lo, hi int) {
			gr, he := make([]float64, n), make([][]float64, n)
			for i := range he {
				he[i] = make([]float64, n)
			}
			for k := lo; k < hi; k++ {
				g := &gs[k]
				var e [game.MaxPlayers]float64
				total, friends := 0.0, 0.0
				for j := 0; j < g.n; j++ {
					e[j] = math.Exp(bot.Evidence(&g.tells[j], &w))
					total += e[j]
					if g.is[j] {
						friends++
					}
				}
				if friends == 0 {
					continue
				}
				mean := make([]float64, n)
				for j := 0; j < g.n; j++ {
					q := e[j] / total
					for i, t := range use {
						x := float64(g.tells[j][t])
						mean[i] += q * x
						if g.is[j] {
							gr[i] += x
						}
						for m := 0; m <= i; m++ {
							he[i][m] += friends * q * x * float64(g.tells[j][use[m]])
						}
					}
				}
				for i := range mean {
					gr[i] -= friends * mean[i]
					for m := 0; m <= i; m++ {
						he[i][m] -= friends * mean[i] * mean[m]
					}
				}
			}
			mu.Lock()
			defer mu.Unlock()
			for i := range gr {
				grad[i] += gr[i]
				for m := 0; m <= i; m++ {
					hess[i][m] += he[i][m]
				}
			}
		})
		for i := range hess {
			for m := i + 1; m < n; m++ {
				hess[i][m] = hess[m][i]
			}
		}
		d := solve(hess, grad)
		move := 0.0
		for i, t := range use {
			w[t] += d[i]
			move += math.Abs(d[i])
		}
		if move < 1e-6 {
			break
		}
	}
	return
}

// solve returns x with a·x = b, by elimination.
func solve(a [][]float64, b []float64) []float64 {
	n := len(b)
	for i := 0; i < n; i++ {
		p := i
		for r := i + 1; r < n; r++ {
			if math.Abs(a[r][i]) > math.Abs(a[p][i]) {
				p = r
			}
		}
		a[i], a[p], b[i], b[p] = a[p], a[i], b[p], b[i]
		for r := i + 1; r < n; r++ {
			f := a[r][i] / a[i][i]
			for c := i; c < n; c++ {
				a[r][c] -= f * a[i][c]
			}
			b[r] -= f * b[i]
		}
	}
	for i := n - 1; i >= 0; i-- {
		for c := i + 1; c < n; c++ {
			b[i] -= a[i][c] * b[c]
		}
		b[i] /= a[i][i]
	}
	return b
}

// TellNames are the tells in the engine's order.
var TellNames = [game.NumTells]string{"fed", "starved", "took", "fedOther", "tookOther", "passed", "ledTrump", "ledCalled", "ledOther"}

// TellStudy says how well hidden friends can be told from their play. The
// weights are fitted on some rounds and everything else is measured on others.
type TellStudy struct {
	Rounds  int       `json:"rounds"`
	Guesses int       `json:"guesses"`
	Tells   []TellRow `json:"tells"`
	Flat    Guessing  `json:"flat"` // every seat alike
	Read    Guessing  `json:"read"` // with the tells the bots use
	Fit     Guessing  `json:"fit"`  // with the weights fitted here
	Said    []Said    `json:"said"`
	Tricks  []ByTrick `json:"tricks"`
	Holders []Holder  `json:"holders"`
}

// TellRow is one tell with its weight in log odds.
type TellRow struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
	CI     float64 `json:"ci"`
	Used   float64 `json:"used"` // the weight the bots play with
}

// Guessing scores a way to guess: the log loss of its chances, and how often its
// first suspect is a friend.
type Guessing struct {
	Loss  float64 `json:"loss"`
	Right float64 `json:"right"`
}

// Said compares a chance the peasants gave with how often it came true.
type Said struct {
	Said float64 `json:"said"`
	Real float64 `json:"real"`
	N    int     `json:"n"`
}

// ByTrick is how often the first suspect is a friend before a trick, and how
// often a blind guess is.
type ByTrick struct {
	Trick int     `json:"trick"`
	Right float64 `json:"right"`
	Blind float64 `json:"blind"`
	N     int     `json:"n"`
}

// Holder says how often somebody with enough copies of a called card is the one
// who fills the call, by the copies still hidden.
type Holder struct {
	Have   int     `json:"have"`
	Hidden int     `json:"hidden"`
	Fills  float64 `json:"fills"`
	N      int     `json:"n"`
}

// StudyTells fits the tells on rounds of rule-based play and tests them on as
// many others.
func StudyTells(cfg *game.Config, rounds int) *TellStudy {
	b := bot.NewRules(bot.Default())
	train, test := collect(cfg, b, 90_000_000, rounds), collect(cfg, b, 95_000_000, rounds)
	all := []game.Tell{}
	for t := game.Tell(0); t < game.NumTells; t++ {
		all = append(all, t)
	}
	d := bot.Default()
	used, fit := d.Tells(), fitTells(train, all)
	const parts = 8 // fitted one by one to see how much the weights move
	var spread [game.NumTells]Stat
	for k := 0; k < parts; k++ {
		var gs []guess
		for _, g := range train {
			if g.round%parts == k {
				gs = append(gs, g)
			}
		}
		for t, w := range fitTells(gs, all) {
			spread[t].Add(w)
		}
	}
	out := &TellStudy{Rounds: rounds, Guesses: len(test)}
	for t, w := range fit {
		out.Tells = append(out.Tells, TellRow{TellNames[t], w, spread[t].CI(), used[t]})
	}
	var none [game.NumTells]float64
	out.Flat, _, _ = score(test, &none)
	out.Fit, _, _ = score(test, &fit)
	out.Read, out.Said, out.Tricks = score(test, &used)
	out.Holders = holders(cfg, b, 96_000_000, rounds)
	return out
}

func score(gs []guess, w *[game.NumTells]float64) (out Guessing, said []Said, tricks []ByTrick) {
	var bin [10][3]float64
	var by [30][3]float64
	n := 0.0
	for i := range gs {
		g := &gs[i]
		p := g.odds(w)
		best, friends := 0, 0.0
		for j := 0; j < g.n; j++ {
			q, y := min(0.99, max(0.01, p[j])), 0.0
			if g.is[j] {
				y = 1
				friends++
			}
			out.Loss -= y*math.Log(q) + (1-y)*math.Log(1-q)
			n++
			b := &bin[min(9, int(p[j]*10))]
			b[0], b[1], b[2] = b[0]+p[j], b[1]+y, b[2]+1
			if p[j] > p[best] {
				best = j
			}
		}
		t := &by[min(g.trick, len(by)-1)]
		t[1], t[2] = t[1]+friends/float64(g.n), t[2]+1
		if g.is[best] {
			out.Right++
			t[0]++
		}
	}
	out.Loss /= n
	out.Right /= float64(len(gs))
	for _, b := range bin {
		if b[2] >= 200 {
			said = append(said, Said{b[0] / b[2], b[1] / b[2], int(b[2])})
		}
	}
	for i, t := range by {
		if t[2] >= 200 {
			tricks = append(tricks, ByTrick{i + 1, t[0] / t[2], t[1] / t[2], int(t[2])})
		}
	}
	return
}

// holders asks before every trick who could fill an open call, and compares with
// who does in the end.
func holders(cfg *game.Config, b bot.Bot, from uint64, rounds int) []Holder {
	var fills, seen [4][4]int
	var mu sync.Mutex
	Parallel(context.Background(), rounds, 0, func(lo, hi int) {
		var f, n [4][4]int
		for i := lo; i < hi; i++ {
			st := Deal(cfg, from+uint64(i))
			type claim struct {
				call         int
				seat         int8
				have, hidden uint8
			}
			var claims []claim
			for st.Phase != game.Done {
				if st.Phase == game.PlayPhase && st.TrickN == 0 && !st.Solo {
					for p := int8(0); int(p) < cfg.Players; p++ {
						v := st.View(p)
						for c, call := range v.Calls() {
							if h := v.Hand()[call.Card]; !v.IsLandlord() && v.Slot(c) < 0 && int(call.Ordinal)-v.Copies(c) == 1 && h > 0 {
								claims = append(claims, claim{c, p, h, v.Unseen()[call.Card]})
							}
						}
					}
				}
				a := b.Act(st.View(st.ToAct))
				st.Do(&a)
			}
			for _, c := range claims {
				n[c.have][c.hidden]++
				if st.Slots[c.call] == c.seat {
					f[c.have][c.hidden]++
				}
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for h := range f {
			for u := range f[h] {
				fills[h][u] += f[h][u]
				seen[h][u] += n[h][u]
			}
		}
	})
	out := []Holder{}
	for h := range fills {
		for u := range fills[h] {
			if seen[h][u] >= 100 {
				out = append(out, Holder{h, u, float64(fills[h][u]) / float64(seen[h][u]), seen[h][u]})
			}
		}
	}
	return out
}
