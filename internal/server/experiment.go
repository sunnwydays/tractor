package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"ffl/internal/game"
	"ffl/internal/lab"
)

// progress is a running or finished experiment on the wire.
type progress struct {
	Done    int     `json:"done"`
	N       int     `json:"n"`
	Diff    float64 `json:"diff"`
	CI      float64 `json:"ci"`
	BaseWin float64 `json:"baseWin"`
	VarWin  float64 `json:"varWin"`
	BasePts float64 `json:"basePts"`
	VarPts  float64 `json:"varPts"`
	Seconds float64 `json:"seconds"`
	Error   string  `json:"error,omitempty"`
}

// experiment streams a paired comparison as server-sent events.
func experiment(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	w.Header().Set("Content-Type", "text/event-stream")
	flush, _ := w.(http.Flusher)
	push := func(p progress) {
		b, _ := json.Marshal(p)
		fmt.Fprintf(w, "data: %s\n\n", b)
		if flush != nil {
			flush.Flush()
		}
	}
	cfg, err := game.NewConfig(num(r, "players", 7, 7, 9))
	if err != nil {
		push(progress{Error: err.Error()})
		return
	}
	e := lab.Experiment{Cfg: cfg, Scope: lab.Scope(q.Get("scope")), From: uint64(num(r, "seed", 7_000_000, 0, 1<<40)), N: num(r, "n", 10000, 100, 200000)}
	for _, p := range []struct {
		key string
		to  *lab.Strategy
	}{{"field", &e.Field}, {"base", &e.Base}, {"variant", &e.Variant}} {
		if *p.to, err = lab.Parse(q.Get(p.key)); err != nil {
			push(progress{Error: err.Error()})
			return
		}
	}
	known := false
	for _, s := range lab.Scopes {
		known = known || s == e.Scope
	}
	if !known {
		push(progress{Error: "unknown scope"})
		return
	}
	start, last := time.Now(), time.Time{}
	at := func(done int, c lab.Comparison) progress {
		return progress{done, e.N, c.Diff.Mean(), c.Diff.CI(), c.BaseWin.Mean(), c.VarWin.Mean(), c.BasePts.Mean(), c.VarPts.Mean(), time.Since(start).Seconds(), ""}
	}
	c := e.Run(r.Context(), func(done int, c lab.Comparison) {
		if time.Since(last) > 150*time.Millisecond {
			last = time.Now()
			push(at(done, c))
		}
	})
	push(at(e.N, c))
}
