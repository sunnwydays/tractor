package tutor

import (
	"fmt"
	"slices"

	"ffl/internal/game"
)

// The short lessons come before the whole round. Each shows one part of the game in
// a place of a real round, asks the reader something about it, and leaves out what
// comes later. All names, cards and answers are read off the round.

func short(cfg *game.Config, m *Measured) (out []Lesson) {
	at := func(rank int, suits ...int) (cs []int) {
		for _, s := range suits {
			cs = append(cs, int(game.MakeCard(s, rank)))
		}
		return
	}
	for _, l := range []struct {
		Lesson
		knows int
		write func(w *writer)
	}{
		{Lesson{ID: "sides", Title: "Sides and points", Line: "Who plays against whom, and what for", Cover: []int{at(5, 1)[0], at(10, 0)[0], at(13, 3)[0]}}, tricksOnly, (*writer).lessonSides},
		{Lesson{ID: "trick", Title: "A trick", Line: "Lead, follow suit, and who wins", Cover: []int{at(8, 3)[0], at(12, 3)[0], at(14, 3)[0]}}, tricksOnly, (*writer).lessonTrick},
		{Lesson{ID: "trumps", Title: "Trumps", Line: "The cards that beat all others", Cover: []int{at(3, 2)[0], game.SmallJoker, game.BigJoker}}, trumpsToo, (*writer).lessonTrumps},
		{Lesson{ID: "pairs", Title: "Pairs", Line: "Two or three equal cards at once", Cover: at(13, 2, 2)}, trumpsToo, (*writer).lessonPairs},
		{Lesson{ID: "tractors", Title: "Tractors", Line: "Pairs in a row", Cover: append(at(6, 2, 2), at(7, 2, 2)...)}, trumpsToo, (*writer).lessonTractors},
		{Lesson{ID: "throws", Title: "Throwing", Line: "Strong cards all at once, and how it goes wrong", Cover: append(at(13, 1, 1), at(14, 1)...)}, trumpsToo, (*writer).lessonThrows},
		{Lesson{ID: "bids", Title: "Bidding and the kitty", Line: "How somebody becomes the landlord", Cover: append([]int{-1, -1, -1}, at(3, 0)...)}, everything, (*writer).lessonBids},
		{Lesson{ID: "friends", Title: "Secret friends", Line: "Calling them, and finding out who they are", Cover: append([]int{-1}, at(14, 1)...)}, everything, (*writer).lessonFriends},
		{Lesson{ID: "score", Title: "The score", Line: "The last trick, levels, and winning the game", Cover: append(append(at(10, 0), at(11, 0)...), at(14, 0)...)}, everything, (*writer).lessonScore},
	} {
		w := newWriter(cfg, m, l.knows)
		l.write(w)
		l.Names, l.Steps = w.names, w.steps
		out = append(out, l.Lesson)
	}
	return
}

// --- the tools ---------------------------------------------------------------------------

// at plays the round of a scene up to its trick.
func (w *writer) at(name string) *game.State {
	sc := scenes[name]
	return w.until(sc.seed, func(s *game.State) bool { return s.Phase == game.PlayPhase && int(s.TrickNo) == sc.trick })
}

func (w *writer) until(seed uint64, there func(s *game.State) bool) *game.State {
	s := game.NewRound(w.cfg, seed, nil, 0, 0)
	for !there(s) {
		a := w.b.Act(s.View(s.ToAct))
		s.Do(&a)
	}
	w.laid = nil
	return s
}

// quiet lets the bots make a move and only puts the cards on the table.
func (w *writer) quiet(s *game.State) {
	w.before = *s
	a := w.b.Act(s.View(s.ToAct))
	s.Do(&a)
	if w.before.TrickN == 0 {
		w.laid = nil
	}
	p := s.Trick[w.before.ToAct]
	shown := inOrder(&p, s.Ctx)
	if w.before.TrickN > 0 {
		shown = flat(answer(&p, &w.before.Lead, s.Ctx))
	}
	w.laid = append(w.laid, Laid{Seat: int(w.before.ToAct), Cards: shown})
}

// rest plays a trick to its end quietly and writes down who takes it.
func (w *writer) rest(s *game.State) {
	for t := s.TrickNo; s.TrickNo == t && s.Phase != game.Done; {
		w.quiet(s)
	}
	w.takes(&w.before, s)
}

// now is the table before the points of a finished trick have gone to anybody.
func (w *writer) now(s *game.State) *game.State {
	now := *s
	if s.TrickN == 0 && len(w.laid) > 0 {
		now.PointsWon, now.Friends = w.before.PointsWon, w.before.Friends
	}
	return &now
}

func (w *writer) last() *Step { return &w.steps[len(w.steps)-1] }

// more adds to the last step.
func (w *writer) more(text string, v ...any) { w.last().Say += " " + fmt.Sprintf(text, v...) }

// shows changes what the last step is an example of.
func (w *writer) shows(rule string) {
	st := w.last()
	if st.New {
		w.met[st.Rule] = false
	}
	st.Rule, st.New, w.met[rule] = rule, !w.met[rule], true
}

// tell writes a step in which nobody moves.
func (w *writer) tell(s *game.State, rule, text string, v ...any) *Step {
	return w.add(Step{Seat: -1, Say: fmt.Sprintf(text, v...)}, w.now(s), rule)
}

