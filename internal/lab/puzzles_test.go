package lab

import (
	"context"
	"slices"
	"testing"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// Rounds written down for puzzles must read back the same, for every kind of
// action.
func TestRoundsSurviveWriting(t *testing.T) {
	gambler, _ := Parse("rules:SoloAt=5")
	learned := bot.NewLearned(bot.Trained())
	for seed := uint64(0); seed < 60; seed++ {
		cfg := game.MustConfig(7 + int(seed%3))
		st := Deal(cfg, seed)
		text := ""
		for i := 0; st.Phase != game.Done; i++ {
			b := bot.Bot(learned)
			if seed%4 == 0 {
				b = gambler.Make(seed)
			}
			a := b.Act(st.View(st.ToAct))
			text += write(&a)
			st.Do(&a)
		}
		p := Puzzle{Players: cfg.Players, Seed: seed, Acts: text}
		states, acts, err := p.Steps()
		if err != nil {
			t.Fatal(err)
		}
		if last := states[len(states)-1]; len(states) != len(acts)+1 || last.Phase != game.Done || last.Result.Points != st.Result.Points {
			t.Fatalf("seed %d reads back differently", seed)
		}
	}
	for _, bad := range []string{"#", "!A", "<", "?A9+", "ABCDEFGHIJKLMNOPQRSTUVWXYZ"} {
		if _, _, err := (&Puzzle{Players: 7, Acts: bad}).Steps(); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// Every puzzle must be solvable: the best play comes first, and the hidden
// friends are really hidden.
func TestPuzzles(t *testing.T) {
	ps := Puzzles(context.Background(), 1000, 2, Kinds, nil)
	if len(ps) != 6 {
		t.Fatalf("%d puzzles", len(ps))
	}
	answers := map[bool]int{}
	for _, p := range ps {
		states, _, err := p.Steps()
		if err != nil {
			t.Fatal(err)
		}
		st := &states[len(states)-1]
		if st.Phase != game.PlayPhase || st.ToAct != 0 {
			t.Fatal("seat 0 has nothing to decide")
		}
		for i, o := range p.Options {
			a, err := o.Action()
			if err != nil || !st.Legal(&a) || i == 0 && o.Behind != 0 {
				t.Errorf("bad option %+v: %v", o, err)
			}
		}
		for _, f := range p.Friends {
			if f == 0 || st.Known()>>f&1 == 1 || slices.Contains(st.Slots[:st.NCalls], int8(f)) {
				t.Errorf("friend %d isn't hidden", f)
			}
		}
		if (p.Kind == "play") != (len(p.Options) > 2) || (p.Kind == "side") != (len(p.Options) == 2) || (p.Kind == "friend") != (len(p.Friends) > 0) {
			t.Errorf("incomplete puzzle %+v", p)
		}
		if p.Kind == "side" {
			a, _ := p.Options[0].Action()
			b, _ := p.Options[1].Action()
			show := bot.Shows(st.View(0), &a.Play)
			if show == bot.Shows(st.View(0), &b.Play) || p.Options[1].Behind < 0.1 {
				t.Errorf("no choice in %+v", p.Options)
			}
			answers[show]++
		}
	}
	if answers[true] != 1 || answers[false] != 1 {
		t.Errorf("the called cards should be shown and kept equally often: %v", answers)
	}
}
