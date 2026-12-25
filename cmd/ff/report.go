package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

// reporter measures the parts of the report. n is the deals per finding, slow
// those for anything that simulates its moves.
type reporter struct {
	lab.Report
	cfg     *game.Config
	n, slow int
}

var reportParts = []struct {
	name string
	run  func(*reporter) error
}{
	{"findings", (*reporter).findings}, {"versus", (*reporter).versus}, {"sizes", (*reporter).sizes}, {"league", (*reporter).league}, {"balance", (*reporter).balance},
	{"tells", (*reporter).tells}, {"showing", (*reporter).showing}, {"joining", (*reporter).joining}, {"timing", (*reporter).timing}, {"cashing", (*reporter).cashing}, {"overrules", (*reporter).overrules}, {"calling", (*reporter).calling}, {"knowing", (*reporter).knowing}, {"thinking", (*reporter).thinking},
	{"habits", (*reporter).habits}, {"solo", (*reporter).solo}, {"fields", (*reporter).fields}, {"champs", (*reporter).champs}, {"atj", (*reporter).atJ}, {"curve", (*reporter).curve},
}

// report measures everything the Lab and Playbook pages show. Parts can be run
// one at a time; the others keep their last results.
func report(args []string) error {
	all := []string{}
	for _, p := range reportParts {
		all = append(all, p.name)
	}
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	out := fs.String("out", "web/data/report.json", "file to update")
	only := fs.String("only", strings.Join(all, ","), "parts to measure")
	n := fs.Int("n", 20000, "deals per finding")
	slow := fs.Int("search", 1200, "deals per comparison with a bot that simulates")
	from := fs.Uint64("seed", 500_000_000, "first seed, apart from every tuning seed")
	fs.Parse(args)
	r := reporter{cfg: game.MustConfig(7), n: *n, slow: *slow}
	if b, err := os.ReadFile(*out); err == nil {
		if err := json.Unmarshal(b, &r.Report); err != nil {
			return err
		}
	}
	r.Players, r.Seed = 7, *from
	start := time.Now()
	for _, name := range strings.Split(*only, ",") {
		known := false
		for _, p := range reportParts {
			if p.name == name {
				known = true
				begin := time.Now()
				if err := p.run(&r); err != nil {
					return err
				}
				fmt.Printf("-- %s took %s\n", name, time.Since(begin).Round(100*time.Millisecond))
			}
		}
		if !known {
			return fmt.Errorf("unknown part %q", name)
		}
	}
	b, err := json.MarshalIndent(r.Report, "", " ")
	if err != nil {
		return err
	}
	fmt.Println("took", time.Since(start).Round(time.Second))
	return os.WriteFile(*out, append(b, '\n'), 0o644)
}

// seeds gives each measurement deals of its own.
func (r *reporter) seeds(k int) uint64 { return r.Seed + uint64(k)*1_000_000 }

func show(f lab.Finding) {
	fmt.Printf("%-70s %+.3f ±%.3f  win %.1f%% -> %.1f%%  (%d)\n", f.Title, f.Diff, f.CI, 100*f.WinFrom, 100*f.WinTo, f.N)
}

// versus is a comparison between two strategies.
type versus struct {
	title                string
	scope                lab.Scope
	field, base, variant string
}

func (r *reporter) compare(list []versus, k, n int) (out []lab.Finding, err error) {
	for i, v := range list {
		deals := n
		if strings.Contains(v.base+v.variant, "search") {
			deals = r.slow
		} else if v.variant == "allseeing" { // tries every move, on one deal
			deals = min(n, 8*r.slow)
		}
		f, err := lab.Compare(r.cfg, v.title, v.scope, v.field, v.base, v.variant, r.seeds(k+i), deals)
		if err != nil {
			return nil, err
		}
		show(f)
		out = append(out, f)
	}
	return out, nil
}

func (r *reporter) findings() error {
	r.Findings = nil
	for i, p := range lab.Principles {
		f, err := p.Measure(r.cfg, r.seeds(i), r.n)
		if err != nil {
			return err
		}
		show(f)
		r.Findings = append(r.Findings, f)
	}
	return nil
}

const (
	theNetwork = "The self-taught network instead of the tuned rules"
	theHabits  = "The network's two habits on top of the tuned rules"
)

func (r *reporter) versus() (err error) {
	r.Versus, err = r.compare([]versus{
		{"The tuned rules instead of the simple bot", lab.Seat, "rules", "greedy", "rules"},
		{"Simulating every move instead of the tuned rules", lab.Seat, "rules", "rules", "search40"},
		{theNetwork, lab.Seat, "rules", "rules", "learned"},
		{"The network instead of simulating every move", lab.Seat, "rules", "search40", "learned"},
		{"The network as landlord", lab.Landlord, "rules", "rules", "learned"},
		{"As landlord, only its friend calls", lab.Landlord, "rules", "rules", "learned:call"},
		{"As landlord, only its bury", lab.Landlord, "rules", "rules", "learned:bury"},
		{"As landlord, only its card play", lab.Landlord, "rules", "rules", "learned:play"},
		{"As landlord, its bury on top of its calls and card play", lab.Landlord, "rules", "learned:call+play", "learned"},
		{"The network as the friends", lab.Friend, "rules", "rules", "learned"},
		{"The network as the peasants", lab.Peasant, "rules", "rules", "learned"},
		{"The network, but only as landlord", lab.Seat, "rules", "rules", "learned@landlord"},
		{"The network, but only while its card is called", lab.Seat, "rules", "rules", "learned@friend"},
		{"The network, but only as a peasant", lab.Seat, "rules", "rules", "learned@peasant"},
		{"All friends join whoever is winning", lab.Friend, "rules", "rules", "count"},
		{"Joining whoever is winning where everybody does", lab.Seat, "count", "rules", "count"},
		{theHabits, lab.Seat, "rules", "rules", lab.Taught},
	}, 100, r.n)
	return err
}

