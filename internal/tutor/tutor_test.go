package tutor

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

// Numbers in the size that Measure finds, for the tests that don't need the real ones.
var about = &Measured{Rounds: 20000, Hist: make([]float64, 15), Mean: 108, SD: 55, Near: 0.67, Wins: 0.43,
	Friend: 0.6, Peasant: 0.25, Hopeful: 0.97, Aces: []float64{0.98, 0.45, 0.19}, First: 0.66}

func table(seed int) *game.Config { return game.MustConfig(7 + seed%3) }

var written = sync.OnceValue(func() []Lesson {
	ls := make([]Lesson, 600)
	if testing.Short() {
		ls = ls[:60]
	}
	lab.Parallel(context.Background(), len(ls), 10, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			ls[i] = Round(table(i), uint64(i), about)
		}
	})
	return ls
})

// many calls f with a lot of written rounds, for all numbers of players.
func many(t *testing.T, f func(seed uint64, cfg *game.Config, l *Lesson)) {
	for i, l := range written() {
		if f(uint64(i), table(i), &l); t.Failed() {
			return
		}
	}
}

// A reason must never be invented: whatever it speaks of has to favour the move in
// the bot's own score, by itself or against the play it is compared with.
func TestReasonsAreTheBots(t *testing.T) {
	t.Parallel()
	b := bot.NewRules(bot.Default())
	checked := 0
	many(t, func(seed uint64, cfg *game.Config, l *Lesson) {
		var plays []*Step
		for i := range l.Steps {
			if l.Steps[i].May != nil {
				plays = append(plays, &l.Steps[i])
			}
		}
		s := game.NewRound(cfg, seed, nil, 0, 0)
		for s.Phase != game.Done {
			v := s.View(s.ToAct)
			a := b.Act(v)
			if s.Phase == game.PlayPhase {
				st, m := plays[0], b.Explain(v)
				plays = plays[1:]
				if st.Seat != int(s.ToAct) || st.Why == nil || len(st.Why.Because) == 0 || len(st.Why.Knew) == 0 {
					t.Errorf("seed %d, %q: no reasons for %+v", seed, st.Say, st)
					return
				}
				for _, c := range st.Why.claims {
					checked++
					if len(m.Plays) == 0 {
						t.Errorf("seed %d, %q: claims %v although nothing was weighed", seed, st.Say, c)
						continue
					}
					mine, other := m.Plays[0].Parts[c.part], 0.0
					if c.over != nil {
						i := slices.IndexFunc(m.Plays, func(p bot.Weighed) bool { return p.Play == *c.over })
						if i < 1 {
							t.Errorf("seed %d, %q: compares with %v, which was never an option", seed, st.Say, c.over)
							continue
						}
						other = m.Plays[i].Parts[c.part]
					}
					if mine <= other {
						t.Errorf("seed %d, %q: %q rests on part %d, but that is %.2f against %.2f", seed, st.Say, st.Why.Because, c.part, mine, other)
					}
				}
			}
			s.Do(&a)
		}
		if len(plays) > 0 {
			t.Errorf("seed %d: %d plays too many", seed, len(plays))
		}
	})
	if checked < 1000 {
		t.Errorf("only %d claims checked", checked)
	}
}

// Every step has to show a table that is possible: no card lost or doubled, and
// every play one that its player could make.
func TestTableAddsUp(t *testing.T) {
	t.Parallel()
	many(t, func(seed uint64, cfg *game.Config, l *Lesson) {
		var last map[int][][]int
		for i, st := range l.Steps {
			var seen [game.NumTypes]int
			held := 0
			for _, h := range st.Hands {
				for _, c := range slices.Concat(h...) {
					seen[c]++
					held++
				}
			}
			for _, c := range st.Pile.Cards {
				seen[c]++
			}
			for c, k := range seen {
				if k > cfg.Decks {
					t.Errorf("seed %d step %d: %d copies of %s", seed, i, k, game.CardName(game.Card(c)))
				}
			}
			if st.May != nil {
				now, before := slices.Concat(st.Hands[st.Seat]...), slices.Concat(last[st.Seat]...)
				if back := slices.Concat(now, st.Used); !same(back, before) {
					t.Errorf("seed %d step %d: %d cards and the play don't make up the hand before", seed, i, len(now))
				}
				for _, c := range st.Used {
					if !slices.Contains(st.May, c) {
						t.Errorf("seed %d step %d: plays %s, but may only play %v", seed, i, game.CardName(game.Card(c)), st.May)
					}
				}
			}
			if st.Middle.Meter != nil && held+cfg.Kitty > cfg.Decks*game.NumTypes {
				t.Errorf("seed %d step %d: %d cards in hand", seed, i, held)
			}
			last = st.Hands
		}
	})
}

