package game

import (
	"errors"
	"math/rand/v2"
	"slices"
)

type Phase uint8

const (
	Deal Phase = iota
	Bury
	CallPhase
	PlayPhase
	Done
)

func (p Phase) String() string {
	return [...]string{"deal", "bury", "call", "play", "done"}[p]
}

type Kind uint8

const (
	Pass Kind = iota
	Declare
	BuryAll
	CallFriends
	GoSolo
	PlayCards
)

// Call is "the Ordinal-th Card", dead or alive.
type Call struct {
	Card    Card  `json:"card"`
	Ordinal uint8 `json:"ordinal"`
	Alive   bool  `json:"alive"`
}

// Action is one decision. Play holds the cards for BuryAll and PlayCards.
type Action struct {
	Kind   Kind
	Card   Card  // Declare
	Count  uint8 // Declare
	Play   Play
	Calls  [3]Call
	NCalls uint8
}

type Declaration struct {
	Player int8 // -1 = nobody
	Card   Card
	Count  uint8
}

const maxDeck = 3 * NumTypes

// maxRedeals guards against a table that never declares.
const maxRedeals = 1000

// State is one round. It holds no slices that change, so copying the struct
// clones the round (the deck and config are shared and never written).
type State struct {
	Cfg *Config
	Ctx *Ctx // nil until trump is set

	Phase   Phase
	ToAct   int8
	First   int8 // seat dealt first
	Closing int8 // players left in the closing round, -1 while dealing
	Redeals int
	Seed    uint64
	Deck    *[maxDeck]Card
	Dealt   int
	Hands   [MaxPlayers]Hand
	HandN   [MaxPlayers]uint8

	Levels   [MaxPlayers]uint8
	Eligible uint16
	Decl     Declaration
	Shown    [MaxPlayers]Declaration // the last declaration of each seat

	Landlord int8
	Buried   Hand
	Solo     bool
	Calls    [3]Call
	NCalls   uint8
	Slots    [3]int8 // seat that filled each call, -1 = open
	SlotAt   [3]uint8
	Copies   [3]uint8 // copies counted so far of Calls[i].Card
	Friends  uint16   // revealed friends

	Leader    int8
	TrickNo   uint8 // finished tricks
	Lead      Lead
	TrickN    uint8
	Trick     [MaxPlayers]Play // by seat; kept after the trick ends
	TrickPts  int16
	BestSeat  int8
	BestKey   int
	Attempted Play // cards of a failed throw this trick (N = 0: none)
	PointsWon [MaxPlayers]int16

	// Public knowledge, kept up to date for bots.
	Seen   Hand              // every card played so far
	Void   [MaxPlayers]uint8 // bit g: showed out of effective suit g
	NoPair [MaxPlayers]uint8 // bit g: followed a pair of suit g without one
	Held   [MaxPlayers]Hand  // copies a seat has shown it holds (the landlord may have buried them)
	Tells  [MaxPlayers]Tells
	Result *Result
}

// Tell is something a seat does in public that hints at which side it is on.
type Tell uint8

const (
	Fed       Tell = iota // points put on tricks the known landlord team was winning
	Starved               // times it gave no points to such a trick
	Took                  // times it took such a trick over
	FedOther              // points put on tricks somebody else was winning
	TookOther             // times it took over a trick from somebody else
	Passed                // followed the called suit without playing an open called card
	LedTrump              // times it led trumps
	LedCalled             // times it led the called suit without a called card
	LedOther              // times it led another suit
	NumTells
)

// Tells counts each tell of one seat while its side was unknown.
type Tells [NumTells]int16

func (s *State) next(seat int8) int8 {
	if seat++; int(seat) == s.Cfg.Players {
		return 0
	}
	return seat
}

