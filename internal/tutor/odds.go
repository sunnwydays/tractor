package tutor

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

// ideas are what the asides are about, in the order in which they come up.
func ideas() []Idea {
	return []Idea{
		{"expect", "Expected value", "What something is worth on average, if you could repeat it many times: every outcome times its chance, all added up. Good players compare moves by it, not by how one try went."},
		{"least", "At least one", "The chance of “at least one” is easiest from the other side. Work out the chance of none, and take it away from 100%."},
		{"given", "Conditional probability", "A chance depends on what you know. The chance of A once you have seen B is written P(A | B). Every card you see changes the chances for all the others."},
		{"both", "Multiplying chances", "If several things all have to go right, and one doesn't affect the other, multiply their chances. Many small risks add up: ten times 90% is only 35%."},
		{"bayes", "Bayes’ rule", "How to learn from a clue. Start with what you believed before. Then ask how much more often the clue turns up if you are right than if you are wrong, and shift your belief by that much."},
		{"birthday", "The birthday problem", "Coincidences are more common than they feel, because couples grow much faster than people. Among 23 people there are 253 couples, and more often than not two of them share a birthday."},
		{"even", "Break-even", "Work out the chance at which two choices are worth the same. Then you don't need the exact chance any more, only which side of that line it is on."},
		{"equal", "Equally likely cases", "If all cases are equally likely, the chance is the number of good ones divided by the number of all of them. Always check first that they really are equally likely."},
		{"judge", "Judging a forecast", "One result can't prove a chance right or wrong. A forecast is good if the things it gives 55% happen in about 55 of 100 cases. The same goes for decisions: a good one can turn out badly."},
		{"dominant", "Dominant choices", "In game theory, a choice is dominant if it is at least as good as any other, whatever everybody else does. Look for one first: it saves you all the guessing."},
		{"backward", "Thinking backwards", "Begin at the end, where the best move is easy to see, and work back one step at a time. Game theory calls it backward induction."},
		{"spread", "Average and spread", "An average says little without the spread around it. The standard deviation measures that: often about two thirds of all cases lie within one of it from the average."},
		{"sample", "How many tries", "The error of a share that you count shrinks with the square root of the number of tries: about 100% ÷ √n. For half the error you need four times as many."},
	}
}

// Measured are the numbers from practice rounds that the asides quote.
type Measured struct {
	Rounds          int
	Hist            []float64 // share of rounds by peasant points, in steps of 20
	Mean, SD, Near  float64   // of the points, and the share of rounds within one SD
	Wins            float64   // share of rounds that the peasants win
	Friend, Peasant float64   // how often each gives 10 points to the landlord's first trick
	Hopeful         float64   // share of those peasants who hold a called card, but too late
	Aces            []float64 // how often a lone ace takes its trick after 0, 1, 2... leads of its suit
	Twice, Four     float64   // how often the buried points count twice and four times for the peasants
	Buried          float64   // the chance that an off-suit ace gets buried
	First           float64   // how often a player with two of the three called cards is the first to play one
}