// board explains something with rows of cards instead of a table.
func (w *writer) board(rule, text string, rows ...Row) *Step {
	st := w.add(Step{Seat: -1, Say: text}, &game.State{Cfg: w.cfg}, rule)
	st.Middle = Middle{Rows: rows}
	return st
}

// ask turns the last step into a question.
func (w *writer) ask(right int, why string, picks ...string) {
	w.last().Ask = &Ask{Picks: picks, Right: right, Say: why}
}

// asks writes a question about a seat's cards, or about the table if seat is -1.
func (w *writer) asks(s *game.State, rule string, seat int, text string, v ...any) *Step {
	st := w.tell(s, rule, text, v...)
	if st.Best = -1; seat >= 0 {
		st.Seat, st.Open = seat, []int{seat}
	}
	return st
}

// inSuit lists what a hand has of a suit, the highest first.
func inSuit(h *game.Hand, x *game.Ctx, g uint8) (p game.Play) {
	for _, c := range x.Cards[g] {
		p.Add(c, int(h[c]))
	}
	return
}

// each names cards one by one: "K♣, 9♠ and 9♠".
func each(p *game.Play, x *game.Ctx) string {
	var out []string
	for _, r := range runs(p, x) {
		for range r.n {
			out = append(out, card(r.c))
		}
	}
	return list(out, "and")
}

// the puts an article before a single card.
func the(c game.Card) string { return "the " + card(c) }

// oneOf says "a K♥", but "an A♥".
func oneOf(c game.Card) string {
	if r := game.Rank(c); r == 14 || r == 8 {
		return "an " + card(c)
	}
	return "a " + card(c)
}

// must stops a lesson whose scene doesn't show any more what it talks about.
func must(ok bool, what string) {
	if !ok {
		panic("a lesson has lost its scene, look for another one with ff lessons -scenes: " + what)
	}
}

func cardsOf(suit int, ranks ...int) (out []int) {
	for _, r := range ranks {
		out = append(out, int(game.MakeCard(suit, r)))
	}
	return
}

func twice(cs []int) (out []int) {
	for _, c := range cs {
		out = append(out, c, c)
	}
	return
}

// --- 1: sides and points --------------------------------------------------------------------

func (w *writer) lessonSides() {
	cfg, n := w.cfg, w.names
	r := recorded(cfg, w.b, scenes["points"].seed)
	l, nobody := int(r.end.Landlord), &game.State{Cfg: cfg}
	with := friends(&r.end)
	must(len(with) == cfg.Friends, "all friends")
	var team []string
	badges := map[int]Badge{l: {"庄", "Landlord", "gold"}}
	for _, p := range with {
		team = append(team, n[p])
		badges[p] = Badge{"友", "Friend", "red"}
	}
	others := cfg.Players - 1 - len(with)

	w.part = "The sides"
	w.tell(nobody, "sides", "%s people play. In every round they split into two sides.", capital(number(cfg.Players)))
	w.tell(nobody, "sides", "One of them becomes the landlord. This time it is %s.", n[l]).Badges = map[int]Badge{l: badges[l]}
	w.tell(nobody, "sides", "The landlord gets %s friends, here %s. The other %s are the peasants, and they play against these %s.", number(cfg.Friends), list(team, "and"), number(others), number(1+len(with))).Badges = badges
	w.tell(nobody, "sides", "The catch: at first nobody knows who the friends are, not even %s. It comes out during the round, when they play certain cards.", n[l]).Badges = map[int]Badge{l: badges[l]}

	w.part = "The points"
	all := []int{0, 1, 2, 3}
	of := func(rank int) (cs []int) {
		for _, s := range all {
			cs = append(cs, int(game.MakeCard(s, rank)))
		}
		return
	}
	w.board("points", "Both sides fight over points. Only three kinds of cards are worth any.",
		Row{Name: "5", Cards: of(5), Text: "5 points each"},
		Row{Name: "10", Cards: of(10), Text: "10 points each"},
		Row{Name: "King", Cards: of(13), Text: "10 points each"})

	s := w.at("points")
	for t := s.TrickNo; s.TrickNo == t; {
		w.quiet(s)
	}
	pts, win := int(s.TrickPts), n[s.BestSeat]
	w.asks(s, "trick", -1, "Now everybody has played one card. That is called a trick. How many points are in it?").Middle.Lines = nil
	w.ask(1, fmt.Sprintf("%s: that makes %d. The other cards are worth nothing.", capital(sum(w.laid)), pts), fmt.Sprint(pts-5), fmt.Sprint(pts), fmt.Sprint(pts+10))
	w.add(Step{Seat: int(s.BestSeat), Say: fmt.Sprintf("%s has the best card and gets all %d points, also those that others have played. So it pays to give points to your own side.", win, pts)}, s, "feed").Best = int(s.BestSeat)

	w.part = "Who wins"
	goal := cfg.Rows[3]
	w.laid = nil
	st := w.tell(nobody, "score", "At the end, only the peasants count their points. With %d of the %d they win the round. With less, the landlord's side does.", goal, 100*cfg.Decks)
	st.Badges, st.Middle.Meter = badges, &Meter{"Peasants", goal, 100 * cfg.Decks}
	st = w.asks(nobody, "score", -1, "Say the round is over, and the peasants have %d points. Who has won?", goal-5)
	st.Badges, st.Middle.Meter = badges, &Meter{"Peasants", goal - 5, goal}
	w.ask(1, fmt.Sprintf("The peasants needed %d, so %d isn't enough. Nobody asks how many points the landlord's side has.", goal, goal-5), "The peasants", "The landlord's side", "Nobody")
}

