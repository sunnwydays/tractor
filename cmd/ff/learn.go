package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
	"ffl/internal/learn"
)

// learnCmd teaches the learned bot by self-play and saves its networks.
func learnCmd(args []string) error {
	fs := flag.NewFlagSet("learn", flag.ExitOnError)
	budget := fs.Duration("time", 5*time.Minute, "how long to learn")
	out := fs.String("out", "internal/bot/nets", "folder for the networks")
	from := fs.String("from", "", "folder with networks to go on from, instead of starting fresh")
	self := fs.Bool("self", false, "play the options out with the learned bot itself instead of the rule-based one (slower)")
	mix := fs.Bool("mix", false, "share the table with the characters, and play the options out with everybody's own style")
	rounds := fs.Int("rounds", 3000, "rounds played between lessons")
	share := fs.Float64("share", 0.16, "share of the card plays that are studied")
	keep := fs.Int("keep", 8, "options tried per card play")
	memo := fs.Int("memo", 700_000, "card plays remembered")
	rate := fs.Float64("rate", 0.0015, "learning rate at the start")
	every := fs.Int("every", 4, "lessons between tests")
	deals := fs.Int("deals", 5000, "deals per test")
	seed := fs.Uint64("seed", 1<<41, "first training deal")
	fs.Parse(args)

	nets := &bot.Nets{}
	var err error
	var past []learn.Point // the curve so far
	if *from != "" {
		if nets, err = bot.LoadNets(os.DirFS(*from)); err != nil {
			return err
		}
		if b, err := os.ReadFile(filepath.Join(*from, "curve.json")); err == nil {
			if err := json.Unmarshal(b, &past); err != nil {
				return err
			}
		}
	} else {
		nets = bot.NewNets(96, 32, rand.New(rand.NewPCG(*seed, 4)), game.Deal, game.Bury, game.CallPhase, game.PlayPhase)
	}
	l := &learn.Learner{Nets: nets, Roll: bot.NewRules(bot.Default()), Seed: *seed, Rate: *rate, Share: *share, Keep: *keep, Extra: 2, Memo: *memo, Log: os.Stdout}
	if *self {
		l.Roll = bot.NewLearned(nets)
	}
	if *mix {
		for _, c := range lab.Characters {
			if c.Spec == "learned" {
				continue
			}
			s, err := lab.Parse(c.Spec)
			if err != nil {
				return err
			}
			l.Mix = append(l.Mix, s.Make(0))
		}
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	l.Save = func() error {
		for i, name := range bot.NetNames {
			if n := nets.For(game.Phase(i)); n != nil {
				if err := os.WriteFile(filepath.Join(*out, name+".net"), n.Bytes(), 0o644); err != nil {
					return err
				}
			}
		}
		curve := append([]learn.Point(nil), past...)
		for _, p := range l.Curve {
			if len(past) > 0 {
				p.Minutes += past[len(past)-1].Minutes
				p.Decisions += past[len(past)-1].Decisions
			}
			curve = append(curve, p)
		}
		b, err := json.Marshal(curve)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(*out, "curve.json"), append(b, '\n'), 0o644)
	}
	if err := l.Run(*rounds, *budget, *every, *deals); err != nil {
		return err
	}
	fmt.Println("saved to", *out)
	return l.Save()
}
