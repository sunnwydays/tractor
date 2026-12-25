package bot

import (
	"fmt"
	"reflect"
	"strings"

	"ffl/internal/game"
)

// Weights is a strategy: every judgement of the rule-based bot as a number.
// Card values are on the scale of trick points (a 10 is worth 10).
type Weights struct {
	// Declaring. Strength is the trump strength projected to a full hand.
	DeclareAt    float64 `doc:"strength needed while cards are still coming"`
	DeclareLast  float64 `doc:"strength needed once every card is dealt and nobody has declared"`
	DeclareOver  float64 `doc:"extra strength needed to override someone"`
	DeclareNT    float64 `doc:"extra strength needed for no-trump"`
	DeclareCount float64 `doc:"extra strength per copy shown when choosing"`
	DeclareJ     float64 `doc:"extra strength needed at level J, where losing as landlord costs you your levels"`
	DeclareA     float64 `doc:"extra strength needed at level A, where you must win as landlord"`

	// Burying.
	BuryVoid  float64 `doc:"worth of each off suit left empty"`
	BuryPoint float64 `doc:"cost per point buried"`
	BuryAce   float64 `doc:"cost of burying an off-suit ace"`
	BuryHigh  float64 `doc:"cost of burying other high off-suit cards"`
	BuryPair  float64 `doc:"cost of burying from a pair"`

	// Calling friends.
	CallRank float64 `doc:"worth per rank step"`
	CallDead float64 `doc:"worth of a dead call"`
	CallSame float64 `doc:"worth of calling the same card twice"`
	CallLen  float64 `doc:"worth per card held in the called suit"`
	CallHeld float64 `doc:"worth per copy of the called card held"`
	CallLate float64 `doc:"worth per copy skipped, as in calling only the 2nd ace"`
	SoloAt   float64 `doc:"go alone from this trump strength"`

	// What a card is worth keeping.
	KeepTrump float64 `doc:"the lowest trump"`
	KeepTop   float64 `doc:"extra for the big joker, falling off cubically"`
	KeepLate  float64 `doc:"how much more top trumps are worth near the end"`
	KeepBoss  float64 `doc:"an off-suit card nobody can beat in its suit"`
	KeepHigh  float64 `doc:"the highest beatable off-suit card, falling off quadratically"`
	KeepPoint float64 `doc:"share of its points a point card is worth in hand"`
	KeepPair  float64 `doc:"cost of breaking a pair or triple"`

	// Judging a trick.
	Expect    float64 `doc:"points each player still to act adds, per card"`
	Tempo     float64 `doc:"worth of winning the lead"`
	WillBeat  float64 `doc:"chance that an enemy who can beat in the suit does"`
	WillTrump float64 `doc:"chance that an enemy who can trump does, on an empty trick"`
	MateHelp  float64 `doc:"chance that a teammate takes a trick an enemy is winning"`
	VoidGain  float64 `doc:"worth of running out of an off suit while holding trumps"`
	Throw     float64 `doc:"least chance of success to try a throw"`

	// Leading.
	Fish     float64 `doc:"landlord leads the called suit to find friends"`
	DrawLL   float64 `doc:"landlord team leads trumps, per card"`
	DrawP    float64 `doc:"peasants lead trumps, per card"`
	LeadLong float64 `doc:"worth per card held in the led off suit"`
	LeadMany float64 `doc:"worth per extra card in the lead"`
	Cash     float64 `doc:"leads a lone off-suit ace before anybody has led its suit"`

	// Friends.
	Reveal     float64 `doc:"hidden friend plays a called card"`
	RevealRace float64 `doc:"extra when somebody else could take the call"`
	Hedge      float64 `doc:"hidden friend allows for another copy taking the call: 0 never, 1 as often as it happens"`

	// Tells: how much each thing a player does speaks for them being a hidden
	// friend, in log odds. Fitted to simulated rounds with "ff tells".
	TellFed       float64 `doc:"each point given to a trick the landlord team is winning"`
	TellStarved   float64 `doc:"giving no points to such a trick"`
	TellTook      float64 `doc:"taking such a trick over"`
	TellFedOther  float64 `doc:"each point given to a trick somebody else is winning"`
	TellTookOther float64 `doc:"taking a trick over from somebody else"`
	TellPassed    float64 `doc:"following the called suit without a called card"`
	TellLedTrump  float64 `doc:"leading trumps"`
	TellLedCalled float64 `doc:"leading the called suit without a called card"`
	TellLedOther  float64 `doc:"leading another suit"`

	// Memory: 1 remembers, 0 forgets everything but the cards on the table.
	MemTrump float64 `doc:"1 remembers which trumps are gone, 0 forgets"`
	MemHigh  float64 `doc:"1 remembers which off-suit aces, kings and queens are gone, 0 forgets"`
	MemLow   float64 `doc:"1 remembers which other cards are gone, 0 forgets"`
	MemVoid  float64 `doc:"1 remembers who ran out of a suit or of pairs, 0 forgets"`
}

