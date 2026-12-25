package tutor

import (
	"fmt"
	"slices"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// claim ties a sentence to the part of the bot's score that it speaks of. That
// part has to favour the move: by itself, or over another play.
type claim struct {
	part bot.Part
	over *game.Play
}

// thought is a play decision being put into words. All of it comes from what the
// bot weighed and from what its seat could see.
type thought struct {
	*writer
	s    *game.State // before the move
	v    game.View
	x    *game.Ctx
	h    *game.Hand
	me   int
	name string
	m    bot.Mind
	c    *bot.Weighed // the play, nil when there was nothing to weigh
	why  Why
}

// think finds the reasons for a play.
func (w *writer) think(s *game.State, p *game.Play) *thought {
	me := int(s.ToAct)
	t := &thought{writer: w, s: s, v: s.View(s.ToAct), x: s.Ctx, h: &s.Hands[me], me: me, name: w.names[me]}
	t.m = w.b.Explain(t.v)
	if len(t.m.Plays) > 0 {
		t.c = &t.m.Plays[0]
	}
	switch {
	case t.forced(p):
	case s.TrickN == 0:
		t.lead()
	default:
		t.follow()
	}
	if len(t.why.Because) == 0 {
		t.plainly()
	}
	t.why.Knew = []string{t.role()}
	return t
}

// say adds a reason, unless the score doesn't bear out what it rests on.
func (t *thought) say(text string, cs ...claim) bool {
	for _, c := range cs {
		if !t.holds(c) {
			return false
		}
	}
	t.why.Because = append(t.why.Because, capital(text))
	t.why.claims = append(t.why.claims, cs...)
	return true
}

func (t *thought) holds(c claim) bool {
	other := 0.0
	if c.over != nil {
		i := slices.IndexFunc(t.m.Plays, func(o bot.Weighed) bool { return o.Play == *c.over })
		other = t.m.Plays[i].Parts[c.part]
	}
	return t.c.Parts[c.part] > other+1e-9
}

// plainly gives the biggest advantage over the runner-up, for plays that nothing
// more telling can be said about.
func (t *thought) plainly() {
	p := &t.c.Play
	if len(t.m.Plays) < 2 {
		t.say(fmt.Sprintf("%s has nothing else to choose from.", t.name))
		return
	}
	o := &t.m.Plays[1]
	most, by := t.edge(o)
	it := map[bool]string{true: "this card", false: "these cards"}[p.N == 1]
	text := ""
	switch most {
	case bot.PartTrick:
		text = fmt.Sprintf("On average, this brings %s's side the most points from the trick.", t.name)
	case bot.PartHand:
		text = fmt.Sprintf("%s can spare %s most easily.", t.name, it)
	case bot.PartPair:
		text = "This keeps the pairs together."
	case bot.PartLead:
		text = fmt.Sprintf("This gives %s the best chance to lead the next trick.", t.name)
	case bot.PartShow:
		t.shows(p)
		return
	case bot.PartVoid:
		text = fmt.Sprintf("This brings %s closer to having none of a suit, and then %s can trump it.", t.name, t.name)
	case bot.PartTrumps:
		text = "It is about the trumps. In practice rounds, leading them like this did better."
	case bot.PartLong:
		text = fmt.Sprintf("%s has the most cards of this suit.", t.name)
	case bot.PartMany:
		text = "The more cards go at once, the harder they are to beat."
	case bot.PartFish:
		text = "It is the suit of the called cards, so a friend may come out."
	default:
		text = "It hardly makes a difference here."
	}
	if by < 1e-6 {
		text = "It makes no difference here."
	}
	t.say(text)
	t.instead(o)
}

// edge is the part of the score that speaks most for the play against another one.
func (t *thought) edge(o *bot.Weighed) (most bot.Part, by float64) {
	most = bot.NumParts
	for k := range t.c.Parts {
		if d := t.c.Parts[k] - o.Parts[k]; d > by+1e-9 {
			most, by = bot.Part(k), d
		}
	}
	return
}

// --- no choice ---------------------------------------------------------------------------

// forced explains a move that the rules or the last cards leave no choice about.
func (t *thought) forced(p *game.Play) bool {
	n, all := int(p.N), int(t.s.HandN[t.me])
	l := &t.s.Lead
	switch {
	case all == n && n == 1:
		t.say(fmt.Sprintf("It is %s's last card.", t.name))
		return true
	case all == n:
		t.say(fmt.Sprintf("These are %s's last cards.", t.name))
		return true
	case t.s.TrickN == 0 || choices(t.s) > 1:
		return false
	}
	held := t.count(l.Suit)
	switch {
	case held == n && n == 1:
		t.say(fmt.Sprintf("%s is the only %s that %s has, and everybody has to follow suit.", cards(p, t.x), suitName(int(l.Suit)), t.name))
	case held == n:
		t.say(fmt.Sprintf("These are the only %s that %s has, and everybody has to follow suit.", suits(l.Suit), t.name))
	case n == 1:
		t.say(fmt.Sprintf("%s has nothing but the %s in %s, and everybody has to follow suit.", t.name, card(p.C[0]), suits(l.Suit)))
	case n == 2:
		t.say(fmt.Sprintf("It is %s's only pair of %s, and whoever has a pair has to play it.", t.name, suits(l.Suit)))
	default:
		t.say(fmt.Sprintf("%s has to match what was led as well as possible, and this is the only way.", t.name))
	}
	t.empties(p)
	return true
}

func (t *thought) count(g uint8) (n int) {
	for _, c := range t.x.Cards[g] {
		n += int(t.h[c])
	}
	return
}

// choices counts the legal answers of the seat to act, up to two.
func choices(s *game.State) (found int) {
	h, l := &s.Hands[s.ToAct], &s.Lead
	held := 0
	for _, c := range s.Ctx.Cards[l.Suit] {
		held += int(h[c])
	}
	var pool []game.Card
	var fixed game.Play
	for c, k := range h {
		switch in := s.Ctx.Group[c] == l.Suit; {
		case k == 0:
		case in && held <= int(l.N):
			fixed.Add(game.Card(c), int(k))
		case in || held < int(l.N):
			pool = append(pool, game.Card(c))
		}
	}
	var try func(i int, p game.Play)
	try = func(i int, p game.Play) {
		switch {
		case found > 1:
		case p.N == l.N:
			if game.LegalFollow(&p, h, l, s.Ctx, s.Cfg.SplitTriple) {
				found++
			}
		case i < len(pool):
			for k := min(int(l.N-p.N), int(h[pool[i]])); k >= 0; k-- {
				q := p
				q.Add(pool[i], k)
				try(i+1, q)
			}
		}
	}
	try(0, fixed)
	return
}

// empties adds that a play leaves the player without a suit, able to trump it.
func (t *thought) empties(p *game.Play) {
	var left [5]int
	for g := range left {
		left[g] = t.count(uint8(g))
	}
	var gone []string
	for _, c := range p.Cards() {
		g := t.x.Group[c]
		if left[g]--; left[g] == 0 && g != game.Trump {
			gone = append(gone, suitName(int(g)))
		}
	}
	if len(gone) == 0 || left[game.Trump] == 0 {
		return
	}
	var cs []claim
	if t.c != nil && t.c.Parts[bot.PartVoid] > 0 {
		cs = append(cs, claim{part: bot.PartVoid})
	}
	t.say(fmt.Sprintf("Now %s has no %s left, and can trump the next time somebody leads it.", t.name, list(gone, "or")), cs...)
}

// --- following ------------------------------------------------------------------------------

func (t *thought) takes(o *bot.Weighed) bool {
	return game.PlayKey(&o.Play, &t.s.Lead, t.x) > t.s.BestKey
}

// best is the highest rated option that fits, apart from the play itself.
func (t *thought) best(fits func(o *bot.Weighed) bool) *bot.Weighed {
	for i := range t.m.Plays[1:] {
		if o := &t.m.Plays[i+1]; fits(o) {
			return o
		}
	}
	return nil
}

// over is a claim that a part speaks for the play against another option, or by
// itself when there is none.
func over(part bot.Part, o *bot.Weighed) claim {
	if o == nil {
		return claim{part: part}
	}
	return claim{part, &o.Play}
}

func (t *thought) follow() {
	c, holder := t.c, int(t.s.BestSeat)
	pts, left := c.Play.Points(), t.s.Cfg.Players-int(t.s.TrickN)-1
	h, side := t.names[holder], t.m.Side[holder]
	rich := t.best(func(o *bot.Weighed) bool { return !t.takes(o) && o.Play.Points() > pts })
	poor := t.best(func(o *bot.Weighed) bool { return !t.takes(o) && o.Play.Points() < pts })
	take := t.best(t.takes)
	if t.takes(c) {
		t.take(side > 0.5, left)
		return
	}
	switch {
	case pts > 0 && c.Win >= 0.5:
		gives := fmt.Sprintf("puts %d points in it", pts)
		switch {
		case holder != int(t.s.Landlord) && side < 0.65:
			t.say(fmt.Sprintf("The trick is going to %s, and %s. That is good enough for %s to take the chance and add %d points.", h, t.about(holder), t.name, pts), over(bot.PartTrick, poor))
		case left == 0 || c.Win > 0.97:
			t.say(fmt.Sprintf("The trick is as good as %s's, and %s. So %s %s.", h, t.about(holder), t.name, gives), over(bot.PartTrick, poor))
		default:
			t.say(fmt.Sprintf("%s will probably win this trick, and %s. So %s %s.", h, t.about(holder), t.name, gives), over(bot.PartTrick, poor))
		}
		t.empties(&c.Play)
		t.instead(poor)
	case rich != nil && c.Win >= 0.5:
		t.say(fmt.Sprintf("The trick is going to %s, and %s. Points would be welcome, but %s has none that are better given away.", h, t.about(holder), t.name))
		t.empties(&c.Play)
		t.instead(rich)
	case rich != nil:
		gives := "gives no points away"
		if pts > 0 {
			gives = "gives as few points as possible"
		}
		switch {
		case side < 0.03:
			t.say(fmt.Sprintf("The trick is going to %s, and %s. So %s %s.", h, t.about(holder), t.name, gives), over(bot.PartHand, rich))
		case side < 0.65:
			t.say(fmt.Sprintf("The trick is going to %s, and %s. That is too risky, so %s %s.", h, t.about(holder), t.name, gives), over(bot.PartHand, rich))
		default:
			t.say(fmt.Sprintf("%s, but others still have to play and could win the trick. So %s %s.", t.about(holder), t.name, gives), over(bot.PartHand, rich))
		}
		t.keepsPair()
		t.empties(&c.Play)
		t.instead(rich)
	case take != nil && take.Play.N == c.Play.N:
		what := cards(&take.Play, t.x)
		switch {
		case side > 0.9:
			t.say(fmt.Sprintf("%s is winning already, and %s. There is no need to take the trick.", h, t.about(holder)))
		case take.Stands < 0.5:
			t.say(fmt.Sprintf("%s could take the trick with %s, but somebody would probably beat that.", t.name, what))
		default:
			t.say(fmt.Sprintf("%s could take the trick with %s, but would rather keep %s for later.", t.name, what, itThem(&take.Play)))
		}
		if pts > 0 {
			t.costs()
		}
		t.keepsPair()
		t.empties(&c.Play)
		t.instead(take)
	default:
		t.cheapest()
		t.keepsPair()
		t.empties(&c.Play)
	}
}

// costs explains points in a trick that the player could have taken but didn't:
// there may be nothing cheaper to leave it with.
func (t *thought) costs() {
	c, others := t.c.Play.C[0], 0
	if t.c.Play.N > 1 {
		return
	}
	for _, k := range may(t.s) {
		var p game.Play
		p.Add(game.Card(k), 1)
		switch {
		case p.C[0] == c || game.PlayKey(&p, &t.s.Lead, t.x) > t.s.BestKey:
		case p.Points() == 0:
			return
		default:
			others++
		}
	}
	if others > 0 {
		t.say(fmt.Sprintf("Apart from that, %s may only play cards with points.", t.name))
	} else {
		t.say(fmt.Sprintf("The %s is the only card that %s may play without taking it.", card(c), t.name))
	}
}

// take explains a play that wins the trick so far.
func (t *thought) take(mate bool, left int) {
	c, holder := t.c, int(t.s.BestSeat)
	duck := t.best(func(o *bot.Weighed) bool { return !t.takes(o) })
	pot := ""
	if n := int(t.s.TrickPts) + c.Play.Points(); n > 0 {
		pot = fmt.Sprintf(", with the %d points in it", n)
	}
	if mate {
		t.say(fmt.Sprintf("%s, but somebody could still take the trick away. This makes it safer.", t.about(holder)), over(bot.PartTrick, duck))
	} else {
		t.say(fmt.Sprintf("%s. So %s takes the trick away%s.", t.about(holder), t.name, pot), over(bot.PartTrick, duck))
	}
	if left == 0 {
		t.say("Nobody is left to beat it.")
	} else if c.Stands > 0.99 {
		t.say("Nobody can beat that.")
	}
	up := t.best(func(o *bot.Weighed) bool { return t.takes(o) && o.Parts[bot.PartHand] < c.Parts[bot.PartHand] })
	if up != nil && c.Play.N == 1 {
		t.say(fmt.Sprintf("%s would do it as well, but %s takes the cheapest card that wins.", cards(&up.Play, t.x), t.name), over(bot.PartHand, up))
	}
	t.empties(&c.Play)
	t.instead(duck)
}

// cheapest explains a play that can't win and has no better use.
func (t *thought) cheapest() {
	p, l := &t.c.Play, &t.s.Lead
	n := 0 // pairs that could follow a pair
	for _, c := range t.x.Cards[l.Suit] {
		if t.h[c] > 1 {
			n++
		}
	}
	switch {
	case p.N == 1:
		t.say(fmt.Sprintf("%s can't win this trick, so the least useful card goes.", t.name))
	case p.N == 2 && l.G[0].W == 2 && p.C[0] == p.C[1] && n > 1:
		t.say(fmt.Sprintf("%s has %s pairs of %s and has to play one of them. None can win, so the least useful one goes.", t.name, number(n), suits(l.Suit)))
	default:
		t.say(fmt.Sprintf("%s can't win this trick, so the least useful cards go.", t.name))
	}
}

// keepsPair adds why a lower card without points stayed in hand.
func (t *thought) keepsPair() {
	if t.c.Play.N != 1 {
		return
	}
	c := t.c.Play.C[0]
	low := t.best(func(o *bot.Weighed) bool {
		q := o.Play.C[0]
		return t.x.Group[q] == t.x.Group[c] && t.x.Order[q] < t.x.Order[c] && o.Play.Points() == 0 && o.Parts[bot.PartPair] < 0
	})
	if low != nil {
		q := low.Play.C[0]
		t.say(fmt.Sprintf("The %s is lower, but %s has %s of them, and a pair is worth keeping.", card(q), t.name, number(int(t.h[q]))), over(bot.PartPair, low))
	}
}

// --- leading ----------------------------------------------------------------------------------

func (t *thought) lead() {
	c := t.c
	p, l := &c.Play, game.MakeLead(&c.Play, t.x)
	g, q := l.Suit, l.G[0]
	alt := t.best(func(o *bot.Weighed) bool { return o.Play.N != p.N || t.x.Group[o.Play.C[0]] != g })
	if c.Parts[bot.PartShow] > 0 {
		t.shows(p)
	}
	above := t.above(g, q)
	ruff := "a trump" // what it takes to trump this
	if q.W > 1 {
		ruff = number(int(q.W)) + " equal trumps"
	}
	if q.L > 1 {
		ruff = "the same thing in trumps"
	}
	switch {
	case len(t.m.Plays) > 1 && c.Score-t.m.Plays[len(t.m.Plays)-1].Score < 1e-9:
		t.say(fmt.Sprintf("%s's cards are all worth the same now, so it makes no difference which one goes first.", t.name))
	case l.IsThrow() && c.Safe > 0.99:
		t.say(fmt.Sprintf("%s has counted the %s: nobody can have anything higher. So all of these can go at once.", t.name, suits(g)), claim{part: bot.PartMany})
	case l.IsThrow():
		t.say(fmt.Sprintf("%s has counted the %s. Most likely nobody can beat any of these, so they go all at once.", t.name, suits(g)), claim{part: bot.PartMany})
	case len(above) == 0 && g == game.Trump:
		t.say("Nothing beats that.", claim{part: bot.PartTrick})
	case len(above) == 0 && p.N == 1 && c.Stands > 0.9:
		t.say(fmt.Sprintf("No other %s beats that. And as nobody has led %s yet, everybody should still have some and can't trump it. A safe way to win points.", suitName(int(g)), suits(g)), claim{part: bot.PartTrick})
	case len(above) == 0:
		t.say(fmt.Sprintf("No other %s beats that. It would take %s, from somebody who has no %s left.", suitName(int(g)), ruff, suits(g)), claim{part: bot.PartTrick})
	case len(above) < 3 && c.Stands > 0.4 && g == game.Trump:
		t.say(fmt.Sprintf("Only %s would beat that.", list(above, "or")), claim{part: bot.PartTrick})
	case len(above) < 3 && c.Stands > 0.4:
		t.say(fmt.Sprintf("Only %s would beat that, or %s from somebody who has no %s left.", list(above, "or"), ruff, suits(g)), claim{part: bot.PartTrick})
	case c.Stands < 0.35 && c.Parts[bot.PartHand] > -2:
		t.say(fmt.Sprintf("%s will probably lose this trick. But low cards cost nothing, and the good ones stay in hand.", t.name))
	case c.Stands < 0.35 && p.N > 1:
		t.say(fmt.Sprintf("Somebody can probably beat that. But everybody has to play %s cards, so there is a lot to win if nobody does.", number(int(p.N))), claim{part: bot.PartTrick})
	case c.Stands < 0.35:
		t.say(fmt.Sprintf("%s has nothing safe to lead.", t.name))
	default:
		t.say("Something higher is still around, but there is a fair chance that nobody can beat it.", claim{part: bot.PartTrick})
	}
	if c.Parts[bot.PartTrumps] > 0 {
		t.say("Leading trumps also draws them out of the other hands, so the peasants can't use them later.", claim{part: bot.PartTrumps})
	}
	if c.Parts[bot.PartFish] > 0 {
		t.say(fmt.Sprintf("%s is also the suit of the called cards, so a friend may come out.", suitName(int(g))), claim{part: bot.PartFish})
	}
	t.empties(p)
	t.instead(alt)
}

// shows explains playing a called card.
func (t *thought) shows(p *game.Play) {
	l, un := t.names[t.s.Landlord], t.v.Unseen()
	for i, c := range t.s.Calls[:t.s.NCalls] {
		if t.s.Slots[i] >= 0 || !slices.Contains(p.Cards(), c.Card) {
			continue
		}
		text := fmt.Sprintf("The %s is a called card. With it %s joins %s's side for all to see.", card(c.Card), t.name, l)
		if un[c.Card] > 0 {
			text += fmt.Sprintf(" Waiting would be risky, because somebody else could play a %s first.", card(c.Card))
		}
		t.say(text, claim{part: bot.PartShow})
		return
	}
}

func suits(g uint8) string {
	if g == game.Trump {
		return "trumps"
	}
	return suitName(int(g))
}

// above lists what could beat a lead within its suit.
func (t *thought) above(g uint8, q game.Group) (out []string) {
	un := t.v.Unseen()
	for o := int(q.Top) + 1; o < t.x.NLev[g]; o++ {
		for _, c := range t.x.Lev[g][o] {
			if un[c] >= q.W {
				p := game.Play{}
				p.Add(c, int(q.W))
				out = append(out, cards(&p, t.x))
			}
		}
	}
	return
}

// --- the alternative ---------------------------------------------------------------------------

// instead says what else could have been played, and what spoke against it most.
func (t *thought) instead(o *bot.Weighed) {
	if o == nil {
		return
	}
	c := t.c
	most, _ := t.edge(o)
	more := o.Play.Points() - c.Play.Points()
	leads := t.s.TrickN == 0
	it, would := itThem(&o.Play), "would have"
	text := ""
	switch most {
	case bot.PartTrick:
		switch {
		case leads && o.Win > c.Win:
			text = "been safer, but with less to win."
		case leads || !t.takes(o) && t.takes(c):
			text = "been less likely to win the trick."
			if !leads {
				text = "left the trick to somebody else."
			}
		case more < 0 && o.Play.Points() == 0:
			text = "added no points."
		case more < 0:
			text = "added fewer points."
		default:
			text = "been less likely to win the trick."
		}
	case bot.PartHand:
		switch {
		case more > 0 && !leads && t.m.Side[t.s.BestSeat] < 0.03:
			text = fmt.Sprintf("given the other side %d more points.", more)
		case more > 0 && !leads:
			text = fmt.Sprintf("risked %d more points.", more)
		case !leads && t.takes(o):
			text = fmt.Sprintf("won the trick for now, but %s will be worth more later.", map[bool]string{true: "it", false: "they"}[o.Play.N == 1])
		default:
			text = fmt.Sprintf("worked too, but %s is better off keeping %s for later.", t.name, it)
		}
	case bot.PartPair:
		text = fmt.Sprintf("broken up a pair, and %s is better off keeping that.", t.name)
	case bot.PartLead:
		text = "given the lead away."
	case bot.PartShow:
		text = "kept the called card hidden."
	case bot.PartVoid:
		text = fmt.Sprintf("left some %s in %s's hand, and with that %s can't trump.", suitName(int(t.x.Group[lowest(&c.Play, t.x)])), t.name, t.name)
	case bot.PartTrumps:
		text = "left the trumps in the other hands."
		if !t.m.With {
			text = "been a trump lead, and those help the landlord more than the peasants."
		}
	case bot.PartLong:
		text = "been from a shorter suit."
	case bot.PartMany:
		text = "been fewer cards at once."
	case bot.PartFish:
		text = "not looked for the friends."
	default:
		return
	}
	rs := runs(&o.Play, t.x)
	if !leads {
		rs = answer(&o.Play, &t.s.Lead, t.x)
	}
	t.why.Instead = &Instead{Cards: flat(rs), Say: fmt.Sprintf("%s %s %s", capital(named(rs)), would, text)}
	t.why.claims = append(t.why.claims, claim{most, &o.Play})
}

// lowest is the off-suit card of a play, if there is one.
func lowest(p *game.Play, x *game.Ctx) game.Card {
	rs := runs(p, x)
	return rs[len(rs)-1].c
}

// --- who is on whose side ---------------------------------------------------------------------

// about says what the player makes of another seat.
func (t *thought) about(p int) string {
	who, l, q := t.names[p], t.names[t.s.Landlord], t.m.Side[p]
	if p == int(t.s.Landlord) {
		if t.m.With {
			return fmt.Sprintf("%s plays for %s's side", t.name, l)
		}
		return fmt.Sprintf("%s plays against %s", t.name, l)
	}
	if t.m.With {
		switch {
		case q > 0.97:
			return fmt.Sprintf("%s is on the same side", who)
		case q > 0.65:
			return fmt.Sprintf("%s is probably a friend too", who)
		case q > 0.35:
			return fmt.Sprintf("%s could be a friend or a peasant", who)
		case q > 0.03:
			return fmt.Sprintf("%s is probably a peasant", who)
		}
		return fmt.Sprintf("%s is a peasant", who)
	}
	switch {
	case q > 0.97:
		return fmt.Sprintf("%s is a peasant like %s", who, t.name)
	case q > 0.65:
		return fmt.Sprintf("%s is probably a peasant too", who)
	case q > 0.35:
		return fmt.Sprintf("%s could be a peasant or one of %s's friends", who, l)
	case q > 0.03:
		return fmt.Sprintf("%s is probably one of %s's friends", who, l)
	}
	return fmt.Sprintf("%s is on %s's side", who, l)
}

// role says what the player knows about their own side.
func (t *thought) role() string {
	s, me, l := t.s, int8(t.me), t.names[t.s.Landlord]
	un := t.v.Unseen()
	var known, open []string // friends, and called cards that are still to come
	late, first := "", ""    // a called card of mine that came too late, and who was faster
	for i, c := range s.Calls[:s.NCalls] {
		if at := s.Slots[i]; at < 0 {
			if !slices.Contains(open, card(c.Card)) {
				open = append(open, card(c.Card))
			}
		} else {
			if !slices.Contains(known, t.names[at]) {
				known = append(known, t.names[at])
			}
			if t.h[c.Card] > 0 && at != me {
				late, first = card(c.Card), t.names[at]
			}
		}
	}
	mine := slices.Contains(known, t.name)
	switch {
	case s.Solo:
		return fmt.Sprintf("%s plays alone against everybody else.", l)
	case len(open) == 0:
		return fmt.Sprintf("Everybody knows the sides by now: %s against the rest.", list(append([]string{l}, known...), "and"))
	case me == s.Landlord && len(known) == 0:
		return fmt.Sprintf("%s doesn't know who the friends are. The landlord finds out like everybody else.", t.name)
	case me == s.Landlord:
		return fmt.Sprintf("%s knows that %s is a friend, but not who the other one is.", t.name, known[0])
	case mine:
		return fmt.Sprintf("Everybody knows that %s is %s's friend. Who the other one is, %s doesn't know either.", t.name, l, t.name)
	}
	for i, c := range s.Calls[:s.NCalls] {
		if s.Slots[i] >= 0 || t.h[c.Card] == 0 {
			continue
		}
		have := number(int(t.h[c.Card]))
		switch {
		case un[c.Card] == 0 && t.h[c.Card] > 1:
			return fmt.Sprintf("%s holds all %s %s, so nobody else can play one. %s is sure to be a friend, and nobody else knows it.", t.name, have, card(c.Card), t.name)
		case un[c.Card] == 0:
			return fmt.Sprintf("%s holds the last %s, so %s is sure to be a friend, and nobody else knows it.", t.name, card(c.Card), t.name)
		case un[c.Card] == 1:
			return fmt.Sprintf("%s holds %s %s and secretly plays for %s's side. But there is one more. If somebody else plays that one first, %s is a peasant after all.", t.name, have, card(c.Card), l, t.name)
		default:
			return fmt.Sprintf("%s holds %s %s and secretly plays for %s's side. But there are %s more. If somebody else plays one first, %s is a peasant after all.", t.name, have, card(c.Card), l, number(int(un[c.Card])), t.name)
		}
	}
	if late != "" {
		return fmt.Sprintf("%s has a %s too, but %s's came first. So %s is a peasant after all.", t.name, late, first, t.name)
	}
	return fmt.Sprintf("%s has no %s. So %s can't be a friend and plays against %s.", t.name, list(open, "and no"), t.name, l)
}

// --- before the first trick ----------------------------------------------------------------------

func (w *writer) whyDeclare(s *game.State, a *game.Action) *Why {
	me, suit := s.ToAct, game.NoTrump
	if a.Card < game.SmallJoker {
		suit = game.PrintedSuit(a.Card)
	}
	x := game.GetCtx(int(s.Levels[me]), suit)
	have := 0
	for _, c := range x.Cards[game.Trump] {
		have += int(s.Hands[me][c])
	}
	name, n := w.names[me], int(s.HandN[me])
	left := s.Cfg.HandSize() - n
	luck := float64(left*len(x.Cards[game.Trump])) / game.NumTypes // trumps to expect among the cards to come
	y := &Why{}
	with, all := "Without a trump suit", "and 2s"
	if suit != game.NoTrump {
		with, all = fmt.Sprintf("With %s as trump", game.SuitName(suit)), fmt.Sprintf("2s and all %s", game.SuitName(suit))
	}
	trumps := number(have) + " trumps"
	if have == 1 {
		trumps = "one trump"
	}
	y.Because = append(y.Because, fmt.Sprintf("%s, %s would have %s among %s cards so far. Jokers, %ss, %s count.", with, name, trumps, number(n), game.RankName(int(s.Levels[me])), all))
	if left > 0 {
		y.Because = append(y.Because, fmt.Sprintf("%s cards are still to come. With average luck, %s of them are trumps as well. That is enough for a bid.", capital(number(left)), number(int(luck+0.5))))
	}
	y.Knew = []string{fmt.Sprintf("Nobody has seen more than their own cards, and %s has only %s of %s yet. A bid is always a bit of a gamble.", name, number(n), number(s.Cfg.HandSize()))}
	if d := s.Decl.Player; d >= 0 && d != me {
		y.Instead = &Instead{Say: fmt.Sprintf("If %s had kept quiet, %s would still have the highest bid.", name, w.names[d])}
	}
	return y
}

func (w *writer) whyBury(s *game.State, a *game.Action) *Why {
	v, x, name := s.View(s.ToAct), s.Ctx, w.names[s.ToAct]
	y := &Why{}
	// empty lists the off suits that a plan leaves nothing of.
	empty := func(p *game.Play) (out []string) {
		left := s.Hands[s.ToAct]
		for _, c := range p.Cards() {
			left[c]--
		}
		for g := 0; g < game.Trump; g++ {
			n := 0
			for _, c := range x.Cards[g] {
				n += int(left[c])
			}
			if n == 0 && g != x.Suit {
				out = append(out, suitName(g))
			}
		}
		return
	}
	gone, pts := empty(&a.Play), a.Play.Points()
	if len(gone) > 0 {
		y.Because = append(y.Because, fmt.Sprintf("Now %s has no %s left, and can trump as soon as somebody leads it. The rest are low cards that would hardly win anything.", name, list(gone, "or")))
	} else {
		y.Because = append(y.Because, "These are low cards that would hardly win anything. Aces, pairs and trumps stay in hand.")
	}
	if pts > 0 {
		y.Because = append(y.Because, fmt.Sprintf("%d points are in there. That is a risk: if the peasants win the last trick, they get them, and more than once.", pts))
	} else {
		y.Because = append(y.Because, "There are no points among them. The peasants would get those if they won the last trick.")
	}
	y.Knew = []string{fmt.Sprintf("%s has seen %s cards by now, more than anybody else.", name, number(int(s.HandN[s.ToAct])))}
	if opts := w.b.Candidates(v); len(opts) > 1 {
		o := &opts[1].Action.Play
		kept := slices.DeleteFunc(slices.Clone(gone), func(g string) bool { return slices.Contains(empty(o), g) })
		in, out := diff(o, &a.Play), diff(&a.Play, o)
		if len(kept) > 0 && in.N < 4 {
			y.Instead = &Instead{Cards: inOrder(o, x), Say: fmt.Sprintf("Burying %s instead of %s would have left some %s in hand, and %s couldn't trump it.", cards(&in, x), cards(&out, x), list(kept, "and"), name)}
			if out.Points() > in.Points() {
				y.Instead.Say = fmt.Sprintf("Burying %s instead of %s would have been safer for the points. But then some %s is left in hand, and %s can't trump it.", cards(&in, x), cards(&out, x), list(kept, "and"), name)
			}
		}
	}
	return y
}

// diff is what p has and q hasn't.
func diff(p, q *game.Play) (out game.Play) {
	left := game.HandOf(q.Cards()...)
	for _, c := range p.Cards() {
		if left[c] > 0 {
			left[c]--
		} else {
			out.Add(c, 1)
		}
	}
	return
}

func (w *writer) whyCall(s *game.State, a *game.Action) *Why {
	name, x, h := w.names[s.ToAct], s.Ctx, &s.Hands[s.ToAct]
	y := &Why{}
	if a.Kind != game.CallFriends {
		return nil
	}
	g, held := x.Group[a.Calls[0].Card], 0
	for _, c := range x.Cards[g] {
		held += int(h[c])
	}
	same := true
	for _, c := range a.Calls[1:a.NCalls] {
		same = same && c.Card == a.Calls[0].Card
	}
	if !same {
		y.Because = append(y.Because, "High cards win tricks. Whoever holds them is a strong friend to have.")
	}
	switch held {
	case 0:
		y.Because = append(y.Because, fmt.Sprintf("%s has no %s left in hand. When a friend leads %s, %s can add points from other suits, or trump.", name, suitName(int(g)), suitName(int(g)), name))
	default:
		y.Because = append(y.Because, fmt.Sprintf("%s has only %s %s in hand, so the friends have the high ones.", name, number(held), suitName(int(g))))
	}
	y.Knew = []string{fmt.Sprintf("%s has no idea who holds these cards. If one player has both, there is only one friend.", name)}
	for _, o := range w.b.Candidates(s.View(s.ToAct)) {
		if b := o.Action; b.Kind == game.CallFriends && b.NCalls > 1 && b.Calls[0].Card == b.Calls[1].Card && !same {
			y.Instead = &Instead{Cards: []int{int(b.Calls[0].Card), int(b.Calls[0].Card)},
				Say: fmt.Sprintf("Calling the first two %s is allowed too. In thousands of practice rounds, two different cards did better.", card(b.Calls[0].Card))}
			break
		}
	}
	return y
}
