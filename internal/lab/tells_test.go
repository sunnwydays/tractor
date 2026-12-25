package lab

import (
	"math"
	"testing"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// Reading the tells must beat a flat guess on rounds the weights never saw, the
// chances must come true about as often as they say, and a holder's own chance
// must match what happens.
func TestTells(t *testing.T) {
	s := StudyTells(game.MustConfig(7), 4000)
	if s.Read.Loss > s.Flat.Loss-0.01 || s.Read.Right < s.Flat.Right+0.05 {
		t.Errorf("tells don't help: %+v against %+v", s.Read, s.Flat)
	}
	if s.Read.Loss > s.Fit.Loss+0.005 {
		t.Errorf("the weights in use are out of date: loss %.4f, fitted %.4f. Run ff tells.", s.Read.Loss, s.Fit.Loss)
	}
	for _, x := range s.Said {
		if x.N > 1000 && math.Abs(x.Said-x.Real) > 0.08 {
			t.Errorf("said %.0f%% but it was %.0f%%", 100*x.Said, 100*x.Real)
		}
	}
	for _, h := range s.Holders {
		if m := bot.Mine(uint8(h.Have), uint8(h.Hidden)); h.N > 1000 && math.Abs(h.Fills-m) > 0.08 {
			t.Errorf("holding %d with %d hidden fills the call %.0f%%, bot.Mine says %.0f%%", h.Have, h.Hidden, 100*h.Fills, 100*m)
		}
	}
}
