package lab

import (
	"context"
	"math/rand/v2"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
)

// maxRounds ends a match that nobody manages to win.
const maxRounds = 500

// Match is one whole match, from the first deal until somebody defends A.
type Match struct {
	Winner    int     `json:"winner"`    // -1 if it was cut off
	Levels    [][]int `json:"levels"`    // before the first round, then after each
	Landlord  []int   `json:"landlord"`  // by round
	Defended  []bool  `json:"defended"`  // by round: the landlord team won
	Penalties int     `json:"penalties"` // landlords thrown back from J
}

// PlayMatch plays one match with a bot per seat.
func PlayMatch(cfg *game.Config, seats []Strategy, seed uint64) *Match {
	n := cfg.Players
	m := &Match{Winner: -1}
	eligible := uint16(0)
	levels := make([]int, n)
	for i := range levels {
		levels[i] = cfg.StartLevel
	}
	m.Levels = append(m.Levels, levels)
	for round := 0; round < maxRounds; round++ {
		deal := seed*1000 + uint64(round)
		s := game.NewRound(cfg, deal, levels, eligible, round%n)
		bots := make([]bot.Bot, n)
		for i := range bots {
			bots[i] = seats[i].Make(deal*16 + uint64(i))
		}
		Play(s, func(v game.View) bot.Bot { return bots[v.Seat] })
		r := s.Result
		levels, eligible = r.NewLevels, r.NextEligible
		m.Levels = append(m.Levels, levels)
		m.Landlord, m.Defended = append(m.Landlord, int(s.Landlord)), append(m.Defended, r.LandlordWon)
		if r.JPenalty {
			m.Penalties++
		}
		if r.GameWinner >= 0 {
			m.Winner = r.GameWinner
			break
		}
	}
	return m
}

const topLevel = 14

// Matches sums up many matches.
type Matches struct {
	N          int   `json:"n"`
	Unfinished int   `json:"unfinished"`
	Length     []int `json:"length"` // matches by number of rounds
	Rounds     int   `json:"rounds"`
	Penalties  int   `json:"penalties"`
	// By level: rounds a player spends there, and times they arrive.
	Spent [topLevel + 1]int `json:"spent"`
	// By player: matches won and landlord rounds.
	Wins     []int `json:"wins"`
	Declared []int `json:"declared"`
	Defended []int `json:"defended"`
	// Equity[mine][best other]: how often a player went on to win from there, and
	// how often that came up.
	Won   [topLevel + 1][topLevel + 1]int `json:"won"`
	Stood [topLevel + 1][topLevel + 1]int `json:"stood"`
}

func (m *Matches) add(x *Match, who []int) {
	m.N++
	n := len(who)
	if m.Wins == nil {
		m.Wins, m.Declared, m.Defended = make([]int, n), make([]int, n), make([]int, n)
		m.Length = make([]int, maxRounds+1)
	}
	rounds := len(x.Levels) - 1
	m.Rounds += rounds
	m.Length[rounds]++
	m.Penalties += x.Penalties
	if x.Winner < 0 {
		m.Unfinished++
	} else {
		m.Wins[who[x.Winner]]++
	}
	for r := 0; r < rounds; r++ {
		l := who[x.Landlord[r]]
		m.Declared[l]++
		if x.Defended[r] {
			m.Defended[l]++
		}
		row := x.Levels[r]
		for p, mine := range row {
			m.Spent[mine]++
			best := 0
			for q, other := range row {
				if q != p {
					best = max(best, other)
				}
			}
			m.Stood[mine][best]++
			if p == x.Winner {
				m.Won[mine][best]++
			}
		}
	}
}

func (m *Matches) merge(o *Matches) {
	if o.N == 0 {
		return
	}
	if m.Wins == nil {
		*m = *o
		return
	}
	m.N += o.N
	m.Unfinished += o.Unfinished
	m.Rounds += o.Rounds
	m.Penalties += o.Penalties
	for i, x := range o.Length {
		m.Length[i] += x
	}
	for i := range o.Wins {
		m.Wins[i] += o.Wins[i]
		m.Declared[i] += o.Declared[i]
		m.Defended[i] += o.Defended[i]
	}
	for a := range o.Spent {
		m.Spent[a] += o.Spent[a]
		for b := range o.Won[a] {
			m.Won[a][b] += o.Won[a][b]
			m.Stood[a][b] += o.Stood[a][b]
		}
	}
}

// shuffle gives the player of each seat for one match.
func shuffle(n int, seed uint64) []int { return rand.New(rand.NewPCG(seed, 23)).Perm(n) }

func seated(players []Strategy, who []int) []Strategy {
	out := make([]Strategy, len(players))
	for s, p := range who {
		out[s] = players[p]
	}
	return out
}

// PlayMatches plays n matches with the players shuffled to random seats. Wins
// and the other counts are by player, in the order given. progress may be nil.
func PlayMatches(ctx context.Context, cfg *game.Config, players []Strategy, from uint64, n int, progress func(m *Matches)) *Matches {
	total := &Matches{}
	var mu sync.Mutex
	Parallel(ctx, n, max(1, min(8, n/100)), func(lo, hi int) {
		mine := &Matches{}
		for i := lo; i < hi && ctx.Err() == nil; i++ {
			seed := from + uint64(i)
			who := shuffle(len(players), seed)
			mine.add(PlayMatch(cfg, seated(players, who), seed), who)
		}
		mu.Lock()
		defer mu.Unlock()
		total.merge(mine)
		if progress != nil {
			progress(total)
		}
	})
	return total
}

// OneMatch is a single match of PlayMatches, told by player instead of by seat.
func OneMatch(cfg *game.Config, players []Strategy, seed uint64) *Match {
	who := shuffle(len(players), seed)
	m := PlayMatch(cfg, seated(players, who), seed)
	if m.Winner >= 0 {
		m.Winner = who[m.Winner]
	}
	for i, row := range m.Levels {
		turned := make([]int, len(row))
		for s, l := range row {
			turned[who[s]] = l
		}
		m.Levels[i] = turned
	}
	for i, l := range m.Landlord {
		m.Landlord[i] = who[l]
	}
	return m
}
