package game

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"sync/atomic"
	"testing"
)

type trace struct {
	Seed, Players, First                           int
	Deck, Levels, Eligible                         []int
	AliveWaste, SplitTriple, JPenalty, FriendsPass bool
	Steps                                          []struct {
		Seat   int
		Phase  string
		Act    []json.RawMessage
		Probes [][2]json.RawMessage
	}
	Tricks []struct {
		Leader, Winner, Points int
		Attempted              []int
		Plays                  [][2]json.RawMessage
	}
	Slots, SlotAt, Friends, PointsWon []int
	Result                            struct {
		TrickPoints, KittyPoints, KittyMult, Points int
		LandlordWon, JPenalty                       bool
		BaseGain, Gain, GameWinner                  int
		NewLevels, Next                             []int
	}
}

func un[T any](t testing.TB, raw json.RawMessage) (v T) {
	t.Helper()
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return
}

func toPlay(cards []int) (p Play) {
	for _, c := range cards {
		p.Add(Card(c), 1)
	}
	return
}

func ints[T uint8 | int8 | int16](v []T) []int {
	out := make([]int, len(v))
	for i, x := range v {
		out[i] = int(x)
	}
	return out
}

func mask(seats []int) (m uint16) {
	for _, s := range seats {
		m |= 1 << s
	}
	return
}

// decode reads an action; ok is false when it can't even be represented.
func decode(t testing.TB, raw []json.RawMessage) (a Action, ok bool) {
	switch un[string](t, raw[0]) {
	case "pass":
		return Action{Kind: Pass}, true
	case "solo":
		return Action{Kind: GoSolo}, true
	case "declare":
		return Action{Kind: Declare, Card: un[Card](t, raw[1]), Count: un[uint8](t, raw[2])}, true
	case "call":
		a.Kind = CallFriends
		for _, c := range un[[][3]json.RawMessage](t, raw[1]) {
			a.Calls[a.NCalls] = Call{un[Card](t, c[0]), un[uint8](t, c[1]), un[bool](t, c[2])}
			a.NCalls++
		}
		return a, true
	case "bury":
		return Action{Kind: BuryAll, Play: toPlay(un[[]int](t, raw[1]))}, true
	}
	return Action{Kind: PlayCards, Play: toPlay(un[[]int](t, raw[1]))}, true
}

