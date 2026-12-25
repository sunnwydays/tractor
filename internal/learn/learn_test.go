package learn

import (
	"math"
	"math/rand/v2"
	"testing"

	"ffl/internal/bot"
)

// The slopes Learn works out must match small nudges of the numbers.
func TestGradient(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	n := bot.NewNet(5, 4, 7, 6)
	n.Init(r.NormFloat64)
	for i := range n.P {
		n.P[i] += float32(r.NormFloat64()) * 0.3
	}
	state := []float32{0.3, 0, -1, 0.7, 0.2}
	acts := [][]float32{{1, 0, 0.5, -0.4}, {0, 1, 0.1, 0.9}, {0.2, -0.3, 0, 1}}
	want := []float32{0.5, -0.2, 0.1}
	loss := func() float64 {
		var p bot.Pass
		s := 0.0
		for i, x := range n.Score(state, acts, &p) {
			s += 0.5 * math.Pow(float64(x-want[i]), 2)
		}
		return s
	}
	var p bot.Pass
	out := n.Score(state, acts, &p)
	slope := make([]float32, len(out))
	for i, x := range out {
		slope[i] = x - want[i]
	}
	g := bot.NewNet(5, 4, 7, 6)
	n.Learn(state, acts, &p, slope, g)
	for i := range n.P {
		x := n.P[i]
		const h = 2e-3
		n.P[i] = x + h
		up := loss()
		n.P[i] = x - h
		down := loss()
		n.P[i] = x
		if d := (up - down) / (2 * h); math.Abs(d-float64(g.P[i])) > 5e-3 {
			t.Fatalf("number %d: slope %.4f, nudging says %.4f", i, g.P[i], d)
		}
	}
}
