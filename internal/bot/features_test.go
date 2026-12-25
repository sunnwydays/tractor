package bot

import (
	"math"
	"testing"

	"ffl/internal/game"
)

// The networks that come with the app must fit what decisions look like now.
func TestTrainedNetsFit(t *testing.T) {
	nets, b := Trained(), NewRules(Default())
	seen := map[game.Phase]bool{}
	for seed := uint64(0); seed < 30; seed++ {
		s := game.NewRound(game.MustConfig(7+int(seed%3)), seed, nil, 0, 0)
		for s.Phase != game.Done {
			v := s.View(s.ToAct)
			var q Ask
			if q.Fill(b, v, 10, 0, nil); len(q.Acts) > 0 {
				n := nets.For(s.Phase)
				if n == nil {
					t.Fatalf("no network for %v", s.Phase)
				}
				if len(q.State) != n.State || len(q.Acts[0]) != n.Action {
					t.Fatalf("%v: the network reads %d+%d numbers, a decision has %d+%d", s.Phase, n.State, n.Action, len(q.State), len(q.Acts[0]))
				}
				seen[s.Phase] = true
			}
			a := b.Act(v)
			s.Do(&a)
		}
	}
	if len(seen) != len(NetNames) {
		t.Errorf("only met %v", seen)
	}
}

// Every state and option must give the same number of finite features.
func TestFeaturesHaveOneShape(t *testing.T) {
	b := NewRules(Default())
	ns, na := 0, 0
	for seed := uint64(0); seed < 90; seed++ {
		s := game.NewRound(game.MustConfig(7+int(seed%3)), seed, nil, 0, 0)
		for s.Phase != game.Done {
			if v := s.View(s.ToAct); s.Phase == game.PlayPhase {
				r := newRead(v, &b.W)
				cs := r.cands()
				var f vec
				r.look(&f)
				if ns == 0 {
					ns = len(f)
				}
				slots := r.slots()
				all := append([]float32{}, f...)
				if len(f) != ns {
					t.Fatalf("%d state features, then %d", ns, len(f))
				}
				for i := range cs {
					var a vec
					r.what(&a, &cs[i], i, cs[0].score, &slots)
					if na == 0 {
						na = len(a)
					}
					if len(a) != na {
						t.Fatalf("%d option features, then %d", na, len(a))
					}
					all = append(all, a...)
				}
				for _, x := range all {
					if x != x || math.Abs(float64(x)) > 12 {
						t.Fatalf("feature out of range: %v", x)
					}
				}
			}
			a := b.Act(s.View(s.ToAct))
			s.Do(&a)
		}
	}
	t.Logf("%d state and %d option features", ns, na)
}
