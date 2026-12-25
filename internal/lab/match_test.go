package lab

import (
	"context"
	"testing"

	"ffl/internal/game"
)

// Matches must add up, and each must be won by somebody defending A.
func TestMatches(t *testing.T) {
	cfg := game.MustConfig(7)
	rules, _ := Parse("rules")
	players := make([]Strategy, 7)
	for i := range players {
		players[i] = rules
	}
	m := PlayMatches(context.Background(), cfg, players, 1, 60, nil)
	sample := OneMatch(cfg, players, 1)
	wins, declared, length := 0, 0, 0
	for i := range m.Wins {
		wins += m.Wins[i]
		declared += m.Declared[i]
	}
	for r, k := range m.Length {
		length += r * k
	}
	if m.N != 60 || wins+m.Unfinished != 60 || declared != m.Rounds || length != m.Rounds {
		t.Fatalf("%d matches, %d wins, %d unfinished, %d of %d rounds declared, lengths add to %d", m.N, wins, m.Unfinished, declared, m.Rounds, length)
	}
	last := len(sample.Levels) - 2 // before the final round
	if w := sample.Winner; w >= 0 && (sample.Levels[last][w] != 14 || sample.Landlord[last] != w || !sample.Defended[last]) {
		t.Fatalf("player %d won from level %d", w, sample.Levels[last][w])
	}
	t.Logf("%.1f rounds a match, %d penalties, %d unfinished", float64(m.Rounds)/60, m.Penalties, m.Unfinished)
	t.Log("rounds spent by level", m.Spent[3:])
}