// Measure plays practice rounds for the numbers that the lab's report doesn't have.
func Measure(cfg *game.Config, r *lab.Report) *Measured {
	m := &Measured{Rounds: 20000, Hist: make([]float64, 15)}
	for _, c := range r.Cashing[:3] {
		m.Aces = append(m.Aces, c.Takes)
	}
	for _, h := range r.Tells.Holders {
		if h.Have == 2 && h.Hidden == 1 {
			m.First = h.Fills
		}
	}
	b := bot.NewRules(bot.Default())
	const from = 50_000_000
	var mu sync.Mutex
	points := make([]float64, m.Rounds)
	wins, mult, aces, buried := 0, [5]int{}, 0, 0
	lab.Parallel(context.Background(), m.Rounds, 100, func(lo, hi int) {
		won, by, had, down := 0, [5]int{}, 0, 0
		for i := lo; i < hi; i++ {
			s := game.NewRound(cfg, from+uint64(i), nil, 0, 0)
			res := bot.Finish(s, b)
			points[i] = float64(res.Points)
			if !res.LandlordWon {
				won++
			}
			by[res.KittyMult]++
			for suit := range 4 {
				if suit != s.Ctx.Suit {
					had += cfg.Decks
					down += int(s.Buried[game.MakeCard(suit, 14)])
				}
			}
		}
		mu.Lock()
		wins += won
		for k := range mult {
			mult[k] += by[k]
		}
		aces += had
		buried += down
		mu.Unlock()
	})
	n := float64(m.Rounds)
	sq := 0.0
	for _, p := range points {
		m.Hist[min(int(p)/20, len(m.Hist)-1)] += 1 / n
		m.Mean += p / n
		sq += p * p / n
	}
	m.SD = math.Sqrt(sq - m.Mean*m.Mean)
	for _, p := range points {
		if math.Abs(p-m.Mean) <= m.SD {
			m.Near += 1 / n
		}
	}
	m.Wins = float64(wins) / n
	m.Twice, m.Four = float64(mult[2])/n, float64(mult[4])/n
	m.Buried = float64(buried) / float64(aces)

	// Few rounds begin with a single card of an off suit, so look at more of them.
	var gave, all [2]int
	hopeful := 0
	lab.Parallel(context.Background(), 5*m.Rounds, 100, func(lo, hi int) {
		var g, a [2]int
		hope := 0
		for i := lo; i < hi; i++ {
			s := game.NewRound(cfg, from+uint64(i), nil, 0, 0)
			for s.Phase != game.PlayPhase {
				x := b.Act(s.View(s.ToAct))
				s.Do(&x)
			}
			x := b.Act(s.View(s.ToAct))
			if s.Solo || x.Play.N > 1 || s.Ctx.IsTrump(x.Play.C[0]) {
				continue
			}
			var seen, tens, called uint16
			for s.Do(&x); s.TrickNo == 0; s.Do(&x) {
				x = b.Act(s.View(s.ToAct))
				if s.BestSeat != s.Landlord {
					continue
				}
				seen |= 1 << s.ToAct
				if x.Play.Points() == 10 {
					tens |= 1 << s.ToAct
				}
				for _, c := range s.Calls[:s.NCalls] {
					if s.Hands[s.ToAct][c.Card] > 0 {
						called |= 1 << s.ToAct
					}
				}
			}
			res := bot.Finish(s, b)
			for p := range cfg.Players {
				if seen>>p&1 == 0 {
					continue
				}
				k := 0
				if res.OnTeam(p) {
					k = 1
				} else {
					hope += int(tens & called >> p & 1)
				}
				a[k]++
				g[k] += int(tens >> p & 1)
			}
		}
		mu.Lock()
		for k := range all {
			gave[k] += g[k]
			all[k] += a[k]
		}
		hopeful += hope
		mu.Unlock()
	})
	m.Peasant, m.Friend = float64(gave[0])/float64(all[0]), float64(gave[1])/float64(all[1])
	m.Hopeful = float64(hopeful) / float64(gave[0])
	return m
}

// --- arithmetic ----------------------------------------------------------------------------

// none is the chance that n cards from a deck contain none of the k special ones.
func none(deck, k, n int) float64 {
	p := 1.0
	for i := range n {
		p *= float64(deck-k-i) / float64(deck-i)
	}
	return p
}

func pct(p float64) string {
	if p > 0.985 && p < 0.9995 {
		return fmt.Sprintf("%.1f%%", 100*p)
	}
	return fmt.Sprintf("%.0f%%", 100*p)
}

// chances makes the answers to pick from, the smallest first.
func chances(right float64, others ...float64) (out []string, at int) {
	all := append([]float64{right}, others...)
	slices.Sort(all)
	for i, p := range all {
		out = append(out, pct(p))
		if p == right {
			at = i
		}
	}
	return
}

// --- the asides ------------------------------------------------------------------------------

// aside adds a question to the last step, once per idea.
func (w *writer) aside(idea string, make func(o *Odds)) {
	st := &w.steps[len(w.steps)-1]
	if w.known == nil || w.asked[idea] || st.Odds != nil {
		return
	}
	o := &Odds{Idea: idea}
	if make(o); o.Ask != "" {
		st.Odds, w.asked[idea] = o, true
	}
}