// sum lists the points of a trick: "a king is 10, ...".
func sum(laid []Laid) string {
	var out []string
	for _, l := range laid {
		for _, c := range l.Cards {
			if p := game.Points(game.Card(c)); p > 0 {
				out = append(out, fmt.Sprintf("%d for the %s", p, card(game.Card(c))))
			}
		}
	}
	return list(out, "and")
}

// --- 2: a trick --------------------------------------------------------------------------------

func (w *writer) lessonTrick() {
	s, n := w.at("trick"), w.names
	x, t := s.Ctx, s.TrickNo
	w.next(s)
	w.last().Part = "One card each"
	w.more("Now the others play one card each, clockwise around the table.")

	me, h := int(s.ToAct), &s.Hands[s.ToAct]
	suit := suitName(int(s.Lead.Suit))
	mine, plays := inSuit(h, x, s.Lead.Suit), w.b.Act(s.View(s.ToAct)).Play
	var others game.Play
	for c, k := range h {
		if x.Group[c] != s.Lead.Suit {
			others.Add(game.Card(c), int(k))
		}
	}
	os := inOrder(&others, x)
	must(mine.N > 1 && len(os) > 1, "a choice for the first to follow")
	hi, lo := game.Card(os[0]), game.Card(os[len(os)-1])
	w.asks(s, "follow", me, "%s is next, and here are %s's cards. Which of these may %s play?", n[me], n[me], n[me])
	w.ask(2, fmt.Sprintf("%s was led. Whoever has any %s has to play one, and %s has %s. Which one is up to %s.", suit, suit, n[me], number(int(mine.N)), n[me]), capital(the(hi)), capital(the(lo)), capital(the(plays.C[0])))
	for s.TrickNo == t {
		held := inSuit(&s.Hands[s.ToAct], x, s.Lead.Suit)
		a := w.b.Act(s.View(s.ToAct))
		first := int(s.BestSeat)
		if a.Play == s.Trick[first] { // the same card again
			who, c := int(s.ToAct), a.Play.C[0]
			w.quiet(s)
			w.asks(s, "same", -1, "%s plays %s too. There are three of every card. Which of the two is winning now?", n[who], the(c))
			w.ask(0, fmt.Sprintf("Of equal cards, the first one counts. So the trick still belongs to %s.", n[first]), n[first]+"'s, it was first", n[who]+"'s, it came last", "Neither of them")
			continue
		}
		w.next(s)
		if s.TrickNo == t && held.N == 1 {
			w.more("It is %s's only %s, so there was no choice.", n[w.last().Seat], suit)
		}
	}
	st := w.last()
	st.Part = "Who gets it"
	w.laid = nil
	w.add(Step{Seat: int(s.BestSeat), Say: fmt.Sprintf("So %s begins the next trick, with any card. And what if somebody has no card left of the suit that is led? Then trumps come in, and they get a lesson of their own.", n[s.BestSeat])}, s, "trick")
}

// --- 3: trumps -----------------------------------------------------------------------------------

