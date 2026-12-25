package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"ffl/internal/lab"
	"ffl/web"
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
			if code := c.call("POST", "new", newRequest{Players: players, Seed: 11, Bots: map[int]string{7: "characters", 8: "rules", 9: "learned"}[players]}, &s); code != 200 {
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
			var dup map[string]side
			if c.call("GET", "duplicate"+id, nil, &dup); dup["you"].Points != s.Result.Points || dup["bot"].Role == "" {
				t.Fatalf("bad comparison %+v", dup)
			}
			var m minds
			if c.call("GET", "minds"+id, nil, &m); len(m.Sure) != len(rp.Events)-m.First+1 || len(m.Sure[0]) != players {
				t.Fatalf("minds for %d steps from %d of %d", len(m.Sure), m.First, len(rp.Events))
			}
			// Every option of a past decision can be tried, and the changed round
			// ends the way it was announced.
			at := "&i=" + itoa(m.First+3)
			var wi struct{ Options []branch }
			if c.call("GET", "whatif"+id+at+"&worlds=8", nil, &wi); len(wi.Options) == 0 {
				t.Fatal("no options to try")
			}
			for _, o := range wi.Options {
				var f struct{ ID string }
				if code := c.call("POST", "fork"+id+at, o.Action, &f); code != 200 {
					t.Fatal("fork failed", code)
				}
				var other replay
				c.call("GET", "replay?id="+f.ID, nil, &other)
				if got := other.Reply.Result.Points; got != o.Points {
					t.Fatalf("the changed round ended with %d points, not %d", got, o.Points)
				}
			}
			if code := c.call("POST", "next"+id, nil, &s); code != 200 || s.Round != 2 {
				t.Fatal("no second round", code)
			}
		})
	}
}

// The company sits where it was asked to, each with their own style.
func TestCompany(t *testing.T) {
	want := []string{"Sun", "Raj", "Ivy", "Ana", "Bo", "Mei"}
	who, names, err := seating("characters", 7, want)
	if err != nil || !slices.Equal(names[1:], want) || slices.Contains(want, names[0]) {
		t.Fatal(names, err)
	}
	for i, n := range names {
		c, _ := lab.FindCharacter(n)
		if s, _ := lab.Parse(c.Spec); who[i].Name != s.Name {
			t.Errorf("%s plays %s", n, who[i].Name)
		}
	}
	c := client{t, New(fstest.MapFS{})}
	for _, bad := range [][]string{want[:5], {"Sun", "Raj", "Ivy", "Ana", "Bo", "Sun"}, {"Sun", "Raj", "Ivy", "Ana", "Bo", "Eve"}} {
		if c.call("POST", "new", newRequest{Players: 7, Bots: "characters", Company: bad}, nil) == 200 {
			t.Errorf("%v sat down", bad)
		}
	}
	var s reply
	c.call("POST", "new", newRequest{Players: 7, Bots: "characters", Company: want}, &s)
	if !slices.Equal(s.Names, append([]string{"You"}, want...)) {
		t.Error(s.Names)
	}
}

// Every puzzle that comes with the app must still fit the rules.
func TestPuzzles(t *testing.T) {
	c := client{t, New(web.Files)}
	var list []puzzleInfo
	if c.call("GET", "puzzles", nil, &list); len(list) == 0 {
		t.Fatal("no puzzles")
	}
	tried := false
	for _, x := range list {
		var p puzzleView
		at := "puzzle?i=" + itoa(x.ID)
		if code := c.call("GET", at, nil, &p); code != 200 || p.Kind != x.Kind || p.State.ToAct != 0 || len(p.Tricks) == 0 {
			t.Fatalf("puzzle %d is broken: %d", x.ID, code)
		}
		switch p.Kind {
		case "play":
			if len(p.Options) < 3 || p.Options[0].Behind != 0 {
				t.Errorf("puzzle %d has no best play", x.ID)
			}
			if !tried { // rating a play costs some time, so once will do
				tried = true
				var o option
				if code := c.call("POST", at, p.Options[1].Action, &o); code != 200 || o.Win <= 0 {
					t.Errorf("a legal play wasn't rated: %d %+v", code, o)
				}
				if c.call("POST", at, actionJSON{Kind: "play", Cards: []int{0, 13, 26, 39, 52}}, nil) == 200 {
					t.Error("an illegal play was rated")
				}
			}
		case "side":
			if len(p.Options) != 2 || p.Options[0].Shows == p.Options[1].Shows || p.Options[0].Behind != 0 || p.Options[1].Behind < 0.1 {
				t.Errorf("puzzle %d has no two sides: %+v", x.ID, p.Options)
			}
		case "friend":
			for _, f := range p.Friends {
				if f == 0 || f == p.State.Landlord || slices.Contains(p.State.Friends, f) || slices.Contains(p.State.Slots, f) {
					t.Errorf("puzzle %d: friend %d isn't hidden", x.ID, f)
				}
			}
			if len(p.Friends) == 0 {
				t.Errorf("puzzle %d has no friend", x.ID)
			}
		}
	}
	if (client{t, New(fstest.MapFS{})}).call("GET", "puzzles", nil, nil) == 200 {
		t.Error("puzzles out of nowhere")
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

// The live simulations end with a complete result.
func TestStreams(t *testing.T) {
	h := New(fstest.MapFS{})
	last := func(path string) string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/"+path, nil))
		lines := strings.Split(strings.TrimSpace(w.Body.String()), "\n\n")
		return strings.TrimPrefix(lines[len(lines)-1], "data: ")
	}
	var m matchProgress
	json.Unmarshal([]byte(last("matches?who=Mei,Bo,Lin,Jun,Ana,Kai,Ivy&n=10")), &m)
	if m.Done != 10 || m.Sum.N != 10 {
		t.Errorf("matches: %+v", m)
	}
	var d day
	json.Unmarshal([]byte(last("town?who=Mei,Ana,Kai&share=50,0,50&days=3&deals=20")), &d)
	if !d.Over || len(d.Next) != 3 || d.Next[1] == 0 {
		t.Errorf("town: %+v", d)
	}
	var p progress
	json.Unmarshal([]byte(last("experiment?scope=landlord&field=rules&base=rules&variant=greedy&n=200")), &p)
	if p.Done != 200 || p.CI <= 0 || p.Apart <= p.CI {
		t.Errorf("experiment: %+v", p)
	}
	for _, bad := range []string{"town?who=Mei,Zoe&share=1,1", "town?who=Mei,Ana&share=1", "town?who=Mei,Ana&share=0,NaN", "matches?who=Mei"} {
		var x struct{ Error string }
		if json.Unmarshal([]byte(last(bad)), &x); x.Error == "" {
			t.Errorf("%s was accepted", bad)
		}
	}
}
