package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

// puzzles are the positions that "ff puzzles" found.
func puzzles(files fs.FS) func() ([]lab.Puzzle, error) {
	return sync.OnceValues(func() (out []lab.Puzzle, err error) {
		b, err := fs.ReadFile(files, "data/puzzles.json")
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("no puzzles yet. Run: ff puzzles")
		} else if err != nil {
			return nil, err
		}
		return out, json.Unmarshal(b, &out)
	})
}

type puzzleInfo struct {
	ID     int    `json:"id"`
	Kind   string `json:"kind"`
	Rating int    `json:"rating"`
}

// trick is a finished trick, or the one going on.
type trick struct {
	Plays   []seatPlay `json:"plays"`
	Winner  int        `json:"winner"` // -1 while it goes on
	Points  int        `json:"points"`
	Friends []int      `json:"friends"` // known when it ended
}

type puzzleView struct {
	puzzleInfo
	State   *reply       `json:"state"`
	Tricks  []trick      `json:"tricks"`
	Options []option     `json:"options"` // of a play, best first
	Friends []int        `json:"friends"` // still hidden
	Friend  []float64    `json:"friend"`  // what the bot in this seat believes, and why
	Tells   []game.Tells `json:"tells"`
	Weights []tellInfo   `json:"weights"`
}

// listPuzzles names the puzzles, without giving anything away.
func listPuzzles(load func() ([]lab.Puzzle, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ps, err := load()
		if err != nil {
			fail(w, http.StatusNotFound, err)
			return
		}
		out := []puzzleInfo{}
		for i, p := range ps {
			out = append(out, puzzleInfo{i, p.Kind, p.Rating})
		}
		send(w, out)
	}
}

// position rebuilds puzzle i as a table with the human to move.
func position(load func() ([]lab.Puzzle, error), r *http.Request) (*lab.Puzzle, *table, error) {
	ps, err := load()
	if err != nil {
		return nil, nil, err
	}
	if len(ps) == 0 {
		return nil, nil, fmt.Errorf("no puzzles yet. Run: ff puzzles")
	}
	p := &ps[num(r, "i", 0, 0, len(ps)-1)]
	states, acts, err := p.Steps()
	if err != nil {
		return nil, nil, err
	}
	names, err := around(states[0].Cfg.Players, nil)
	if err != nil {
		return nil, nil, err
	}
	t := &table{cfg: states[0].Cfg, seed: p.Seed, human: 0, names: names, s: &states[len(acts)]}
	for i := range acts {
		t.steps = append(t.steps, step{states[i], acts[i]})
	}
	return p, t, nil
}

func puzzle(load func() ([]lab.Puzzle, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, t, err := position(load, r)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		weights := bot.Default()
		v := t.s.View(0)
		out := puzzleView{puzzleInfo: puzzleInfo{num(r, "i", 0, 0, 1<<30), p.Kind, p.Rating}, State: t.reply(nil), Tricks: []trick{},
			Options: []option{}, Friends: append([]int{}, p.Friends...), Friend: bot.Suspicion(v, &weights),
			Tells: t.s.Tells[:t.cfg.Players], Weights: tellWeights()}
		for i := range t.steps {
			after := t.s
			if i+1 < len(t.steps) {
				after = &t.steps[i+1].before
			}
			e := describe(&t.steps[i].before, after, &t.steps[i].act)
			if e.Kind != "play" {
				continue
			}
			if e.Leads {
				out.Tricks = append(out.Tricks, trick{Winner: -1})
			}
			now := &out.Tricks[len(out.Tricks)-1]
			now.Plays = append(now.Plays, seatPlay{e.Seat, e.Cards})
			now.Winner, now.Points, now.Friends = e.Winner, e.Points, e.Friends
		}
		for _, o := range p.Options {
			a, err := o.Action()
			if err != nil {
				fail(w, http.StatusInternalServerError, err)
				return
			}
			out.Options = append(out.Options, option{Action: toJSON(&a), Note: note(v, &a), Win: o.Win, Points: o.Points, Behind: o.Behind, Shows: shows(v, &a)})
		}
		send(w, out)
	}
}

// tryPuzzle rates a play that isn't among a puzzle's options.
func tryPuzzle(load func() ([]lab.Puzzle, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, t, err := position(load, r)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		var j actionJSON
		if err := json.NewDecoder(r.Body).Decode(&j); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		a, err := j.action()
		if err == nil && !t.s.Legal(&a) {
			err = fmt.Errorf("%s", t.whyNot(&a))
		}
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		b := bot.NewSearch(bot.Default(), 400, t.seed) // as the other options were rated
		b.Workers = workers()
		x := t.advise(b, t.s, &a)
		send(w, x.Options[x.Chosen])
	}
}