func (w *writer) oddsPoints() {
	w.aside("expect", func(o *Odds) {
		deck, n := w.cfg.Decks*game.NumTypes, w.cfg.Players
		all := 100 * w.cfg.Decks
		each := float64(all) / float64(deck)
		o.Ask = fmt.Sprintf("There are %d points in %d cards. How many are in a trick of %s single cards, on average?", all, deck, number(n))
		o.Picks, o.Right = []string{"About 5", fmt.Sprintf("About %.0f", each*float64(n)), "About 30"}, 1
		o.Work = []string{
			fmt.Sprintf("%d ÷ %d = %.2f points per card.", all, deck, each),
			fmt.Sprintf("%s cards make a trick: %d × %.2f = %.0f points.", capital(number(n)), n, each, each*float64(n)),
			fmt.Sprintf("No trick has exactly %.0f points in it. It is the average over many tricks.", each*float64(n)),
		}
	})
}

func (w *writer) oddsBid(s *game.State) {
	w.aside("least", func(o *Odds) {
		deck, n, k := w.cfg.Decks*game.NumTypes, w.cfg.HandSize(), 4*w.cfg.Decks
		no, r := none(deck, k, n), game.RankName(int(s.Levels[s.ToAct]))
		o.Ask = fmt.Sprintf("There are %s %ss among the %d cards. How likely is it to get at least one of them in %d cards?", number(k), r, deck, n)
		o.Picks, o.Right = chances(1-no, 0.45, 0.65)
		o.Work = []string{
			fmt.Sprintf("Ask the other way round: how likely is no %s at all? For the first card it is %d/%d, for the second %d/%d, and so on.", r, deck-k, deck, deck-k-1, deck-1),
			fmt.Sprintf("All %d of them multiplied: %s.", n, pct(no)),
			fmt.Sprintf("So at least one %s: 100%% − %s = %s.", r, pct(no), pct(1-no)),
		}
	})
}

func (w *writer) oddsHidden(s *game.State) {
	w.aside("given", func(o *Odds) {
		c, d := card(s.Calls[0].Card), w.cfg.Decks
		deck, n := d*game.NumTypes, w.cfg.HandSize()
		before, after := 1-none(deck, d, n), 1-none(deck-n, d-1, n)
		o.Ask = fmt.Sprintf("There are %s %s. Before you look at your cards, the player next to you has one with a chance of %s. Then you find one in your own hand. What is their chance now?", number(d), c, pct(before))
		o.Picks, o.Right = []string{"Lower", "The same", "Higher"}, 0
		o.Work = []string{
			fmt.Sprintf("You can't see %d cards, and only %s of them are %s now.", deck-n, number(d-1), c),
			fmt.Sprintf("The chance that none of these is among their %d cards is %s. So they have one with %s instead of %s.", n, pct(1-after), pct(after), pct(before)),
			"The cards are the same as before. What you know has changed.",
		}
	})
}

