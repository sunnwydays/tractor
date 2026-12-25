package server

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ffl/internal/game"
	"ffl/internal/lab"
)

// styles turns a comma-separated list of characters into their strategies.
func styles(list string) ([]lab.Strategy, error) {
	var out []lab.Strategy
	for _, n := range strings.Split(list, ",") {
		c, ok := lab.FindCharacter(n)
		if !ok {
			return nil, fmt.Errorf("nobody here is called %q", n)
		}
		s, err := lab.Parse(c.Spec)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

type day struct {
	lab.Generation
	Next    []float64 `json:"next"` // shares after everybody has switched
	Seconds float64   `json:"seconds"`
	Error   string    `json:"error,omitempty"`
	Over    bool      `json:"over"`
}

// town streams the days of a town whose people copy the characters who do well.
// It starts from the given shares, so the page can stop, change them and go on.
func town(w http.ResponseWriter, r *http.Request) {
	push := stream(w)
	q := r.URL.Query()
	cfg, err := game.NewConfig(num(r, "players", 7, 7, 9))
	if err != nil {
		push(day{Error: err.Error()})
		return
	}
	who, err := styles(q.Get("who"))
	if err != nil {
		push(day{Error: err.Error()})
		return
	}
	t := &lab.Town{Cfg: cfg, Who: who, Deals: num(r, "deals", 400, 20, 5000), Press: 4, Mutate: 0.01, Seed: uint64(num(r, "seed", 1, 0, 1<<40))}
	total := 0.0
	for _, s := range strings.Split(q.Get("share"), ",") {
		x, err := strconv.ParseFloat(s, 64)
		if err != nil || !(x >= 0 && x <= 1000) {
			push(day{Error: "bad shares"})
			return
		}
		t.Share = append(t.Share, x)
		total += x
	}
	if len(t.Share) != len(who) || total == 0 {
		push(day{Error: "every style needs a share"})
		return
	}
	for i := range t.Share {
		t.Share[i] /= total
	}
	start := time.Now()
	for n := num(r, "days", 60, 1, 500); n > 0; n-- {
		g := t.Step(r.Context())
		if r.Context().Err() != nil {
			return
		}
		push(day{Generation: g, Next: append([]float64(nil), t.Share...), Seconds: time.Since(start).Seconds(), Over: n == 1})
	}
}