// Tells are the friend-guessing weights, one per game.Tell.
func (w *Weights) Tells() [game.NumTells]float64 {
	return [game.NumTells]float64{w.TellFed, w.TellStarved, w.TellTook, w.TellFedOther, w.TellTookOther,
		w.TellPassed, w.TellLedTrump, w.TellLedCalled, w.TellLedOther}
}

// Default is the best strategy found so far: hand-set, then tuned by self-play
// with "ff tune".
func Default() Weights {
	return Weights{
		DeclareAt: 8, DeclareLast: 0, DeclareOver: 1, DeclareNT: 1, DeclareCount: 0.3,
		BuryVoid: 6, BuryPoint: 0.6, BuryAce: 9, BuryHigh: 3, BuryPair: 3,
		CallRank: 4, CallDead: -1, CallSame: -8, CallLen: -3, CallHeld: -1.5, CallLate: -9, SoloAt: 99,
		KeepTrump: 2, KeepTop: 4.5, KeepLate: 1, KeepBoss: 5, KeepHigh: 2, KeepPoint: 0.5, KeepPair: 3.4,
		Expect: 1.5, Tempo: 2, WillBeat: 1, WillTrump: 0.4, MateHelp: 0.3, VoidGain: 3, Throw: 0.225,
		Fish: 4, DrawLL: 2, DrawP: -3, LeadLong: 0.2, LeadMany: 0.5,
		Reveal: 0.75, RevealRace: 0.75, Hedge: 0,
		TellFed: 0.026, TellStarved: -0.107, TellTook: 0.142, TellFedOther: -0.056, TellTookOther: 0.111,
		TellPassed: 0.241, TellLedTrump: 0.239, TellLedCalled: -0.508, TellLedOther: -0.38,
		MemTrump: 1, MemHigh: 1, MemLow: 1, MemVoid: 1,
	}
}

// Names lists the weights in order.
func Names() []string {
	t := reflect.TypeOf(Weights{})
	out := make([]string, t.NumField())
	for i := range out {
		out[i] = t.Field(i).Name
	}
	return out
}

// Get and Set reach a weight by its position in Names.
func (w *Weights) Get(i int) float64    { return reflect.ValueOf(w).Elem().Field(i).Float() }
func (w *Weights) Set(i int, x float64) { reflect.ValueOf(w).Elem().Field(i).SetFloat(x) }

// With returns a copy with changes such as "BuryVoid=0,Tempo=3".
func (w Weights) With(changes string) (Weights, error) {
	for _, part := range strings.FieldsFunc(changes, func(r rune) bool { return r == ',' || r == ' ' }) {
		name, val, _ := strings.Cut(part, "=")
		var x float64
		if _, err := fmt.Sscan(val, &x); err != nil {
			return w, fmt.Errorf("bad weight %q", part)
		}
		f := reflect.ValueOf(&w).Elem().FieldByName(name)
		if !f.IsValid() {
			return w, fmt.Errorf("unknown weight %q", name)
		}
		f.SetFloat(x)
	}
	return w, nil
}

// Doc says what a weight means.
func Doc(i int) string { return reflect.TypeOf(Weights{}).Field(i).Tag.Get("doc") }
