package lab

import (
	"context"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// Tuner improves weights by self-play: it nudges one weight at a time for one
// role while everyone else keeps the current ones, on the same deals.
type Tuner struct {
	Cfg   *game.Config
	W     bot.Weights
	Seed  uint64 // next unused training seed
	Deals int    // per role and nudge
	Log   io.Writer
}

// declaring weights matter before roles exist, so they are judged by seat.
func scopesFor(name string) []Scope {
	switch {
	case strings.HasPrefix(name, "Declare"):
		return []Scope{Seat}
	case strings.HasPrefix(name, "Bury"), strings.HasPrefix(name, "Call"), name == "SoloAt", name == "Fish":
		return []Scope{Landlord}
	case strings.HasPrefix(name, "Reveal"):
		return []Scope{Friend}
	}
	return []Scope{Landlord, Friend, Peasant}
}

// gain is the summed paired gain over the scopes, and its standard error.
func (t *Tuner) gain(w bot.Weights, scopes []Scope, from uint64, base [][]float64) (sum, se float64) {
	cur, alt := fixed("cur", bot.NewRules(t.W)), fixed("alt", bot.NewRules(w))
	for i, sc := range scopes {
		e := Experiment{Cfg: t.Cfg, Field: cur, Scope: sc}
		var st Stat
		var mu sync.Mutex
		Parallel(context.Background(), t.Deals, 0, func(lo, hi int) {
			var s Stat
			for k := lo; k < hi; k++ {
				seed := from + uint64(k)
				if math.IsNaN(base[i][k]) {
					base[i][k], _ = e.one(seed, cur)
				}
				v, _ := e.one(seed, alt)
				s.Add(v - base[i][k])
			}
			mu.Lock()
			st.Merge(s)
			mu.Unlock()
		})
		sum += st.Mean()
		se += math.Pow(st.CI()/1.96, 2)
	}
	return sum, math.Sqrt(se)
}

// apart are weights that single rounds can't tune: no declaration means a redeal,
// levels only matter over a match, tells are fitted, and memory is a handicap.
var apart = []string{"DeclareLast", "DeclareJ", "DeclareA", "Tell", "Mem"}

// Pass nudges every weight up and down once and keeps clear improvements.
func (t *Tuner) Pass(step float64) (changed int) {
	for i, name := range bot.Names() {
		if name == "SoloAt" && t.W.SoloAt > 90 || slices.ContainsFunc(apart, func(p string) bool { return strings.HasPrefix(name, p) }) {
			continue
		}
		scopes := scopesFor(name)
		base := make([][]float64, len(scopes))
		for k := range base {
			base[k] = make([]float64, t.Deals)
			for j := range base[k] {
				base[k][j] = math.NaN()
			}
		}
		from := t.Seed
		t.Seed += uint64(t.Deals)
		x := t.W.Get(i)
		size := step * math.Max(math.Abs(x), scale(name))
		best, bestGain := t.W, 0.0
		for _, d := range []float64{size, -size} {
			w := t.W
			w.Set(i, clamp(name, x+d))
			if w == t.W {
				continue
			}
			if g, se := t.gain(w, scopes, from, base); g > 2*se && g > bestGain {
				best, bestGain = w, g
			}
		}
		if bestGain > 0 {
			t.W = best
			changed++
			fmt.Fprintf(t.Log, "%-13s %7.3f -> %7.3f  %+.3f\n", name, x, t.W.Get(i), bestGain)
		}
	}
	return
}

func scale(name string) float64 {
	switch name {
	case "WillBeat", "WillTrump", "MateHelp", "Throw", "KeepPoint", "BuryPoint":
		return 0.3
	}
	return 1
}

func clamp(name string, x float64) float64 {
	switch name {
	case "WillBeat", "WillTrump", "MateHelp", "Throw":
		return math.Min(1, math.Max(0, x))
	}
	return x
}
