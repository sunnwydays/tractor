// Command ff runs the Finding Friends lab.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"math"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
	"ffl/internal/tutor"
)

func main() {
	cmds := map[string]func([]string) error{"compare": compare, "tune": tune, "serve": serve, "report": report, "match": match, "learn": learnCmd, "tells": tells, "habits": habits, "evolve": evolve, "puzzles": puzzles, "lessons": lessons}
	if len(os.Args) < 2 || cmds[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, "usage: ff serve|compare|match|evolve|puzzles|lessons|habits|tells|learn|tune|report [flags]")
		os.Exit(2)
	}
	// Playing rounds leaves a lot of garbage on a small heap. Collecting it less
	// often makes simulations about half again as fast.
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(1000)
	}
	if err := cmds[os.Args[1]](os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "ff:", err)
		os.Exit(1)
	}
}

func compare(args []string) error {
	fs := flag.NewFlagSet("compare", flag.ExitOnError)
	field := fs.String("field", "rules", "strategy of everyone else")
	base := fs.String("base", "rules", "strategy to compare against")
	scope := fs.String("scope", "seat", "who changes: seat, landlord, friend, peasant")
	players := fs.Int("players", 7, "7, 8 or 9")
	n := fs.Int("n", 10000, "deals")
	from := fs.Uint64("seed", 1_000_000, "first seed")
	nets := fs.String("nets", "", "folder with networks to call \"new\"")
	fs.Parse(args)
	if err := tryNets(*nets); err != nil {
		return err
	}
	cfg, err := game.NewConfig(*players)
	if err != nil {
		return err
	}
	e := lab.Experiment{Cfg: cfg, Scope: lab.Scope(*scope), From: *from, N: *n}
	if e.Field, err = lab.Parse(*field); err != nil {
		return err
	}
	if e.Base, err = lab.Parse(*base); err != nil {
		return err
	}
	for _, spec := range fs.Args() {
		if e.Variant, err = lab.Parse(spec); err != nil {
			return err
		}
		start := time.Now()
		c := e.Run(context.Background(), nil)
		fmt.Printf("%-40s %+.3f ±%.3f levels  win %.1f%% -> %.1f%%  pts %.0f -> %.0f  (%s)\n", spec,
			c.Diff.Mean(), c.Diff.CI(), 100*c.BaseWin.Mean(), 100*c.VarWin.Mean(), c.BasePts.Mean(), c.VarPts.Mean(), time.Since(start).Round(time.Millisecond))
	}
	return nil
}

func tune(args []string) error {
	fs := flag.NewFlagSet("tune", flag.ExitOnError)
	players := fs.Int("players", 7, "7, 8 or 9")
	n := fs.Int("n", 5000, "deals per nudge")
	budget := fs.Duration("time", time.Minute, "stop after the pass that ends past this")
	step := fs.Float64("step", 0.5, "first nudge, as a share of the weight")
	from := fs.Uint64("seed", 1<<40, "first training seed")
	start := fs.String("start", "", "changes to the default weights to start from")
	fs.Parse(args)
	cfg, err := game.NewConfig(*players)
	if err != nil {
		return err
	}
	w, err := bot.Default().With(*start)
	if err != nil {
		return err
	}
	t := lab.Tuner{Cfg: cfg, W: w, Seed: *from, Deals: *n, Log: os.Stdout}
	begin := time.Now()
	for s := *step; time.Since(begin) < *budget && s > 0.05; {
		k := t.Pass(s)
		fmt.Printf("pass: step %.2f, %d changes, %s\n", s, k, time.Since(begin).Round(time.Second))
		if k < 4 {
			s *= 0.6
		}
		out := ""
		for i, name := range bot.Names() {
			if x := t.W.Get(i); x != w.Get(i) || *start != "" {
				out += fmt.Sprintf("%s=%.4g,", name, x)
			}
		}
		fmt.Println("weights:", out)
	}
	return nil
}

