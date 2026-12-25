package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"ffl/internal/game"
	"ffl/internal/lab"
)

// report measures everything the Lab and Playbook pages show. Parts can be run
// one at a time; the others keep their last results.
func report(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	out := fs.String("out", "web/data/report.json", "file to update")
	only := fs.String("only", "findings,versus,league,balance", "parts to measure")
	n := fs.Int("n", 20000, "deals per finding")
	slow := fs.Int("search", 400, "deals per comparison with the search bot")
	from := fs.Uint64("seed", 500_000_000, "first seed, apart from every tuning seed")
	fs.Parse(args)
	var r lab.Report
	if b, err := os.ReadFile(*out); err == nil {
		if err := json.Unmarshal(b, &r); err != nil {
			return err
		}
	}
	cfg := game.MustConfig(7)
	r.Players, r.Seed = 7, *from
	start := time.Now()
	for _, part := range strings.Split(*only, ",") {
		switch part {
		case "findings":
			r.Findings = nil
			for i, p := range lab.Principles {
				f, err := p.Measure(cfg, *from+uint64(i*1_000_000), *n)
				if err != nil {
					return err
				}
				r.Findings = append(r.Findings, f)
				fmt.Printf("%-16s %+.3f ±%.3f  win %.1f%% -> %.1f%%\n", p.ID, f.Diff, f.CI, 100*f.WinFrom, 100*f.WinTo)
			}
		case "versus":
			r.Versus = nil
			for i, v := range [][3]string{
				{"greedy", "rules", "The tuned bot instead of the simple one"},
				{"rules", "search40", "Simulating every move instead of the tuned rules"},
				{"greedy", "search40", "Simulating every move instead of the simple bot"},
			} {
				e := lab.Experiment{Cfg: cfg, Scope: lab.Seat, From: *from + uint64(100+i)*1_000_000, N: *n}
				if strings.HasPrefix(v[1], "search") {
					e.N = *slow
				}
				e.Field, _ = lab.Parse("rules")
				e.Base, _ = lab.Parse(v[0])
				e.Variant, _ = lab.Parse(v[1])
				f := lab.FindingOf(lab.Principle{ID: v[0] + "-" + v[1], Title: v[2], Scope: lab.Seat, Without: v[0], With: v[1]}, &e)
				r.Versus = append(r.Versus, f)
				fmt.Printf("%-16s %+.3f ±%.3f  win %.1f%% -> %.1f%%  (%d)\n", f.ID, f.Diff, f.CI, 100*f.WinFrom, 100*f.WinTo, f.N)
			}
		case "league":
			names := []string{"greedy", "rules:" + lab.Untuned, "rules", "search20"}
			labels := []string{"Simple", "Hand-set rules", "Tuned rules", "Search"}
			l, err := lab.League(cfg, names, *from+200_000_000, *slow*2)
			if err != nil {
				return err
			}
			for i := range l {
				l[i].Label = labels[i]
				fmt.Printf("%-16s %+.3f ±%.3f  win %.1f%%\n", labels[i], l[i].Mean, l[i].CI, 100*l[i].Win)
			}
			r.League = l
		case "balance":
			r.Balance = nil
			for i, p := range []int{7, 8, 9} {
				r.Balance = append(r.Balance, lab.MeasureBalance(p, 2, 4, "×2, pairs ×4", *from+uint64(300+i)*1_000_000, *n))
			}
			for i, k := range [][2]int{{0, 0}, {1, 1}, {4, 8}} {
				label := []string{"no kitty points", "×1", "×4, pairs ×8"}[i]
				r.Balance = append(r.Balance, lab.MeasureBalance(7, k[0], k[1], label, *from+300_000_000, *n))
			}
			for _, b := range r.Balance {
				fmt.Printf("%d players %-16s landlord %.1f%% ±%.1f  points %.0f  fair at %d\n", b.Players, b.Kitty, 100*b.Landlord, 100*b.CI, b.Points, b.Fair)
			}
		default:
			return fmt.Errorf("unknown part %q", part)
		}
	}
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return err
	}
	fmt.Println("took", time.Since(start).Round(time.Second))
	return os.WriteFile(*out, append(b, '\n'), 0o644)
}
