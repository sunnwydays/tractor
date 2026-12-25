package lab

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"strings"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// Principle is a strategy idea as a paired experiment. Without is play that
// ignores the idea, With follows it; both are changes to the tuned weights, or
// the name of a strategy.
type Principle struct {
	ID      string `json:"id"`
	Group   string `json:"group"`
	Title   string `json:"title"`
	Why     string `json:"why"`
	Scope   Scope  `json:"scope"`
	Without string `json:"without"`
	With    string `json:"with"`
}

// Finding is a measured principle.
type Finding struct {
	Principle
	N       int     `json:"n"`
	Diff    float64 `json:"diff"`
	CI      float64 `json:"ci"`
	WinFrom float64 `json:"winFrom"`
	WinTo   float64 `json:"winTo"`
	PtsFrom float64 `json:"ptsFrom"`
	PtsTo   float64 `json:"ptsTo"`
	Field   string  `json:"field"` // how everybody else plays
}

// Untuned are the hand-set weights the tuning started from.
const Untuned = "DeclareAt=10.5,CallRank=3,CallDead=1,CallSame=0,CallLen=0.3,CallHeld=0.5,KeepTop=9,KeepPair=1.5,WillBeat=0.8,Throw=0.9,Reveal=6,RevealRace=3,DrawP=-2,DrawLL=1,MateHelp=0.6"

func (p Principle) Measure(cfg *game.Config, from uint64, n int) (Finding, error) {
	spec := func(s string) string {
		if s != "" && !strings.Contains(s, "=") {
			return s
		}
		return "rules:" + s
	}
	f, err := Compare(cfg, p.Title, p.Scope, "rules", spec(p.Without), spec(p.With), from, n)
	f.Principle = p
	return f, err
}

// FindingOf runs an experiment and sums it up.
func FindingOf(p Principle, e *Experiment) Finding {
	c := e.Run(context.Background(), nil)
	return Finding{p, e.N, c.Diff.Mean(), c.Diff.CI(), c.BaseWin.Mean(), c.VarWin.Mean(), c.BasePts.Mean(), c.VarPts.Mean(), e.Field.Name}
}

// Standing is a strategy's result in the league.
type Standing struct {
	Name  string  `json:"name"`
	Label string  `json:"label"`
	Mean  float64 `json:"mean"` // levels per round, against the average
	CI    float64 `json:"ci"`
	Win   float64 `json:"win"`
	N     int     `json:"n"` // rounds
}

// League plays every deal once per strategy. The players sit down in a random order
// and move on by one seat each time, so that everybody plays every hand once, as in
// duplicate bridge. The score is what a strategy does better than all of them on
// average.
func League(cfg *game.Config, names []string, from uint64, n int) ([]Standing, error) {
	var ss []Strategy
	for _, name := range names {
		s, err := Parse(name)
		if err != nil {
			return nil, err
		}
		ss = append(ss, s)
	}
	swing, win := make([]Stat, len(ss)), make([]Stat, len(ss))
	var mu sync.Mutex
	Parallel(context.Background(), n, 1, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			seed := from + uint64(i)
			order := rand.New(rand.NewPCG(seed, 17)).Perm(len(ss))
			levels, wins, all := make([]Stat, len(ss)), make([]Stat, len(ss)), 0.0
			for shift := range ss {
				who := func(p int) int { return order[(p+shift)%len(ss)] }
				bots := make([]bot.Bot, cfg.Players)
				for p := range bots {
					bots[p] = ss[who(p)].Make(seed*64 + uint64(p))
				}
				st := Deal(cfg, seed)
				Play(st, func(v game.View) bot.Bot { return bots[v.Seat] })
				for p := range bots {
					x := st.Result.SwingFor(p)
					levels[who(p)].Add(x)
					wins[who(p)].Add(share(x > 0))
				}
			}
			for _, x := range levels {
				all += x.Mean() / float64(len(ss))
			}
			mu.Lock()
			for k := range ss {
				swing[k].Add(levels[k].Mean() - all)
				win[k].Add(wins[k].Mean())
			}
			mu.Unlock()
		}
	})
	out := make([]Standing, len(ss))
	for k := range ss {
		out[k] = Standing{Name: names[k], Mean: swing[k].Mean(), CI: swing[k].CI(), Win: win[k].Mean(), N: n * len(ss)}
	}
	return out, nil
}

// Balance is how a table size and kitty rule play out.
type Balance struct {
	Players  int       `json:"players"`
	Kitty    string    `json:"kitty"` // multipliers: single/pair and up
	N        int       `json:"n"`
	Landlord float64   `json:"landlord"` // landlord team wins
	CI       float64   `json:"ci"`
	Points   float64   `json:"points"` // mean peasant points
	Fair     int       `json:"fair"`   // peasant points that split the rounds closest to 50/50
	Rows     []float64 `json:"rows"`   // share of rounds per result row
}