// match plays whole matches: one player with each given strategy, the others
// with the field's.
func match(args []string) error {
	fs := flag.NewFlagSet("match", flag.ExitOnError)
	field := fs.String("field", "rules", "strategy of everyone else")
	players := fs.Int("players", 7, "7, 8 or 9")
	n := fs.Int("n", 2000, "matches")
	from := fs.Uint64("seed", 1_000_000, "first seed")
	fs.Parse(args)
	cfg, err := game.NewConfig(*players)
	if err != nil {
		return err
	}
	other, err := lab.Parse(*field)
	if err != nil {
		return err
	}
	for _, spec := range append([]string{*field}, fs.Args()...) {
		s, err := lab.Parse(spec)
		if err != nil {
			return err
		}
		table := []lab.Strategy{s}
		for len(table) < *players {
			table = append(table, other)
		}
		start := time.Now()
		m := lab.PlayMatches(context.Background(), cfg, table, *from, *n, nil)
		p, k := float64(m.Wins[0])/float64(m.N), float64(m.N)
		fmt.Printf("%-40s wins %.1f%% ±%.1f of matches, %.1f rounds each, %.2f J penalties  (%s)\n", spec, 100*p,
			196*math.Sqrt(p*(1-p)/k), float64(m.Rounds)/k, float64(m.Penalties)/k, time.Since(start).Round(time.Millisecond))
	}
	return nil
}

// tells fits what gives a hidden friend away and tests it on other rounds.
func tells(args []string) error {
	fs := flag.NewFlagSet("tells", flag.ExitOnError)
	players := fs.Int("players", 7, "7, 8 or 9")
	rounds := fs.Int("rounds", 30000, "rounds to fit on, and as many to test on")
	fs.Parse(args)
	cfg, err := game.NewConfig(*players)
	if err != nil {
		return err
	}
	s := lab.StudyTells(cfg, *rounds)
	for _, t := range s.Tells {
		fmt.Printf("%-10s %+.3f ±%.3f  odds x%.2f  in use %+.3f\n", t.Name, t.Weight, t.CI, math.Exp(t.Weight), t.Used)
	}
	for _, g := range []struct {
		name string
		lab.Guessing
	}{{"flat", s.Flat}, {"in use", s.Read}, {"fitted", s.Fit}} {
		fmt.Printf("%-7s log loss %.4f, first suspect right %.1f%%\n", g.name, g.Loss, 100*g.Right)
	}
	for _, x := range s.Said {
		fmt.Printf("said %2.0f%%: true %2.0f%% of %d\n", 100*x.Said, 100*x.Real, x.N)
	}
	for _, x := range s.Tricks {
		fmt.Printf("trick %2d: first suspect right %2.0f%%, blind %2.0f%%\n", x.Trick, 100*x.Right, 100*x.Blind)
	}
	for _, h := range s.Holders {
		fmt.Printf("holds %d of a called card, %d hidden: fills the call %.0f%% of %d\n", h.Have, h.Hidden, 100*h.Fills, h.N)
	}
	return nil
}

// habits lists what strategies do differently, each in one seat among the field.
func habits(args []string) error {
	fs := flag.NewFlagSet("habits", flag.ExitOnError)
	players := fs.Int("players", 7, "7, 8 or 9")
	rounds := fs.Int("rounds", 20000, "rounds per strategy")
	from := fs.Uint64("seed", 97_000_000, "first seed")
	fs.Parse(args)
	cfg, err := game.NewConfig(*players)
	if err != nil {
		return err
	}
	who := []lab.Strategy{}
	for _, spec := range fs.Args() {
		s, err := lab.Parse(spec)
		if err != nil {
			return err
		}
		who = append(who, s)
	}
	if len(who) == 0 {
		return fmt.Errorf("name some strategies")
	}
	field, _ := lab.Parse("rules")
	fmt.Printf("%-55s", "")
	for _, s := range who {
		fmt.Printf("%16s", s.Name)
	}
	fmt.Println()
	for _, h := range lab.Habits(cfg, field, who, *from, *rounds) {
		fmt.Printf("%-9s %-45s", h.Role, h.Name)
		for i := range who {
			fmt.Printf("%9.1f ±%-5.1f", h.Mean[i], h.CI[i])
		}
		fmt.Println(" ", h.Unit)
	}
	return nil
}

// evolve lets a town of players copy whoever does well. The first strategy
// starts with nearly everybody.
func evolve(args []string) error {
	fs := flag.NewFlagSet("evolve", flag.ExitOnError)
	players := fs.Int("players", 7, "7, 8 or 9")
	gens := fs.Int("generations", 30, "generations")
	deals := fs.Int("deals", 600, "deals per generation")
	press := fs.Float64("press", 4, "how fast success is copied")
	mutate := fs.Float64("mutate", 0.01, "share of players who try something at random")
	seed := fs.Uint64("seed", 400_000_000, "first deal")
	nets := fs.String("nets", "", "folder with networks to call \"new\"")
	fs.Parse(args)
	if err := tryNets(*nets); err != nil {
		return err
	}
	cfg, err := game.NewConfig(*players)
	if err != nil {
		return err
	}
	t := &lab.Town{Cfg: cfg, Deals: *deals, Press: *press, Mutate: *mutate, Seed: *seed}
	for _, spec := range fs.Args() {
		s, err := lab.Parse(spec)
		if err != nil {
			return err
		}
		t.Who = append(t.Who, s)
	}
	if len(t.Who) < 2 {
		return fmt.Errorf("name at least two strategies")
	}
	for i := range t.Who {
		t.Share = append(t.Share, 0.02)
		if i == 0 {
			t.Share[0] = 1 - 0.02*float64(len(t.Who)-1)
		}
		fmt.Printf("%d: %s\n", i, t.Who[i].Name)
	}
	for g := 0; g < *gens; g++ {
		x := t.Step(context.Background())
		fmt.Printf("%3d ", g)
		for i := range x.Share {
			fmt.Printf("  %3.0f%% %+.2f", 100*x.Share[i], x.Score[i])
		}
		fmt.Printf("   landlord wins %.0f%%, %.0f points\n", 100*x.Landlord, x.Points)
	}
	return nil
}

