package lab

import (
	"context"
	"math/rand/v2"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// Habit is one thing a player does, as an average over the times it could.
type Habit struct {
	Role  string    `json:"role"` // when it counts: any, landlord, friend, peasant
	Name  string    `json:"name"`
	Unit  string    `json:"unit"` // "%" or what is counted
	Stats []Stat    `json:"-"`    // by strategy
	Mean  []float64 `json:"mean"`
	CI    []float64 `json:"ci"`
}

type habit int

const (
	isLandlord habit = iota
	soloed
	buriedPts
	buriedVoids
	calledAce
	calledDead
	calledLater
	leadsTrump
	lateTrumps
	lastTrick
	leadsTop
	throws
	showsBy
	becomes
	feeds
	ruffs
	numHabits
)

var habitInfo = [numHabits][3]string{
	isLandlord:  {"any", "Becomes the landlord", "%"},
	soloed:      {"landlord", "Goes solo", "%"},
	buriedPts:   {"landlord", "Points buried", "points"},
	buriedVoids: {"landlord", "Off suits emptied by the bury", "suits"},
	calledAce:   {"landlord", "Calls that are aces", "%"},
	calledDead:  {"landlord", "Dead calls", "%"},
	calledLater: {"landlord", "Calls for a later copy only", "%"},
	leadsTrump:  {"landlord", "Leads that are trumps", "%"},
	lateTrumps:  {"landlord", "Trumps left with five cards in hand", "trumps"},
	lastTrick:   {"landlord", "Its side wins the last trick", "%"},
	leadsTop:    {"any", "Off-suit leads nobody can beat in the suit", "%"},
	throws:      {"any", "Leads that throw", "%"},
	showsBy:     {"friend", "Trick in which a called card is played", "trick"},
	becomes:     {"friend", "Holders who become a friend", "%"},
	feeds:       {"peasant", "Points given to the landlord side's tricks", "points a round"},
	ruffs:       {"any", "Trumps in when out of the suit", "%"},
}

// Habits seats each strategy in turn among the field and writes down what it does.
func Habits(cfg *game.Config, field Strategy, who []Strategy, from uint64, rounds int) []Habit {
	sum := make([][numHabits]Stat, len(who))
	var mu sync.Mutex
	Parallel(context.Background(), rounds, 16, func(lo, hi int) {
		mine := make([][numHabits]Stat, len(who))
		for i := lo; i < hi; i++ {
			seed := from + uint64(i)
			for k, s := range who {
				watchSeat(cfg, field.Make(seed), s.Make(seed), seed, &mine[k])
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for k := range mine {
			for h := range mine[k] {
				sum[k][h].Merge(mine[k][h])
			}
		}
	})
	out := []Habit{}
	for h, info := range habitInfo {
		x := Habit{Role: info[0], Name: info[1], Unit: info[2]}
		by := 1.0
		if x.Unit == "%" {
			by = 100
		}
		for k := range who {
			x.Mean = append(x.Mean, by*sum[k][h].Mean())
			x.CI = append(x.CI, by*sum[k][h].CI())
		}
		out = append(out, x)
	}
	return out
}

func watchSeat(cfg *game.Config, field, b bot.Bot, seed uint64, out *[numHabits]Stat) {
	st := Deal(cfg, seed)
	me := int8(rand.New(rand.NewPCG(seed, 3)).IntN(cfg.Players))
	yes := func(h habit, ok bool) {
		x := 0.0
		if ok {
			x = 1
		}
		out[h].Add(x)
	}
	holder, fed, peasant, late := false, 0.0, false, false
	for st.Phase != game.Done {
		v := st.View(st.ToAct)
		if v.Seat != me {
			a := field.Act(v)
			st.Do(&a)
			continue
		}
		a := b.Act(v)
		x := st.Ctx
		switch st.Phase {
		case game.Bury:
			out[buriedPts].Add(float64(a.Play.Points()))
			left, voids := st.Hands[me], 0.0
			for _, c := range a.Play.Cards() {
				left[c]--
			}
			for g := 0; g < 4; g++ {
				n := 0
				for _, c := range x.Cards[g] {
					n += int(left[c])
				}
				if n == 0 && len(x.Cards[g]) > 0 {
					voids++
				}
			}
			out[buriedVoids].Add(voids)
		case game.CallPhase:
			yes(soloed, a.Kind == game.GoSolo)
			for _, c := range a.Calls[:a.NCalls] {
				yes(calledAce, game.Rank(c.Card) == 14)
				yes(calledDead, !c.Alive)
				first := false
				for _, d := range a.Calls[:a.NCalls] {
					first = first || d.Card == c.Card && d.Ordinal == 1
				}
				yes(calledLater, !first)
			}
		case game.PlayPhase:
			if st.TrickNo == 0 {
				holder = !st.Solo && RoleOf(v) == Friend
				peasant = RoleOf(v) == Peasant
			}
			if v.IsLandlord() && !late && v.HandN(me) <= 5 {
				late = true
				n := 0
				for _, c := range x.Cards[game.Trump] {
					n += int(st.Hands[me][c])
				}
				out[lateTrumps].Add(float64(n))
			}
			if holder {
				for i, c := range v.Calls() {
					for _, p := range a.Play.Cards() {
						if holder && v.Slot(i) < 0 && p == c.Card {
							out[showsBy].Add(float64(st.TrickNo + 1))
							yes(becomes, true)
							holder = false
						}
					}
				}
			}
			if st.TrickN == 0 {
				l := game.MakeLead(&a.Play, x)
				yes(throws, l.IsThrow())
				if v.IsLandlord() {
					yes(leadsTrump, l.Suit == game.Trump)
				}
				if l.Suit != game.Trump && !l.IsThrow() {
					top := a.Play.C[0]
					higher, un := 0, v.Unseen()
					for _, c := range x.Cards[l.Suit] {
						if x.Order[c] > x.Order[top] {
							higher += int(un[c])
						}
					}
					yes(leadsTop, higher == 0)
				}
				break
			}
			held := 0
			for _, c := range x.Cards[v.Lead().Suit] {
				held += int(st.Hands[me][c])
			}
			_, best := v.Best()
			wins := game.PlayKey(&a.Play, v.Lead(), x) > best
			if held == 0 && v.Lead().Suit != game.Trump {
				yes(ruffs, wins)
			}
			if peasant && !wins && v.Known()>>st.BestSeat&1 == 1 {
				fed += float64(a.Play.Points())
			}
		}
		st.Do(&a)
	}
	yes(isLandlord, st.Landlord == me)
	if st.Landlord == me {
		yes(lastTrick, st.Result.KittyMult == 0)
	}
	if holder {
		yes(becomes, false)
	}
	if peasant {
		out[feeds].Add(fed)
	}
}