func (w *writer) lessonTrumps() {
	s, n := w.at("ruff"), w.names
	x, t := s.Ctx, s.TrickNo
	suit, plain := suitName(x.Suit), 0 // plain is some other suit
	if x.Suit == 0 {
		plain = 1
	}
	var own []int
	for r := 14; r > 2; r-- {
		if c := game.MakeCard(x.Suit, r); r != x.Rank {
			own = append(own, int(c))
		}
	}
	marked := ints(x.Cards[game.Trump])
	low := game.Card(own[len(own)-1])
	w.part = "Which cards are trumps"
	w.board("trumps", fmt.Sprintf("In every round, one suit is trump. Say it is %s. Then even the %s beats an %s.", suit, card(low), card(game.MakeCard(plain, 14))),
		Row{Name: suit, Cards: own}).Marked = marked
	of := func(r int) []int {
		cs := []int{int(game.MakeCard(x.Suit, r))}
		for s := range 4 {
			if s != x.Suit {
				cs = append(cs, int(game.MakeCard(s, r)))
			}
		}
		return cs
	}
	level := game.RankName(x.Rank)
	w.board("trumps", fmt.Sprintf("Some cards are trumps in every suit: the jokers, the %ss and the 2s. They are even higher than the %s.", level, card(game.Card(own[0]))),
		Row{Name: "Jokers", Cards: []int{game.BigJoker, game.SmallJoker}, Text: "the big one is the highest card of all"},
		Row{Name: level + "s", Cards: of(x.Rank), Text: fmt.Sprintf("the %s is the highest, the others are equal", card(game.Card(of(x.Rank)[0])))},
		Row{Name: "2s", Cards: of(2), Text: fmt.Sprintf("the same with the %s", card(game.Card(of(2)[0])))},
		Row{Name: suit, Cards: own, Text: fmt.Sprintf("from the ace down to the %s", game.RankName(game.Rank(low)))}).Marked = marked
	w.oddsTrumps(x)
	a, b, c := game.MakeCard(plain, x.Rank), game.Card(own[0]), game.MakeCard(x.Suit, 2)
	must(x.Order[a] > x.Order[c] && x.Order[c] > x.Order[b], "the order of trumps")
	w.board("trumps", "Which of these three is the highest?", Row{Cards: []int{int(c), int(b), int(a)}}).Marked = marked
	w.ask(2, fmt.Sprintf("All %ss come before the 2s, and the 2s before the %s. Only the jokers and the %s beat %s.", level, card(b), card(game.MakeCard(x.Suit, x.Rank)), the(a)), capital(the(c)), capital(the(b)), capital(the(a)))
	k, two, three := game.MakeCard(plain, 13), game.MakeCard(plain, 2), a
	ps := suitName(plain)
	w.board("follow", fmt.Sprintf("Somebody leads %s, and you have these three cards. Which of them may you play?", ps), Row{Cards: []int{int(k), int(two), int(three)}}).Marked = marked
	must(int(x.Group[k]) == plain && x.IsTrump(two) && x.IsTrump(three), "2s are trumps")
	w.ask(1, fmt.Sprintf("The %s and the %s are trumps, so they don't count as %s, whatever is printed on them. And as long as you have a real %s, you have to play it.", card(two), card(three), ps, ps), "Any of the three", "Only "+the(k), "Only "+the(two)+" or "+the(three))

	w.next(s)
	w.last().Part = "Trumping a trick"
	lead := suitName(int(s.Lead.Suit))
	w.more("No other %s is higher.", lead)
	leader, ruffer := int(s.BestSeat), -1
	var same []string // who has simply followed since the last step
	for s.TrickNo == t {
		me := int(s.ToAct)
		h, p := s.Hands[me], w.b.Act(s.View(s.ToAct)).Play
		switch in := suited(&h, x, s.Lead.Suit); {
		case in > 0 && ruffer < 0:
			w.quiet(s)
			if same = append(same, n[me]); suited(&s.Hands[s.ToAct], x, s.Lead.Suit) == 0 {
				w.add(Step{Seat: me, Say: fmt.Sprintf("%s still have %s and follow suit.", list(same, "and"), lead)}, s, "follow")
				w.last().Best = int(s.BestSeat)
			}
		case in > 0:
			w.next(s)
			w.more("%s still has %s, and so can't trump.", n[me], lead)
		case !x.IsTrump(p.C[0]):
			w.next(s)
			w.more("It is a high card, but in the wrong suit, so it can't win.")
		case ruffer < 0:
			w.next(s)
			ruffer = me
		default: // the second trump is higher
			old := s.Trick[ruffer].C[0]
			w.quiet(s)
			must(s.TrickNo > t && int(s.BestSeat) == me, "the last one trumps higher")
			w.asks(s, "ruff", -1, "%s has no %s left either and plays %s. Whose trick is it now?", n[me], lead, the(p.C[0]))
			w.ask(2, fmt.Sprintf("Both trumps beat the %s, and the %s is higher than the %s.", card(s.Trick[leader].C[0]), card(p.C[0]), card(old)), n[leader]+"'s", n[ruffer]+"'s", n[me]+"'s")
			w.takes(&w.before, s)
		}
	}
	w.laid = nil
	w.tell(s, "rank", "One more thing: the %ss are only trumps because %s, the landlord, is at level %s. Every round has its own special number.", level, n[s.Landlord], level)
}

// --- 4: pairs --------------------------------------------------------------------------------------

func (w *writer) lessonPairs() {
	n := w.names
	w.part = "What a pair is"
	w.board("pair", "You can also lead several cards at once, if they belong together. The simplest is a pair.",
		Row{Name: "A pair", Cards: twice(cardsOf(2, 13)), Text: "the same card twice"},
		Row{Name: "Not a pair", Cards: []int{int(game.MakeCard(2, 13)), int(game.MakeCard(0, 13))}, Text: "two different suits"},
		Row{Name: "Three of a kind", Cards: append(twice(cardsOf(1, 8)), cardsOf(1, 8)...), Text: "that is all there are of a card"})

	s := w.at("pair")
	x, t := s.Ctx, s.TrickNo
	w.next(s)
	w.last().Part = "A pair is led"
	g := s.Lead.Suit
	suit, whole := suits(g), false
	for s.TrickNo == t {
		me := int(s.ToAct)
		h := s.Hands[me]
		k := suited(&h, x, g)
		pairs, triples := sets(&h, x, g)
		last := int(s.TrickN) == w.cfg.Players-1
		switch have := inSuit(&h, x, g); {
		case k > 2 && pairs+triples == 0 && !w.met["asked"]:
			w.met["asked"] = true
			w.asks(s, "pair", me, "%s has %s %s, but no pair. What may %s play?", n[me], number(k), suit, n[me])
			w.ask(0, fmt.Sprintf("The suit comes first: it has to be two %s. But any two will do, and they can't win.", suit), "Any two "+suit, "Any two cards", "A pair of another suit")
			w.next(s)
		case k == 2 && pairs == 0:
			w.next(s)
			w.last().Say = fmt.Sprintf("%s has only two %s left, so both have to go.", n[me], suit)
		case k > 3 && pairs == 0 && triples == 1:
			three := game.Card(0)
			for _, c := range x.Cards[g] {
				if h[c] == 3 {
					three = c
				}
			}
			whole = true
			w.asks(s, "pair", me, "%s has %s. Do two of the three %s have to be played now?", n[me], each(&have, x), card(three))
			w.ask(1, fmt.Sprintf("Nobody has to break up three of a kind for a pair. So %s may play two other %s.", n[me], suit), "Yes, there is a pair in them", "No, they may stay together")
			w.next(s)
		case last:
			w.next(s)
		default:
			w.next(s)
		}
	}
	must(whole, "three of a kind that stay together")

	s = w.at("triple")
	x, t, g = s.Ctx, s.TrickNo, 0
	w.next(s)
	w.last().Part = "Three of a kind"
	g = s.Lead.Suit
	suit = suits(g)
	asked := false
	var quietly []string
	for s.TrickNo == t {
		me := int(s.ToAct)
		h, p := s.Hands[me], w.b.Act(s.View(s.ToAct)).Play
		k := suited(&h, x, g)
		pairs, triples := sets(&h, x, g)
		have := inSuit(&h, x, g)
		switch {
		case !asked && k > 3 && pairs == 1 && triples == 0:
			asked = true
			two := game.Card(0)
			for _, c := range x.Cards[g] {
				if h[c] == 2 {
					two = c
				}
			}
			w.asks(s, "triple", me, "Three %s were led, and %s has %s. What does %s have to play?", suit, n[me], each(&have, x), n[me])
			w.ask(1, fmt.Sprintf("%s has no three of a kind, but a pair. That is the closest match, so it has to go in. The third card is up to %s.", n[me], n[me]), "Any three "+suit, fmt.Sprintf("Both %s and one more %s", card(two), suit), "Any three cards")
			w.next(s)
		case game.PlayKey(&p, &s.Lead, x) > s.BestKey:
			if len(quietly) > 0 {
				w.tell(s, "triple", "%s have no three of a kind either. However high their cards are, they can't win.", list(quietly, "and"))
				w.last().Best = int(s.BestSeat)
			}
			w.next(s)
		case asked:
			w.quiet(s)
			quietly = append(quietly, n[me])
		default:
			w.next(s)
		}
	}
}

