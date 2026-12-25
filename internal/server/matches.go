package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"ffl/internal/game"
	"ffl/internal/lab"
)

// stream opens a run of server-sent events and returns how to send one.
func stream(w http.ResponseWriter) func(any) {
	w.Header().Set("Content-Type", "text/event-stream")
	flush, _ := w.(http.Flusher)
	return func(v any) {
		b, _ := json.Marshal(v)
		fmt.Fprintf(w, "data: %s\n\n", b)
		if flush != nil {
			flush.Flush()
		}
	}
}

// matchTable reads who plays and on which rules.
func matchTable(r *http.Request) (*game.Config, []lab.Strategy, error) {
	out, err := styles(r.URL.Query().Get("who"))
	if err != nil {
		return nil, nil, err
	}
	cfg, err := game.NewConfig(len(out))
	if err != nil {
		return nil, nil, err
	}
	cfg.StartLevel = num(r, "start", cfg.StartLevel, 3, 14)
	cfg.JPenalty = num(r, "jpenalty", 1, 0, 1) == 1
	if num(r, "defend", 1, 0, 1) == 0 {
		cfg.MustDefend = nil
	}
	cfg.SetTarget(num(r, "target", cfg.Rows[3], 60, 200))
	return cfg, out, nil
}

type matchProgress struct {
	Done    int          `json:"done"`
	N       int          `json:"n"`
	Seconds float64      `json:"seconds"`
	Sum     *lab.Matches `json:"sum"`
	Error   string       `json:"error,omitempty"`
}

// matches streams the results of many whole matches.
func matches(w http.ResponseWriter, r *http.Request) {
	push := stream(w)
	cfg, table, err := matchTable(r)
	if err != nil {
		push(matchProgress{Error: err.Error()})
		return
	}
	n := num(r, "n", 1000, 10, 50000)
	from := uint64(num(r, "seed", 1, 0, 1<<40))
	start, last := time.Now(), time.Time{}
	sum := lab.PlayMatches(r.Context(), cfg, table, from, n, func(m *lab.Matches) {
		if time.Since(last) > 200*time.Millisecond {
			last = time.Now()
			push(matchProgress{Done: m.N, N: n, Seconds: time.Since(start).Seconds(), Sum: m})
		}
	})
	push(matchProgress{Done: sum.N, N: n, Seconds: time.Since(start).Seconds(), Sum: sum})
}

// match plays one match, for the race.
func match(w http.ResponseWriter, r *http.Request) {
	cfg, table, err := matchTable(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	send(w, lab.OneMatch(cfg, table, uint64(num(r, "seed", 1, 0, 1<<40))))
}
