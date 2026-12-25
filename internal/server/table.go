package server

import (
	"encoding/json"
	"fmt"
	"math/bits"
	"net/http"
	"slices"
	"strconv"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

// table is one match between a human (or nobody) and bots.
type table struct {
	mu       sync.Mutex
	id       string
	cfg      *game.Config
	seed     uint64
	round    int
	human    int            // seat, -1 = watching
	auto     bool           // the bots play the human's seat too, in a changed round
	name     string         // which bots
	names    []string       // by seat
	who      []lab.Strategy // by seat; the human's is only used in changed rounds
	bots     []bot.Bot
	levels   []int
	eligible uint16
	s        *game.State
	steps    []step // this round
	past     []roundNote
}

// step is a decision with the state it was made in.
type step struct {
	before game.State
	act    game.Action
}

type roundNote struct {
	Round  int          `json:"round"`
	Result *game.Result `json:"result"`
	Rank   int          `json:"rank"`
	Suit   int          `json:"suit"`
}

// actionJSON is an action on the wire.
type actionJSON struct {
	Kind  string      `json:"kind"` // pass, declare, bury, call, solo, play
	Card  int         `json:"card"`
	Count int         `json:"count"`
	Cards []int       `json:"cards"`
	Calls []game.Call `json:"calls"`
}

var kinds = map[game.Kind]string{game.Pass: "pass", game.Declare: "declare", game.BuryAll: "bury",
	game.CallFriends: "call", game.GoSolo: "solo", game.PlayCards: "play"}

func toJSON(a *game.Action) actionJSON {
	out := actionJSON{Kind: kinds[a.Kind], Card: int(a.Card), Count: int(a.Count), Cards: list(a.Play.Cards())}
	out.Calls = append([]game.Call{}, a.Calls[:a.NCalls]...)
	return out
}

func (j *actionJSON) action() (a game.Action, err error) {
	for k, name := range kinds {
		if name == j.Kind {
			a.Kind = k
			if len(j.Cards) > 25 || len(j.Calls) > 3 || j.Card < 0 || j.Card >= game.NumTypes || j.Count < 0 || j.Count > 3 {
				return a, fmt.Errorf("malformed action")
			}
			for _, c := range j.Cards {
				if c < 0 || c >= game.NumTypes {
					return a, fmt.Errorf("unknown card %d", c)
				}
				a.Play.Add(game.Card(c), 1)
			}
			a.Card, a.Count = game.Card(j.Card), uint8(j.Count)
			for _, c := range j.Calls {
				if c.Card >= game.NumTypes {
					return a, fmt.Errorf("unknown card %d", c.Card)
				}
				a.Calls[a.NCalls] = c
				a.NCalls++
			}
			return a, nil
		}
	}
	return a, fmt.Errorf("unknown action %q", j.Kind)
}

func list(cs []game.Card) []int {
	out := make([]int, len(cs))
	for i, c := range cs {
		out[i] = int(c)
	}
	return out
}

func seats(mask uint16) []int {
	out := []int{}
	for ; mask != 0; mask &= mask - 1 {
		out = append(out, bits.TrailingZeros16(mask))
	}
	return out
}

// event is one action as everyone at the table sees it.
type event struct {
	Seat      int         `json:"seat"`
	Phase     string      `json:"phase"`
	Kind      string      `json:"kind"`
	Card      int         `json:"card"`
	Count     int         `json:"count"`
	Cards     []int       `json:"cards"` // what was played
	Attempted []int       `json:"attempted"`
	Calls     []game.Call `json:"calls"`
	Dealt     int         `json:"dealt"`
	Leads     bool        `json:"leads"`
	Winner    int         `json:"winner"` // of the trick this play ended, else -1
	Points    int         `json:"points"` // of that trick
	Friends   []int       `json:"friends"`
	Best      int         `json:"best"` // who is winning the trick after this play
	Redeals   int         `json:"redeals"`
}

func describe(before, after *game.State, a *game.Action) event {
	seat := before.ToAct
	e := event{Seat: int(seat), Phase: before.Phase.String(), Kind: kinds[a.Kind], Card: int(a.Card), Count: int(a.Count),
		Calls: append([]game.Call{}, a.Calls[:a.NCalls]...), Dealt: before.Dealt, Winner: -1, Friends: seats(after.Friends),
		Best: int(after.BestSeat), Cards: []int{}, Attempted: []int{}, Redeals: after.Redeals}
	if a.Kind == game.PlayCards {
		played := after.Trick[seat]
		e.Cards, e.Leads = list(played.Cards()), before.TrickN == 0
		if e.Leads {
			e.Attempted = list(after.Attempted.Cards())
		}
		if after.TrickNo > before.TrickNo {
			e.Winner, e.Points = int(after.BestSeat), int(after.TrickPts)
		}
	}
	return e
}

// --- the match -----------------------------------------------------------------

// seating reads who sits where: one strategy for everybody, or "characters",
// each with a style of their own.
func seating(spec string, players int, company []string) (who []lab.Strategy, names []string, err error) {
	names, err = around(players, company)
	if err != nil {
		return nil, nil, err
	}
	for _, n := range names {
		one := spec
		if spec == "characters" {
			c, _ := lab.FindCharacter(n)
			one = c.Spec
		}
		s, err := lab.Parse(one)
		if err != nil {
			return nil, nil, err
		}
		who = append(who, s)
	}
	return who, names, nil
}

// around names every seat: the company from seat 1 on, or else the characters
// in their usual order, and in seat 0 the last one who is left over.
func around(players int, company []string) ([]string, error) {
	if len(company) == 0 {
		for _, c := range lab.Characters[:players-1] {
			company = append(company, c.Name)
		}
	}
	if len(company) != players-1 {
		return nil, fmt.Errorf("%d players need a company of %d", players, players-1)
	}
	for i, n := range company {
		if _, ok := lab.FindCharacter(n); !ok {
			return nil, fmt.Errorf("nobody here is called %q", n)
		}
		if slices.Contains(company[:i], n) {
			return nil, fmt.Errorf("%s can only sit in one place", n)
		}
	}
	first := ""
	for _, c := range lab.Characters {
		if !slices.Contains(company, c.Name) {
			first = c.Name
		}
	}
	return append([]string{first}, company...), nil
}

// fresh returns this round from the start, with bots that remember nothing.
func (t *table) fresh() (*game.State, []bot.Bot) {
	var bots []bot.Bot
	for i, s := range t.who {
		b := s.Make(t.seed*1000 + uint64(t.round*16+i))
		if s, ok := b.(*bot.Search); ok {
			s.Workers = workers()
		}
		bots = append(bots, b)
	}
	return game.NewRound(t.cfg, t.seed+uint64(t.round)*1_000_003, t.levels, t.eligible, t.round%t.cfg.Players), bots
}

func (t *table) deal() any {
	t.steps = nil
	t.s, t.bots = t.fresh()
	return t.reply(t.run())
}

// side is how a round went for one seat.
type side struct {
	Role   string  `json:"role"`
	Points int     `json:"points"`
	Held   bool    `json:"held"`   // the landlord team won
	Levels float64 `json:"levels"` // won or, below zero, lost to the other side
}

func sideOf(s *game.State, seat int) side {
	role := "peasant"
	if int(s.Landlord) == seat {
		role = "landlord"
	} else if s.Result.OnTeam(seat) {
		role = "friend"
	}
	return side{role, s.Result.Points, s.Result.LandlordWon, s.Result.SwingFor(seat)}
}

// duplicate plays the finished round again with the self-taught bot in the
// human's seat: same cards, same company.
func (s *Server) duplicate(w http.ResponseWriter, r *http.Request) {
	var st *game.State
	var bots []bot.Bot
	var you side
	seat := 0
	if !s.with(w, r, func(t *table) error {
		if t.s.Phase != game.Done || t.human < 0 {
			return fmt.Errorf("finish a round first")
		}
		st, bots = t.fresh()
		seat = t.human
		you = sideOf(t.s, seat)
		return nil
	}) {
		return
	}
	// The table is free again while the bots play.
	bots[seat] = bot.NewLearned(bot.Trained())
	for st.Phase != game.Done {
		a := bots[st.ToAct].Act(st.View(st.ToAct))
		st.Do(&a)
	}
	send(w, map[string]side{"you": you, "bot": sideOf(st, seat)})
}

func (t *table) do(a *game.Action) (event, error) {
	before := *t.s
	if err := t.s.Apply(a); err != nil {
		return event{}, err
	}
	t.steps = append(t.steps, step{before, *a})
	if t.s.Phase == game.Done {
		t.past = append(t.past, roundNote{t.round + 1, t.s.Result, t.s.Ctx.Rank, t.s.Ctx.Suit})
	}
	return describe(&before, t.s, a), nil
}

// run lets the bots act until the human has a decision or the round ends.
func (t *table) run() []event {
	out := []event{}
	for t.s.Phase != game.Done && (t.auto || int(t.s.ToAct) != t.human) {
		a := t.bots[t.s.ToAct].Act(t.s.View(t.s.ToAct))
		e, err := t.do(&a)
		if err != nil {
			panic(fmt.Sprintf("bot made an illegal move: %+v", a))
		}
		out = append(out, e)
	}
	return out
}

func (t *table) act(r *http.Request) (any, error) {
	var j actionJSON
	if err := json.NewDecoder(r.Body).Decode(&j); err != nil {
		return nil, err
	}
	a, err := j.action()
	if err != nil {
		return nil, err
	}
	if t.s.Phase == game.Done || int(t.s.ToAct) != t.human {
		return nil, fmt.Errorf("it isn't your turn")
	}
	e, err := t.do(&a)
	if err != nil {
		return nil, fmt.Errorf("%s", t.whyNot(&a))
	}
	return t.reply(append([]event{e}, t.run()...)), nil
}

// whyNot explains an illegal action in words.
func (t *table) whyNot(a *game.Action) string {
	s := t.s
	switch s.Phase {
	case game.Deal:
		return "You can't make that declaration now."
	case game.Bury:
		return fmt.Sprintf("Bury exactly %d cards.", t.cfg.Kitty)
	case game.CallPhase:
		return "Those calls don't fit the rules: same suit, no trumps, and a dead call needs you to hold every other copy."
	}
	if a.Play.N == 0 {
		return "Pick some cards first."
	}
	if s.TrickN == 0 {
		return "A lead must be all one suit (trump counts as one suit)."
	}
	if a.Play.N != s.Lead.N {
		return fmt.Sprintf("Play exactly %d card(s).", s.Lead.N)
	}
	g := s.Lead.Suit
	held, in := 0, 0
	for _, c := range s.Ctx.Cards[g] {
		held += int(s.Hands[s.ToAct][c])
	}
	for _, c := range a.Play.Cards() {
		if s.Ctx.Group[c] == g {
			in++
		}
	}
	name := "trump"
	if g < game.Trump {
		name = game.SuitName(int(g))
	}
	if in < min(held, int(s.Lead.N)) {
		return "You must follow suit: play " + name + "."
	}
	return "You must match the lead's pairs, triples or tractors as well as you can."
}

func (t *table) nextRound(*http.Request) (any, error) {
	res := t.s.Result
	if res == nil {
		return nil, fmt.Errorf("the round is still going")
	}
	if res.GameWinner >= 0 {
		return nil, fmt.Errorf("the match is over")
	}
	t.levels, t.eligible = res.NewLevels, res.NextEligible
	t.round++
	return t.deal(), nil
}

// --- what the browser gets --------------------------------------------------------

type reply struct {
	ID       string           `json:"id"`
	Seed     uint64           `json:"seed"`
	Round    int              `json:"round"`
	Human    int              `json:"human"`
	Bots     string           `json:"bots"`
	Names    []string         `json:"names"` // by seat
	Cfg      *game.Config     `json:"cfg"`
	HandSize int              `json:"handSize"`
	Events   []event          `json:"events"`
	Phase    string           `json:"phase"`
	ToAct    int              `json:"toAct"`
	Dealt    int              `json:"dealt"`
	First    int              `json:"first"`
	Mine     []int            `json:"mine"` // my dealt cards in order, while dealing
	Hand     []int            `json:"hand"`
	HandN    []int            `json:"handN"`
	Levels   []int            `json:"levels"`
	Eligible []int            `json:"eligible"`
	Decl     game.Declaration `json:"decl"`
	Declares []actionJSON     `json:"declares"`
	Landlord int              `json:"landlord"`
	Rank     int              `json:"rank"`
	Suit     int              `json:"suit"` // -1 no-trump
	Group    []int            `json:"group"`
	Order    []int            `json:"order"`
	Kitty    []int            `json:"kitty"`
	Buried   []int            `json:"buried"`
	Solo     bool             `json:"solo"`
	Calls    []game.Call      `json:"calls"`
	Slots    []int            `json:"slots"`
	Friends  []int            `json:"friends"`
	Leader   int              `json:"leader"`
	TrickNo  int              `json:"trickNo"`
	Trick    []seatPlay       `json:"trick"`
	TrickPts int              `json:"trickPts"`
	Best     int              `json:"best"`
	Points   []int            `json:"points"`
	Seen     []int            `json:"seen"` // copies played, by card type
	Voids    [][]int          `json:"voids"`
	Result   *game.Result     `json:"result"`
	Past     []roundNote      `json:"past"`
}

type seatPlay struct {
	Seat  int   `json:"seat"`
	Cards []int `json:"cards"`
}

func (t *table) reply(events []event) *reply {
	s, n := t.s, t.cfg.Players
	if events == nil {
		events = []event{}
	}
	r := &reply{ID: t.id, Seed: t.seed, Round: t.round + 1, Human: t.human, Bots: t.name, Cfg: t.cfg,
		HandSize: t.cfg.HandSize(), Events: events, Phase: s.Phase.String(), ToAct: int(s.ToAct), Dealt: s.Dealt,
		First: int(s.First), Eligible: seats(s.Eligible), Decl: s.Decl, Landlord: int(s.Landlord), Solo: s.Solo,
		Calls: append([]game.Call{}, s.Calls[:s.NCalls]...), Friends: seats(s.Friends), Leader: int(s.Leader),
		TrickNo: int(s.TrickNo), TrickPts: int(s.TrickPts), Best: int(s.BestSeat), Result: s.Result, Past: t.past,
		Declares: []actionJSON{}, Slots: []int{}, Trick: []seatPlay{}, Hand: []int{}, Mine: []int{}, Rank: 0, Suit: -1}
	r.Names = slices.Clone(t.names)
	if t.human >= 0 {
		r.Names[t.human] = "You"
	}
	for i := 0; i < n; i++ {
		r.HandN = append(r.HandN, int(s.HandN[i]))
		r.Levels = append(r.Levels, int(s.Levels[i]))
		r.Points = append(r.Points, int(s.PointsWon[i]))
		void := []int{}
		for g := 0; g < 5; g++ {
			if s.Void[i]>>g&1 == 1 {
				void = append(void, g)
			}
		}
		r.Voids = append(r.Voids, void)
	}
	for i := range s.Calls[:s.NCalls] {
		r.Slots = append(r.Slots, int(s.Slots[i]))
	}
	for _, k := range s.Seen {
		r.Seen = append(r.Seen, int(k))
	}
	if s.Ctx != nil {
		r.Rank, r.Suit = s.Ctx.Rank, s.Ctx.Suit
		for c := 0; c < game.NumTypes; c++ {
			r.Group = append(r.Group, int(s.Ctx.Group[c]))
			r.Order = append(r.Order, int(s.Ctx.Order[c]))
		}
	}
	if s.TrickN > 0 {
		for i, p := 0, int(s.Leader); i < int(s.TrickN); i, p = i+1, (p+1)%n {
			r.Trick = append(r.Trick, seatPlay{p, list(s.Trick[p].Cards())})
		}
	}
	if h := t.human; h >= 0 {
		r.Hand = list(s.Hands[h].List())
		for i := 0; i < n*t.cfg.HandSize(); i++ {
			if (int(s.First)+i)%n == h && i < s.Dealt {
				r.Mine = append(r.Mine, int(s.Deck[i]))
			}
		}
		if s.Phase == game.Deal && int(s.ToAct) == h {
			for _, a := range s.DeclareOptions(int8(h)) {
				r.Declares = append(r.Declares, toJSON(&a))
			}
		}
		if int(s.Landlord) == h {
			r.Kitty, r.Buried = list(s.KittyCards()), list(s.Buried.List())
		}
	}
	if s.Phase == game.Done {
		r.Buried = list(s.Buried.List())
	}
	return r
}

// replay is the finished round with every card visible.
type replay struct {
	Reply  *reply  `json:"state"`
	Hands  [][]int `json:"hands"` // as dealt
	Kitty  []int   `json:"kitty"`
	Buried []int   `json:"buried"`
	Events []event `json:"events"`
}

func (t *table) replay() any {
	out := replay{Reply: t.reply(nil), Kitty: list(t.s.KittyCards()), Buried: list(t.s.Buried.List()), Events: []event{}}
	n := t.cfg.Players
	out.Hands = make([][]int, n)
	for i, c := range t.s.Deck[:n*t.cfg.HandSize()] {
		p := (int(t.s.First) + i) % n
		out.Hands[p] = append(out.Hands[p], int(c))
	}
	for i := range t.steps {
		after := t.s
		if i+1 < len(t.steps) {
			after = &t.steps[i+1].before
		}
		out.Events = append(out.Events, describe(&t.steps[i].before, after, &t.steps[i].act))
	}
	return out
}

func num(r *http.Request, key string, def, lo, hi int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		v = def
	}
	return min(hi, max(lo, v))
}
