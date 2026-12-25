// Package server is the local web app: play with a coach, watch rounds, and run
// lab experiments.
package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"runtime"
	"strconv"
	"sync"

	"ffl/internal/bot"
	"ffl/internal/game"
	"ffl/internal/lab"
)

type Server struct {
	mu    sync.Mutex
	games map[string]*table
	order []string // oldest first
}

const maxGames = 50

func New(static fs.FS) http.Handler {
	s := &Server{games: map[string]*table{}}
	m := http.NewServeMux()
	m.HandleFunc("POST /api/new", s.newGame)
	m.HandleFunc("GET /api/view", s.on(func(t *table, r *http.Request) (any, error) { return t.reply(nil), nil }))
	m.HandleFunc("POST /api/act", s.on((*table).act))
	m.HandleFunc("POST /api/next", s.on((*table).nextRound))
	m.HandleFunc("GET /api/coach", s.on((*table).coach))
	m.HandleFunc("GET /api/review", s.on((*table).review))
	m.HandleFunc("GET /api/replay", s.on(func(t *table, r *http.Request) (any, error) {
		if t.s.Phase != game.Done {
			return nil, fmt.Errorf("the round is still going")
		}
		return t.replay(), nil
	}))
	m.HandleFunc("GET /api/chance", s.on((*table).chance))
	m.HandleFunc("GET /api/experiment", experiment)
	m.HandleFunc("GET /api/weights", func(w http.ResponseWriter, r *http.Request) {
		d := bot.Default()
		out := []map[string]any{}
		for i, n := range bot.Names() {
			out = append(out, map[string]any{"name": n, "value": d.Get(i), "doc": bot.Doc(i)})
		}
		send(w, out)
	})
	m.Handle("GET /", http.FileServerFS(static))
	return local(m)
}

// local refuses requests that other web pages could trigger.
func local(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			http.Error(w, "cross-site request", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

func send(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// on finds the table of a request and locks it.
func (s *Server) on(f func(*table, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		t := s.games[r.URL.Query().Get("id")]
		s.mu.Unlock()
		if t == nil {
			fail(w, http.StatusNotFound, fmt.Errorf("that game is gone; start a new one"))
			return
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		v, err := f(t, r)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		send(w, v)
	}
}

type newRequest struct {
	Players int    `json:"players"`
	Seed    uint64 `json:"seed"` // 0 = random
	Bots    string `json:"bots"`
	Watch   bool   `json:"watch"` // no human: play the round out at once
	Level   int    `json:"level"` // starting level, 0 = the house rule
}

func (s *Server) newGame(w http.ResponseWriter, r *http.Request) {
	var q newRequest
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	cfg, err := game.NewConfig(q.Players)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	st, err := lab.Parse(q.Bots)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if q.Seed == 0 {
		q.Seed = uint64(rand.IntN(1_000_000)) + 1
	}
	if q.Level != 0 && (q.Level < 3 || q.Level > 14) {
		fail(w, http.StatusBadRequest, fmt.Errorf("levels go from 3 to A"))
		return
	}
	t := &table{id: strconv.FormatUint(rand.Uint64(), 36), cfg: cfg, seed: q.Seed, human: 0, strategy: st}
	if q.Watch {
		t.human = -1
	}
	for i := 0; i < cfg.Players; i++ {
		t.levels = append(t.levels, max(q.Level, cfg.StartLevel))
	}
	s.mu.Lock()
	s.games[t.id] = t
	s.order = append(s.order, t.id)
	if len(s.order) > maxGames {
		delete(s.games, s.order[0])
		s.order = s.order[1:]
	}
	s.mu.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	send(w, t.deal())
}

func workers() int { return max(1, runtime.GOMAXPROCS(0)-1) }
