package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

type client struct {
	t *testing.T
	h http.Handler
}

func (c client) call(method, path string, body, out any) int {
	c.t.Helper()
	b, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, httptest.NewRequest(method, "/api/"+path, bytes.NewReader(b)))
	if out != nil && w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			c.t.Fatal(err)
		}
	}
	return w.Code
}

// A whole round through the API, taking the coach's best option each time.
func TestPlayARoundWithTheCoach(t *testing.T) {
	for _, players := range []int{7, 8, 9} {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			c := client{t, New(fstest.MapFS{})}
			var s reply
			if code := c.call("POST", "new", newRequest{Players: players, Seed: 11, Bots: "rules"}, &s); code != 200 {
				t.Fatal("new game failed", code)
			}
			id := "?id=" + s.ID
			for s.Phase != "done" {
				if s.ToAct != 0 {
					t.Fatalf("stopped at seat %d", s.ToAct)
				}
				if len(s.Buried) > 0 && s.Landlord != 0 {
					t.Fatal("the buried cards leaked")
				}
				if c.call("GET", "replay"+id, nil, nil) == 200 {
					t.Fatal("replay shows hidden cards mid-round")
				}
				var a advice
				if code := c.call("GET", "coach"+id+"&worlds=8", nil, &a); code != 200 || len(a.Options) == 0 {
					t.Fatal("no advice", code)
				}
				if c.call("POST", "act"+id, actionJSON{Kind: "play", Cards: []int{0, 13, 26, 39, 52}}, nil) == 200 {
					t.Fatal("an illegal play was accepted")
				}
				s = reply{}
				if code := c.call("POST", "act"+id, a.Options[0].Action, &s); code != 200 {
					t.Fatalf("the coach's option was refused: %+v", a.Options[0].Action)
				}
			}
			var steps []int
			if c.call("GET", "review"+id, nil, &steps); len(steps) == 0 {
				t.Fatal("nothing to review")
			}
			var rv struct{ Advice advice }
			c.call("GET", "review"+id+"&i="+itoa(steps[0])+"&worlds=8", nil, &rv)
			if rv.Advice.Chosen < 0 || rv.Advice.Verdict == "" {
				t.Fatalf("bad review %+v", rv)
			}
			var rp replay
			if c.call("GET", "replay"+id, nil, &rp); len(rp.Hands) != players || len(rp.Events) == 0 {
				t.Fatal("bad replay")
			}
			if code := c.call("POST", "next"+id, nil, &s); code != 200 || s.Round != 2 {
				t.Fatal("no second round", code)
			}
		})
	}
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

func TestCrossSiteRequestsAreRefused(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/new", bytes.NewReader([]byte(`{"players":7,"bots":"rules"}`)))
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	New(fstest.MapFS{}).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
}
