package tutor

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

// writer follows a round and writes its steps.
type writer struct {
	cfg   *game.Config
	b     *bot.Rules
	names []string
	steps []Step
	met   map[string]bool // rules and remarks that have come up
	part  string          // begins with the next step
	laid  []Laid          // the trick on the table, in order
	known *Measured       // for the asides, nil = none of them
	asked map[string]bool // ideas that an aside has been about

	suspect   int // the player that an aside suspected of being a friend
	suspicion float64

	knows  int        // how much of the game the reader knows by now
	before game.State // the last move of a short lesson
}

// The short lessons leave out what comes later.
const (
	tricksOnly = iota
	trumpsToo
	everything
)

// names are the seats as on the Watch page.
func names(n int) []string {
	out := []string{lab.Characters[len(lab.Characters)-1].Name}
	for _, c := range lab.Characters[:n-1] {
		out = append(out, c.Name)
	}
	return out
}

// Round plays a first round between tuned bots and writes it down. Watch shows
// the same round for the same seed. Without measured numbers there are no asides.
func Round(cfg *game.Config, seed uint64, m *Measured) Lesson {
	w := newWriter(cfg, m, everything)
	s := game.NewRound(cfg, seed, nil, 0, 0)
	w.start(s)
	for s.Phase != game.Done {
		w.next(s)
	}
	w.ends(s)
	return Lesson{Names: w.names, Steps: w.steps}
}

func newWriter(cfg *game.Config, m *Measured, knows int) *writer {
	return &writer{cfg: cfg, b: bot.NewRules(bot.Default()), names: names(cfg.Players), met: map[string]bool{}, known: m, asked: map[string]bool{}, knows: knows}
}

// next lets the bots make a move and writes it down.
func (w *writer) next(s *game.State) {
	before := *s
	a := w.b.Act(s.View(s.ToAct))
	s.Do(&a)
	switch a.Kind {
	case game.Declare:
		w.declares(&before, s, &a)
	case game.BuryAll:
		w.buries(&before, s, &a)
	case game.CallFriends:
		w.calls(&before, s, &a)
	case game.PlayCards:
		w.plays(&before, s, &a.Play)
	}
	if before.Phase == game.Deal && s.Phase == game.Bury {
		w.settles(s)
	}
}

// --- steps and what the table looks like -------------------------------------------

// add writes a step. Of the rules it touches, the first that is new comes up, or
// else the first one.
func (w *writer) add(st Step, s *game.State, rules ...string) *Step {
	st.Rule = rules[0]
	for _, r := range rules {
		if !w.met[r] {
			st.Rule, st.New, w.met[r] = r, true, true
			break
		}
	}
	st.Part, w.part = w.part, ""
	w.look(&st.Table, s)
	w.steps = append(w.steps, st)
	return &w.steps[len(w.steps)-1]
}

func (w *writer) look(t *Table, s *game.State) {
	t.Hands, t.Badges = map[int][][]int{}, map[int]Badge{}
	for p := range w.names {
		t.Hands[p] = groups(&s.Hands[p], s, w.knows > tricksOnly)
		note := ""
		if pts := s.PointsWon[p]; pts > 0 {
			note = fmt.Sprintf("%d points", pts)
		}
		t.Notes = append(t.Notes, note)
		if s.Phase > game.Deal && s.Friends>>p&1 == 1 {
			t.Badges[p] = Badge{"友", "Friend", "red"}
		}
	}
	t.Trick, t.Best = append([]Laid{}, w.laid...), -1
	t.Marked = []int{}
	if s.Ctx == nil {
		return
	}
	t.Badges[int(s.Landlord)] = Badge{"庄", "Landlord", "gold"}
	defer func() {
		if pts := pointsOf(w.laid); pts > 0 && s.Phase >= game.PlayPhase {
			t.Middle.Lines = append(t.Middle.Lines, fmt.Sprintf("%d points in this trick", pts))
		}
	}()
	if w.knows < trumpsToo {
		return
	}
	for _, c := range s.Ctx.Cards[game.Trump] {
		t.Marked = append(t.Marked, int(c))
	}
	t.Middle.Big = suitName(s.Ctx.Suit) + " is trump"
	if s.Ctx.Suit == game.NoTrump {
		t.Middle.Big = "No trump suit"
	}
	if w.knows < everything {
		return
	}
	for i, c := range s.Calls[:s.NCalls] {
		who := "nobody yet"
		if p := s.Slots[i]; p >= 0 {
			who = w.names[p]
		}
		t.Middle.Lines = append(t.Middle.Lines, fmt.Sprintf("%s %s: %s", capital(nth(c.Ordinal)), card(c.Card), who))
	}
	if s.Phase < game.PlayPhase {
		return
	}
	t.Middle.Meter = &Meter{"Peasants", w.loose(s), w.cfg.Rows[3]}
	t.Pile = Pile{N: w.cfg.Kitty, Name: "buried"}
}