// tryNets lets a command play networks from a folder as the strategy "new".
func tryNets(dir string) error {
	if dir == "" {
		return nil
	}
	nets, err := bot.LoadNets(os.DirFS(dir))
	if err != nil {
		return err
	}
	lab.Named["new"] = lab.Strategy{Name: "new", Make: func(uint64) bot.Bot { return bot.NewLearned(nets) }}
	return nil
}

// puzzles looks for positions worth training on and saves them for the app.
func puzzles(args []string) error {
	fs := flag.NewFlagSet("puzzles", flag.ExitOnError)
	n := fs.Int("n", 150, "puzzles of each kind")
	budget := fs.Duration("time", 5*time.Minute, "stop looking after this long")
	out := fs.String("out", "web/data/puzzles.json", "file to write")
	from := fs.Uint64("seed", 600_000_000, "first round to look through")
	kinds := fs.String("kinds", strings.Join(lab.Kinds, ","), "what to look for")
	add := fs.Bool("add", false, "keep the puzzles that are in the file already, with their numbers")
	fs.Parse(args)
	var ps []lab.Puzzle
	if *add {
		b, err := os.ReadFile(*out)
		if err == nil {
			err = json.Unmarshal(b, &ps)
		}
		if err != nil {
			return err
		}
	}
	ctx, stop := context.WithTimeout(context.Background(), *budget)
	defer stop()
	last := time.Now()
	ps = append(ps, lab.Puzzles(ctx, *from, *n, strings.Split(*kinds, ","), func(found map[string]int) {
		if time.Since(last) > 5*time.Second {
			last = time.Now()
			fmt.Println(found)
		}
	})...)
	b, err := json.Marshal(ps)
	if err != nil {
		return err
	}
	fmt.Printf("%d puzzles, %d KB\n", len(ps), len(b)/1024)
	return os.WriteFile(*out, append(b, '\n'), 0o644)
}

func lessons(args []string) error {
	fs := flag.NewFlagSet("lessons", flag.ExitOnError)
	seed := fs.Uint64("seed", tutor.First, "round to teach with")
	players := fs.Int("players", 7, "7, 8 or 9")
	out := fs.String("out", "web/data/learn.json", "file to write")
	find := fs.Int("find", 0, "look through this many rounds for good ones instead, starting at the seed")
	scenes := fs.Int("scenes", 0, "look through this many rounds for the tricks that the short lessons need instead")
	fs.Parse(args)
	cfg, err := game.NewConfig(*players)
	if err != nil {
		return err
	}
	if *scenes > 0 {
		found := tutor.Scenes(cfg, *seed, *scenes, 5)
		for _, name := range slices.Sorted(maps.Keys(found)) {
			for _, p := range found[name] {
				fmt.Printf("%-8s {%d, %d} %4.0f marks\n", name, p.Seed, p.Trick, p.Marks)
			}
		}
		return nil
	}
	if *find > 0 {
		for _, f := range tutor.Find(cfg, *seed, *find, 20) {
			fmt.Printf("seed %-9d %4.1f marks, %d tricks, friends in %v, trumped in %v, %d points, biggest mistake %.2f levels\n", f.Seed, f.Marks, f.Tricks, f.Friends, f.Ruffs, f.Points, f.Worst)
		}
		return nil
	}
	b, err := os.ReadFile("web/data/report.json")
	if err != nil {
		return err
	}
	var r lab.Report
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	if b, err = json.Marshal(tutor.NewBook(cfg, *seed, &r)); err != nil {
		return err
	}
	fmt.Printf("%d KB\n", len(b)/1024)
	return os.WriteFile(*out, append(b, '\n'), 0o644)
}