// oddsPlay looks for something to ask about a play.
func (w *writer) oddsPlay(t *thought, p *game.Play) {
	s, x, l := t.s, t.x, &t.s.Lead
	left := w.cfg.Players - int(s.TrickN) - 1
	c := t.c
	lead := s.TrickN == 0

	if g := x.Group[p.C[0]]; lead && s.TrickNo == 0 && p.N == 1 && g != game.Trump && game.Rank(p.C[0]) == 14 {
		w.aside("both", func(o *Odds) {
			un, others := t.v.Unseen(), w.cfg.Players-1
			k, deck := 0, un.Count()
			for _, c := range x.Cards[g] {
				k += int(un[c])
			}
			one := 1 - none(deck, k, w.cfg.HandSize())
			all, exact, ways := math.Pow(one, float64(others)), 0.0, 1.0
			for j := range others + 1 { // j of them have none
				exact += ways * none(deck, k, j*w.cfg.HandSize())
				ways *= -float64(others-j) / float64(j+1)
			}
			suit := suitName(int(g))
			o.Ask = fmt.Sprintf("Only somebody without any %s can trump this ace. Each of the others has some %s with a chance of %s. How likely is it that all %s do?", suit, suit, pct(one), number(others))
			o.Picks, o.Right = []string{pct(0.75), pct(all), pct(one)}, 1
			o.Work = []string{
				fmt.Sprintf("All %s have to have some, so multiply: %.3f × %.3f and so on, %s times, is %s.", number(others), one, one, number(others), pct(all)),
				fmt.Sprintf("That isn't quite exact, because the hands come from one deck and do affect each other. But it is close: %.2f%% instead of %.2f%%.", 100*all, 100*exact),
				fmt.Sprintf("In practice rounds, such an ace takes its trick %.0f%% of the time. When the suit is led for the second time it is only %.0f%%, and %.0f%% for the third. By then too many have run out.", 100*w.known.Aces[0], 100*w.known.Aces[1], 100*w.known.Aces[2]),
			}
		})
	}
	if lead {
		if n := w.reveals(t, p); n > 0 {
			w.aside("equal", func(o *Odds) { w.oddsRace(o, t, p.C[0], n) })
		}
		return
	}
	if s.TrickNo == 0 && l.N == 1 && l.Suit != game.Trump && s.BestSeat == s.Landlord && p.Points() == 10 {
		w.aside("bayes", func(o *Odds) { w.oddsClue(o, t) })
	}
	if n := t.count(l.Suit); l.G[0].W == 2 && l.G[0].L == 1 && n >= 5 && !slices.ContainsFunc(x.Cards[l.Suit], func(c game.Card) bool { return t.h[c] > 1 }) {
		w.aside("birthday", func(o *Odds) {
			d := w.cfg.Decks
			deck, no := d*len(x.Cards[l.Suit]), 1.0
			var first []string
			for i := 1; i < n; i++ {
				no *= float64(deck-d*i) / float64(deck-i)
				if i < 4 {
					first = append(first, fmt.Sprintf("%d/%d", deck-d*i, deck-i))
				}
			}
			what := suits(l.Suit)
			o.Ask = fmt.Sprintf("%s holds %s %s, all different. How often do %s random %s have at least one pair among them?", t.name, number(n), what, number(n), what)
			o.Picks, o.Right = chances(1-no, (1-no)/4, (1-no)/1.8)
			o.Work = []string{
				fmt.Sprintf("%s cards make %d × %d ÷ 2 = %d couples, and each of them could be a pair.", capital(number(n)), n, n-1, n*(n-1)/2),
				fmt.Sprintf("Chance of no pair: the second card has to differ from the first, the third from both, and so on: %s and so on make %s.", strings.Join(first, " × "), pct(no)),
				fmt.Sprintf("So at least one pair: %s.", pct(1-no)),
			}
		})
	}
	if c == nil {
		return
	}
	holder, side := w.names[s.BestSeat], t.m.Side[s.BestSeat]
	if t.takes(c) {
		w.oddsEnd(t, p)
		return
	}
	rich := t.best(func(o *bot.Weighed) bool { return !t.takes(o) && o.Play.Points() == p.Points()+10 })
	if rich != nil && c.Win > 0.4 && c.Win < 0.5 && side > 0.35 && side < 0.65 {
		w.aside("even", func(o *Odds) {
			more := diff(&rich.Play, p)
			o.Ask = fmt.Sprintf("%s is winning. %s could add %s, 10 points, but may be giving them to the wrong side. From what chance on would that pay?", holder, t.name, cards(&more, x))
			o.Picks, o.Right = []string{"From 25%", "From 50%", "From 90%"}, 1
			o.Work = []string{
				"Points in hand aren't safe either. Sooner or later they fall into a trick, and either side may win it. So 10 points in hand are worth about 5.",
				"In this trick they are worth 10 times the chance that the right side wins. That is more than 5 from 50% on.",
				fmt.Sprintf("%s puts the chance at %s. So they stay in hand, but only just.", t.name, pct(c.Win)),
			}
		})
	}
	poor := t.best(func(o *bot.Weighed) bool { return !t.takes(o) && o.Play.Points() < p.Points() })
	if left == 0 && side > 0.97 && p.N == 1 && poor != nil && x.Group[poor.Play.C[0]] == x.Group[p.C[0]] && x.Order[poor.Play.C[0]] > x.Order[p.C[0]] {
		w.aside("dominant", func(o *Odds) {
			a, b := cards(p, x), cards(&poor.Play, x)
			o.Ask = fmt.Sprintf("%s has this trick for sure, and %s plays last. What does %s need to know about the other hands to choose between %s and %s?", holder, t.name, t.name, a, b)
			o.Picks, o.Right = []string{"Who has the last jokers", "Who has the last trumps", "Nothing"}, 2
			o.Work = []string{
				fmt.Sprintf("Playing %s: its %d points are safe, and the stronger %s stays in hand.", a, p.Points(), card(poor.Play.C[0])),
				fmt.Sprintf("Playing %s: the points are still at risk, and the weaker card stays.", b),
				fmt.Sprintf("So %s is at least as good, whatever the others hold.", a),
			}
		})
	}
}

