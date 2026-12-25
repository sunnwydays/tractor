package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

// tellInfo is how much each tell weighs, in log odds.
type tellInfo struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
}

func tellWeights() []tellInfo {
	w := bot.Default()
	out := []tellInfo{}
	for i, x := range w.Tells() {
		out = append(out, tellInfo{lab.TellNames[i], x})
	}
	return out
}

// minds is what everybody believed, step by step: Sure[k][viewer][seat] is the
// chance in percent, by viewer, that seat is on the landlord team.
type minds struct {
	First   int            `json:"first"` // step of Sure[0]
	Sure    [][][]int      `json:"sure"`
	Tells   [][]game.Tells `json:"tells"` // by step and seat
	Weights []tellInfo     `json:"weights"`
}

func (t *table) minds(*http.Request) (any, error) {
	if t.s.Phase != game.Done {
		return nil, fmt.Errorf("the round is still going")
	}
	n, w := t.cfg.Players, bot.Default()
	out := minds{First: -1, Weights: tellWeights()}
	note := func(s *game.State) {
		row := make([][]int, n)
		for p := range row {
			for _, x := range bot.Suspicion(s.View(int8(p)), &w) {
				row[p] = append(row[p], int(100*x+0.5))
			}
		}
		out.Sure = append(out.Sure, row)
		out.Tells = append(out.Tells, append([]game.Tells(nil), s.Tells[:n]...))
	}
	for i := range t.steps {
		if s := &t.steps[i].before; s.Phase == game.PlayPhase {
			if out.First < 0 {
				out.First = i
			}
			note(s)
		}
	}
	note(t.s)
	return out, nil
}

// branch is an option of a past decision with what would have come of it.
type branch struct {
	option
	Points int  `json:"then"` // peasant points at the end, on the real cards
	Held   bool `json:"held"` // the landlord team would have won
	Taken  bool `json:"taken"`
}

// step finds a decision of the finished round by its number.
func (t *table) step(r *http.Request) (int, *step, error) {
	if t.s.Phase != game.Done {
		return 0, nil, fmt.Errorf("the round is still going")
	}
	i := num(r, "i", 0, 0, len(t.steps)-1)
	return i, &t.steps[i], nil
}

// whatIf rates the options somebody had, from what that seat knew, and plays
// each one out on the real cards.
func (t *table) whatIf(r *http.Request) (any, error) {
	i, st, err := t.step(r)
	if err != nil {
		return nil, err
	}
	a := t.advise(t.thinker(num(r, "worlds", 60, 8, 400)), &st.before, &st.act)
	bots := slices.Clone(t.bots)
	for i, b := range bots { // on instinct, or every option would take seconds
		if s, ok := b.(*bot.Search); ok && s.Net != nil {
			bots[i] = s.Net
		}
	}
	out := []branch{}
	for k, o := range a.Options {
		act, err := o.Action.action()
		if err != nil {
			return nil, err
		}
		s := st.before
		s.Do(&act)
		for s.Phase != game.Done {
			next := bots[s.ToAct].Act(s.View(s.ToAct))
			s.Do(&next)
		}
		out = append(out, branch{o, s.Result.Points, s.Result.LandlordWon, k == a.Chosen})
	}
	return map[string]any{"i": i, "seat": st.before.ToAct, "options": out}, nil
}

// fork starts a new round that goes like this one up to a step, takes another
// action there, and lets the bots play on.
func (s *Server) fork(w http.ResponseWriter, r *http.Request) {
	s.on(func(t *table, r *http.Request) (any, error) {
		i, st, err := t.step(r)
		if err != nil {
			return nil, err
		}
		var j actionJSON
		if err := json.NewDecoder(r.Body).Decode(&j); err != nil {
			return nil, err
		}
		act, err := j.action()
		if err != nil {
			return nil, err
		}
		state := st.before
		f := &table{id: newID(), cfg: t.cfg, seed: t.seed, round: t.round, human: t.human, auto: true, name: t.name, names: t.names, who: t.who,
			bots: t.bots, levels: t.levels, eligible: t.eligible, s: &state, steps: append([]step(nil), t.steps[:i]...)}
		if _, err := f.do(&act); err != nil {
			return nil, fmt.Errorf("%s", f.whyNot(&act))
		}
		f.run()
		s.add(f)
		return map[string]string{"id": f.id}, nil
	})(w, r)
}
