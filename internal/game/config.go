package game

import "fmt"

// Config holds every house-rule option from game_rules.md.
type Config struct {
	Players int `json:"players"`
	Decks   int `json:"decks"`
	Kitty   int `json:"kitty"`
	Friends int `json:"friends"`

	StartLevel   int   `json:"startLevel"`
	MustDefend   []int `json:"mustDefend"`
	FriendsPass  bool  `json:"friendsPassMustDefend"`
	JPenalty     bool  `json:"jPenalty"`
	NoFaceRedeal bool  `json:"noFaceRedeal"`
	AllowSolo    bool  `json:"allowSolo"`
	SoloMult     int   `json:"soloMult"`
	// AliveWaste: on an alive call the landlord's own copy counts and wastes
	// the slot. House rule is false: it doesn't count.
	AliveWaste  bool `json:"aliveWaste"`
	SplitTriple bool `json:"splitTriple"` // must split a triple to follow a pair

	KittySingle  int `json:"kittySingle"`
	KittyPair    int `json:"kittyPair"`
	KittyTriple  int `json:"kittyTriple"`
	KittyTractor int `json:"kittyTractor"`

	// Rows are the lowest peasant points of each result: landlord +3, +2, +1,
	// peasants win +0, +1, +2, +3.
	Rows [7]int `json:"rows"`
}

var rowGain = [7]int{3, 2, 1, 0, 1, 2, 3}

const firstPeasantRow = 3

// NewConfig returns the house rules for 7, 8 or 9 players.
func NewConfig(players int) (*Config, error) {
	table := map[int][3]int{7: {3, 8, 2}, 8: {3, 10, 3}, 9: {3, 9, 3}}
	t, ok := table[players]
	if !ok {
		return nil, fmt.Errorf("no setup for %d players (7, 8 or 9)", players)
	}
	step := 20 * t[0]
	c := &Config{
		Players: players, Decks: t[0], Kitty: t[1], Friends: t[2],
		StartLevel: 3, MustDefend: []int{10, 11, 14}, FriendsPass: true, JPenalty: true,
		NoFaceRedeal: true, AllowSolo: true, SoloMult: 2,
		KittySingle: 2, KittyPair: 4, KittyTriple: 4, KittyTractor: 4,
	}
	c.SetTarget(2 * step)
	return c, nil
}

// SetTarget makes the peasants win from target points on. The other results
// keep their distances.
func (c *Config) SetTarget(target int) {
	step := 20 * c.Decks
	c.Rows = [7]int{0, 5, target - step, target, target + step, target + 2*step, target + 3*step}
}

func MustConfig(players int) *Config {
	c, err := NewConfig(players)
	if err != nil {
		panic(err)
	}
	return c
}

func (c *Config) HandSize() int { return (c.Decks*NumTypes - c.Kitty) / c.Players }

func (c *Config) mustDefend(level int) bool {
	for _, l := range c.MustDefend {
		if l == level {
			return true
		}
	}
	return false
}

func (c *Config) kittyMult(w, l uint8) int {
	switch {
	case l >= 2:
		return c.KittyTractor
	case w == 1:
		return c.KittySingle
	case w == 2:
		return c.KittyPair
	}
	return c.KittyTriple
}