// sizes measures the ideas and the network again at bigger tables, for which
// nothing was tuned.
func (r *reporter) sizes() error {
	r.Sizes = lab.Sizes{}
	for k, players := range []int{8, 9} {
		cfg := game.MustConfig(players)
		add := func(f lab.Finding, err error) error {
			if err != nil {
				return err
			}
			r.Sizes[f.Title] = append(r.Sizes[f.Title], lab.Sized{Players: players, Effect: lab.Effect{Mean: f.Diff, CI: f.CI}})
			f.Title = fmt.Sprintf("%d players: %s", players, f.Title)
			show(f)
			return nil
		}
		if err := add(lab.Compare(cfg, theNetwork, lab.Seat, "rules", "rules", "learned", r.seeds(500+100*k), r.n)); err != nil {
			return err
		}
		if err := add(lab.Compare(cfg, theHabits, lab.Seat, "rules", "rules", lab.Taught, r.seeds(550+100*k), r.n)); err != nil {
			return err
		}
		for i, p := range lab.Principles {
			if err := add(p.Measure(cfg, r.seeds(501+100*k+i), r.n)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *reporter) league() error {
	names := []string{"greedy", "rules:" + lab.Untuned, "rules", lab.Taught, "search40", "learned", "think40"}
	labels := []string{"Simple", "Hand-set rules", "Tuned rules", "Tuned rules, two habits more", "Rules that simulate", "Self-taught network", "Network that simulates"}
	l, err := lab.League(r.cfg, names, r.seeds(200), r.slow)
	if err != nil {
		return err
	}
	for i := range l {
		l[i].Label = labels[i]
		fmt.Printf("%-20s %+.3f ±%.3f  win %.1f%%\n", labels[i], l[i].Mean, l[i].CI, 100*l[i].Win)
	}
	r.League = l
	return nil
}

func (r *reporter) balance() error {
	r.Balance = nil
	for i, p := range []int{7, 8, 9} {
		r.Balance = append(r.Balance, lab.MeasureBalance(p, 2, 4, "×2, pairs ×4", r.seeds(300+i), r.n))
	}
	for i, k := range [][2]int{{0, 0}, {1, 1}, {4, 8}} {
		label := []string{"no kitty points", "×1", "×4, pairs ×8"}[i]
		r.Balance = append(r.Balance, lab.MeasureBalance(7, k[0], k[1], label, r.seeds(300), r.n))
	}
	for _, b := range r.Balance {
		fmt.Printf("%d players %-16s landlord %.1f%% ±%.1f  points %.0f  fair at %d\n", b.Players, b.Kitty, 100*b.Landlord, 100*b.CI, b.Points, b.Fair)
	}
	return nil
}

func (r *reporter) tells() error {
	r.Tells = lab.StudyTells(r.cfg, r.n*3/2)
	fmt.Printf("first suspect right %.1f%%, blind %.1f%%\n", 100*r.Tells.Read.Right, 100*r.Tells.Flat.Right)
	return nil
}

func (r *reporter) showing() error {
	r.Showing = lab.StudyShowing(r.cfg, r.seeds(400), r.n*2)
	for _, s := range r.Showing {
		fmt.Printf("%-40s friend %.0f%%, wins %.0f%% then and %.0f%% otherwise  own %+.3f ±%.3f  team %+.3f ±%.3f\n", s.Name, 100*s.Friend, 100*s.AsFriend, 100*s.AsPeasant, s.Own.Mean, s.Own.CI, s.Team.Mean, s.Team.CI)
	}
	return nil
}

func (r *reporter) timing() error {
	r.Timing = nil
	for i, players := range []int{7, 8, 9} {
		t := lab.StudyTiming(game.MustConfig(players), r.seeds(410+i), r.n*5)
		r.Timing = append(r.Timing, t)
		fmt.Printf("%d players, mark %d:", players, t.Mark)
		for _, x := range t.Worth {
			fmt.Printf(" %+d: %+.2f", x.Lead, x.Mean)
		}
		fmt.Println()
	}
	return nil
}

func (r *reporter) cashing() error {
	r.Cashing = lab.StudyCashing(r.cfg, r.seeds(420), r.n*5)
	for _, x := range r.Cashing {
		fmt.Printf("%-8s %+.3f ±%.3f  takes its trick %.0f%%  (%d)\n", x.ID, x.Mean, x.CI, 100*x.Takes, x.N)
	}
	return nil
}

func (r *reporter) overrules() error {
	r.Overrule = lab.StudyOverrules(r.cfg, r.seeds(425), r.n*5)
	all := 0.0
	for _, x := range r.Overrule {
		all += x.Gain.Mean
		fmt.Printf("%-8s %.3f times a round  %+.4f ±%.4f\n", x.ID, x.Times, x.Gain.Mean, x.Gain.CI)
	}
	fmt.Printf("together %+.4f\n", all)
	return nil
}

func (r *reporter) joining() (err error) {
	if r.Joining, err = lab.StudyJoining(r.cfg, []string{"rules", "learned"}, r.seeds(405), r.n); err != nil {
		return err
	}
	for _, j := range r.Joining {
		fmt.Printf("%-8s", j.Spec)
		for _, x := range j.Show {
			fmt.Printf(" %+d: %.0f%%", x.Lead, 100*x.Mean)
		}
		fmt.Println()
	}
	return nil
}

func (r *reporter) calling() (err error) {
	r.Calling, err = r.compare([]versus{
		{"When holders take the call for granted", lab.Landlord, "rules", "rules", "learned:call"},
		{"When holders know the odds", lab.Landlord, "rules:Hedge=1", "rules", "learned:call"},
	}, 410, r.n)
	return err
}

func (r *reporter) knowing() (err error) {
	r.Knowing, err = r.compare([]versus{
		{"Remember every card played", lab.Seat, "rules", "rules:MemTrump=0,MemHigh=0,MemLow=0,MemVoid=0", "rules"},
		{"Read the others for hidden friends", lab.Seat, "rules", "rules:" + lab.NoTells, "rules"},
		{"Be told who the friends are", lab.Seat, "rules", "rules", "told"},
		{"Try every move with all hands open", lab.Seat, "rules", "rules", "allseeing"},
	}, 420, r.n*2)
	return err
}

func (r *reporter) thinking() error {
	r.Thinking = nil
	for _, worlds := range []int{10, 40, 160} {
		d, err := lab.StudyDepth(r.cfg, worlds, r.seeds(480), r.slow)
		if err != nil {
			return err
		}
		show(d.Rules)
		show(d.Network)
		r.Thinking = append(r.Thinking, d)
	}
	return nil
}

func (r *reporter) habits() error {
	h := &lab.HabitStudy{Who: []string{"rules", "learned"}}
	var who []lab.Strategy
	for _, name := range h.Who {
		s, err := lab.Parse(name)
		if err != nil {
			return err
		}
		who = append(who, s)
	}
	h.Rows = lab.Habits(r.cfg, who[0], who, r.seeds(430), r.n)
	for _, x := range h.Rows {
		fmt.Printf("%-9s %-45s %6.1f %6.1f %s\n", x.Role, x.Name, x.Mean[0], x.Mean[1], x.Unit)
	}
	r.Habits = h
	return nil
}

func (r *reporter) solo() error {
	r.Solo = lab.StudySolo(r.cfg, r.seeds(440), min(r.n*10, 1_000_000))
	for _, s := range r.Solo {
		fmt.Printf("%2d trumps (%4.1f%% of hands): alone wins %4.1f%%, with friends %4.1f%%, %+.2f ±%.2f\n", s.Trumps, 100*s.Share, 100*s.Alone, 100*s.Called, s.Gain.Mean, s.Gain.CI)
	}
	return nil
}

func (r *reporter) fields() (err error) {
	if r.Fields, err = lab.StudyFields(r.cfg, lab.Characters, r.seeds(450), r.n/2); err != nil {
		return err
	}
	for i, row := range r.Fields.Gain {
		fmt.Printf("%-4s landlord wins %.0f%%", r.Fields.Who[i], 100*r.Fields.Landlord[i])
		for _, g := range row {
			fmt.Printf("  %+.2f", g.Mean)
		}
		fmt.Println()
	}
	return nil
}

func (r *reporter) champs() (err error) {
	if r.Champs, err = lab.Champions(r.cfg, lab.Characters[:r.cfg.Players], r.seeds(460), r.n/4); err != nil {
		return err
	}
	for _, c := range r.Champs {
		fmt.Printf("%-4s wins %.1f%% ±%.1f of %d matches\n", c.Name, 100*c.Win.Mean, 100*c.Win.CI, c.N)
	}
	return nil
}

// atJ seats somebody who never declares first at level J among six regulars.
func (r *reporter) atJ() (err error) {
	who := []lab.Character{{Name: "Waits at J", Spec: "rules:DeclareJ=99"}}
	for len(who) < r.cfg.Players {
		who = append(who, lab.Characters[0])
	}
	if r.AtJ, err = lab.Champions(r.cfg, who, r.seeds(470), r.n); err != nil {
		return err
	}
	fmt.Printf("waiting at J wins %.1f%% ±%.1f of %d matches\n", 100*r.AtJ[0].Win.Mean, 100*r.AtJ[0].Win.CI, r.AtJ[0].N)
	return nil
}

func (r *reporter) curve() error {
	r.Curve = bot.LearningCurve()
	return nil
}
