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
	m := Measure(cfg, r)
	l := Round(cfg, seed, m)
	l.ID, l.Title, l.Line, l.Cover = "round", "A whole round", "Everything together, from the first card to the score", []int{-1, -1, -1, -1, -1}
	l.About = fmt.Sprintf("%s players and one round, from the first card to the score. The players are bots. They remember every card, and thousands of practice rounds have shaped their habits.", capital(number(cfg.Players)))
	l.More = []Link{
		{"See who suspected whom in this round", fmt.Sprintf("#watch?seed=%d&bots=rules&tab=minds", seed)},
		{"Play a round yourself", "#play"},
	}
	return Book{
		Title:   "Learn Finding Friends",
		About:   "Short lessons on real rounds, and then a whole one to watch. You can stop anywhere, turn over any hand, and ask why somebody made a move.",
		Rules:   rules(cfg),
		Words:   words(),
		Ideas:   ideas(),
		Lessons: append(short(cfg, m), l),
	}
}
