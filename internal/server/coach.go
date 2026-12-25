package server

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// option is a rated choice.
type option struct {
	Action actionJSON `json:"action"`
	Note   string     `json:"note"`
	Win    float64    `json:"win"`
	Swing  float64    `json:"swing"`
	Points float64    `json:"points"`
	Behind float64    `json:"behind"` // levels lost against the best option
	SE     float64    `json:"se"`
	N      int        `json:"n"`
	Shows  bool       `json:"shows"` // makes the player a friend
}

type advice struct {
	Phase   string       `json:"phase"`
	Options []option     `json:"options"`
	Win     float64      `json:"win"`
	Points  float64      `json:"points"`
	Friend  []float64    `json:"friend"` // chance each seat is on the landlord team
	Tells   []game.Tells `json:"tells"`  // what speaks for it, by seat
	Weights []tellInfo   `json:"weights"`
	Unseen  []int        `json:"unseen"`  // hidden copies by card type
	Safe    []int        `json:"safe"`    // my off-suit cards nobody can beat in the suit
	Chosen  int          `json:"chosen"`  // index of the action really taken, in reviews
	Verdict string       `json:"verdict"` // in reviews
}

func (t *table) coach(r *http.Request) (any, error) {
	if t.human < 0 || t.s.Phase == game.Done || int(t.s.ToAct) != t.human {
		return nil, fmt.Errorf("nothing to decide right now")
	}
	return t.advise(t.thinker(num(r, "worlds", 120, 8, 1000)), t.s, nil), nil
}

// thinker is the mind behind the coach: the strongest bot, on every core.
func (t *table) thinker(worlds int) *bot.Search {
	b := bot.NewThinker(bot.Trained(), worlds, t.seed+uint64(len(t.steps)))
	b.Workers = workers()
	return b
}

// advise lets a bot rate the options in a state for the seat to act, adding the
// action that was really taken if it isn't among them.
func (t *table) advise(b *bot.Search, s *game.State, taken *game.Action) *advice {
	v := s.View(s.ToAct)
	opts := b.Options(v)
	if len(opts) > 10 {
		opts = opts[:10]
	}
	if taken != nil && !slices.ContainsFunc(opts, func(o bot.Option) bool { return o.Action == *taken }) {
		opts = append(opts, bot.Option{Action: *taken, Score: bot.Unrated})
	}
	out := &advice{Phase: s.Phase.String(), Chosen: -1, Safe: []int{}, Unseen: []int{}, Friend: []float64{}}
	for i, e := range b.Eval(v, opts, false) {
		if taken != nil && e.Action == *taken {
			out.Chosen = i
		}
		out.Options = append(out.Options, option{toJSON(&e.Action), note(v, &e.Action), e.Win, e.Swing, e.Points, e.Behind, e.SE, e.N, shows(v, &e.Action)})
	}
	out.Win, out.Points = out.Options[0].Win, out.Options[0].Points
	un := v.Unseen()
	for _, k := range un {
		out.Unseen = append(out.Unseen, int(k))
	}
	if s.Phase == game.PlayPhase {
		out.Friend = bot.Suspicion(v, &b.Rules.W)
		out.Tells, out.Weights = append(out.Tells, s.Tells[:s.Cfg.Players]...), tellWeights()
		x := v.Ctx()
		for g := 0; g < 4; g++ {
			for o := x.NLev[g] - 1; o >= 0; o-- {
				c := x.Lev[g][o][0]
				if v.Hand()[c] > 0 {
					out.Safe = append(out.Safe, int(c))
				}
				if un[c] > 0 {
					break
				}
			}
		}
	}
	return out
}

// shows reports whether an action turns the player into a friend.
func shows(v game.View, a *game.Action) bool {
	return a.Kind == game.PlayCards && v.Friends()>>v.Seat&1 == 0 && bot.Shows(v, &a.Play)
}