// --- 5: tractors ------------------------------------------------------------------------------------

func isTractor(x *game.Ctx, cs []int) bool {
	var p game.Play
	for _, c := range cs {
		p.Add(game.Card(c), 1)
	}
	if game.PlaySuit(&p, x) < 0 {
		return false
	}
	l := game.MakeLead(&p, x)
	return !l.IsThrow() && l.G[0].L > 1
}

func (w *writer) lessonTractors() {
	n := w.names
	x := game.GetCtx(w.cfg.StartLevel, 1)
	two, three := twice(cardsOf(2, 7, 6)), twice(cardsOf(3, 11, 10, 9))
	gap, mixed := twice(cardsOf(2, 8, 6)), append(twice(cardsOf(2, 7)), twice(cardsOf(0, 6))...)
	must(isTractor(x, two) && isTractor(x, three) && !isTractor(x, gap) && !isTractor(x, mixed), "what a tractor is")
	w.part = "What a tractor is"
	w.board("tractor", "Pairs that follow each other in one suit make a tractor. All of it can be led at once.",
		Row{Name: "A tractor", Cards: two}, Row{Name: "A longer one", Cards: three},
		Row{Name: "Not a tractor", Cards: gap, Text: "the 7s are missing"},
		Row{Name: "Not a tractor", Cards: mixed, Text: "two different suits"})
	yes, no, nor := twice(cardsOf(0, 12, 11)), twice(cardsOf(0, 13, 11)), append(twice(cardsOf(3, 12)), twice(cardsOf(0, 11))...)
	must(isTractor(x, yes) && !isTractor(x, no) && !isTractor(x, nor), "the answers")
	w.board("tractor", "Which of these is a tractor?", Row{Name: "A", Cards: no}, Row{Name: "B", Cards: nor}, Row{Name: "C", Cards: yes})
	w.ask(2, "Same suit, and no rank between the J and the Q. In A the queens are missing, and B mixes two suits.", "A", "B", "C")

	s := w.at("tractor")
	x, t := s.Ctx, s.TrickNo
	w.next(s)
	w.last().Part = "A tractor is led"
	w.more("Now everybody has to play four cards.")
	g := s.Lead.Suit
	suit := suits(g)
	beaten, asked := false, false
	for s.TrickNo == t {
		me := int(s.ToAct)
		h := s.Hands[me]
		k := suited(&h, x, g)
		pairs, triples := sets(&h, x, g)
		switch have := inSuit(&h, x, g); {
		case !asked && k > 4 && pairs == 1 && triples == 0:
			asked = true
			pair := game.Card(0)
			for _, c := range x.Cards[g] {
				if h[c] == 2 {
					pair = c
				}
			}
			lead := s.Trick[s.Leader]
			w.asks(s, "tractor", me, "%s has %s. What does %s have to play?", n[me], each(&have, x), n[me])
			w.ask(1, fmt.Sprintf("%s has no tractor, but a pair. That is the closest match, so it has to go in, with any two other %s.", n[me], suit), "Any four "+suit, fmt.Sprintf("Both %s and two more %s", card(pair), suit), "Four trumps")
			w.next(s)
			if x.Order[pair] > x.Order[lead.C[lead.N-1]] {
				w.more("The %s are higher than anything %s has led. But only a tractor beats a tractor.", card(pair), n[s.Leader])
			}
		case !beaten:
			w.next(s)
			beaten = s.TrickNo > t || int(s.BestSeat) == me
		default:
			var rest []string
			for s.TrickNo == t {
				rest = append(rest, n[s.ToAct])
				w.quiet(s)
			}
			w.takes(&w.before, s)
			w.last().Say = list(rest, "and") + " can't beat that. " + w.last().Say
		}
	}
	must(beaten && asked, "a higher tractor")

	seven := game.GetCtx(7, 1)
	sixes, jokers := twice(cardsOf(2, 8, 6)), twice([]int{game.BigJoker, game.SmallJoker})
	top := append(twice(cardsOf(0, 2)), twice(cardsOf(1, 14))...)
	must(isTractor(seven, sixes) && isTractor(seven, jokers) && isTractor(seven, top), "tractors with a gap")
	w.laid, w.part = nil, "Two surprises"
	w.board("chain", "What is missing doesn't count as a gap if it is a trump. And trumps can make tractors of their own.",
		Row{Name: "If 7s are special", Cards: sixes, Text: "a tractor, because the 7s are trumps"},
		Row{Name: "If ♥ is trump", Cards: top, Text: "a tractor, because the 2s come right after the A♥"},
		Row{Name: "Always", Cards: jokers, Text: "the highest tractor there is"})
}