// NewDeck shuffles a full deck for (seed, redeal).
func NewDeck(decks int, seed uint64, redeal int) *[maxDeck]Card {
	d := new([maxDeck]Card)
	n := decks * NumTypes
	for i := range d[:n] {
		d[i] = Card(i / decks)
	}
	r := rand.New(rand.NewPCG(seed, uint64(redeal)*0x9e3779b97f4a7c15+1))
	r.Shuffle(n, func(i, j int) { d[i], d[j] = d[j], d[i] })
	return d
}

// NewRound shuffles and deals up to the first decision. levels nil = everyone at
// the start level; eligible 0 = everyone may declare.
func NewRound(cfg *Config, seed uint64, levels []int, eligible uint16, first int) *State {
	s := &State{Cfg: cfg, Seed: seed, First: int8(first)}
	s.setLevels(levels, eligible)
	s.fresh()
	return s
}

// NewRoundFromDeck deals a given deck (no clothesless check on this deal).
func NewRoundFromDeck(cfg *Config, deck []Card, levels []int, eligible uint16, first int) *State {
	s := &State{Cfg: cfg, First: int8(first)}
	s.setLevels(levels, eligible)
	d := new([maxDeck]Card)
	copy(d[:], deck)
	s.start(d)
	return s
}

func (s *State) setLevels(levels []int, eligible uint16) {
	for i := 0; i < s.Cfg.Players; i++ {
		s.Levels[i] = uint8(s.Cfg.StartLevel)
		if levels != nil {
			s.Levels[i] = uint8(levels[i])
		}
	}
	if s.Eligible = eligible; eligible == 0 {
		s.Eligible = 1<<s.Cfg.Players - 1
	}
}

func (s *State) fresh() {
	for ; ; s.Redeals++ {
		if s.Redeals > maxRedeals {
			panic("nobody declared after 1000 redeals")
		}
		d := NewDeck(s.Cfg.Decks, s.Seed, s.Redeals)
		if !s.Cfg.NoFaceRedeal || !s.clothesless(d) {
			s.start(d)
			return
		}
	}
}

// clothesless: some dealt hand has no J, Q or K.
func (s *State) clothesless(d *[maxDeck]Card) bool {
	n := s.Cfg.Players
	clothed := 0
	for i, c := range d[:n*s.Cfg.HandSize()] {
		if r := rankOf[c]; r >= 11 && r <= 13 {
			clothed |= 1 << (i % n)
		}
	}
	return clothed != 1<<n-1
}

func (s *State) start(d *[maxDeck]Card) {
	*s = State{Cfg: s.Cfg, Seed: s.Seed, Redeals: s.Redeals, First: s.First,
		Levels: s.Levels, Eligible: s.Eligible, Deck: d, Closing: -1, Landlord: -1,
		Decl: Declaration{Player: -1}, Slots: [3]int8{-1, -1, -1}, BestSeat: -1}
	for i := range s.Shown {
		s.Shown[i].Player = -1
	}
	s.dealOn()
}

// --- declaring ---------------------------------------------------------------

func strength(c Card, count uint8) int {
	v := int(count) << 1
	if c >= SmallJoker {
		v |= 1 << 8
	}
	if c == BigJoker {
		v |= 1
	}
	return v
}

func (s *State) canDeclare(p int8, c Card, count uint8) bool {
	if p < 0 || int(p) >= s.Cfg.Players || c >= NumTypes || count < 1 ||
		s.Eligible>>p&1 == 0 || s.Hands[p][c] < count {
		return false
	}
	if c >= SmallJoker {
		if count < 2 {
			return false
		}
	} else if rankOf[c] != s.Levels[p] {
		return false
	}
	d := s.Decl
	if d.Player < 0 {
		return true
	}
	if d.Player == p { // reinforce: same card, more copies
		return c == d.Card && count > d.Count
	}
	if strength(c, count) <= strength(d.Card, d.Count) {
		return false
	}
	return c >= SmallJoker || d.Card >= SmallJoker || printedSuit[c] != printedSuit[d.Card]
}