// TestParity replays rounds from the Python reference engine and compares every
// legality verdict, trick and score. Set FFL_TRACES to replay a bigger file
// from tools/export_traces.py.
func TestParity(t *testing.T) {
	path := os.Getenv("FFL_TRACES")
	if path == "" {
		path = "testdata/traces.jsonl.gz"
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(z)
	sc.Buffer(nil, 1<<24)
	rounds := 0
	var legal, illegal, throws atomic.Int64
	t.Cleanup(func() {
		t.Logf("%d rounds, %d legal and %d illegal probes, %d failed throws", rounds, legal.Load(), illegal.Load(), throws.Load())
	})
	for sc.Scan() {
		var tr trace
		if err := json.Unmarshal(sc.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		rounds++
		t.Run(fmt.Sprint("seed", tr.Seed), func(t *testing.T) {
			t.Parallel()
			ok, bad, th := replay(t, &tr)
			legal.Add(ok)
			illegal.Add(bad)
			throws.Add(th)
		})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if rounds == 0 {
		t.Fatal("no rounds in the trace file")
	}
}

func replay(t *testing.T, tr *trace) (legal, illegal, throws int64) {
	t.Helper()
	at := fmt.Sprintf("seed %d", tr.Seed)
	eq := func(what string, got, want any) {
		t.Helper()
		if g, w := fmt.Sprint(got), fmt.Sprint(want); g != w {
			t.Fatalf("%s: %s = %s, want %s", at, what, g, w)
		}
	}
	cfg := MustConfig(tr.Players)
	cfg.AliveWaste, cfg.SplitTriple = tr.AliveWaste, tr.SplitTriple
	cfg.JPenalty, cfg.FriendsPass = tr.JPenalty, tr.FriendsPass
	deck := make([]Card, len(tr.Deck))
	for i, c := range tr.Deck {
		deck[i] = Card(c)
	}
	s := NewRoundFromDeck(cfg, deck, tr.Levels, mask(tr.Eligible), tr.First)
	for i, step := range tr.Steps {
		at = fmt.Sprintf("seed %d step %d", tr.Seed, i)
		eq("phase", s.Phase, step.Phase)
		eq("to act", s.ToAct, step.Seat)
		for _, pr := range step.Probes {
			raw := un[[]json.RawMessage](t, pr[0])
			a, _ := decode(t, raw)
			if got, want := s.Legal(&a), un[bool](t, pr[1]); got != want {
				t.Fatalf("%s: legal(%s) = %v, want %v\nlead %v hand %v", at, pr[0], got, want,
					s.Lead.G[:s.Lead.NG], s.Hands[s.ToAct].List())
			}
			if s.Legal(&a) {
				legal++
			} else {
				illegal++
			}
		}
		a, _ := decode(t, step.Act)
		trick := int(s.TrickNo)
		leader, pts := s.Leader, s.PointsWon
		if err := s.Apply(&a); err != nil {
			t.Fatalf("%s: %v: %s", at, err, step.Act)
		}
		if int(s.TrickNo) == trick {
			continue
		}
		want := tr.Tricks[trick]
		eq("leader", leader, want.Leader)
		eq("winner", s.BestSeat, want.Winner)
		eq("trick points", s.PointsWon[want.Winner]-pts[want.Winner], want.Points)
		eq("attempted", ints(s.Attempted.Cards()), want.Attempted)
		if len(want.Attempted) > 0 {
			throws++
		}
		for _, pl := range want.Plays {
			seat := un[int](t, pl[0])
			eq("cards played", ints(s.Trick[seat].Cards()), un[[]int](t, pl[1]))
		}
	}
	at = fmt.Sprintf("seed %d end", tr.Seed)
	eq("phase", s.Phase, Done)
	eq("tricks", s.TrickNo, len(tr.Tricks))
	eq("slots", ints(s.Slots[:s.NCalls]), tr.Slots)
	eq("slot tricks", ints(s.SlotAt[:s.NCalls]), tr.SlotAt)
	eq("friends", s.Friends, mask(tr.Friends))
	eq("points won", ints(s.PointsWon[:tr.Players]), tr.PointsWon)
	r, w := s.Result, tr.Result
	eq("result", []any{r.TrickPoints, r.KittyPoints, r.KittyMult, r.Points, r.LandlordWon, r.BaseGain, r.Gain, r.NewLevels, r.NextEligible, r.GameWinner, r.JPenalty},
		[]any{w.TrickPoints, w.KittyPoints, w.KittyMult, w.Points, w.LandlordWon, w.BaseGain, w.Gain, w.NewLevels, mask(w.Next), w.GameWinner, w.JPenalty})
	return
}

// randomRound plays a round with quick random legal actions.
func randomRound(t testing.TB, cfg *Config, seed uint64) *State {
	r := rand.New(rand.NewPCG(seed, 7))
	s := NewRound(cfg, seed, nil, 0, int(seed)%cfg.Players)
	for s.Phase != Done {
		a := Action{Kind: Pass}
		h := s.Hands[s.ToAct].List()
		r.Shuffle(len(h), func(i, j int) { h[i], h[j] = h[j], h[i] })
		switch s.Phase {
		case Deal:
			if o := s.DeclareOptions(s.ToAct); r.IntN(3) == 0 {
				a = o[r.IntN(len(o))]
			}
		case Bury:
			a = Action{Kind: BuryAll, Play: PlayOf(h[:cfg.Kitty]...)}
		case CallPhase:
			a = Action{Kind: GoSolo}
		case PlayPhase:
			a = Action{Kind: PlayCards, Play: PlayOf(h[0])}
			if s.TrickN > 0 && !s.Legal(&a) { // only singles are led, so follow suit
				for _, c := range h {
					if a.Play = PlayOf(c); s.Legal(&a) {
						break
					}
				}
			}
		}
		if err := s.Apply(&a); err != nil {
			t.Fatalf("seed %d: %v in %v", seed, err, s.Phase)
		}
	}
	return s
}

func TestCardsAndPointsConserved(t *testing.T) {
	for _, n := range []int{7, 8, 9} {
		cfg := MustConfig(n)
		for seed := uint64(0); seed < 300; seed++ {
			s := randomRound(t, cfg, seed)
			pts := s.Buried.Points()
			for _, p := range s.PointsWon {
				pts += int(p)
			}
			if pts != 300 {
				t.Fatalf("%d players seed %d: %d points", n, seed, pts)
			}
			for c := range s.Seen {
				if s.Seen[c]+s.Buried[c] != 3 {
					t.Fatalf("%d players seed %d: %d copies of %s", n, seed, s.Seen[c]+s.Buried[c], CardName(Card(c)))
				}
			}
		}
	}
}

func TestSameSeedSameRound(t *testing.T) {
	cfg := MustConfig(7)
	a, b := randomRound(t, cfg, 5), randomRound(t, cfg, 5)
	if !slices.Equal(a.PointsWon[:], b.PointsWon[:]) || a.Landlord != b.Landlord {
		t.Fatal("same seed, different round")
	}
}

func BenchmarkRandomRound(b *testing.B) {
	cfg := MustConfig(7)
	for i := 0; i < b.N; i++ {
		randomRound(b, cfg, uint64(i))
	}
}