// --- 6: throwing ---------------------------------------------------------------------------------------

func (w *writer) lessonThrows() {
	s, n := w.at("throw"), w.names
	x, t := s.Ctx, s.TrickNo
	leader := int(s.ToAct)
	what := w.b.Act(s.View(s.ToAct)).Play
	w.next(s)
	st := w.last()
	g := s.Lead.Suit
	suit := suits(g)
	st.Part = "All at once"
	st.Say = fmt.Sprintf("%s leads %s all at once: a pair and a single card. That is allowed, because nobody can beat either of them.", n[leader], cards(&what, x))
	pair, single := s.Lead.G[0], s.Lead.G[s.Lead.NG-1]
	must(pair.W == 2 && single.W == 1 && s.Lead.N == 3, "a pair and a single card")
	asked := false
	for s.TrickNo == t {
		me := int(s.ToAct)
		h := s.Hands[me]
		k := suited(&h, x, g)
		pairs, triples := sets(&h, x, g)
		have := inSuit(&h, x, g)
		switch {
		case k == 0:
			w.next(s)
			w.last().Say = fmt.Sprintf("%s has no %s left and could trump. But that would take a pair of trumps and a single one, so %s throws away %s.", n[me], suit, n[me], cards(&s.Trick[me], x))
		case !asked && k > 3 && pairs == 1 && triples == 0:
			asked = true
			two := game.Card(0)
			for _, c := range x.Cards[g] {
				if h[c] == 2 {
					two = c
				}
			}
			w.asks(s, "throw", me, "%s has %s. What does %s have to play?", n[me], each(&have, x), n[me])
			w.ask(1, fmt.Sprintf("As always: match what was led as well as you can. There is a pair in it, so %s's pair has to go in as well.", n[me]), "Any three "+suit, fmt.Sprintf("Both %s and one more %s", card(two), suit), "Only one card")
			w.next(s)
		case int(s.TrickN) == w.cfg.Players-1:
			w.next(s)
		default:
			w.quiet(s)
		}
	}
	must(asked, "somebody with a pair")

	s = w.at("fail")
	x, t = s.Ctx, s.TrickNo
	me := int(s.ToAct)
	tried := w.b.Act(s.View(s.ToAct)).Play
	after := *s
	after.Do(&game.Action{Kind: game.PlayCards, Play: tried})
	played := after.Trick[me]
	var kept game.Play
	for _, r := range runs(&tried, x) {
		if r.c != played.C[0] {
			kept.Add(r.c, r.n)
		}
	}
	foe := -1
	for p := range n {
		if p != me && game.CanBeat(&s.Hands[p], x, x.Group[played.C[0]], after.Lead.G[0]) {
			foe = p
		}
	}
	must(played.N == 1 && kept.N == 1 && foe >= 0 && s.Hands[foe][kept.C[0]] > 0, "the same card in another hand")
	low, high := played.C[0], kept.C[0]
	w.laid, w.part = nil, "When it goes wrong"
	st = w.asks(s, "throw", me, "%s wants to lead the %s and the %s together. But %s has an %s as well. Which of %s's two cards can be beaten?", n[me], card(high), card(low), n[foe], card(high), n[me])
	st.Open = []int{me, foe}
	w.ask(0, fmt.Sprintf("An %s beats the %s. It doesn't beat the other %s, because of equal cards the first one counts.", card(high), card(low), card(high)), "Only "+the(low), "Only "+the(high), "Both")
	w.next(s)
	st = w.last()
	st.Part = ""
	st.Say = fmt.Sprintf("One card that can be beaten is enough: only the %s gets played, and the %s goes back into %s's hand.", card(low), card(high), n[me])
	w.oddsThrow(s)
	for s.TrickNo == t {
		if int(s.ToAct) == foe {
			w.next(s)
			break
		}
		w.quiet(s)
	}
	w.rest(s)
	w.more("%s had to guess what the others hold. Good players count the cards that are gone.", n[me])
}

// --- 7: bidding and the kitty -----------------------------------------------------------------------------