// reveals counts the copies of a called card that a player comes out with while
// somebody else has one as well.
func (w *writer) reveals(t *thought, p *game.Play) int {
	un := t.v.Unseen()
	for i, c := range t.s.Calls[:t.s.NCalls] {
		if t.s.Slots[i] < 0 && c.Ordinal == 1 && slices.Contains(p.Cards(), c.Card) && un[c.Card] == 1 && t.h[c.Card] == 2 {
			return 2
		}
	}
	return 0
}

func (w *writer) oddsRace(o *Odds, t *thought, c game.Card, n int) {
	d := w.cfg.Decks
	o.Ask = fmt.Sprintf("%s held %s of the %s %s, and somebody else the other one. If each of them is equally likely to be played first, how likely was it to be one of %s's?", t.name, number(n), number(d), card(c), t.name)
	o.Picks, o.Right = chances(float64(n)/float64(d), 0.33, 0.5)
	o.Work = []string{
		fmt.Sprintf("Any of the %s could have been the first, and %s of them were %s's: %d ÷ %d = %s.", number(d), number(n), t.name, n, d, pct(float64(n)/float64(d))),
		fmt.Sprintf("In practice rounds it is %.0f%%, so counting cases works here.", 100*w.known.First),
		"It is a race. Keeping the card hides you, but every trick you wait, somebody else may be faster.",
	}
}

func (w *writer) oddsClue(o *Odds, t *thought) {
	f, p, rest := w.cfg.Friends, w.known.Peasant, w.cfg.Players-1
	prior := float64(f) / float64(rest)
	a, b := prior*w.known.Friend, (1-prior)*p
	post := a / (a + b)
	many := 10 * rest // players in the same spot, to count with
	friends := 10 * f
	yes, no := math.Round(float64(friends)*w.known.Friend), math.Round(float64(many-friends)*p)
	w.suspect, w.suspicion = t.me, post
	l := w.names[t.s.Landlord]
	o.Ask = fmt.Sprintf("%s of the %s others are friends, so each of them started with %s. Now %s has given %s's trick 10 points. How likely is %s a friend?", capital(number(f)), number(rest), pct(prior), t.name, l, t.name)
	o.Picks, o.Right = []string{"Still " + pct(prior), "About " + pct(post), "Nearly certain"}, 1
	o.Work = []string{
		fmt.Sprintf("In practice rounds, friends give the landlord's first trick 10 points in %.0f%% of cases, and peasants in %.0f%%. Nearly all of those peasants (%.0f%%) hold a called card too and hope to be friends, but somebody else is faster.", 100*w.known.Friend, 100*p, 100*w.known.Hopeful),
		fmt.Sprintf("Picture %d players in this spot: %d friends and %d peasants. About %.0f of the friends give 10 points, and %.0f of the peasants.", many, friends, many-friends, yes, no),
		fmt.Sprintf("That makes %.0f players, and %.0f of them are friends: about %s.", yes+no, yes, pct(post)),
	}
}

// oddsSettled comes back to that suspicion when all friends are known.
func (w *writer) oddsSettled(s *game.State) {
	if w.suspicion == 0 || s.Slots[s.NCalls-1] < 0 || slices.Contains(s.Slots[:s.NCalls], -1) {
		return
	}
	w.aside("judge", func(o *Odds) {
		who, said := w.names[w.suspect], pct(w.suspicion)
		is, other := "isn't one", "peasants"
		rest := 1 - w.suspicion
		if s.Friends>>w.suspect&1 == 1 {
			is, other, rest = "is one", "friends", w.suspicion
		}
		o.Ask = fmt.Sprintf("After the first trick, %s looked like a friend with a chance of %s. Now all friends are known, and %s %s. Was the %s wrong?", who, said, who, is, said)
		o.Picks, o.Right = []string{"Yes", "No", "One case can't tell"}, 2
		o.Work = []string{
			fmt.Sprintf("%s also means that %.0f of 100 such players are %s. %s is one of those.", said, 100*rest, other, who),
			fmt.Sprintf("To check the number, look at many players who did the same, and count how many of them are friends. It should be about %s of them.", said),
		}
	})
}