func same(a, b []int) bool {
	a, b = slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b))
	return slices.Equal(a, b)
}

// Texts are put together from pieces, so look for joints that show. All rules and
// ideas they name have to exist, and each is new once.
func TestTexts(t *testing.T) {
	t.Parallel()
	names := map[string]bool{}
	for _, r := range rules(game.MustConfig(7)) {
		names[r.ID] = true
	}
	for _, i := range ideas() {
		names[i.ID] = true
	}
	met := map[string]bool{}
	many(t, func(seed uint64, cfg *game.Config, l *Lesson) {
		check := func(texts ...string) {
			for _, s := range texts {
				for _, bad := range []string{"%!", "  ", " .", " ,", "..", "<nil>", "one points", " 0 points", " 1 cards", "MISSING"} {
					if strings.Contains(s, bad) {
						t.Errorf("seed %d: %q in %q", seed, bad, s)
					}
				}
				if s == "" || capital(s) != s || !strings.ContainsAny(s[len(s)-1:], ".?!") {
					t.Errorf("seed %d: not a sentence: %q", seed, s)
				}
			}
		}
		new := map[string]bool{}
		for i, st := range l.Steps {
			check(st.Say)
			met[st.Rule] = true
			if !names[st.Rule] || st.New && new[st.Rule] {
				t.Errorf("seed %d step %d: rule %q, new %v", seed, i, st.Rule, st.New)
			}
			new[st.Rule] = new[st.Rule] || st.New
			if y := st.Why; y != nil {
				check(y.Because...)
				check(y.Knew...)
				if y.Instead != nil {
					check(y.Instead.Say)
				}
			}
			if o := st.Odds; o != nil {
				check(o.Ask)
				check(o.Work...)
				if !names[o.Idea] || o.Right >= len(o.Picks) || new[o.Idea] || len(o.Work) == 0 {
					t.Errorf("seed %d step %d: %+v", seed, i, o)
				}
				for j, p := range o.Picks {
					if slices.Contains(o.Picks[:j], p) {
						t.Errorf("seed %d step %d: two answers are the same in %v", seed, i, o.Picks)
					}
				}
				new[o.Idea], met[o.Idea] = true, true
			}
		}
	})
	for n := range names {
		if !met[n] {
			t.Errorf("%s never comes up", n)
		}
	}
}

// The file has only what changes from step to step. Put together again, it has to
// be the whole lesson.
func TestStepsFromChanges(t *testing.T) {
	l := Round(game.MustConfig(7), First, about)
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Steps []map[string]json.RawMessage
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	table, hands := map[string]json.RawMessage{}, map[int][][]int{}
	for i, st := range got.Steps {
		if h := st["hands"]; h != nil {
			var some map[int][][]int
			if err := json.Unmarshal(h, &some); err != nil {
				t.Fatal(err)
			}
			maps.Copy(hands, some)
		}
		maps.Copy(table, st)
		table["hands"], _ = json.Marshal(hands)
		whole, _ := json.Marshal(table)
		var back Table
		if err := json.Unmarshal(whole, &back); err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(l.Steps[i].Table)
		have, _ := json.Marshal(back)
		if string(want) != string(have) {
			t.Fatalf("step %d:\nwant %s\nhave %s", i, want, have)
		}
	}
}

// The page shows a file. It has to be what the current bots, rules and texts make.
func TestFileIsCurrent(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 120,000 rounds")
	}
	t.Parallel()
	read := func(name string) []byte {
		b, err := os.ReadFile("../../web/data/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var r lab.Report
	if err := json.Unmarshal(read("report.json"), &r); err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(NewBook(game.MustConfig(7), First, &r))
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if json.Unmarshal(want, &a) != nil || json.Unmarshal(read("learn.json"), &b) != nil || !reflect.DeepEqual(a, b) {
		t.Error("web/data/learn.json is old, run: go run ./cmd/ff lessons")
	}
}
