package lab

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// Puzzle is a position from a simulated round for seat 0 to solve: find the best
// play, tell who a hidden friend is, or show a called card or keep it.
type Puzzle struct {
	Kind    string         `json:"kind"` // one of Kinds
	Players int            `json:"players"`
	Seed    uint64         `json:"seed"`
	Acts    string         `json:"acts"` // every action so far, see write
	Rating  int            `json:"rating"`
	Options []PuzzleOption `json:"options,omitempty"` // best first
	Friends []int          `json:"friends,omitempty"` // still hidden
	shows   bool           // the answer to a "side" puzzle
}

// Kinds of puzzles.
var Kinds = []string{"play", "friend", "side"}

// PuzzleOption is a play with what the simulations say about it.
type PuzzleOption struct {
	Play   string  `json:"play"`
	Win    float64 `json:"win"`
	Points float64 `json:"points"`
	Behind float64 `json:"behind"` // levels lost against the best
}

// Cards are written as one letter each, so that a whole round fits in a line.
const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz01"

func write(a *game.Action) string {
	cards := func(cs []game.Card) string {
		var b strings.Builder
		for _, c := range cs {
			b.WriteByte(letters[c])
		}
		return b.String()
	}
	switch a.Kind {
	case game.Pass:
		return "."
	case game.Declare:
		return fmt.Sprintf("!%c%d ", letters[a.Card], a.Count)
	case game.BuryAll:
		return "<" + cards(a.Play.Cards()) + " "
	case game.GoSolo:
		return "= "
	case game.CallFriends:
		s := "?"
		for _, c := range a.Calls[:a.NCalls] {
			alive := byte('-')
			if c.Alive {
				alive = '+'
			}
			s += fmt.Sprintf("%c%d%c", letters[c.Card], c.Ordinal, alive)
		}
		return s + " "
	}
	return cards(a.Play.Cards()) + " "
}

func read(s string) (out []game.Action, err error) {
	card := func(b byte) game.Card {
		i := strings.IndexByte(letters, b)
		if i < 0 {
			err = fmt.Errorf("bad card %q", b)
			return 0
		}
		return game.Card(i)
	}
	for len(s) > 0 && err == nil {
		if s[0] == '.' {
			out = append(out, game.Action{Kind: game.Pass})
			s = s[1:]
			continue
		}
		word, rest, _ := strings.Cut(s, " ")
		s = rest
		a := game.Action{Kind: game.PlayCards}
		switch {
		case word == "=":
			a.Kind, word = game.GoSolo, ""
		case word[0] == '!' && len(word) == 3:
			a.Kind, a.Card, a.Count, word = game.Declare, card(word[1]), word[2]-'0', ""
		case word[0] == '<':
			a.Kind, word = game.BuryAll, word[1:]
		case word[0] == '?':
			a.Kind = game.CallFriends
			for word = word[1:]; len(word) >= 3 && int(a.NCalls) < len(a.Calls); word = word[3:] {
				a.Calls[a.NCalls] = game.Call{Card: card(word[0]), Ordinal: word[1] - '0', Alive: word[2] == '+'}
				a.NCalls++
			}
		}
		if len(word) > 25 {
			return nil, fmt.Errorf("too many cards in %q", word)
		}
		for i := range len(word) {
			a.Play.Add(card(word[i]), 1)
		}
		out = append(out, a)
	}
	return out, err
}

// Steps replays the round up to the puzzle: the states before every action, and
// the position to solve last.
func (p *Puzzle) Steps() ([]game.State, []game.Action, error) {
	cfg, err := game.NewConfig(p.Players)
	if err != nil {
		return nil, nil, err
	}
	acts, err := read(p.Acts)
	if err != nil {
		return nil, nil, err
	}
	s := Deal(cfg, p.Seed)
	states := []game.State{*s}
	for i := range acts {
		if err := s.Apply(&acts[i]); err != nil {
			return nil, nil, fmt.Errorf("the puzzle no longer fits the rules: %w", err)
		}
		states = append(states, *s)
	}
	return states, acts, nil
}

// Action reads the play of an option.
func (o *PuzzleOption) Action() (game.Action, error) {
	a, err := read(o.Play + " ")
	if err != nil || len(a) != 1 {
		return game.Action{}, fmt.Errorf("bad play %q", o.Play)
	}
	return a[0], nil
}