// DeclareOptions lists the declarations seat p may make now.
func (s *State) DeclareOptions(p int8) []Action {
	var out []Action
	s.eachDeclare(p, func(c Card, k uint8) bool {
		out = append(out, Action{Kind: Declare, Card: c, Count: k})
		return true
	})
	return out
}

func (s *State) eachDeclare(p int8, f func(Card, uint8) bool) {
	lv := int(s.Levels[p])
	for _, c := range [6]Card{MakeCard(0, lv), MakeCard(1, lv), MakeCard(2, lv), MakeCard(3, lv), SmallJoker, BigJoker} {
		for k := uint8(1); k <= s.Hands[p][c]; k++ {
			if s.canDeclare(p, c, k) && !f(c, k) {
				return
			}
		}
	}
}

func (s *State) hasDeclare(p int8) (ok bool) {
	s.eachDeclare(p, func(Card, uint8) bool { ok = true; return false })
	return
}

func (s *State) dealOn() {
	n := s.Cfg.Players
	total := n * s.Cfg.HandSize()
	for s.Dealt < total {
		p := int8((int(s.First) + s.Dealt) % n)
		c := s.Deck[s.Dealt]
		s.Hands[p][c]++
		s.HandN[p]++
		s.Dealt++
		if (c >= SmallJoker || rankOf[c] == s.Levels[p]) && s.hasDeclare(p) {
			s.ToAct = p
			return
		}
	}
	s.Closing = int8(n)
	s.closingOn(s.First)
}

func (s *State) closingOn(seat int8) {
	for ; s.Closing > 0; s.Closing-- {
		if s.hasDeclare(seat) {
			s.ToAct = seat
			return
		}
		seat = s.next(seat)
	}
	if s.Decl.Player < 0 {
		s.Redeals++
		s.fresh()
		return
	}
	s.Landlord = s.Decl.Player
	s.Leader, s.ToAct = s.Landlord, s.Landlord
	suit := NoTrump
	if s.Decl.Card < SmallJoker {
		suit = int(printedSuit[s.Decl.Card])
	}
	s.Ctx = GetCtx(int(s.Levels[s.Landlord]), suit)
	for _, c := range s.KittyCards() {
		s.Hands[s.Landlord][c]++
		s.HandN[s.Landlord]++
	}
	s.Phase = Bury
}

// KittyCards are the cards the landlord picked up (hidden from everyone else).
func (s *State) KittyCards() []Card {
	from := s.Cfg.Players * s.Cfg.HandSize()
	return s.Deck[from : from+s.Cfg.Kitty]
}

// --- friend calls --------------------------------------------------------------

func (s *State) callsLegal(a *Action) bool {
	n := int(a.NCalls)
	if n != s.Cfg.Friends || n > len(a.Calls) {
		return false
	}
	l := s.Landlord
	for i, c := range a.Calls[:n] {
		if c.Card >= SmallJoker || s.Ctx.Group[c.Card] == Trump ||
			printedSuit[c.Card] != printedSuit[a.Calls[0].Card] ||
			c.Ordinal < 1 || int(c.Ordinal) > s.Cfg.Decks {
			return false
		}
		same := 0
		for j, d := range a.Calls[:n] {
			if d.Card != c.Card {
				continue
			}
			same++
			if d.Alive != c.Alive || (i != j && d.Ordinal == c.Ordinal) {
				return false
			}
		}
		if !c.Alive && (int(c.Ordinal) > same ||
			int(s.Hands[l][c.Card]+s.Buried[c.Card]) != s.Cfg.Decks-same) {
			return false
		}
	}
	return true
}

func (s *State) startPlay() {
	s.Phase = PlayPhase
	s.Leader, s.ToAct = s.Landlord, s.Landlord
}

