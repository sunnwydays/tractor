package game

import "slices"

// Result is a scored round.
type Result struct {
	TrickPoints  int    `json:"trickPoints"` // won in tricks by the final peasants
	KittyPoints  int    `json:"kittyPoints"` // face value of the buried cards
	KittyMult    int    `json:"kittyMult"`   // 0 when the landlord team won the last trick
	Points       int    `json:"points"`      // peasant total
	Row          int    `json:"row"`         // index into Config.Rows
	LandlordWon  bool   `json:"landlordWon"`
	BaseGain     int    `json:"baseGain"`
	Gain         int    `json:"gain"` // after the solo multiplier
	Team         []int  `json:"team"` // landlord first, then friends by seat
	NewLevels    []int  `json:"newLevels"`
	NextEligible uint16 `json:"nextEligible"`
	GameWinner   int    `json:"gameWinner"` // -1 = the match goes on
	JPenalty     bool   `json:"jPenalty"`
}

// AdvanceLevel steps up gain levels, capped at A. It stops on reaching a
// must-defend level and leaves one only on the first step, if allowed.
func (c *Config) AdvanceLevel(level, gain int, canPass bool) int {
	for i := 0; i < gain && level < 14; i++ {
		if c.mustDefend(level) && (i > 0 || !canPass) {
			break
		}
		level++
	}
	return level
}

func (s *State) score(last int8) {
	c, n, l := s.Cfg, s.Cfg.Players, int(s.Landlord)
	r := &Result{GameWinner: -1, KittyPoints: s.Buried.Points(), Team: []int{l}}
	team := uint16(1)<<l | s.Friends
	for i := 0; i < n; i++ {
		r.NewLevels = append(r.NewLevels, int(s.Levels[i]))
		if team>>i&1 == 0 {
			r.TrickPoints += int(s.PointsWon[i])
		} else if i != l {
			r.Team = append(r.Team, i)
		}
	}
	if team>>last&1 == 0 {
		r.KittyMult = c.kittyMult(s.Lead.G[0].W, s.Lead.G[0].L)
	}
	r.Points = r.TrickPoints + r.KittyPoints*r.KittyMult
	for i, min := range c.Rows {
		if r.Points >= min {
			r.Row = i
		}
	}
	r.BaseGain = rowGain[r.Row]
	r.Gain = r.BaseGain
	r.LandlordWon = r.Row < firstPeasantRow
	if r.LandlordWon {
		if s.Solo {
			r.Gain *= c.SoloMult
		}
		for _, p := range r.Team {
			r.NewLevels[p] = c.AdvanceLevel(int(s.Levels[p]), r.Gain, p == l || c.FriendsPass)
		}
		r.NextEligible = team
		if s.Ctx.Rank == 14 {
			r.GameWinner = l
		}
	} else {
		r.NextEligible = (1<<n - 1) &^ team
		for i := 0; i < n; i++ {
			if team>>i&1 == 0 {
				r.NewLevels[i] = c.AdvanceLevel(int(s.Levels[i]), r.Gain, false)
			}
		}
		if c.JPenalty && s.Ctx.Rank == 11 {
			r.JPenalty = true
			r.NewLevels[l] = c.StartLevel
			for _, p := range r.Team[1:] {
				r.NewLevels[p] = max(c.StartLevel, int(s.Levels[p])/2)
			}
		}
	}
	s.Result = r
}

// Swing is a round's worth to the landlord team: the levels it gained, or minus
// the levels the peasants gained. A peasant win without levels counts as half a
// level, for taking over the deal.
func (r *Result) Swing() float64 {
	switch {
	case r.LandlordWon:
		return float64(r.Gain)
	case r.Gain == 0:
		return -0.5
	}
	return -float64(r.Gain)
}

// OnTeam reports whether a seat ended up on the landlord team.
func (r *Result) OnTeam(seat int) bool { return slices.Contains(r.Team, seat) }

// SwingFor is Swing seen from one seat.
func (r *Result) SwingFor(seat int) float64 {
	if r.OnTeam(seat) {
		return r.Swing()
	}
	return -r.Swing()
}