// MeasureBalance plays rounds with the rule-based bot in every seat.
func MeasureBalance(players int, single, pair int, label string, from uint64, n int) Balance {
	cfg := game.MustConfig(players)
	cfg.KittySingle, cfg.KittyPair, cfg.KittyTriple, cfg.KittyTractor = single, pair, pair, pair
	out := Balance{Players: players, Kitty: label, N: n, Rows: make([]float64, len(cfg.Rows))}
	var win, pts Stat
	hist := make([]int, 400)
	b := bot.NewRules(bot.Default())
	var mu sync.Mutex
	Parallel(context.Background(), n, 0, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			st := Deal(cfg, from+uint64(i))
			Play(st, func(game.View) bot.Bot { return b })
			r := st.Result
			mu.Lock()
			w := 0.0
			if r.LandlordWon {
				w = 1
			}
			win.Add(w)
			pts.Add(float64(r.Points))
			hist[min(len(hist)-1, r.Points/5)]++
			out.Rows[r.Row]++
			mu.Unlock()
		}
	})
	for i := range out.Rows {
		out.Rows[i] /= float64(n)
	}
	out.Landlord, out.CI, out.Points = win.Mean(), win.CI(), pts.Mean()
	below, best := 0, n
	for i, k := range hist {
		if d := abs(2*below - n); d < best {
			best, out.Fair = d, i*5
		}
		below += k
	}
	return out
}

func abs(x int) int { return max(x, -x) }

// Report is everything the Lab and Playbook pages show, and the table on the
// Town page.
type Report struct {
	Players  int             `json:"players"`
	Seed     uint64          `json:"seed"`
	Findings []Finding       `json:"findings"`
	League   []Standing      `json:"league"`
	Versus   []Finding       `json:"versus"` // strategies against each other on the same deals
	Sizes    Sizes           `json:"sizes"`
	Balance  []Balance       `json:"balance"`
	Tells    *TellStudy      `json:"tells"`
	Showing  []Showing       `json:"showing"`
	Joining  []Joining       `json:"joining"`
	Timing   []Timing        `json:"timing"`    // when to show a called card, by the number of players
	Cashing  []Cashing       `json:"cashing"`   // when to lead a sure winner
	Overrule []Overrule      `json:"overrules"` // where the network's edge comes from
	Calling  []Finding       `json:"calling"`   // the network's friend calls, by what the holders believe
	Knowing  []Finding       `json:"knowing"`   // what information is worth
	Thinking []Depth         `json:"thinking"`  // what playing moves out adds, by the deals tried
	Habits   *HabitStudy     `json:"habits"`
	Solo     []Solo          `json:"solo"`
	Fields   *Fields         `json:"fields"`
	Champs   []Champ         `json:"champs"`
	AtJ      []Champ         `json:"atJ"`   // one who won't volunteer at J, and six regulars
	Curve    json.RawMessage `json:"curve"` // how the networks got better, from "ff learn"
}

// Champ is how often a character wins whole matches at a table of characters.
type Champ struct {
	Name string `json:"name"`
	Win  Effect `json:"win"`
	N    int    `json:"n"`
}

// Champions plays matches between the characters given, one per seat.
func Champions(cfg *game.Config, who []Character, from uint64, n int) ([]Champ, error) {
	var table []Strategy
	for _, c := range who {
		s, err := Parse(c.Spec)
		if err != nil {
			return nil, err
		}
		table = append(table, s)
	}
	m := PlayMatches(context.Background(), cfg, table, from, n, nil)
	out := []Champ{}
	for i, c := range who {
		k := float64(m.Wins[i]) // wins are ones, everything else zeros
		out = append(out, Champ{c.Name, Stat{float64(m.N), k, k}.Effect(), m.N})
	}
	return out, nil
}

// HabitStudy says what strategies do differently.
type HabitStudy struct {
	Who  []string `json:"who"`
	Rows []Habit  `json:"rows"`
}

// Compare measures one strategy against another in a field, all three as Parse
// reads them.
func Compare(cfg *game.Config, title string, scope Scope, field, base, variant string, from uint64, n int) (Finding, error) {
	e := Experiment{Cfg: cfg, Scope: scope, From: from, N: n}
	for _, x := range []struct {
		to   *Strategy
		spec string
	}{{&e.Field, field}, {&e.Base, base}, {&e.Variant, variant}} {
		var err error
		if *x.to, err = Parse(x.spec); err != nil {
			return Finding{}, err
		}
	}
	return FindingOf(Principle{Title: title, Scope: scope, Without: base, With: variant}, &e), nil
}