// oddsEnd asks about the order of the last two cards.
func (w *writer) oddsEnd(t *thought, p *game.Play) {
	s := t.s
	if s.HandN[t.me] != 2 || p.N != 1 || t.c.Stands < 0.999 || len(t.m.Plays) != 2 {
		return
	}
	other := t.m.Plays[1].Play
	if other.N != 1 || t.takesLast(&other) {
		return
	}
	// How the round would have ended with the two cards the other way round.
	end := func(play game.Play) *game.Result {
		c := *s
		a := game.Action{Kind: game.PlayCards, Play: play}
		c.Do(&a)
		return bot.Finish(&c, w.b)
	}
	real, turned := end(*p), end(other)
	worse := real.Points - turned.Points
	if !real.OnTeam(t.me) {
		worse = -worse
	}
	if worse <= 0 {
		return
	}
	w.aside("backward", func(o *Odds) {
		a, b := cards(p, t.x), cards(&other, t.x)
		o.Ask = fmt.Sprintf("%s has two cards left, %s and %s. Which one is better kept for the last trick?", t.name, a, b)
		o.Picks, o.Right = []string{capital(a), capital(b), "It makes no difference"}, 0
		o.Work = []string{
			fmt.Sprintf("Begin at the end. The last trick also decides about the buried points, so it is the one to be sure of, and only %s is sure.", a),
			fmt.Sprintf("Then go back one step: this trick has to make do with %s.", b),
			fmt.Sprintf("%s did it the other way round. These bots look at one trick at a time. With %s first, the peasants would have ended with %d points instead of %d.", t.name, b, turned.Points, real.Points),
		}
	})
}

// takesLast reports whether a card is sure to win any trick as well.
func (t *thought) takesLast(p *game.Play) bool {
	return t.x.IsTrump(p.C[0]) && int(t.x.Order[p.C[0]]) == t.x.NLev[game.Trump]-1
}

func (w *writer) oddsScore(r *game.Result) {
	w.aside("spread", func(o *Odds) {
		m, goal := w.known, w.cfg.Rows[3]
		o.Ask = fmt.Sprintf("The peasants need %d points. In how many of 100 rounds do they get them?", goal)
		o.Picks, o.Right = []string{"About 25", fmt.Sprintf("About %.0f", 100*m.Wins), "About 60"}, 1
		where := "close to the average, so nothing unusual"
		if d := math.Abs(float64(r.Points) - m.Mean); d > 2*m.SD {
			where = "far from the average, which is rare"
		} else if d > m.SD {
			where = "well off the average, though that happens all the time"
		}
		o.Work = []string{
			fmt.Sprintf("The chart shows %s practice rounds. The peasants had %.0f points on average, with a standard deviation of %.0f.", thousands(m.Rounds), m.Mean, m.SD),
			fmt.Sprintf("%s of the rounds lie within one standard deviation, from %.0f to %.0f points.", pct(m.Near), m.Mean-m.SD, m.Mean+m.SD),
			fmt.Sprintf("This round ended with %d: %s.", r.Points, where),
		}
		o.Chart = &Chart{Name: "How many points the peasants get, in practice rounds", At: float64(r.Points) / 20, Mark: "this round"}
		for i, x := range m.Hist {
			name := ""
			if i%2 == 0 {
				name = fmt.Sprint(20 * i)
			}
			o.Chart.Cols = append(o.Chart.Cols, Col{Name: name, Label: fmt.Sprintf("%d to %d points", 20*i, 20*i+15), Share: x})
		}
	})
}

func (w *writer) oddsLevels(r *game.Result) {
	w.aside("sample", func(o *Odds) {
		side, m := "The landlord's side", w.known
		if !r.LandlordWon {
			side = "The peasants"
		}
		off := func(n int) float64 { return 100 / math.Sqrt(float64(n)) }
		o.Ask = fmt.Sprintf("%s won this one round. How many rounds would you have to watch to know how often they win, give or take 5 in 100?", side)
		o.Picks, o.Right = []string{"About 20", "About 100", "About 400"}, 2
		o.Work = []string{
			fmt.Sprintf("The error is about 100 ÷ √n. With 20 rounds that is ±%.0f, with 100 rounds ±%.0f, with 400 rounds ±%.0f.", off(20), off(100), off(400)),
			fmt.Sprintf("One round tells you almost nothing. The numbers in these asides come from %s rounds and more, and even they are only good to about ±%.1f.", thousands(m.Rounds), off(m.Rounds)),
		}
	})
}

