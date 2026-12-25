package tutor

import (
	"fmt"

	"ffl/internal/game"
	"ffl/internal/lab"
)

// First is the round that the first lesson shows. Find looked through 3 million
// rounds for it: a bit of everything, no blunder, and open until the last trick.
const First = 824440

// NewBook writes the lessons. The asides take some of their numbers from the report.
func NewBook(cfg *game.Config, seed uint64, r *lab.Report) Book {
	l := Round(cfg, seed, Measure(cfg, r))
	l.Title = "A whole round"
	l.About = fmt.Sprintf("%s players and one round, from the first card to the score. The players are bots. They remember every card, and thousands of practice rounds have shaped their habits.", capital(number(cfg.Players)))
	l.More = []Link{
		{"See who suspected whom in this round", fmt.Sprintf("#watch?seed=%d&bots=rules&tab=minds", seed)},
		{"Play a round yourself", "#play"},
	}
	return Book{Rules: rules(cfg), Ideas: ideas(), Lessons: []Lesson{l}}
}
