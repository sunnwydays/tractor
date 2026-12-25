package lab

import (
	"context"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// Taught is the tuned rules with the two habits of the network that a person can
// copy: join whoever is winning, and cash lone aces first.
const Taught = "count:Cash=50"

// finish plays a round out from s, with mine in one seat, and returns the levels
// that seat gains.
func finish(s *game.State, me int8, mine, rest bot.Bot) float64 {
	x := *s
	for x.Phase != game.Done {
		b := rest
		if x.ToAct == me {
			b = mine
		}
		a := b.Act(x.View(x.ToAct))
		x.Do(&a)
	}
	return x.Result.SwingFor(int(me))
}

// either is what action a gains a seat over action b.
func either(s *game.State, a, b *game.Action, mine, rest bot.Bot) float64 {
	x, y := *s, *s
	x.Do(a)
	y.Do(b)
	return finish(&x, s.ToAct, mine, rest) - finish(&y, s.ToAct, mine, rest)
}

// Timing is what showing a called card right now is worth to its holder, against
// keeping it for the moment, by the lead of the landlord's side.
type Timing struct {
	Players int      `json:"players"`
	Mark    int      `json:"mark"` // the lead that Mark says is enough
	Worth   []AtLead `json:"worth"`
}

// StudyTiming tries both whenever one player has the choice. After that the
// counting bot decides about the card, and everybody else plays the tuned rules.
func StudyTiming(cfg *game.Config, from uint64, n int) Timing {
	rules, count := bot.NewRules(bot.Default()), bot.JoinByCount(bot.Default(), bot.Mark)
	var worth [leads]Stat
	var mu sync.Mutex
	Parallel(context.Background(), n, 0, func(lo, hi int) {
		var part [leads]Stat
		for i := lo; i < hi; i++ {
			st := Deal(cfg, from+uint64(i))
			me := int8((from + uint64(i)) % uint64(cfg.Players))
			if !until(st, rules, game.PlayPhase) || RoleOf(st.View(me)) != Friend {
				continue
			}
			for st.Phase != game.Done {
				v, b := st.View(st.ToAct), bot.Bot(rules)
				if v.Seat == me {
					b = count
					if show, keep, ok := rules.Dilemma(v); ok {
						part[atLead(bot.Lead(v))].Add(either(st, &show.Action, &keep.Action, count, rules))
					}
				}
				a := b.Act(v)
				st.Do(&a)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for k := range part {
			worth[k].Merge(part[k])
		}
	})
	out := Timing{Players: cfg.Players, Mark: bot.Mark(cfg.Players)}
	for k, x := range worth {
		out.Worth = append(out.Worth, AtLead{Lead: leadAt(k), Effect: x.Effect(), N: int(x.N)})
	}
	return out
}

// Cashing is what it is worth to the landlord to lead a sure off-suit winner right
// now, against whatever the tuned rules want to lead instead.
type Cashing struct {
	ID string `json:"id"`
	Effect
	Takes float64 `json:"takes"` // how often it takes its trick, at the first chance to lead it
	N     int     `json:"n"`
}

// StudyCashing sorts these leads by how often the suit has been led before: "0",
// "1", "2" and "3" or more. "pair" is one of two or three equal cards that could
// be led together, and "called" the suit of a called card.
func StudyCashing(cfg *game.Config, from uint64, n int) []Cashing {
	ids := []string{"0", "1", "2", "3", "pair", "called"}
	rules := bot.NewRules(bot.Default())
	sum, takes := make([]Stat, len(ids)), make([]Stat, len(ids))
	var mu sync.Mutex
	Parallel(context.Background(), n, 0, func(lo, hi int) {
		part, took := make([]Stat, len(ids)), make([]Stat, len(ids))
		for i := lo; i < hi; i++ {
			st := Deal(cfg, from+uint64(i))
			if !until(st, rules, game.PlayPhase) {
				continue
			}
			var led [5]int
			first := map[[2]int]bool{} // by card and kind
			for st.Phase != game.Done {
				v := st.View(st.ToAct)
				a := rules.Act(v)
				if v.TrickN() == 0 && v.HandN(v.Seat) > int(a.Play.N) {
					best, found := bot.Option{}, false
					for _, o := range rules.Plays(v) {
						if o.Action.Play.N == 1 && v.IsLandlord() && sure(v, o.Action.Play.C[0]) && (!found || o.Score > best.Score) {
							best, found = o, true
						}
					}
					if found {
						c := best.Action.Play.C[0]
						g, k := st.Ctx.Group[c], 0
						switch {
						case called(v, int(g)):
							k = 5
						case v.Hand()[c] > 1:
							k = 4
						default:
							k = min(led[g], 3)
						}
						if at := [2]int{int(c), k}; !first[at] {
							first[at] = true
							took[k].Add(takesTrick(st, &best.Action, rules))
						}
						if best.Action != a {
							part[k].Add(either(st, &best.Action, &a, rules, rules))
						}
					}
				}
				if v.TrickN() == 0 {
					led[st.Ctx.Group[a.Play.C[0]]]++
				}
				st.Do(&a)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for k := range part {
			sum[k].Merge(part[k])
			takes[k].Merge(took[k])
		}
	})
	out := []Cashing{}
	for k, id := range ids {
		out = append(out, Cashing{id, sum[k].Effect(), takes[k].Mean(), int(sum[k].N)})
	}
	return out
}

// takesTrick reports whether leading with a wins the trick, 1 or 0.
func takesTrick(s *game.State, a *game.Action, b bot.Bot) float64 {
	x := *s
	x.Do(a)
	for x.TrickNo == s.TrickNo {
		next := b.Act(x.View(x.ToAct))
		x.Do(&next)
	}
	return share(x.BestSeat == s.ToAct)
}

// sure reports whether an off-suit card can only be beaten by trumps.
func sure(v game.View, c game.Card) bool {
	x, hidden := v.Ctx(), v.Unseen()
	if x.Group[c] == game.Trump {
		return false
	}
	for _, o := range x.Cards[x.Group[c]] {
		if x.Order[o] > x.Order[c] && hidden[o] > 0 {
			return false
		}
	}
	return true
}

// called reports whether an open call names a card of suit g.
func called(v game.View, g int) bool {
	for i, c := range v.Calls() {
		if v.Slot(i) < 0 && int(v.Ctx().Group[c.Card]) == g {
			return true
		}
	}
	return false
}

// Overrule is one way in which the network departs from the tuned rules.
type Overrule struct {
	ID    string  `json:"id"`
	Times float64 `json:"times"` // a round
	Gain  Effect  `json:"gain"`  // levels a round for the player
}

// StudyOverrules splits what one player gains by playing like the network. Each
// time it departs from the tuned rules, both ways are played out by the rules, so
// the gains add up to all of the difference between the two.
func StudyOverrules(cfg *game.Config, from uint64, n int) []Overrule {
	ids := []string{"declare", "bury", "call", "show", "keep", "cash", "ruff", "rest"}
	at := map[string]int{}
	for k, id := range ids {
		at[id] = k
	}
	rules, net := bot.NewRules(bot.Default()), bot.NewLearned(bot.Trained())
	times, gain := make([]Stat, len(ids)), make([]Stat, len(ids))
	var mu sync.Mutex
	Parallel(context.Background(), n, 0, func(lo, hi int) {
		ts, gs := make([]Stat, len(ids)), make([]Stat, len(ids))
		for i := lo; i < hi; i++ {
			st := Deal(cfg, from+uint64(i))
			me := int8((from + uint64(i)) % uint64(cfg.Players))
			t, g := make([]float64, len(ids)), make([]float64, len(ids))
			for st.Phase != game.Done {
				v := st.View(st.ToAct)
				a := rules.Act(v)
				if v.Seat == me {
					b := a
					if a = net.Act(v); a != b {
						k := at[departure(v, &b, &a)]
						t[k]++
						g[k] += either(st, &a, &b, rules, rules)
					}
				}
				st.Do(&a)
			}
			for k := range ids {
				ts[k].Add(t[k])
				gs[k].Add(g[k])
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for k := range ids {
			times[k].Merge(ts[k])
			gain[k].Merge(gs[k])
		}
	})
	out := []Overrule{}
	for k, id := range ids {
		out = append(out, Overrule{id, times[k].Mean(), gain[k].Effect()})
	}
	return out
}

// departure names the kind of change from action a to action b.
func departure(v game.View, a, b *game.Action) string {
	switch v.Phase() {
	case game.Deal:
		return "declare"
	case game.Bury:
		return "bury"
	case game.CallPhase:
		return "call"
	}
	if x, y := bot.Shows(v, &a.Play), bot.Shows(v, &b.Play); y && !x {
		return "show"
	} else if x && !y {
		return "keep"
	}
	if v.TrickN() == 0 {
		if b.Play.N == 1 && bot.Cashes(v, b.Play.C[0]) {
			return "cash"
		}
		return "rest"
	}
	_, best := v.Best()
	wins := func(p *game.Play) bool { return game.PlayKey(p, v.Lead(), v.Ctx()) > best }
	if v.Lead().Suit != game.Trump && v.Ctx().Group[a.Play.C[0]] == game.Trump && wins(&a.Play) && !wins(&b.Play) {
		return "ruff"
	}
	return "rest"
}