// loose are the points of everybody who isn't known to be on the landlord's side.
func (w *writer) loose(s *game.State) int {
	sum := 0
	for p := range w.names {
		if s.Known()>>p&1 == 0 {
			sum += int(s.PointsWon[p])
		}
	}
	return sum
}

func pointsOf(laid []Laid) int {
	sum := 0
	for _, l := range laid {
		for _, c := range l.Cards {
			sum += game.Points(game.Card(c))
		}
	}
	return sum
}

// groups sorts a hand as a player would hold it: trumps first, then the suits with
// their colours alternating, high to low. Without trumps, cards stay in the suit
// that is printed on them.
func groups(h *game.Hand, s *game.State, trumps bool) [][]int {
	key := func(c game.Card) (group, order int) {
		switch {
		case !trumps && c < game.SmallJoker:
			return 1 + game.PrintedSuit(c), -game.Rank(c)
		case s.Ctx != nil:
			g := int(s.Ctx.Group[c])
			return (g + 1) % 5, -int(s.Ctx.Order[c])*4 + game.PrintedSuit(c)
		case c >= game.SmallJoker:
			return 0, -int(c)
		case game.Rank(c) == int(s.Levels[0]):
			return 0, game.PrintedSuit(c)
		case game.Rank(c) == 2:
			return 0, 10 + game.PrintedSuit(c)
		}
		return 1 + game.PrintedSuit(c), -game.Rank(c)
	}
	cs := h.List()
	slices.SortStableFunc(cs, func(a, b game.Card) int {
		g, o := key(a)
		k, q := key(b)
		return (g-k)*1000 + o - q
	})
	out, last := [][]int{}, -1
	for _, c := range cs {
		if g, _ := key(c); g != last {
			out, last = append(out, nil), g
		}
		out[len(out)-1] = append(out[len(out)-1], int(c))
	}
	return out
}

// --- words -----------------------------------------------------------------------------

func card(c game.Card) string {
	switch c {
	case game.SmallJoker:
		return "small joker"
	case game.BigJoker:
		return "big joker"
	}
	return game.CardName(c)
}

func suitName(g int) string {
	if g == game.Trump || g == game.NoTrump {
		return "trump"
	}
	return game.SuitName(g)
}

func nth(n uint8) string { return [...]string{"", "first", "second", "third"}[n] }

func number(n int) string {
	if n < 13 {
		return [...]string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}[n]
	}
	return fmt.Sprint(n)
}

// run is some copies of a card.
type run struct {
	c game.Card
	n int
}

// runs lists the cards of a play by type, the highest first.
func runs(p *game.Play, x *game.Ctx) (out []run) {
	for _, c := range p.Cards() {
		if n := len(out); n > 0 && out[n-1].c == c {
			out[n-1].n++
		} else {
			out = append(out, run{c, 1})
		}
	}
	if x != nil {
		slices.SortStableFunc(out, func(a, b run) int {
			return (int(x.Group[b.c])*100 + int(x.Order[b.c])) - (int(x.Group[a.c])*100 + int(x.Order[a.c]))
		})
	}
	return
}