// Puzzles looks through rounds for good puzzles of the given kinds, until ctx is
// over or it has n of each. Half of the called cards are to be shown and half to
// be kept, so that guessing doesn't help. note is told how many there are so far.
func Puzzles(ctx context.Context, from uint64, n int, kinds []string, note func(found map[string]int)) []Puzzle {
	var mu sync.Mutex
	var out []Puzzle
	found, sides := map[string]int{}, map[bool]int{}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	wanted := func() (w []string) {
		for _, k := range kinds {
			if found[k] < n {
				w = append(w, k)
			}
		}
		return w
	}
	Parallel(ctx, 1<<30, 1, func(lo, hi int) {
		for i := lo; i < hi && ctx.Err() == nil; i++ {
			mu.Lock()
			w := wanted()
			mu.Unlock()
			got := puzzlesIn(ctx, game.MustConfig([]int{7, 7, 7, 8, 9}[i%5]), from+uint64(i), w)
			mu.Lock()
			for _, p := range got {
				if found[p.Kind] == n {
					continue
				}
				if p.Kind == "side" {
					if sides[p.shows] == (n+1)/2 {
						continue
					}
					sides[p.shows]++
				}
				found[p.Kind]++
				out = append(out, p)
			}
			if note != nil {
				note(found)
			}
			if len(wanted()) == 0 {
				stop()
			}
			mu.Unlock()
		}
	})
	slices.SortFunc(out, func(a, b Puzzle) int {
		return cmp.Or(slices.Index(Kinds, a.Kind)-slices.Index(Kinds, b.Kind), a.Rating-b.Rating, cmp.Compare(a.Seed, b.Seed))
	})
	return out
}

// puzzlesIn plays one round between characters and returns at most one puzzle of
// each kind from it.
func puzzlesIn(ctx context.Context, cfg *game.Config, seed uint64, kinds []string) (out []Puzzle) {
	r := rand.New(rand.NewPCG(seed, 61))
	rules := bot.NewRules(bot.Default())
	table := []bot.Bot{rules, rules}
	for len(table) < cfg.Players {
		s, err := Parse(Characters[r.IntN(len(Characters))].Spec)
		if err != nil {
			panic(err)
		}
		table = append(table, s.Make(seed))
	}
	table[0] = bot.NewLearned(bot.Trained())
	st := Deal(cfg, seed)
	acts := ""
	var hidden []Puzzle // friend puzzles, to be settled when the round is over
	play, friend, side := slices.Contains(kinds, "play"), slices.Contains(kinds, "friend"), slices.Contains(kinds, "side")
	for st.Phase != game.Done && ctx.Err() == nil {
		v := st.View(st.ToAct)
		if st.Phase == game.PlayPhase && st.ToAct == 0 {
			p := Puzzle{Players: cfg.Players, Seed: seed, Acts: acts}
			if play && st.TrickNo > 0 && r.IntN(3) == 0 && p.isPlay(v) {
				out, play = append(out, p), false
			}
			if side && st.TrickNo > 1 && r.IntN(2) == 0 && p.isSide(v) {
				out, side = append(out, p), false
			}
			if friend && !st.Solo && st.TrickNo >= 3 && RoleOf(v) == Peasant {
				p.Kind = "friend"
				hidden = append(hidden, p)
			}
		}
		a := table[st.ToAct].Act(v)
		acts += write(&a)
		st.Do(&a)
	}
	if ctx.Err() != nil {
		return nil
	}
	r.Shuffle(len(hidden), func(i, j int) { hidden[i], hidden[j] = hidden[j], hidden[i] })
	for _, p := range hidden {
		if p.isFriend(st.Result.Team) {
			return append(out, p)
		}
	}
	return out
}

