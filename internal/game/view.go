package game

import "math/rand/v2"

// View is the round as one seat sees it. The state is unexported, so a bot in
// another package can only reach public facts and its own cards.
type View struct {
	s    *State
	Seat int8
	open bool
}

func (s *State) View(seat int8) View { return View{s: s, Seat: seat} }

// OpenView also shows hidden cards to a bot that asks for the Truth. Only the
// lab makes one, to measure what knowing more would be worth.
func (s *State) OpenView(seat int8) View { return View{s, seat, true} }

// Truth is the real round in an OpenView, nil in every other view.
func (v View) Truth() *State {
	if v.open {
		return v.s
	}
	return nil
}

func (v View) Cfg() *Config              { return v.s.Cfg }
func (v View) Ctx() *Ctx                 { return v.s.Ctx }
func (v View) Phase() Phase              { return v.s.Phase }
func (v View) ToAct() int8               { return v.s.ToAct }
func (v View) Closing() bool             { return v.s.Closing >= 0 } // every card is dealt
func (v View) Redeals() int              { return v.s.Redeals }
func (v View) Hand() *Hand               { return &v.s.Hands[v.Seat] }
func (v View) HandN(seat int8) int       { return int(v.s.HandN[seat]) }
func (v View) Level(seat int8) int       { return int(v.s.Levels[seat]) }
func (v View) Eligible() uint16          { return v.s.Eligible }
func (v View) Decl() Declaration         { return v.s.Decl }
func (v View) Landlord() int8            { return v.s.Landlord }
func (v View) IsLandlord() bool          { return v.s.Landlord == v.Seat }
func (v View) Solo() bool                { return v.s.Solo }
func (v View) Calls() []Call             { return v.s.Calls[:v.s.NCalls] }
func (v View) Slot(i int) int8           { return v.s.Slots[i] }
func (v View) Copies(i int) int          { return int(v.s.Copies[i]) }
func (v View) Friends() uint16           { return v.s.Friends }
func (v View) Known() uint16             { return v.s.Known() }
func (v View) Leader() int8              { return v.s.Leader }
func (v View) TrickNo() int              { return int(v.s.TrickNo) }
func (v View) Lead() *Lead               { return &v.s.Lead }
func (v View) TrickN() int               { return int(v.s.TrickN) } // plays so far this trick
func (v View) TrickPts() int             { return int(v.s.TrickPts) }
func (v View) Best() (int8, int)         { return v.s.BestSeat, v.s.BestKey }
func (v View) Played(p int8) *Play       { return &v.s.Trick[p] } // in this trick, if p has played
func (v View) PointsWon(p int8) int      { return int(v.s.PointsWon[p]) }
func (v View) Seen() *Hand               { return &v.s.Seen }
func (v View) Void(p int8, g int) bool   { return v.s.Void[p]>>g&1 == 1 }
func (v View) NoPair(p int8, g int) bool { return v.s.NoPair[p]>>g&1 == 1 }
func (v View) Held(p int8) *Hand         { return &v.s.Held[p] }
func (v View) Tells(p int8) *Tells       { return &v.s.Tells[p] }
func (v View) DeadHeld(c Card) int       { return int(v.s.DeadHeld(c)) }

// Buried is the kitty the landlord buried, nil for everyone else.
func (v View) Buried() *Hand {
	if v.Seat == v.s.Landlord {
		return &v.s.Buried
	}
	return nil
}

// Legal checks an action of this seat, when it is its turn.
func (v View) Legal(a *Action) bool { return v.s.ToAct == v.Seat && v.s.Legal(a) }

// DeclareOptions lists the declarations this seat may make now.
func (v View) DeclareOptions() []Action { return v.s.DeclareOptions(v.Seat) }

// Unseen counts the cards this seat can't place: not played, not its own, and
// not buried by itself.
func (v View) Unseen() Hand {
	s, d := v.s, uint8(v.s.Cfg.Decks)
	var u Hand
	h, own := &s.Hands[v.Seat], v.Seat == s.Landlord
	for c := range u {
		u[c] = d - s.Seen[c] - h[c]
		if own {
			u[c] -= s.Buried[c]
		}
	}
	return u
}

