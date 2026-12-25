package bot

import (
	"math"
	"testing"

	"ffl/internal/game"
)

// What the bot says about a play must be what made it choose: the parts add up to
// the score, and the best score is the play it makes.
func TestExplainIsTrue(t *testing.T) {
	for name, b := range map[string]*Rules{"tuned": NewRules(Default()), "daring": bots()["daring"].(*Rules)} {
		b.W.Cash = 7
		var met [NumParts]int
		for seed := uint64(0); seed < 150; seed++ {
			s := game.NewRound(game.MustConfig(7+int(seed%3)), seed, nil, 0, 0)
			for s.Phase != game.Done {
				v := s.View(s.ToAct)
				a := b.Act(v)
				if s.Phase == game.PlayPhase {
					m := b.Explain(v)
					if _, forced := only(v); forced != (len(m.Plays) == 0) {
						t.Fatalf("%s seed %d trick %d: forced %v with %d plays", name, seed, s.TrickNo, forced, len(m.Plays))
					}
					for i, p := range m.Plays {
						sum := 0.0
						for k, x := range p.Parts {
							sum += x
							if x != 0 {
								met[k]++
							}
						}
						if math.Abs(sum-p.Score) > 1e-9 {
							t.Fatalf("%s seed %d trick %d: %v scores %.4f, its parts %v add up to %.4f", name, seed, s.TrickNo, p.Play, p.Score, p.Parts, sum)
						}
						if i == 0 && p.Play != a.Play {
							t.Fatalf("%s seed %d trick %d: plays %v but explains %v", name, seed, s.TrickNo, a.Play, p.Play)
						}
					}
				}
				s.Do(&a)
			}
		}
		for k, n := range met {
			if n == 0 {
				t.Errorf("%s: part %d never counted", name, k)
			}
		}
	}
}