// isSide decides whether it clearly matters if the called card is shown now. The
// options are the best play that shows it and the best that doesn't.
func (p *Puzzle) isSide(v game.View) bool {
	b := bot.NewSearch(bot.Default(), 60, p.Seed)
	if _, _, ok := b.Rules.Dilemma(v); !ok {
		return false
	}
	// two returns the best option on either side, the better one first.
	two := func(opts []bot.Option) (best []bot.Eval) {
		var had [2]bool
		for _, e := range b.Eval(v, opts, false) {
			k := 0
			if bot.Shows(v, &e.Action.Play) {
				k = 1
			}
			if !had[k] {
				had[k] = true
				best = append(best, e)
			}
		}
		return best
	}
	rough := two(b.Rules.Candidates(v))
	if len(rough) < 2 || rough[1].Behind < 0.12 {
		return false
	}
	b.Worlds = 1200
	best := two([]bot.Option{{Action: rough[0].Action}, {Action: rough[1].Action}})
	gap := best[1].Behind
	if gap < 0.12 || best[1].Win > best[0].Win-0.02 || best[0].Win < 0.12 || best[0].Win > 0.9 {
		return false // close, hard to explain, or nearly over
	}
	for _, e := range best {
		p.Options = append(p.Options, PuzzleOption{strings.TrimSpace(write(&e.Action)), e.Win, e.Points, e.Behind})
	}
	// Easy when a clear lead says what to do, hard when it says the opposite.
	ahead := bot.Lead(v) - bot.Mark(v.Cfg().Players)
	p.Kind, p.shows = "side", bot.Shows(v, &best[0].Action.Play)
	p.Rating = 950 + int(250*math.Exp(-math.Abs(float64(ahead))/40)) + int(300*math.Exp(-gap/0.25))
	if (ahead >= 0) != p.shows {
		p.Rating += 450
	}
	return true
}

// isPlay decides whether a position makes a puzzle: few good plays, clearly
// better than the rest, with the round still open. It fills in the options.
func (p *Puzzle) isPlay(v game.View) bool {
	b := bot.NewSearch(bot.Default(), 48, p.Seed)
	opts := b.Rules.Candidates(v)
	if len(opts) > 9 {
		opts = opts[:9]
	}
	simple := bot.Greedy{}.Act(v)
	if !slices.ContainsFunc(opts, func(o bot.Option) bool { return o.Action == simple }) {
		opts = append(opts, bot.Option{Action: simple})
	}
	if len(opts) < 3 {
		return false
	}
	rough := b.Eval(v, opts, false)
	if e := rough[0]; e.Win < 0.12 || e.Win > 0.88 || rough[len(rough)/2].Behind < 0.12 {
		return false
	}
	b.Worlds = 1200
	evals := b.Eval(v, opts, false)
	good, gap := 0, 1.0
	at := func(a game.Action) (behind float64) {
		for _, e := range evals {
			if e.Action == a {
				behind = e.Behind
			}
		}
		return
	}
	for _, e := range evals {
		if e.Win > evals[0].Win+0.02 {
			return false // worth more, but wins less often: hard to explain
		}
		if e.Behind < 0.05 {
			good++
		} else {
			gap = min(gap, e.Behind)
		}
		p.Options = append(p.Options, PuzzleOption{strings.TrimSpace(write(&e.Action)), e.Win, e.Points, e.Behind})
	}
	if evals[0].Win < 0.1 || evals[0].Win > 0.9 || gap < 0.09 || good > max(1, len(evals)/3) {
		return false
	}
	ruleMiss, simpleMiss := at(opts[0].Action), at(simple)
	if simpleMiss < 0.05 && ruleMiss < 0.05 {
		return false // the natural play is right
	}
	// Harder when the rule-based bot goes wrong, and when little is at stake.
	p.Kind = "play"
	p.Rating = 1150
	if simpleMiss >= 0.05 {
		p.Rating += 80
	}
	if ruleMiss >= 0.05 {
		p.Rating += 330
	}
	p.Rating += int(350 * math.Exp(-gap/0.12))
	p.Rating -= 60 * (good - 1)
	return true
}

// isFriend decides whether the clues at this point give a hidden friend away.
func (p *Puzzle) isFriend(team []int) bool {
	states, _, err := p.Steps()
	if err != nil {
		panic(err)
	}
	st := &states[len(states)-1]
	w := bot.Default()
	odds := bot.Suspicion(st.View(0), &w)
	known := st.Known()
	for _, seat := range st.Slots[:st.NCalls] {
		if seat >= 0 {
			known |= 1 << seat // just showed the called card
		}
	}
	top, second := 0, 0
	for seat := 1; seat < p.Players; seat++ {
		if known>>seat&1 == 1 {
			continue
		}
		if top == 0 || odds[seat] > odds[top] {
			top, second = seat, top
		} else if second == 0 || odds[seat] > odds[second] {
			second = seat
		}
	}
	if top == 0 || second == 0 || odds[top] < 0.42 || odds[top] < 1.4*odds[second] || !slices.Contains(team, top) {
		return false
	}
	for _, f := range team {
		if known>>f&1 == 0 {
			p.Friends = append(p.Friends, f)
		}
	}
	p.Rating = 1900 - int(900*min(1, (odds[top]-odds[second])*1.6))
	return true
}