// fillSlots counts copies of called cards in a play.
func (s *State) fillSlots(seat int8, p *Play) {
	for i := 0; i < int(s.NCalls); i++ {
		call := s.Calls[i]
		if seat == s.Landlord && !(call.Alive && s.Cfg.AliveWaste) {
			continue
		}
		for _, c := range p.Cards() {
			if c != call.Card {
				continue
			}
			if s.Copies[i]++; s.Copies[i] == call.Ordinal && s.Slots[i] < 0 {
				s.Slots[i], s.SlotAt[i] = seat, s.TrickNo+1
			}
		}
	}
}

// --- public API ------------------------------------------------------------------

var ErrIllegal = errors.New("illegal action")

// Legal is the full rule check for the player to act.
func (s *State) Legal(a *Action) bool {
	p := s.ToAct
	switch s.Phase {
	case Deal:
		return a.Kind == Pass || a.Kind == Declare && s.canDeclare(p, a.Card, a.Count)
	case Bury:
		return a.Kind == BuryAll && int(a.Play.N) == s.Cfg.Kitty && holds(&s.Hands[p], &a.Play)
	case CallPhase:
		return a.Kind == GoSolo && s.Cfg.AllowSolo || a.Kind == CallFriends && s.callsLegal(a)
	case PlayPhase:
		if a.Kind != PlayCards {
			return false
		}
		if s.TrickN == 0 {
			return LegalLead(&a.Play, &s.Hands[p], s.Ctx)
		}
		return LegalFollow(&a.Play, &s.Hands[p], &s.Lead, s.Ctx, s.Cfg.SplitTriple)
	}
	return false
}

// Apply checks and performs an action.
func (s *State) Apply(a *Action) error {
	if !s.Legal(a) {
		return ErrIllegal
	}
	s.Do(a)
	return nil
}

// Do performs an action known to be legal.
func (s *State) Do(a *Action) {
	p := s.ToAct
	switch s.Phase {
	case Deal:
		left := s.Closing - 1
		if a.Kind == Declare {
			s.Decl = Declaration{p, a.Card, a.Count}
			s.Shown[p] = s.Decl
			s.Held[p][a.Card] = max(s.Held[p][a.Card], a.Count)
			left = int8(s.Cfg.Players - 1)
		}
		if s.Closing < 0 {
			s.dealOn()
			return
		}
		s.Closing = left
		s.closingOn(s.next(p))
	case Bury:
		for _, c := range a.Play.Cards() {
			s.Hands[p][c]--
			s.Buried[c]++
		}
		s.HandN[p] -= a.Play.N
		s.Phase = CallPhase
	case CallPhase:
		if a.Kind == GoSolo {
			s.Solo = true
		} else {
			s.Calls, s.NCalls = a.Calls, a.NCalls
			for _, c := range a.Calls[:a.NCalls] {
				if !c.Alive { // the landlord has every copy the calls don't cover
					s.Held[p][c.Card] = s.DeadHeld(c.Card)
				}
			}
		}
		s.startPlay()
	case PlayPhase:
		s.play(&a.Play)
	}
}

func (s *State) play(want *Play) {
	p, x := s.ToAct, s.Ctx
	cards := want
	if s.TrickN == 0 {
		s.Attempted = Play{}
		played, failed := s.throwResult(want)
		if failed {
			s.Attempted = *want
			for c, k := range HandOf(want.Cards()...) {
				s.Held[p][c] = max(s.Held[p][c], k)
			}
			cards = &played
		}
		s.Lead = MakeLead(cards, x)
		s.BestSeat, s.BestKey, s.TrickPts = p, int(s.Lead.G[0].Top), 0
		s.noticeLead(p, cards)
	} else {
		in := 0
		for _, c := range cards.Cards() {
			if x.Group[c] == s.Lead.Suit {
				in++
			}
		}
		key := PlayKey(cards, &s.Lead, x)
		s.notice(p, cards, in, key)
		if key > s.BestKey {
			s.BestSeat, s.BestKey = p, key
		}
	}
	s.fillSlots(p, cards)
	for _, c := range cards.Cards() {
		s.Hands[p][c]--
		s.Seen[c]++
		if s.Held[p][c] > 0 {
			s.Held[p][c]--
		}
	}
	s.HandN[p] -= cards.N
	s.TrickPts += int16(cards.Points())
	s.Trick[p] = *cards
	if s.TrickN++; int(s.TrickN) < s.Cfg.Players {
		s.ToAct = s.next(p)
		return
	}
	s.endTrick()
}