func (w *writer) lessonBids() {
	n, level := w.names, game.RankName(w.cfg.StartLevel)
	s := game.NewRound(w.cfg, scenes["bids"].seed, nil, 0, 0)
	w.part = "The bids"
	w.tell(s, "deal", "The cards are dealt one by one. In the first round everybody is at level %s, so a %s is the card to wait for.", level, level).Pile = w.deck(s)
	w.last().Middle = Middle{}
	asked, held := false, false
	for s.Phase == game.Deal {
		me, d := int(s.ToAct), s.Decl
		if a := w.b.Act(s.View(s.ToAct)); a.Kind == game.Pass {
			s.Do(&a)
			if s.Phase == game.Bury {
				w.ladder(level)
				w.settles(s)
			}
			continue
		} else if d.Player >= 0 && int(d.Player) != me && !asked {
			asked = true
			must(d.Count == 1 && a.Count == 2, "a pair against a single card")
			w.laid = []Laid{{Seat: int(d.Player), Cards: []int{int(d.Card)}}}
			st := w.asks(s, "declare", -1, "%s has bid with one %s. What would beat that?", n[d.Player], card(d.Card))
			st.Pile, st.Middle = w.deck(s), Middle{Lines: []string{"Highest bid: " + n[d.Player]}}
			w.ask(2, fmt.Sprintf("It takes more copies, and they must be of another suit. So neither one %s nor two %s would do.", card(a.Card), card(d.Card)), "One "+card(a.Card), "Two "+card(d.Card), "Two "+card(a.Card))
		} else if int(d.Player) == me {
			held = true
		}
		w.next(s)
	}
	must(asked && held, "a bid that is beaten and one that is held")

	l := n[s.Landlord]
	w.next(s) // buries
	pts := s.Buried.Points()
	must(pts > 0, "buried points")
	st := w.asks(s, "last", -1, "There are %d points among the buried cards. Who gets them?", pts)
	st.Pile, st.Middle.Lines, st.Middle.Meter = Pile{N: w.cfg.Kitty, Name: "buried"}, nil, nil
	w.ask(2, "If the peasants win the last trick, they get these points, and at least twice. If the landlord's side wins it, nobody does.", l+", who buried them", "Nobody, they are out of the game", "That depends on the last trick")
	w.oddsBuried(pts, l)
}

// ladder lists all bids, the highest first.
func (w *writer) ladder(level string) {
	many := func(c game.Card, k int) (out []int) {
		for range k {
			out = append(out, int(c))
		}
		return
	}
	r := w.cfg.StartLevel
	c := func(suit int) game.Card { return game.MakeCard(suit, r) }
	w.laid = nil
	w.board("notrump", fmt.Sprintf("Only two equal jokers could still beat three %ss. Then no suit would be trump.", level),
		Row{Name: "Two big jokers", Cards: many(game.BigJoker, 2), Text: "no trump suit"},
		Row{Name: "Two small jokers", Cards: many(game.SmallJoker, 2), Text: "no trump suit"},
		Row{Name: "Three " + level + "s", Cards: many(c(0), 3), Text: suitName(0) + " would be trump"},
		Row{Name: "Two " + level + "s", Cards: many(c(3), 2), Text: suitName(3) + " would be trump"},
		Row{Name: "One " + level, Cards: many(c(1), 1), Text: suitName(1) + " would be trump"})
}

// --- 8: friends ----------------------------------------------------------------------------------------------

func (w *writer) lessonFriends() {
	n, sc := w.names, scenes["friend"]
	s := w.until(sc.seed, func(s *game.State) bool { return s.Phase == game.CallPhase })
	w.next(s)
	w.last().Part = ""
	l := n[s.Landlord]

	// The first call that comes true, and who could have made it so.
	end := recorded(w.cfg, w.b, sc.seed)
	i := slices.IndexFunc(end.after(sc.trick).Slots[:], func(p int8) bool { return p >= 0 })
	who, c := int(end.after(sc.trick).Slots[i]), s.Calls[i].Card
	other := s.Calls[1-i].Card
	var hold []string
	var seats []int
	for p := range n {
		if p != int(s.Landlord) && s.Hands[p][c] > 0 {
			hold, seats = append(hold, n[p]), append(seats, p)
		}
	}
	must(len(hold) == 3 && s.Hands[who][other] > 0, "three who could be the friend")
	w.asks(s, "hidden", -1, "Only we can look into all hands: %s have an %s each. Who will be the friend?", list(hold, "and"), card(c)).Open = seats
	w.ask(1, fmt.Sprintf("%s called the first %s, so only the first one counts. The other two are peasants, unless they play the first %s.", l, card(c), card(other)), "All three of them", "Whoever plays it first", l+" picks one of them")

	s = w.at("friend")
	for t := s.TrickNo; s.TrickNo == t; {
		p := w.b.Act(s.View(s.ToAct)).Play
		me := int(s.ToAct)
		switch late := s.Slots[i] >= 0 && slices.Contains(p.Cards(), c); {
		case s.TrickN == 0:
			must(me == who, "the friend leads")
			w.next(s)
		case late:
			w.next(s)
			w.more("That goes for the call as well, so this one doesn't make %s a friend.", n[me])
			w.shows("hidden")
		case int(s.TrickN) == w.cfg.Players-1:
			w.next(s)
		default:
			w.quiet(s)
		}
	}
	w.laid, w.part = nil, "Some odd cases"
	w.asks(s, "fewer", who, "%s also has %s, the other called card. What if %s is the first to play that, too?", n[who], oneOf(other), n[who])
	w.ask(0, fmt.Sprintf("Both calls are used up then. %s would have to win with one friend, two against five.", l), l+" has only one friend", l+" calls somebody else", "It doesn't count")
	ace := int(c)
	w.board("dead", fmt.Sprintf("The landlord may also call the same card twice, such as two %s. If the third one is in the landlord's own hand, the call is dead: it can't miss.", card(c)),
		Row{Name: "The landlord", Cards: []int{ace}}, Row{Name: "The others", Cards: []int{ace, ace}, Text: "two copies, two friends"})
	w.board("dead", "If the landlord has none, the call is alive: there are more copies than friends, and only the first two count.",
		Row{Name: "The landlord", Text: "none"}, Row{Name: "The others", Cards: []int{ace, ace, ace}, Text: "three copies, two friends"})
	w.board("dead", fmt.Sprintf("%s has one %s and calls the other two, dead. You have one of them. Are you a friend?", l, card(c)),
		Row{Name: l, Cards: []int{ace}}, Row{Name: "You", Cards: []int{ace}}, Row{Name: "Somebody", Cards: []int{ace}})
	w.ask(0, "Both of the other copies count, so nobody can be faster than you. That is the point of a dead call.", "Yes, for sure", "Only if I play it first", "No")
	w.tell(&game.State{Cfg: w.cfg}, "alone", "And with very strong cards, the landlord can do without friends and play against all the others. Winning alone counts double.").Badges = map[int]Badge{int(s.Landlord): {"庄", "Landlord", "gold"}}
}