// Prior tilts Sample. The zero value deals every fitting layout about equally.
type Prior struct {
	Kitty  *[NumTypes]float64  // how readily each card gets buried, nil = all the same
	Friend [MaxPlayers]float64 // how likely each seat is to hold an open called card
	Tilt   bool                // use Friend
}

const kittySeat = MaxPlayers // holder index of the buried cards while sampling

// layout is a partial deal: who holds which hidden card, and the room left.
type layout struct {
	s    *State
	room [MaxPlayers + 1]int
	n    [MaxPlayers + 1]int
	card [MaxPlayers + 1][32]Card
	dead [3]Card // dead-called cards: the landlord's side is settled up front
	nd   int
}

func (d *layout) allowed(h int, c Card) bool {
	for _, x := range d.dead[:d.nd] {
		if x == c && (h == kittySeat || h == int(d.s.Landlord)) {
			return false
		}
	}
	return h == kittySeat || d.s.Void[h]>>d.s.Ctx.Group[c]&1 == 0
}

func (d *layout) put(h int, c Card) {
	d.card[h][d.n[h]] = c
	d.n[h]++
	d.room[h]--
}

// place finds room for a card, moving already placed cards along if needed.
func (d *layout) place(c Card, tried *uint16) bool {
	for h := range d.room {
		if d.room[h] > 0 && d.allowed(h, c) {
			d.put(h, c)
			return true
		}
	}
	for h := range d.room {
		if *tried>>h&1 == 1 || !d.allowed(h, c) {
			continue
		}
		*tried |= 1 << h
		for i := 0; i < d.n[h]; i++ {
			if d.place(d.card[h][i], tried) {
				d.card[h][i] = c
				return true
			}
		}
	}
	return false
}

