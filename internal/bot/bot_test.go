package bot

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"ffl/internal/game"
)

func bots() map[string]Bot {
	with := func(changes string) *Rules {
		w, err := Default().With(changes)
		if err != nil {
			panic(err)
		}
		return NewRules(w)
	}
	return map[string]Bot{
		"greedy":    Greedy{},
		"rules":     with(""),
		"forgetful": with("MemTrump=0,MemHigh=0,MemLow=0,MemVoid=0"),
		"daring":    with("DeclareAt=0,DeclareJ=5,DeclareA=-5,SoloAt=20,Hedge=1,Reveal=8,CallLate=20,Throw=0.02"),
		"learned":   NewLearned(Trained()),
		"oracle":    &Oracle{with(""), true}, // blind like the others unless it gets an OpenView
		"counting":  JoinByCount(Default(), Mark),
		"trying":    JoinByTrial(Default(), 4, 1),
	}
}

// Every action must be legal, and must not change when the cards the seat
// can't see are dealt again.
func TestBotsAreLegalAndBlind(t *testing.T) {
	for name, b := range bots() {
		for _, n := range []int{7, 8, 9} {
			t.Run(name+string(rune('0'+n)), func(t *testing.T) {
				t.Parallel()
				r := rand.New(rand.NewPCG(1, uint64(n)))
				for seed := uint64(0); seed < 60; seed++ {
					cfg := game.MustConfig(n)
					cfg.SplitTriple = seed%4 == 0
					levels := make([]int, n)
					for i := range levels {
						levels[i] = 3 + r.IntN(12)
					}
					s := game.NewRound(cfg, seed, levels, 0, 0)
					for s.Phase != game.Done {
						v := s.View(s.ToAct)
						a := b.Act(v)
						other := v.Sample(r, nil)
						if got := b.Act(other.View(s.ToAct)); got != a {
							t.Fatalf("seed %d %v: saw hidden cards: %v then %v", seed, s.Phase, a, got)
						}
						if err := s.Apply(&a); err != nil {
							t.Fatalf("seed %d %v: illegal %+v", seed, s.Phase, a)
						}
					}
				}
			})
		}
	}
}

// Sampled rounds must fit everything public, and still be playable.
func TestSampleFits(t *testing.T) {
	b := NewRules(Default())
	r := rand.New(rand.NewPCG(3, 3))
	bad, total := 0, 0
	for seed := uint64(0); seed < 150; seed++ {
		cfg := game.MustConfig(7 + int(seed%3))
		s := game.NewRound(cfg, seed, nil, 0, 0)
		for s.Phase != game.Done {
			for seat := int8(0); int(seat) < cfg.Players; seat++ {
				o := s.View(seat).Sample(r, nil)
				if o.Hands[seat] != s.Hands[seat] || o.HandN != s.HandN {
					t.Fatal("own hand or hand sizes changed")
				}
				var all game.Hand
				for p := range o.Hands {
					if o.Hands[p].Count() != int(o.HandN[p]) {
						t.Fatalf("seat %d has %d cards, want %d", p, o.Hands[p].Count(), o.HandN[p])
					}
					for c, k := range o.Hands[p] {
						all[c] += k
						if k > 0 && s.Phase == game.PlayPhase && o.Void[p]>>o.Ctx.Group[c]&1 == 1 {
							bad++
						}
					}
				}
				total++
				if s.Phase == game.PlayPhase {
					for c := range all {
						if all[c]+o.Seen[c]+o.Buried[c] != 3 {
							t.Fatalf("%d copies of %s", all[c]+o.Seen[c]+o.Buried[c], game.CardName(game.Card(c)))
						}
					}
				}
			}
			a := b.Act(s.View(s.ToAct))
			if err := s.Apply(&a); err != nil {
				t.Fatal(err)
			}
		}
	}
	if bad > 0 {
		t.Fatalf("%d of %d samples broke a void", bad, total)
	}
}

func benchRound(b *testing.B, bot Bot) {
	cfg := game.MustConfig(7)
	for i := 0; i < b.N; i++ {
		s := game.NewRound(cfg, uint64(i), nil, 0, 0)
		for s.Phase != game.Done {
			a := bot.Act(s.View(s.ToAct))
			s.Do(&a)
		}
	}
}

func BenchmarkGreedyRound(b *testing.B) { benchRound(b, Greedy{}) }
func BenchmarkRulesRound(b *testing.B)  { benchRound(b, NewRules(Default())) }
func BenchmarkLearnedRound(b *testing.B) {
	r := rand.New(rand.NewPCG(1, 1))
	benchRound(b, NewLearned(NewNets(96, 32, r, game.Deal, game.Bury, game.CallPhase, game.PlayPhase)))
}

// The bots that simulate must play legal rounds, the same way for the same seed.
func TestSearchIsLegalAndRepeatable(t *testing.T) {
	play := func(n int, seed uint64) *game.Result {
		s := game.NewRound(game.MustConfig(n), seed, nil, 0, 0)
		b := NewSearch(Default(), 6, seed)
		if seed%2 == 1 {
			b = NewThinker(Trained(), 6, seed)
		}
		for s.Phase != game.Done {
			a := b.Act(s.View(s.ToAct))
			if err := s.Apply(&a); err != nil {
				t.Fatalf("seed %d %v: illegal %+v", seed, s.Phase, a)
			}
		}
		return s.Result
	}
	for i := 0; i < 6; i++ {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			a, b := play(7+i%3, uint64(i)), play(7+i%3, uint64(i))
			if a.Points != b.Points {
				t.Fatalf("%d points, then %d", a.Points, b.Points)
			}
		})
	}
}

