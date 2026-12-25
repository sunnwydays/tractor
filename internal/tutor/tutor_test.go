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
	Friend: 0.6, Peasant: 0.25, Hopeful: 0.97, Aces: []float64{0.98, 0.45, 0.19}, Twice: 0.52, Four: 0.03, Buried: 0.003, First: 0.66}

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

// Rules that nothing on the table shows. They are only in the list.
var listed = []string{"players", "redeal", "later"}

// Texts are put together from pieces, so look for joints that show. All rules and
// ideas they name have to exist, and each is new once in a lesson.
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
	lesson := func(where any, l *Lesson) {
		check := func(texts ...string) {
			for _, s := range texts {
				for _, bad := range []string{"%!", "  ", " .", " ,", "..", "<nil>", "one points", " 0 points", " 1 cards", "MISSING", " a A", " a 8"} {
					if strings.Contains(s, bad) {
						t.Errorf("%v: %q in %q", where, bad, s)
					}
				}
				if s == "" || capital(s) != s || !strings.ContainsAny(s[len(s)-1:], ".?!") {
					t.Errorf("%v: not a sentence: %q", where, s)
				}
			}
		}
		picks := func(ps []string, right int) {
			if right < 0 || right >= len(ps) || len(ps) < 2 {
				t.Errorf("%v: answer %d of %v", where, right, ps)
			}
			for j, p := range ps {
				if slices.Contains(ps[:j], p) {
					t.Errorf("%v: two answers are the same in %v", where, ps)
				}
			}
		}
		new := map[string]bool{}
		for i, st := range l.Steps {
			check(st.Say)
			met[st.Rule] = true
			if !names[st.Rule] || st.New && new[st.Rule] {
				t.Errorf("%v step %d: rule %q, new %v", where, i, st.Rule, st.New)
			}
			new[st.Rule] = new[st.Rule] || st.New
			if y := st.Why; y != nil {
				check(y.Because...)
				check(y.Knew...)
				if y.Instead != nil {
					check(y.Instead.Say)
				}
			}
			if a := st.Ask; a != nil {
				check(a.Say)
				picks(a.Picks, a.Right)
			}
			if o := st.Odds; o != nil {
				check(o.Ask)
				check(o.Work...)
				picks(o.Picks, o.Right)
				if !names[o.Idea] || new[o.Idea] || len(o.Work) == 0 {
					t.Errorf("%v step %d: %+v", where, i, o)
				}
				new[o.Idea], met[o.Idea] = true, true
			}
		}
	}
	many(t, func(seed uint64, cfg *game.Config, l *Lesson) { lesson(seed, l) })
	for _, l := range short(game.MustConfig(7), about) {
		lesson(l.ID, &l)
	}
	for n := range names {
		if met[n] == slices.Contains(listed, n) {
			t.Errorf("%s comes up: %v", n, met[n])
		}
	}
}

// The short lessons take their tricks from real rounds. Every one still has to be a
// good example, or the text and the cards don't fit any more.
func TestScenes(t *testing.T) {
	t.Parallel()
	cfg, b := game.MustConfig(7), bot.NewRules(bot.Default())
	for name, sc := range scenes {
		if r := recorded(cfg, b, sc.seed); sc.trick >= len(r.tricks) || sc.marks(r, sc.trick) <= 0 {
			t.Errorf("%s is no scene any more, look for another one: go run ./cmd/ff lessons -scenes 60000", name)
		}
	}
}

// A short lesson jumps around, but every table in it has to be possible, and so has
// every question about a hand.
func TestShortLessons(t *testing.T) {
	t.Parallel()
	cfg := game.MustConfig(7)
	ids := map[string]bool{}
	for _, l := range short(cfg, about) {
		if ids[l.ID] || l.ID == "" || l.Title == "" || l.Line == "" || len(l.Cover) == 0 {
			t.Errorf("%q: no proper place in the list", l.ID)
		}
		ids[l.ID] = true
		asked := 0
		for i, st := range l.Steps {
			var seen [game.NumTypes]int
			held := 0
			for _, h := range st.Hands {
				for _, c := range slices.Concat(h...) {
					seen[c]++
					held++
				}
			}
			for _, x := range st.Trick {
				for _, c := range x.Cards {
					if l.ID != "bids" { // these are shown and stay in the hand
						seen[c]++
					}
				}
			}
			for _, c := range st.Pile.Cards {
				seen[c]++
			}
			for c, k := range seen {
				if k > cfg.Decks {
					t.Errorf("%s step %d: %d copies of %s", l.ID, i, k, card(game.Card(c)))
				}
			}
			if len(st.Middle.Rows) > 0 && held+len(st.Trick) > 0 {
				t.Errorf("%s step %d: cards on the board and in hands", l.ID, i)
			}
			for _, p := range st.Open {
				if len(st.Hands[p]) == 0 {
					t.Errorf("%s step %d: asks about an empty hand", l.ID, i)
				}
			}
			if st.Ask != nil {
				asked++
			}
		}
		if asked == 0 || len(l.Steps) > 20 {
			t.Errorf("%s: %d questions in %d steps", l.ID, asked, len(l.Steps))
		}
	}
}

// Both lists are for looking things up, so everything in them needs a name and a text
// of its own, and the parts of the rules have to stay together.
func TestLists(t *testing.T) {
	for n := 7; n <= 9; n++ {
		ids, part := map[string]bool{}, map[string]bool{}
		for i, r := range rules(game.MustConfig(n)) {
			if ids[r.ID] || r.Name == "" || !strings.HasSuffix(r.Text, ".") || i == 0 && r.Part == "" || part[r.Part] && r.Part != "" {
				t.Errorf("rule %+v", r)
			}
			ids[r.ID], part[r.Part] = true, true
		}
	}
	names, terms := map[string]bool{}, map[string]bool{}
	for _, w := range words() {
		if names[w.Name] || terms[w.Term] || w.Name == "" || w.Term == "" || w.Say == "" || !strings.HasSuffix(w.Text, ".") {
			t.Errorf("word %+v", w)
		}
		names[w.Name], terms[w.Term] = true, true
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
