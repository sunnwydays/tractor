// Package game is the rules engine: cards, trump order, play rules, scoring and
// round state. It is a port of the Python reference in engine/, checked against
// it by TestParity.
package game

import (
	"fmt"
	"strconv"
	"strings"
)

// Card names a card type 0..53: suit*13 + rank-2, then the two jokers.
type Card = uint8

const (
	SmallJoker = 52
	BigJoker   = 53
	NumTypes   = 54
	Trump      = 4 // effective suit of trumps; off suits are 0..3
	MaxPlayers = 9
	MaxLevels  = 18 // most distinct orders in one effective suit
	NoTrump    = -1
)

const suitSymbols = "♠♥♣♦"

var pointsOf, rankOf, printedSuit [NumTypes]uint8

func init() {
	for c := 0; c < SmallJoker; c++ {
		r := c%13 + 2
		rankOf[c] = uint8(r)
		printedSuit[c] = uint8(c / 13)
		switch r {
		case 5:
			pointsOf[c] = 5
		case 10, 13:
			pointsOf[c] = 10
		}
	}
	printedSuit[SmallJoker], printedSuit[BigJoker] = 9, 9
	for r := 2; r <= 14; r++ {
		for s := -1; s < 4; s++ {
			ctxCache[r][s+1] = buildCtx(r, s)
		}
	}
}

func MakeCard(suit, rank int) Card { return Card(suit*13 + rank - 2) }
func Points(c Card) int            { return int(pointsOf[c]) }
func Rank(c Card) int              { return int(rankOf[c]) } // 0 for jokers
func PrintedSuit(c Card) int       { return int(printedSuit[c]) }

func RankName(r int) string {
	switch r {
	case 11:
		return "J"
	case 12:
		return "Q"
	case 13:
		return "K"
	case 14:
		return "A"
	}
	return strconv.Itoa(r)
}

func SuitName(s int) string {
	if s < 0 || s > 3 {
		return "NT"
	}
	return string([]rune(suitSymbols)[s])
}

func CardName(c Card) string {
	switch c {
	case SmallJoker:
		return "SJ"
	case BigJoker:
		return "BJ"
	}
	return RankName(Rank(c)) + SuitName(PrintedSuit(c))
}

// ParseCard reads "AS", "10h", "SJ", "BJ".
func ParseCard(t string) (Card, error) {
	t = strings.ToUpper(strings.TrimSpace(t))
	if t == "SJ" {
		return SmallJoker, nil
	}
	if t == "BJ" {
		return BigJoker, nil
	}
	if len(t) < 2 {
		return 0, fmt.Errorf("unknown card %q", t)
	}
	s := strings.IndexByte("SHCD", t[len(t)-1])
	r := 0
	switch h := t[:len(t)-1]; h {
	case "J":
		r = 11
	case "Q":
		r = 12
	case "K":
		r = 13
	case "A":
		r = 14
	default:
		r, _ = strconv.Atoi(h)
	}
	if s < 0 || r < 2 || r > 14 {
		return 0, fmt.Errorf("unknown card %q", t)
	}
	return MakeCard(s, r), nil
}

// Ctx is everything that depends on the trump rank and suit: each card's
// effective suit and its order inside it. Two cards chain in a tractor exactly
// when their orders differ by one.
type Ctx struct {
	Rank  int
	Suit  int // NoTrump for 无主
	Group [NumTypes]uint8
	Order [NumTypes]uint8
	// Lev[g][o] lists the card types of effective suit g at order o.
	Lev   [5][MaxLevels][]Card
	NLev  [5]int
	Cards [5][]Card // types of g, low to high
}

var ctxCache [15][5]*Ctx

// GetCtx returns the shared context for a trump rank and suit (NoTrump = 无主).
func GetCtx(rank, suit int) *Ctx { return ctxCache[rank][suit+1] }

func buildCtx(rank, suit int) *Ctx {
	x := &Ctx{Rank: rank, Suit: suit}
	special := []int{2, rank}
	if rank == 2 {
		special = special[:1]
	}
	for c := range x.Group {
		x.Group[c] = Trump
	}
	level := 0
	for r := 2; r <= 14; r++ {
		if r == 2 || r == rank {
			continue
		}
		for s := 0; s < 4; s++ {
			c := MakeCard(s, r)
			if s != suit {
				x.Group[c] = uint8(s)
			}
			x.Order[c] = uint8(level)
		}
		level++
	}
	if suit == NoTrump {
		level = 0
	}
	for _, r := range special {
		for s := 0; s < 4; s++ {
			if s != suit {
				x.Order[MakeCard(s, r)] = uint8(level)
			}
		}
		level++
		if suit != NoTrump {
			x.Order[MakeCard(suit, r)] = uint8(level)
			level++
		}
	}
	x.Order[SmallJoker] = uint8(level)
	x.Order[BigJoker] = uint8(level + 1)
	for c := Card(0); c < NumTypes; c++ {
		g, o := x.Group[c], int(x.Order[c])
		x.Lev[g][o] = append(x.Lev[g][o], c)
		if o+1 > x.NLev[g] {
			x.NLev[g] = o + 1
		}
	}
	for g := range x.Lev {
		for o := 0; o < x.NLev[g]; o++ {
			x.Cards[g] = append(x.Cards[g], x.Lev[g][o]...)
		}
	}
	return x
}

func (x *Ctx) IsTrump(c Card) bool { return x.Group[c] == Trump }

// Hand counts copies per card type.
type Hand [NumTypes]uint8

func (h *Hand) Count() int {
	n := 0
	for _, k := range h {
		n += int(k)
	}
	return n
}

func (h *Hand) Points() int {
	n := 0
	for c, k := range h {
		n += int(k) * int(pointsOf[c])
	}
	return n
}

func (h *Hand) List() []Card {
	out := make([]Card, 0, 32)
	for c, k := range h {
		for ; k > 0; k-- {
			out = append(out, Card(c))
		}
	}
	return out
}

func HandOf(cards ...Card) Hand {
	var h Hand
	for _, c := range cards {
		h[c]++
	}
	return h
}

// Play is a small sorted set of cards, held by value so simulations don't allocate.
type Play struct {
	N uint8
	C [25]Card
}

func PlayOf(cards ...Card) Play {
	var p Play
	for _, c := range cards {
		p.Add(c, 1)
	}
	return p
}

// Add inserts k copies of c, keeping the cards sorted.
func (p *Play) Add(c Card, k int) {
	for ; k > 0; k-- {
		i := int(p.N)
		for i > 0 && p.C[i-1] > c {
			p.C[i] = p.C[i-1]
			i--
		}
		p.C[i] = c
		p.N++
	}
}

func (p *Play) Cards() []Card { return p.C[:p.N] }

func (p *Play) Points() int {
	n := 0
	for _, c := range p.C[:p.N] {
		n += int(pointsOf[c])
	}
	return n
}

func (p Play) String() string {
	s := make([]string, p.N)
	for i, c := range p.Cards() {
		s[i] = CardName(c)
	}
	return strings.Join(s, " ")
}