// --- for the short lessons ---------------------------------------------------------------------

func (w *writer) oddsTrumps(x *game.Ctx) {
	w.aside("equal", func(o *Odds) {
		all, k, d, n := w.cfg.Decks*game.NumTypes, len(x.Cards[game.Trump]), w.cfg.Decks, w.cfg.HandSize()
		p := float64(k*d) / float64(all)
		own := k - 10 // without the jokers and the two special ranks
		o.Ask = fmt.Sprintf("You are dealt a card. How likely is it to be a trump, if %s is the trump suit?", suitName(x.Suit))
		o.Picks, o.Right = chances(p, 0.25, 0.55)
		o.Work = []string{
			fmt.Sprintf("Count them: two kinds of jokers, four %ss, four 2s and %s %s. That makes %d kinds of cards.", game.RankName(x.Rank), number(own), suitName(x.Suit), k),
			fmt.Sprintf("Each of them exists %s times: %d trumps among %d cards, or %s.", number(d), k*d, all, pct(p)),
			fmt.Sprintf("In a hand of %d cards, that makes about %.0f trumps on average.", n, p*float64(n)),
		}
	})
}

// oddsThrow asks where a card is that made a throw fail.
func (w *writer) oddsThrow(s *game.State) {
	me := int(s.Leader)
	if s.TrickN != 1 || s.Attempted.N != 2 {
		return
	}
	high := s.Attempted.C[0]
	if s.Ctx.Order[s.Attempted.C[1]] > s.Ctx.Order[high] {
		high = s.Attempted.C[1]
	}
	un := s.View(s.Leader).Unseen()
	if un[high] != 1 || me == int(s.Landlord) {
		return
	}
	w.aside("equal", func(o *Odds) {
		held := 0
		for p := range w.cfg.Players {
			if p != me {
				held += int(s.HandN[p])
			}
		}
		all := held + w.cfg.Kitty
		p := float64(w.cfg.Kitty) / float64(all)
		o.Ask = fmt.Sprintf("%s hadn't seen one of the %s. It was among the %d cards of the others or the %s buried ones. If all of these are equally likely, what is the chance that nobody has it?", w.names[me], card(high), held, number(w.cfg.Kitty))
		o.Picks, o.Right = chances(p, 0.08, 0.5)
		o.Work = []string{
			fmt.Sprintf("%d cards were hidden from %s, and %d of them were buried: %d ÷ %d = %s.", all, w.names[me], w.cfg.Kitty, w.cfg.Kitty, all, pct(p)),
			fmt.Sprintf("But they aren't equally likely. Landlords choose what they bury. In practice rounds, only %.1f%% of these aces end up there. Of cards picked at random it would be %.1f%%.", 100*w.known.Buried, 100*float64(w.cfg.Kitty)/float64(w.cfg.Decks*game.NumTypes)),
			"So somebody almost certainly had it. A number is only as good as what it takes for granted.",
		}
	})
}

// oddsBuried works out what buried points cost on average.
func (w *writer) oddsBuried(pts int, landlord string) {
	w.aside("expect", func(o *Odds) {
		m := w.known
		cost := float64(pts) * (2*m.Twice + 4*m.Four)
		o.Ask = fmt.Sprintf("%s has buried %d points. How many do the peasants get for them, on average?", landlord, pts)
		o.Picks, o.Right = []string{fmt.Sprintf("About %.0f", cost/3), fmt.Sprintf("About %.0f", cost), fmt.Sprintf("About %.0f", 2.2*cost)}, 1
		o.Work = []string{
			fmt.Sprintf("In practice rounds, the points count twice in %.1f%% of cases, four times in %.1f%%, and not at all in the other %.1f%%.", 100*m.Twice, 100*m.Four, 100*(1-m.Twice-m.Four)),
			fmt.Sprintf("Every outcome times its chance: %d × %.3f + %d × %.3f = %.1f points.", 2*pts, m.Twice, 4*pts, m.Four, cost),
			"In tricks these points aren't safe either. So burying them is only a mistake if they would have been safer there.",
		}
	})
}

func thousands(n int) string { return fmt.Sprintf("%d,%03d", n/1000, n%1000) }