// DeadHeld is how many copies of a dead-called card the landlord started with.
func (s *State) DeadHeld(c Card) uint8 {
	left := uint8(s.Cfg.Decks)
	for _, d := range s.Calls[:s.NCalls] {
		if d.Card == c {
			left--
		}
	}
	return left
}

// Known is the public landlord team: the landlord and the revealed friends.
func (s *State) Known() uint16 { return s.Friends | 1<<s.Landlord }

// Holders are the seats, apart from the landlord, that hold a card.
func (s *State) Holders(c Card) (who uint16) {
	for p := 0; p < s.Cfg.Players; p++ {
		if p != int(s.Landlord) && s.Hands[p][c] > 0 {
			who |= 1 << p
		}
	}
	return
}

// notice records what everyone learns from a follow, before it can take the
// trick. in is how many of the cards are of the led suit, key the play's strength.
func (s *State) notice(p int8, cards *Play, in, key int) {
	g := s.Lead.Suit
	if in < int(s.Lead.N) {
		s.Void[p] |= 1 << g
		for _, c := range s.Ctx.Cards[g] {
			s.Held[p][c] = 0 // the last ones are being played now
		}
	} else if s.Lead.G[0].W >= 2 {
		pair := false
		for i, c := range cards.C[1:cards.N] {
			pair = pair || c == cards.C[i]
		}
		if !pair {
			s.NoPair[p] |= 1 << g
		}
	}
	known, t := s.Known(), &s.Tells[p]
	if known>>p&1 == 1 {
		return
	}
	if in > 0 && s.NCalls > 0 && s.Ctx.Group[s.Calls[0].Card] == g && s.withheld(cards) {
		t[Passed]++
	}
	pts, ll := int16(cards.Points()), known>>s.BestSeat&1 == 1
	switch {
	case key > s.BestKey && ll:
		t[Took]++
	case key > s.BestKey:
		t[TookOther]++
	case !ll:
		t[FedOther] += pts
	case pts > 0:
		t[Fed] += pts
	default:
		t[Starved]++
	}
}

// withheld reports whether a play leaves out an open called card.
func (s *State) withheld(cards *Play) bool {
	for i, c := range s.Calls[:s.NCalls] {
		if s.Slots[i] < 0 && !slices.Contains(cards.Cards(), c.Card) {
			return true
		}
	}
	return false
}

// noticeLead is notice for the seat that leads.
func (s *State) noticeLead(p int8, cards *Play) {
	if s.Known()>>p&1 == 1 || s.NCalls == 0 {
		return
	}
	switch g := s.Lead.Suit; {
	case g == Trump:
		s.Tells[p][LedTrump]++
	case g != s.Ctx.Group[s.Calls[0].Card]:
		s.Tells[p][LedOther]++
	case s.withheld(cards):
		s.Tells[p][LedCalled]++
	}
}

func (s *State) endTrick() {
	w := s.BestSeat
	s.PointsWon[w] += s.TrickPts
	s.TrickNo++
	for i := 0; i < int(s.NCalls); i++ {
		if s.Slots[i] >= 0 && s.Slots[i] != s.Landlord {
			s.Friends |= 1 << s.Slots[i]
		}
	}
	s.TrickN = 0
	s.Leader, s.ToAct = w, w
	if s.HandN[w] == 0 {
		s.score(w)
		s.Phase = Done
	}
}