// --- 9: the score ----------------------------------------------------------------------------------------------

func (w *writer) lessonScore() {
	cfg, n, s := w.cfg, w.names, w.at("end")
	goal, l := cfg.Rows[3], n[s.Landlord]
	have := w.loose(s)
	w.part = "The last trick"
	w.tell(s, "score", "The round is nearly over, everybody has two cards left. The peasants have %d points and need %d.", have, goal)
	win := int(s.ToAct)
	w.next(s)
	w.last().Part = ""
	for s.Phase != game.Done {
		w.quiet(s)
	}
	must(int(s.BestSeat) == win && s.Lead.N == 2, "a pair that wins the last trick")
	w.takes(&w.before, s)
	r := s.Result
	must(r.KittyMult == 4 && r.TrickPoints < goal && r.Points >= goal, "the buried points decide")
	w.laid = nil
	st := w.asks(s, "last", -1, "That makes %d. The buried cards are turned over, with %d points among them. A pair has won the last trick, so they count four times. How many points are that in all?", r.TrickPoints, r.KittyPoints)
	w.faceUp(st, s, r.TrickPoints)
	w.ask(2, fmt.Sprintf("%d + 4 × %d = %d. With a single card they would have counted only twice, and %d points are too few.", r.TrickPoints, r.KittyPoints, r.Points, r.TrickPoints+2*r.KittyPoints), fmt.Sprint(r.TrickPoints+r.KittyPoints), fmt.Sprint(r.TrickPoints+2*r.KittyPoints), fmt.Sprint(r.Points))
	must(r.TrickPoints+2*r.KittyPoints < goal, "twice would be too few")

	w.part = "The levels"
	rows := results(cfg)
	rows[r.Row].Mark = true
	w.board("levels", fmt.Sprintf("Everybody has a level, and what the peasants get decides who goes up. With %d points they have won, but only just.", r.Points), slices.Clone(rows)...)
	rows[r.Row].Mark = false
	w.board("levels", fmt.Sprintf("What if the peasants had got only %d points?", cfg.Rows[2]-20), rows...)
	must(cfg.Rows[2]-20 >= cfg.Rows[1], "the second best result")
	w.ask(1, fmt.Sprintf("Below %d points, %s's side goes up by two levels. With no points at all it would have been three.", cfg.Rows[2], l), "Nobody goes up", l+"'s side goes up by two", "The peasants go up by one")
	stairs := Row{Name: "Levels"}
	for r := cfg.StartLevel; r <= 14; r++ {
		stairs.Cards = append(stairs.Cards, int(game.MakeCard(0, r)))
	}
	var stops []int
	for _, r := range cfg.MustDefend {
		stops = append(stops, int(game.MakeCard(0, r)))
	}
	w.part = "The whole game"
	w.board("defend", "The levels go from 3 up to the ace. Nobody can jump over the 10, the J and the A: everybody stops there, and only goes on by winning on the landlord's side.", stairs).Marked = stops
	from, up := 8, 3
	to := cfg.AdvanceLevel(from, up, true)
	must(to == 10, "the stop at 10")
	w.board("defend", fmt.Sprintf("You are at level %d, and your side goes up by %s. Where do you end up?", from, number(up)), stairs).Marked = stops
	w.ask(1, "You have to stop at 10 first. The rest is lost.", "At level 9", "At level 10", "At level J")
	w.board("jack", fmt.Sprintf("J is a dangerous level. A landlord who loses there falls back to %s, and the friends to half their level.", game.RankName(cfg.StartLevel)), stairs).Marked = cardsOf(0, 11)
	w.board("win", "And that is how the whole game ends: whoever wins a round as the landlord at level A has won it.", stairs).Marked = cardsOf(0, 14)
}

// results lists what the points of the peasants lead to.
func results(c *game.Config) (out []Row) {
	for i, from := range c.Rows {
		name := fmt.Sprintf("%d or more", from)
		if i+1 < len(c.Rows) {
			if name = fmt.Sprintf("%d to %d", from, c.Rows[i+1]-5); c.Rows[i+1]-5 == from {
				name = fmt.Sprint(from)
			}
		}
		text := "the peasants take over, nobody goes up"
		switch {
		case i < 3:
			text = fmt.Sprintf("the landlord's side goes up by %s", number(3-i))
		case i > 3:
			text = fmt.Sprintf("the peasants go up by %s", number(i-3))
		}
		out = append(out, Row{Name: name, Text: text})
	}
	return
}