// cards names a play: "the K♣", "two K♣", "K♣ and 4♣".
func cards(p *game.Play, x *game.Ctx) string { return named(runs(p, x)) }

func named(rs []run) string {
	var out []string
	for _, r := range rs {
		s := card(r.c)
		if r.c >= game.SmallJoker && r.n > 1 {
			s += "s"
		}
		switch {
		case r.n > 1:
			s = number(r.n) + " " + s
		case len(rs) == 1 || r.c >= game.SmallJoker:
			s = "the " + s
		}
		out = append(out, s)
	}
	return list(out, "and")
}

// answer lists the cards of a follow, those of the led suit first.
func answer(p *game.Play, l *game.Lead, x *game.Ctx) []run {
	rs := runs(p, x)
	slices.SortStableFunc(rs, func(a, b run) int {
		in := func(r run) int {
			if x.Group[r.c] == l.Suit {
				return 0
			}
			return 1
		}
		return in(a) - in(b)
	})
	return rs
}

func list(xs []string, last string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " " + last + " " + xs[len(xs)-1]
}

func ints(cs []game.Card) []int {
	out := make([]int, len(cs))
	for i, c := range cs {
		out[i] = int(c)
	}
	return out
}

func capital(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// inOrder lists the cards of a play for the table, the highest first.
func inOrder(p *game.Play, x *game.Ctx) []int { return flat(runs(p, x)) }

func flat(rs []run) (out []int) {
	for _, r := range rs {
		for range r.n {
			out = append(out, int(r.c))
		}
	}
	return
}

// --- before the first trick ---------------------------------------------------------------

func (w *writer) start(s *game.State) {
	empty := game.State{Cfg: w.cfg}
	w.part = "Before the deal"
	n, f := w.cfg.Players, w.cfg.Friends
	w.add(Step{Seat: -1, Say: fmt.Sprintf("One of these %s will be the landlord and play with %s secret friends against the other %s.", number(n), number(f), number(n-1-f))}, &empty, "sides").Pile = Pile{N: w.cfg.Decks * game.NumTypes, Name: "cards"}
	w.add(Step{Seat: -1, Say: "They fight over points, and only 5s, 10s and kings are worth any."}, &empty, "points").Pile = Pile{N: w.cfg.Decks * game.NumTypes, Name: "cards"}
	w.oddsPoints()
	w.part = "The deal"
	first := *s
	first.Dealt = min(s.Dealt, 3*n)
	first.Hands = [game.MaxPlayers]game.Hand{}
	for i, c := range s.Deck[:first.Dealt] {
		first.Hands[(int(s.First)+i)%n][c]++
	}
	w.add(Step{Seat: -1, Say: fmt.Sprintf("The cards are dealt one at a time, %d for everybody.", w.cfg.HandSize())}, &first, "deal").Pile = w.deck(&first)
}

func (w *writer) deck(s *game.State) Pile {
	return Pile{N: w.cfg.Decks*game.NumTypes - s.Dealt, Name: "cards"}
}

func (w *writer) declares(before, after *game.State, a *game.Action) {
	name, old := w.names[before.ToAct], before.Decl
	p := game.Play{}
	p.Add(a.Card, int(a.Count))
	what, suit, would := cards(&p, nil), "no trump suit", "there would be no trump suit"
	if a.Card < game.SmallJoker {
		suit = game.SuitName(game.PrintedSuit(a.Card))
		suit, would = suit+" as trump", suit+" would be trump"
	}
	say := fmt.Sprintf("%s has drawn %s and shows %s. That is a bid to be the landlord, with %s.", name, what, itThem(&p), suit)
	switch {
	case old.Player == before.ToAct:
		say = fmt.Sprintf("%s has drawn another %s and shows %s, which is harder to beat.", name, card(a.Card), map[uint8]string{2: "both", 3: "all three"}[a.Count])
	case old.Player >= 0:
		say = fmt.Sprintf("%s shows %s. That beats %s's bid, and now %s.", name, what, w.names[old.Player], would)
	}
	w.laid = []Laid{{Seat: int(before.ToAct), Cards: ints(p.Cards())}}
	rule := "declare"
	switch {
	case old.Player == before.ToAct:
		rule = "hold"
	case a.Card >= game.SmallJoker:
		rule = "notrump"
	}
	st := w.add(Step{Seat: int(before.ToAct), Used: ints(p.Cards()), Say: say, Why: w.whyDeclare(before, a)}, before, rule)
	st.Pile, st.Best = w.deck(before), int(before.ToAct)
	st.Middle = Middle{Lines: []string{"Highest bid: " + w.names[before.ToAct]}}
	w.oddsBid(before)
}

// settles says who won the bidding, before the landlord takes the kitty.
func (w *writer) settles(s *game.State) {
	x, l := *s, s.Landlord
	for _, c := range s.KittyCards() {
		x.Hands[l][c]--
	}
	w.laid = nil
	say := fmt.Sprintf("All cards are dealt and nobody shows more: %s is the landlord, and %s is trump.", w.names[l], suitName(s.Ctx.Suit))
	if s.Ctx.Suit == game.NoTrump {
		say = fmt.Sprintf("All cards are dealt and nobody shows more: %s is the landlord, and no suit is trump.", w.names[l])
	}
	w.add(Step{Seat: -1, Say: say}, &x, "trumps").Pile = Pile{N: w.cfg.Kitty, Name: "in the kitty"}
	w.part = "The kitty"
	w.add(Step{Seat: int(l), Used: ints(s.KittyCards()), Say: fmt.Sprintf("%s takes the %s cards that are left, the kitty.", w.names[l], number(w.cfg.Kitty))}, s, "kitty")
}

func (w *writer) buries(before, after *game.State, a *game.Action) {
	st := w.add(Step{Seat: int(before.ToAct), Used: inOrder(&a.Play, before.Ctx), Why: w.whyBury(before, a),
		Say: fmt.Sprintf("%s puts %s cards back, face down. Nobody else sees which.", w.names[before.ToAct], number(w.cfg.Kitty))}, after, "kitty")
	st.Pile = Pile{N: w.cfg.Kitty, Name: "buried"}
}

func (w *writer) calls(before, after *game.State, a *game.Action) {
	w.part = "The call"
	l := w.names[before.ToAct]
	var whos []string
	for _, c := range a.Calls[:a.NCalls] {
		whos = append(whos, fmt.Sprintf("the %s %s", nth(c.Ordinal), card(c.Card)))
	}
	w.add(Step{Seat: int(before.ToAct), Why: w.whyCall(before, a), Say: fmt.Sprintf("%s calls the friends: whoever plays %s.", l, list(whos, "or"))}, after, "call")
	seen := map[game.Card]bool{}
	var which []string
	for _, c := range a.Calls[:a.NCalls] {
		if !seen[c.Card] {
			seen[c.Card] = true
			which = append(which, card(c.Card))
		}
	}
	w.add(Step{Seat: -1, Say: fmt.Sprintf("Nobody says a word. But whoever holds the %s now hopes to be a friend.", list(which, "or the"))}, after, "hidden")
	w.oddsHidden(after)
}

// --- tricks -----------------------------------------------------------------------------------

func itThem(p *game.Play) string {
	if p.N == 1 {
		return "it"
	}
	return "them"
}

func (w *writer) plays(before, after *game.State, tried *game.Play) {
	me := int(before.ToAct)
	p := after.Trick[me]
	if before.TrickN == 0 {
		w.laid = nil
		w.part = fmt.Sprintf("Trick %d", before.TrickNo+1)
	}
	// What the trick brings comes with the step that ends it.
	now := *after
	now.PointsWon, now.Friends = before.PointsWon, before.Friends
	say, rules := "", []string{}
	if before.TrickN == 0 {
		say, rules = w.leads(before, after, &p, tried)
	} else {
		say, rules = w.follows(before, &p)
	}
	for i := range after.Calls[:after.NCalls] {
		if after.Slots[i] == int8(me) && before.Slots[i] < 0 {
			say += fmt.Sprintf(" That is the %s %s, so %s is a friend!", nth(after.Calls[i].Ordinal), card(after.Calls[i].Card), w.names[me])
			rules = append([]string{"friend"}, rules...)
		}
	}
	shown := inOrder(&p, before.Ctx)
	if before.TrickN > 0 {
		shown = flat(answer(&p, &before.Lead, before.Ctx))
	}
	w.laid = append(w.laid, Laid{Seat: me, Cards: shown})
	t := w.think(before, &p)
	st := w.add(Step{Seat: me, Used: shown, May: may(before), Say: say, Why: &t.why}, &now, rules...)
	st.Best = int(after.BestSeat)
	w.oddsPlay(t, &p)
	if after.TrickNo > before.TrickNo {
		w.takes(before, after)
	}
}

// may lists the card types a seat could choose from: those of the led suit, unless
// it holds too few of them.
func may(s *game.State) []int {
	h, out := &s.Hands[s.ToAct], []int{}
	in := 0
	if s.TrickN > 0 {
		for _, c := range s.Ctx.Cards[s.Lead.Suit] {
			in += int(h[c])
		}
	}
	for c, k := range h {
		if k > 0 && (s.TrickN == 0 || in < int(s.Lead.N) || s.Ctx.Group[c] == s.Lead.Suit) {
			out = append(out, c)
		}
	}
	return out
}

func (w *writer) leads(before, after *game.State, p, tried *game.Play) (string, []string) {
	name, what, l := w.names[before.ToAct], cards(p, before.Ctx), &after.Lead
	if after.TrickNo > before.TrickNo {
		l = &before.Lead
	}
	trump := l.Suit == game.Trump
	verb := "leads"
	if before.TrickNo == 0 {
		verb = "leads the first trick with"
	}
	switch q := l.G[0]; {
	case tried.N != p.N:
		return fmt.Sprintf("%s tries to play %s all at once, but somebody can beat a part of it. So it's only %s.", name, cards(tried, before.Ctx), what), []string{"throw", "trick"}
	case l.IsThrow():
		return fmt.Sprintf("%s leads %s, all at once: nobody can beat any of them in %s.", name, what, suitName(int(l.Suit))), []string{"throw", "trick"}
	case q.L > 1:
		return fmt.Sprintf("%s %s %s: %s in a row, a tractor.", name, verb, what, map[uint8]string{2: "pairs", 3: "triples"}[q.W]), []string{"tractor", "trick"}
	case q.W == 3:
		return fmt.Sprintf("%s %s %s. Now everybody has to play three cards.", name, verb, what), []string{"triple", "trick"}
	case q.W == 2:
		return fmt.Sprintf("%s %s a pair, %s. Now everybody has to play two cards.", name, verb, what), []string{"pair", "trick"}
	case trump:
		return fmt.Sprintf("%s %s %s, a trump.", name, verb, what), []string{"trick", "leadtrump"}
	}
	return fmt.Sprintf("%s %s %s.", name, verb, what), []string{"trick"}
}

func (w *writer) follows(before *game.State, p *game.Play) (string, []string) {
	x, l, h := before.Ctx, &before.Lead, &before.Hands[before.ToAct]
	name, what, some := w.names[before.ToAct], named(answer(p, l, x)), suits(l.Suit)
	wins := game.PlayKey(p, l, x) > before.BestKey
	in, trumps := 0, 0
	for _, c := range p.Cards() {
		if x.Group[c] == l.Suit {
			in++
		} else if x.Group[c] == game.Trump {
			trumps++
		}
	}
	extra, rules := "", []string{}
	if pts := p.Points(); pts > 0 {
		more := "more "
		if before.TrickPts == 0 {
			more = ""
		}
		extra = fmt.Sprintf(" That puts %d %spoints in the trick.", pts, more)
		rules = append(rules, "feed")
	}
	if in < int(l.N) { // 2s and the like look as if they belonged to their suit
		var odd []string
		for _, r := range runs(p, x) {
			if x.Group[r.c] == game.Trump && l.Suit != game.Trump && r.c < game.SmallJoker && game.PrintedSuit(r.c) == int(l.Suit) {
				odd = append(odd, card(r.c))
			}
		}
		if len(odd) > 0 {
			extra += fmt.Sprintf(" The %s counts as a trump, not as %s.", list(odd, "and the"), some)
		}
	}
	ruffed := before.BestKey >= 100
	n := int(l.N)
	switch {
	case in == 0 && trumps == n && wins && ruffed:
		return fmt.Sprintf("%s has no %s either and trumps higher, with %s.", name, some, what) + extra, append([]string{"ruff"}, rules...)
	case in == 0 && trumps == n && wins:
		return fmt.Sprintf("%s has no %s left and trumps with %s.", name, some, what) + extra, append([]string{"ruff"}, rules...)
	case in == 0 && trumps == n && n > 1 && !ruffed:
		need := "the same combination"
		if q := l.G[0]; !l.IsThrow() && q.L == 1 {
			need = map[uint8]string{2: "a pair", 3: "three equal ones"}[q.W]
		}
		return fmt.Sprintf("%s has no %s left and throws away %s. These are trumps, but it would take %s to win.", name, some, what, need) + extra, append([]string{"discard"}, rules...)
	case in == 0 && trumps == n:
		return fmt.Sprintf("%s has no %s left and throws away %s, which is too low to win.", name, some, what) + extra, append([]string{"discard"}, rules...)
	case in == 0:
		return fmt.Sprintf("%s has no %s left and throws away %s.", name, some, what) + extra, append([]string{"discard"}, rules...)
	case in < n:
		return fmt.Sprintf("%s has only %s %s left, so plays %s.", name, number(in), some, what) + extra, append([]string{"discard"}, rules...)
	case wins && n == 1:
		return fmt.Sprintf("%s plays %s, the best card so far.", name, what) + extra, append([]string{"follow", "high"}, rules...)
	case wins:
		return fmt.Sprintf("%s beats that with %s.", name, what) + extra, append([]string{shape(l), "high"}, rules...)
	case n == 1 && slices.Contains(ints(before.Trick[before.BestSeat].Cards()), int(p.C[0])):
		return fmt.Sprintf("%s plays %s as well, but the first one counts.", name, what) + extra, append([]string{"same", "follow"}, rules...)
	case n == 1:
		return fmt.Sprintf("%s follows with %s.", name, what) + extra, append([]string{"follow"}, rules...)
	}
	pairs := 0 // the hand could have offered
	for _, c := range x.Cards[l.Suit] {
		if h[c] > 1 {
			pairs++
		}
	}
	if a, b := p.C[0], p.C[1]; n == 2 && l.G[0].W == 2 && a != b && b < game.SmallJoker && game.Rank(a) == game.Rank(b) && !w.met["mixed"] {
		w.met["mixed"] = true
		extra += " They look like a pair, but their suits differ."
	}
	if l.G[0].W > 1 && pairs == 0 {
		return fmt.Sprintf("%s has no pair of %s, so any %s will do: %s.", name, some, number(n), what) + extra, append([]string{shape(l)}, rules...)
	}
	return fmt.Sprintf("%s follows with %s.", name, what) + extra, append([]string{shape(l)}, rules...)
}

// shape is the rule about what was led.
func shape(l *game.Lead) string {
	switch q := l.G[0]; {
	case l.IsThrow():
		return "throw"
	case q.L > 1:
		return "tractor"
	case q.W == 3:
		return "triple"
	case q.W == 2:
		return "pair"
	}
	return "follow"
}

// takes ends a trick.
func (w *writer) takes(before, after *game.State) {
	win, pts := w.names[after.BestSeat], int(after.TrickPts)
	what := cards(&after.Trick[after.BestSeat], after.Ctx)
	are := "wins"
	if after.Trick[after.BestSeat].N > 1 {
		are = "win"
	}
	say := fmt.Sprintf("%s %s the trick for %s", capital(what), are, win)
	if pts > 0 {
		say += fmt.Sprintf(", with %d points in it", pts)
	} else {
		say += ", but there are no points in it"
	}
	if after.Phase != game.Done {
		say += fmt.Sprintf(". %s leads next.", win)
	} else {
		say += "."
	}
	rules := []string{"trick"}
	if out := after.Friends &^ before.Friends; out != 0 {
		var who []string
		had := 0
		for p := range w.names {
			if out>>p&1 == 1 {
				who = append(who, w.names[p])
				had += int(before.PointsWon[p])
			}
		}
		verb := "is"
		if len(who) > 1 {
			verb = "are"
		}
		say += fmt.Sprintf(" Now everybody knows: %s %s with %s.", list(who, "and"), verb, w.names[after.Landlord])
		if had > 0 {
			say += fmt.Sprintf(" The %d points from before go with %s, so the peasants lose them.", had, list(who, "and"))
		}
		rules = []string{"friend"}
	}
	if after.Phase == game.Done {
		rules = []string{"last"}
	}
	st := w.add(Step{Seat: int(after.BestSeat), Say: say}, after, rules...)
	st.Best = int(after.BestSeat)
	w.oddsSettled(after)
}

// faceUp turns over the buried cards and sets the count of the peasants.
func (w *writer) faceUp(st *Step, s *game.State, points int) {
	p := game.PlayOf(s.Buried.List()...)
	st.Pile = Pile{N: w.cfg.Kitty, Name: "buried", Cards: inOrder(&p, s.Ctx)}
	for _, c := range st.Pile.Cards {
		if game.Points(game.Card(c)) == 0 {
			st.Pile.Faint = append(st.Pile.Faint, c)
		}
	}
	st.Middle.Meter.At = points
}

// --- the score ----------------------------------------------------------------------------------

func (w *writer) ends(s *game.State) {
	w.part, w.laid = "The score", nil
	r := s.Result
	var team, rest []string
	for p := range w.names {
		if r.OnTeam(p) {
			team = append(team, w.names[p])
		} else {
			rest = append(rest, w.names[p])
		}
	}
	face := func(st *Step) { w.faceUp(st, s, r.Points) }
	say := fmt.Sprintf("The buried cards are turned over: %d points. ", r.KittyPoints)
	switch {
	case r.KittyPoints == 0:
		say = "The buried cards are turned over. There are no points among them."
	case r.KittyMult == 0:
		say += "The landlord's side won the last trick, so the peasants don't get them."
	default:
		say += fmt.Sprintf("The peasants won the last trick, so they get them %s: %d more.", map[int]string{2: "twice", 4: "four times"}[r.KittyMult], r.KittyPoints*r.KittyMult)
	}
	face(w.add(Step{Seat: -1, Say: say}, s, "last"))
	goal := w.cfg.Rows[3]
	if r.LandlordWon {
		have := fmt.Sprintf("%d points", r.Points)
		if r.Points == 0 {
			have = "no points at all"
		}
		say = fmt.Sprintf("The peasants have %s and needed %d. So %s win the round.", have, goal, list(team, "and"))
	} else {
		say = fmt.Sprintf("The peasants have %d points, and %d were enough. So %s win the round.", r.Points, goal, list(rest, "and"))
	}
	face(w.add(Step{Seat: -1, Say: say}, s, "score"))
	w.oddsScore(r)
	win := team
	if !r.LandlordWon {
		win = rest
	}
	from := int(s.Levels[0])
	switch {
	case r.Gain == 0:
		say = "It was close, so nobody's level changes. But next round only the peasants may bid to be the landlord."
	default:
		say = fmt.Sprintf("%s go up from level %s to %s. In the next round only they may bid, by showing a %s.", list(win, "and"), game.RankName(from), game.RankName(from+r.Gain), game.RankName(from+r.Gain))
	}
	face(w.add(Step{Seat: -1, Say: say}, s, "levels"))
	w.oddsLevels(r)
}