// Sample returns the round with every hidden card dealt at random in a way that
// fits what this seat knows: hand sizes, suits players ran out of, cards they
// have shown, and dead calls. The result shares nothing hidden with the real round.
func (v View) Sample(r *rand.Rand, prior *Prior) State {
	s := *v.s
	if s.Phase == Deal {
		v.sampleDeck(r, &s)
		return s
	}
	s.Deck = nil
	if s.Phase == Done {
		return s
	}
	if prior == nil {
		prior = &Prior{}
	}
	x, un, me := s.Ctx, v.Unseen(), int(v.Seat)
	d := layout{s: v.s}
	for p := 0; p < s.Cfg.Players; p++ {
		if p != me {
			d.room[p] = int(s.HandN[p])
			s.Hands[p] = Hand{}
		}
	}
	mine := v.Seat == s.Landlord
	if !mine && s.Phase > Bury {
		s.Buried = Hand{}
		d.room[kittySeat] = s.Cfg.Kitty
	}
	give := func(h int, c Card, k int) {
		for ; k > 0 && un[c] > 0 && d.room[h] > 0; k-- {
			d.put(h, c)
			un[c]--
		}
	}
	// Dead calls fix how many copies the landlord has in hand or buried.
	for i, c := range s.Calls[:s.NCalls] {
		if c.Alive || i > 0 && c.Card == s.Calls[i-1].Card && !s.Calls[i-1].Alive {
			continue
		}
		if !mine {
			k := int(s.DeadHeld(c.Card)) - int(s.Seen[c.Card]-s.Copies[i])
			to := int(s.Landlord)
			if s.Void[to]>>x.Group[c.Card]&1 == 1 || d.room[to] < k {
				to = kittySeat
			}
			give(to, c.Card, k)
		}
		d.dead[d.nd] = c.Card
		d.nd++
	}
	for p := 0; p < s.Cfg.Players; p++ {
		if p == me {
			continue
		}
		for c, k := range s.Held[p] {
			if k > 0 && d.allowed(p, Card(c)) {
				give(p, Card(c), int(k))
			}
		}
	}
	var pool [maxDeck]Card
	n := 0
	for c, k := range un {
		for ; k > 0; k-- {
			pool[n] = Card(c)
			n++
		}
	}
	r.Shuffle(n, func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	if d.room[kittySeat] > 0 && prior.Kitty != nil {
		n = d.bury(r, pool[:n], prior.Kitty)
	}
	// Deal the cards with the fewest possible holders first.
	open := s.Cfg.Players - 1
	holders := func(c Card) int {
		k := 0
		for h := 0; h < s.Cfg.Players; h++ {
			if h != me && d.allowed(h, c) {
				k++
			}
		}
		return k
	}
	var few [NumTypes]int8
	for c := range few {
		if un[c] > 0 {
			few[c] = int8(holders(Card(c)))
		}
	}
	for want := 0; want <= open; want++ {
		for _, c := range pool[:n] {
			if int(few[c]) == want {
				d.deal(r, c, prior)
			}
		}
	}
	for p := 0; p < s.Cfg.Players; p++ {
		for _, c := range d.card[p][:d.n[p]] {
			s.Hands[p][c]++
		}
	}
	for _, c := range d.card[kittySeat][:d.n[kittySeat]] {
		s.Buried[c]++
	}
	return s
}

// bury fills the kitty from the pool, weighted by how readily each card is
// buried, and returns how many cards remain in the pool.
func (d *layout) bury(r *rand.Rand, pool []Card, w *[NumTypes]float64) int {
	n := len(pool)
	total := 0.0
	weight := func(c Card) float64 {
		if !d.allowed(kittySeat, c) {
			return 0
		}
		return w[c]
	}
	for _, c := range pool {
		total += weight(c)
	}
	for d.room[kittySeat] > 0 && total > 1e-9 {
		at := r.Float64() * total
		i := 0
		for ; i < n-1; i++ {
			if at -= weight(pool[i]); at < 0 {
				break
			}
		}
		c := pool[i]
		if weight(c) == 0 {
			break
		}
		total -= weight(c)
		d.put(kittySeat, c)
		n--
		pool[i] = pool[n]
	}
	return n
}

// deal gives one card to a random allowed holder, in proportion to its room.
func (d *layout) deal(r *rand.Rand, c Card, prior *Prior) {
	called := false
	if prior.Tilt {
		for i, k := range d.s.Calls[:d.s.NCalls] {
			called = called || k.Card == c && d.s.Slots[i] < 0
		}
	}
	var w [MaxPlayers + 1]float64
	total := 0.0
	for h := range d.room {
		if d.room[h] > 0 && d.allowed(h, c) {
			w[h] = float64(d.room[h])
			if called && h < kittySeat {
				w[h] *= prior.Friend[h] + 0.02
			}
			total += w[h]
		}
	}
	if total > 0 {
		at, last := r.Float64()*total, 0
		for h := range w {
			if w[h] > 0 {
				last = h
				if at -= w[h]; at < 0 {
					break
				}
			}
		}
		d.put(last, c)
		return
	}
	tried := uint16(0)
	if d.place(c, &tried) {
		return
	}
	for h := range d.room { // nothing fits: keep the hand sizes right at least
		if d.room[h] > 0 {
			d.put(h, c)
			return
		}
	}
}

// sampleDeck reshuffles the cards this seat hasn't seen while dealing goes on.
func (v View) sampleDeck(r *rand.Rand, s *State) {
	n, total := s.Cfg.Players, s.Cfg.Decks*NumTypes
	deck := *s.Deck
	un := v.Unseen()
	var free [maxDeck]int
	nf := 0
	owner := func(i int) int { return (int(s.First) + i) % n }
	for i := 0; i < total; i++ {
		if i >= s.Dealt || owner(i) != int(v.Seat) {
			free[nf] = i
			nf++
		}
	}
	r.Shuffle(nf, func(i, j int) { free[i], free[j] = free[j], free[i] })
	for p := 0; p < n; p++ { // cards others have shown stay with them
		if p == int(v.Seat) {
			continue
		}
		for c, k := range s.Held[p] {
			for i := 0; i < nf && k > 0; i++ {
				if free[i] < s.Dealt && owner(free[i]) == p {
					deck[free[i]] = Card(c)
					un[c]--
					k--
					nf--
					free[i] = free[nf]
					i--
				}
			}
		}
	}
	i := 0
	for c, k := range un {
		for ; k > 0; k-- {
			deck[free[i]] = Card(c)
			i++
		}
	}
	for p := 0; p < n; p++ {
		if p != int(v.Seat) {
			s.Hands[p] = Hand{}
		}
	}
	for i, c := range deck[:s.Dealt] {
		if p := owner(i); p != int(v.Seat) {
			s.Hands[p][c]++
		}
	}
	s.Deck, s.Seed = &deck, r.Uint64() // a redeal must not show the real next deck
}