// The network's opinion counts like more deals, and an option it wasn't asked
// about is neither helped nor hurt by that.
func TestNetworkHasASay(t *testing.T) {
	b := NewThinker(&Nets{}, 60, 1)
	option := func(sim, guess float64) *Eval {
		e := &Eval{Guess: guess, N: 60}
		for range e.N {
			e.vals = append(e.vals, sim)
		}
		return e
	}
	liked, disliked, unasked := option(-1, 0.3), option(-0.9, -0.3), option(-0.9, Unrated)
	b.weigh([]*Eval{liked, disliked, unasked})
	for _, x := range []struct{ got, want float64 }{{liked.Value, -0.825}, {disliked.Value, -1.075}, {unasked.Value, -0.9}} {
		if math.Abs(x.got-x.want) > 1e-9 {
			t.Fatalf("worth %.3f, want %.3f", x.got, x.want)
		}
	}
}

// Whoever holds a called card must be offered both sides, know which play means
// what, and join the landlord when that side is ahead and not before.
func TestJoiner(t *testing.T) {
	met := map[bool]int{}
	for seed := uint64(0); seed < 150; seed++ {
		b := JoinByCount(Default(), Mark)
		if seed%3 == 0 {
			b = JoinByTrial(Default(), 20, seed)
		}
		s := game.NewRound(game.MustConfig(7+int(seed%3)), seed, nil, 0, 0)
		for s.Phase != game.Done {
			v := s.View(s.ToAct)
			mine := func(s *game.State) bool { return slices.Contains(s.Slots[:s.NCalls], v.Seat) }
			had := mine(s)
			a := b.Act(v)
			show, keep, ok := b.Dilemma(v)
			next := *s
			next.Do(&a)
			if s.Phase == game.PlayPhase && !had && Shows(v, &a.Play) != mine(&next) {
				t.Fatalf("seed %d trick %d: %v doesn't do what Shows says", seed, s.TrickNo, a.Play)
			}
			if ok {
				ahead := b.Ahead(v)
				met[ahead]++
				w := Default()
				if odds := Suspicion(v, &w)[v.Seat]; odds <= 0 || odds >= 1 {
					t.Fatalf("seed %d trick %d: a friend with a chance of %.2f has nothing to decide", seed, s.TrickNo, odds)
				}
				if had || !Shows(v, &show.Action.Play) || Shows(v, &keep.Action.Play) {
					t.Fatalf("seed %d trick %d: no choice between %v and %v", seed, s.TrickNo, show.Action.Play, keep.Action.Play)
				}
				if ahead != (a == show.Action) || ahead == (a == keep.Action) {
					t.Fatalf("seed %d trick %d: %v with the landlord ahead: %v", seed, s.TrickNo, a.Play, ahead)
				}
			}
			*s = next
		}
	}
	if met[true] < 50 || met[false] < 50 {
		t.Fatalf("too few choices: %v", met)
	}
}

// The lead counts what everybody saw: the landlord's side against the rest,
// without the seat that asks.
func TestLead(t *testing.T) {
	s := game.NewRound(game.MustConfig(7), 1, nil, 0, 0)
	b := NewRules(Default())
	for s.Phase != game.PlayPhase {
		a := b.Act(s.View(s.ToAct))
		s.Do(&a)
	}
	s.Landlord, s.Friends, s.Slots = 2, 1<<4, [len(s.Slots)]int8{5, -1, -1}
	s.PointsWon = [len(s.PointsWon)]int16{5, 10, 40, 20, 35, 15, 25}
	for seat, want := range map[int8]int{0: 90 - 55, 1: 90 - 50, 2: 90 - 60, 3: 90 - 40, 6: 90 - 35} {
		if got := Lead(s.View(seat)); got != want {
			t.Errorf("seat %d counts a lead of %d, want %d", seat, got, want)
		}
	}
	// Points on the table count for whoever is winning them.
	s.Leader, s.ToAct, s.TrickN, s.TrickPts = 3, 0, 4, 30
	for best, want := range map[int8]int{2: 90 - 55 + 30, 4: 90 - 55 + 30, 5: 90 - 55 + 30, 6: 90 - 55 - 30} {
		s.BestSeat = best
		if got := Lead(s.View(0)); got != want {
			t.Errorf("with seat %d winning the trick the lead is %d, want %d", best, got, want)
		}
	}
}

// Cashing takes a lone ace in a suit that nobody has led, before anything but a
// throw.
func TestCash(t *testing.T) {
	w := Default()
	w.Cash = 1000 // always
	b, seen := NewRules(w), 0
	for seed := uint64(0); seed < 200; seed++ {
		s := game.NewRound(game.MustConfig(7+int(seed%3)), seed, nil, 0, 0)
		led := [5]bool{}
		for s.Phase != game.Done {
			v := s.View(s.ToAct)
			a := b.Act(v)
			if s.Phase == game.PlayPhase && v.TrickN() == 0 {
				any := false
				for c, k := range v.Hand() {
					any = any || k > 0 && Cashes(v, game.Card(c))
				}
				c := a.Play.C[0]
				if l := game.MakeLead(&a.Play, s.Ctx); any && !l.IsThrow() {
					seen++
					if a.Play.N != 1 || !Cashes(v, c) || led[s.Ctx.Group[c]] || v.Hand()[c] != 1 {
						t.Fatalf("seed %d trick %d: leads %v", seed, s.TrickNo, a.Play)
					}
				}
				led[s.Ctx.Group[c]] = true
			}
			s.Do(&a)
		}
	}
	if seen < 100 {
		t.Fatalf("only %d aces to cash", seen)
	}
}
