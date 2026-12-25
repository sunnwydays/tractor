package lab

import (
	"context"
	"math"
	"math/rand/v2"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// Town is a population of players who copy the strategies that do well.
type Town struct {
	Cfg    *game.Config
	Who    []Strategy
	Share  []float64 // of the population, by strategy
	Deals  int       // per generation
	Press  float64   // a strategy that is a level a round better grows by e^Press
	Mutate float64   // share of players who try something at random
	Seed   uint64    // next unused deal
}

// Generation is one day in the town.
type Generation struct {
	Share    []float64 `json:"share"`    // when it began
	Score    []float64 `json:"score"`    // levels a round by strategy, against the town's average
	Landlord float64   `json:"landlord"` // how often the landlord team wins
	Points   float64   `json:"points"`   // peasant points
}

// Step plays a generation and lets the players switch. Every strategy sits down
// once at each table, among players drawn from the town.
func (t *Town) Step(ctx context.Context) Generation {
	k, n := len(t.Who), t.Cfg.Players
	out := Generation{Share: append([]float64(nil), t.Share...), Score: make([]float64, k)}
	from := t.Seed
	t.Seed += uint64(t.Deals)
	var mu sync.Mutex
	rounds, wins, points := 0.0, 0.0, 0.0
	Parallel(ctx, t.Deals, 8, func(lo, hi int) {
		score, w, p := make([]float64, k), 0.0, 0.0
		table := make([]bot.Bot, n)
		for i := lo; i < hi; i++ {
			seed := from + uint64(i)
			for me := range t.Who {
				r := rand.New(rand.NewPCG(seed, 21)) // the same company for everyone
				seat := r.IntN(n)
				for s := range table {
					table[s] = t.Who[draw(t.Share, r.Float64())].Make(seed)
				}
				table[seat] = t.Who[me].Make(seed)
				st := Deal(t.Cfg, seed)
				Play(st, func(v game.View) bot.Bot { return table[v.Seat] })
				score[me] += st.Result.SwingFor(seat)
				if st.Result.LandlordWon {
					w += t.Share[me]
				}
				p += t.Share[me] * float64(st.Result.Points)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for i, x := range score {
			out.Score[i] += x
		}
		rounds, wins, points = rounds+float64(hi-lo), wins+w, points+p
	})
	if rounds == 0 {
		return out
	}
	out.Landlord, out.Points = wins/rounds, points/rounds
	mean := 0.0
	for i := range out.Score {
		out.Score[i] /= rounds
		mean += t.Share[i] * out.Score[i]
	}
	total := 0.0
	for i := range t.Share {
		out.Score[i] -= mean
		t.Share[i] *= math.Exp(t.Press * out.Score[i])
		total += t.Share[i]
	}
	for i := range t.Share {
		t.Share[i] = (1-t.Mutate)*t.Share[i]/total + t.Mutate/float64(k)
	}
	return out
}

// draw picks a place with the given chances for x in [0, 1).
func draw(share []float64, x float64) int {
	for i, s := range share {
		if x -= s; x < 0 {
			return i
		}
	}
	return len(share) - 1
}
