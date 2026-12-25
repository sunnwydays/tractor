// Command ff runs the Finding Friends lab.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

func main() {
	cmds := map[string]func([]string) error{"compare": compare, "tune": tune, "serve": serve, "report": report, "learn": learnCmd}
	if len(os.Args) < 2 || cmds[os.Args[1]] == nil {
		fmt.Fprintln(os.Stderr, "usage: ff serve|compare|learn|tune|report [flags]")
		os.Exit(2)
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
