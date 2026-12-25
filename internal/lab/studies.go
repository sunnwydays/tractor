package lab

import (
	"context"
	"fmt"
	"math/rand/v2"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// Effect is a mean with the half width of its 95% interval.
type Effect struct {
	Mean float64 `json:"mean"`
	CI   float64 `json:"ci"`
}

func (s Stat) Effect() Effect { return Effect{s.Mean(), s.CI()} }

// Sized is an effect at a table of another size.
type Sized struct {
	Players int `json:"players"`
	Effect
}

// Sizes are findings again at bigger tables, by title.
type Sizes map[string][]Sized

func share(ok bool) float64 {
	if ok {
		return 1
	}
	return 0
}

// until plays a round up to a phase, and reports whether it got there.
func until(st *game.State, b bot.Bot, phase game.Phase) bool {
	for st.Phase != phase && st.Phase != game.Done {
		a := b.Act(st.View(st.ToAct))
		st.Do(&a)
	}
	return st.Phase == phase
}

// Showing is how a player with a called card fares, by when they play it.
type Showing struct {
	Name      string  `json:"name"`
	Spec      string  `json:"spec"`
	Friend    float64 `json:"friend"`    // how often the call ends up theirs
	AsFriend  float64 `json:"asFriend"`  // how often they win the round then
	AsPeasant float64 `json:"asPeasant"` // and when it doesn't
	Own       Effect  `json:"own"`       // levels a round for them, against the tuned way
	Team      Effect  `json:"team"`      // the same for the landlord's team
}

// StudyShowing gives one holder of a called card another temper, from the first
// trick on. The second is the tuned one.
func StudyShowing(cfg *game.Config, from uint64, n int) []Showing {
	out := []Showing{{Name: "Hide it", Spec: "rules:Reveal=-25,RevealRace=0"}, {Name: "Wait for a good moment", Spec: "rules"}, {Name: "Play it at once", Spec: "rules:Reveal=15"},
		{Name: "Join whoever is winning", Spec: "count"}, {Name: "Play the round out to see who is winning", Spec: "join40"}, {Name: "Play like the network", Spec: "learned"}}
	styles := []Strategy{}
	for _, x := range out {
		s, err := Parse(x.Spec)
		if err != nil {
			panic(err)
		}
		styles = append(styles, s)
	}
	rules := styles[1].Make(0)
	type tally struct{ own, team, friend, asFriend, asPeasant Stat }
	total := make([]tally, len(out))
	var mu sync.Mutex
	Parallel(context.Background(), n, 0, func(lo, hi int) {
		part := make([]tally, len(out))
		for i := lo; i < hi; i++ {
			seed := from + uint64(i)
			st := Deal(cfg, seed)
			if !until(st, rules, game.PlayPhase) || st.Solo {
				continue
			}
			var holders []int8
			for p := int8(0); int(p) < cfg.Players; p++ {
				if RoleOf(st.View(p)) == Friend {
					holders = append(holders, p)
				}
			}
			if len(holders) == 0 {
				continue
			}
			me := holders[rand.New(rand.NewPCG(seed, 5)).IntN(len(holders))]
			ends := make([]*game.Result, len(out))
			for k, s := range styles {
				x, mine := *st, s.Make(seed)
				Play(&x, func(v game.View) bot.Bot {
					if v.Seat == me {
						return mine
					}
					return rules
				})
				ends[k] = x.Result
			}
			for k, r := range ends {
				t, own := &part[k], r.SwingFor(int(me))
				t.own.Add(own - ends[1].SwingFor(int(me)))
				t.team.Add(r.Swing() - ends[1].Swing())
				t.friend.Add(share(r.OnTeam(int(me))))
				if r.OnTeam(int(me)) {
					t.asFriend.Add(share(own > 0))
				} else {
					t.asPeasant.Add(share(own > 0))
				}
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for k, t := range part {
			total[k].own.Merge(t.own)
			total[k].team.Merge(t.team)
			total[k].friend.Merge(t.friend)
			total[k].asFriend.Merge(t.asFriend)
			total[k].asPeasant.Merge(t.asPeasant)
		}
	})
	for k, t := range total {
		x := &out[k]
		x.Own, x.Team, x.Friend, x.AsFriend, x.AsPeasant = t.own.Effect(), t.team.Effect(), t.friend.Mean(), t.asFriend.Mean(), t.asPeasant.Mean()
	}
	return out
}

// Joining is how often a player shows a called card that they could also keep,
// by how many points the landlord's side leads.
type Joining struct {
	Spec string   `json:"spec"`
	Show []AtLead `json:"show"`
}

type AtLead struct {
	Lead int `json:"lead"` // to the nearest 20; the first and the last take in everything beyond
	Effect
	Chance float64 `json:"chance,omitempty"` // the landlord team's to win, as far as the player can tell
	N      int     `json:"n"`
}

const leads = 13 // steps of 20 points, from -80 on

func leadAt(k int) int    { return 20*k - 80 }
func atLead(lead int) int { return max(0, min(leads-1, (lead+80+10)/20)) }

// StudyJoining watches one player among the tuned rules, from the second trick
// on: before that nobody leads.
func StudyJoining(cfg *game.Config, specs []string, from uint64, n int) ([]Joining, error) {
	const worlds = 40
	rules := bot.NewRules(bot.Default())
	var out []Joining
	for _, spec := range specs {
		s, err := Parse(spec)
		if err != nil {
			return nil, err
		}
		var show, chance [leads]Stat
		var mu sync.Mutex
		Parallel(context.Background(), n, 0, func(lo, hi int) {
			var sh, ch [leads]Stat
			for i := lo; i < hi; i++ {
				seed := from + uint64(i)
				st := Deal(cfg, seed)
				me, mine := int8(seed%uint64(cfg.Players)), s.Make(seed)
				if !until(st, rules, game.PlayPhase) || RoleOf(st.View(me)) != Friend {
					continue
				}
				for st.Phase != game.Done {
					v := st.View(st.ToAct)
					if v.Seat != me {
						a := rules.Act(v)
						st.Do(&a)
						continue
					}
					a := mine.Act(v)
					if _, _, ok := rules.Dilemma(v); ok && st.TrickNo > 0 {
						k := atLead(bot.Lead(v))
						win, _ := rules.Forecast(v, worlds, 1, rand.New(rand.NewPCG(seed, uint64(st.TrickNo))))
						sh[k].Add(share(bot.Shows(v, &a.Play)))
						ch[k].Add(win)
					}
					st.Do(&a)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			for k := range sh {
				show[k].Merge(sh[k])
				chance[k].Merge(ch[k])
			}
		})
		j := Joining{Spec: spec}
		for k, x := range show {
			j.Show = append(j.Show, AtLead{leadAt(k), x.Effect(), chance[k].Mean(), int(x.N)})
		}
		out = append(out, j)
	}
	return out, nil
}

// Solo compares going alone with calling friends, for landlords who hold so many
// trumps after the bury.
type Solo struct {
	Trumps int     `json:"trumps"` // the first and last row take in everything beyond
	Share  float64 `json:"share"`  // of all landlord hands
	Gain   Effect  `json:"gain"`   // levels a round, alone minus with friends
	Alone  float64 `json:"alone"`  // how often the landlord wins
	Called float64 `json:"called"`
	N      int     `json:"n"`
}

// StudySolo plays every deal out twice from the call on.
func StudySolo(cfg *game.Config, from uint64, n int) []Solo {
	const top = 25
	var gain, alone, called [top + 1]Stat
	rules := bot.NewRules(bot.Default())
	var mu sync.Mutex
	Parallel(context.Background(), n, 0, func(lo, hi int) {
		var g, a, c [top + 1]Stat
		for i := lo; i < hi; i++ {
			st := Deal(cfg, from+uint64(i))
			if !until(st, rules, game.CallPhase) {
				continue
			}
			k := 0
			for _, card := range st.Ctx.Cards[game.Trump] {
				k += int(st.Hands[st.Landlord][card])
			}
			k = min(k, top)
			with, without := *st, *st
			without.Do(&game.Action{Kind: game.GoSolo})
			until(&with, rules, game.Done)
			until(&without, rules, game.Done)
			g[k].Add(without.Result.Swing() - with.Result.Swing())
			a[k].Add(share(without.Result.LandlordWon))
			c[k].Add(share(with.Result.LandlordWon))
		}
		mu.Lock()
		defer mu.Unlock()
		for k := range g {
			gain[k].Merge(g[k])
			alone[k].Merge(a[k])
			called[k].Merge(c[k])
		}
	})
	// Rare counts join their neighbours towards the middle.
	total := 0.0
	for k := range gain {
		total += gain[k].N
	}
	lo, hi := 0, top
	fold := func(from, to int) {
		gain[to].Merge(gain[from])
		alone[to].Merge(alone[from])
		called[to].Merge(called[from])
	}
	for ; lo < hi && gain[lo].N < max(200, total/200); lo++ {
		fold(lo, lo+1)
	}
	for ; hi > lo && gain[hi].N < max(200, total/400); hi-- {
		fold(hi, hi-1)
	}
	out := []Solo{}
	for k := lo; k <= hi; k++ {
		out = append(out, Solo{k, gain[k].N / total, gain[k].Effect(), alone[k].Mean(), called[k].Mean(), int(gain[k].N)})
	}
	return out
}

// Fields says how one newcomer does where everybody else plays the same style.
type Fields struct {
	Who      []string   `json:"who"`      // the characters, down and across
	Gain     [][]Effect `json:"gain"`     // [table][newcomer]: levels a round, against playing like the table
	Landlord []float64  `json:"landlord"` // how often the landlord team wins, by table
	N        int        `json:"n"`
}

// StudyFields seats every character at a table of every other one.
func StudyFields(cfg *game.Config, who []Character, from uint64, n int) (*Fields, error) {
	out := &Fields{N: n}
	var styles []Strategy
	for _, c := range who {
		s, err := Parse(c.Spec)
		if err != nil {
			return nil, err
		}
		styles = append(styles, s)
		out.Who = append(out.Who, c.Name)
	}
	for f, field := range styles {
		gain, wins := make([]Stat, len(who)), Stat{}
		var mu sync.Mutex
		Parallel(context.Background(), n, 16, func(lo, hi int) {
			g, w := make([]Stat, len(who)), Stat{}
			for i := lo; i < hi; i++ {
				seed := from + uint64(i)
				me := int8(seed % uint64(cfg.Players))
				rest := field.Make(seed)
				end := func(mine bot.Bot) *game.Result {
					st := Deal(cfg, seed)
					Play(st, func(v game.View) bot.Bot {
						if v.Seat == me {
							return mine
						}
						return rest
					})
					return st.Result
				}
				base := end(rest)
				w.Add(share(base.LandlordWon))
				for k, s := range styles {
					if k != f {
						g[k].Add(end(s.Make(seed)).SwingFor(int(me)) - base.SwingFor(int(me)))
					}
				}
			}
			mu.Lock()
			defer mu.Unlock()
			for k := range g {
				gain[k].Merge(g[k])
			}
			wins.Merge(w)
		})
		row := []Effect{}
		for _, g := range gain {
			row = append(row, g.Effect())
		}
		out.Gain, out.Landlord = append(out.Gain, row), append(out.Landlord, wins.Mean())
	}
	return out, nil
}

// Depth is what playing ideas out on a number of possible deals before every
// move adds to playing on instinct, for one player among the tuned rules.
type Depth struct {
	Worlds  int     `json:"worlds"`
	Rules   Finding `json:"rules"`
	Network Finding `json:"network"`
}

// StudyDepth plays n deals for the rules. The network gains less by thinking, so
// it gets more deals.
func StudyDepth(cfg *game.Config, worlds int, from uint64, n int) (Depth, error) {
	d, err := Depth{Worlds: worlds}, error(nil)
	if d.Rules, err = Compare(cfg, fmt.Sprintf("The rules, playing their ideas out on %d deals", worlds), Seat, "rules", "rules", fmt.Sprint("search", worlds), from, n); err == nil {
		d.Network, err = Compare(cfg, fmt.Sprintf("The network, playing its ideas out on %d deals", worlds), Seat, "rules", "learned", fmt.Sprint("think", worlds), from, n*5/2)
	}
	return d, err
}