// note says in a few words what an action does.
func note(v game.View, a *game.Action) string {
	var out []string
	add := func(f string, args ...any) { out = append(out, fmt.Sprintf(f, args...)) }
	x, h := v.Ctx(), v.Hand()
	switch a.Kind {
	case game.BuryAll:
		left := *h
		for _, c := range a.Play.Cards() {
			left[c]--
		}
		for g := 0; g < 4; g++ {
			n := 0
			for _, c := range x.Cards[g] {
				n += int(left[c])
			}
			if n == 0 && len(x.Cards[g]) > 0 {
				add("no %s left", game.SuitName(g))
			}
		}
		add("buries %d points", a.Play.Points())
	case game.CallFriends:
		dead := 0
		for _, c := range a.Calls[:a.NCalls] {
			if !c.Alive {
				dead++
			}
		}
		add("%d dead, %d alive", dead, int(a.NCalls)-dead)
	case game.GoSolo:
		add("alone against everyone, double levels")
	case game.PlayCards:
		p := &a.Play
		if v.TrickN() == 0 {
			l := game.MakeLead(p, x)
			switch {
			case l.IsThrow():
				add("throw")
			case l.Suit == game.Trump:
				add("draws trumps")
			case p.N == 1 && bot.Cashes(v, p.C[0]):
				add("cashes a sure trick")
			}
		} else {
			holder, best := v.Best()
			if game.PlayKey(p, v.Lead(), x) > best {
				if x.Group[p.C[0]] == game.Trump && v.Lead().Suit != game.Trump {
					add("trumps in")
				} else {
					add("takes the lead")
				}
			} else if pts := p.Points(); pts > 0 {
				add("gives %d to seat %d", pts, holder+1)
			}
		}
		if shows(v, a) {
			add("shows you as a friend")
		}
		left := *h
		for _, c := range p.Cards() {
			left[c]--
		}
		for g := 0; g < 4; g++ {
			had, has := 0, 0
			for _, c := range x.Cards[g] {
				had += int(h[c])
				has += int(left[c])
			}
			if had > 0 && has == 0 {
				add("empties %s", game.SuitName(g))
			}
		}
	}
	return strings.Join(out, ", ")
}

// review rates one of the human's decisions of the finished round. Without i it
// lists which steps can be reviewed.
func (t *table) review(r *http.Request) (any, error) {
	if t.s.Phase != game.Done {
		return nil, fmt.Errorf("the round is still going")
	}
	if r.URL.Query().Get("i") == "" {
		out := []int{}
		for i := range t.steps {
			if st := &t.steps[i]; int(st.before.ToAct) == t.human && hasChoice(st) {
				out = append(out, i)
			}
		}
		return out, nil
	}
	i := num(r, "i", 0, 0, len(t.steps)-1)
	st := &t.steps[i]
	if int(st.before.ToAct) != t.human {
		return nil, fmt.Errorf("that wasn't your decision")
	}
	a := t.advise(t.thinker(num(r, "worlds", 120, 8, 1000)), &st.before, &st.act)
	c := a.Options[a.Chosen]
	switch {
	case c.Behind < 0.05 || c.Behind < 2*c.SE:
		a.Verdict = "good"
	case c.Behind < 0.25:
		a.Verdict = "slip"
	default:
		a.Verdict = "mistake"
	}
	return map[string]any{"i": i, "trick": st.before.TrickNo + 1, "seen": snapshot(&st.before, t.human), "advice": a}, nil
}

func hasChoice(st *step) bool {
	return len(bot.NewRules(bot.Default()).Candidates(st.before.View(st.before.ToAct))) > 1
}

// snapshot is what a seat was looking at when it decided.
func snapshot(s *game.State, seat int) map[string]any {
	trick := []seatPlay{}
	for i, p := 0, int(s.Leader); i < int(s.TrickN); i, p = i+1, (p+1)%s.Cfg.Players {
		trick = append(trick, seatPlay{p, list(s.Trick[p].Cards())})
	}
	return map[string]any{"hand": list(s.Hands[seat].List()), "trick": trick, "trickPts": s.TrickPts}
}

// chance is the landlord team's winning chance before a step, as somebody would
// judge it who sees only what the landlord sees.
func (t *table) chance(r *http.Request) (any, error) {
	if t.s.Phase != game.Done {
		return nil, fmt.Errorf("the round is still going")
	}
	i := num(r, "i", 0, 0, len(t.steps))
	s := t.s
	if i < len(t.steps) {
		s = &t.steps[i].before
	}
	if s.Phase == game.Done {
		w := 0.0
		if s.Result.LandlordWon {
			w = 1
		}
		return map[string]any{"i": i, "win": w, "points": s.Result.Points}, nil
	}
	if s.Phase != game.PlayPhase {
		return nil, fmt.Errorf("play hasn't started there")
	}
	win, pts := bot.NewRules(bot.Default()).Forecast(s.View(s.Landlord), num(r, "worlds", 100, 8, 1000), workers(), rand.New(rand.NewPCG(t.seed, uint64(i))))
	return map[string]any{"i": i, "win": win, "points": pts}, nil
}
