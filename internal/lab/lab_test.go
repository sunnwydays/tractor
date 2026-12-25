package lab

import (
	"testing"

	"ffl/internal/game"
)

// A strategy for one role must play that role its own way and the others by the
// tuned rules, and misspelt names must not pass for something else.
func TestParse(t *testing.T) {
	for _, bad := range []string{"", "ruler", "rules:Nothing=1", "learned:walk", "join0", "learned@seat", "learned@", "ruler@friend"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	cfg := game.MustConfig(7)
	for _, role := range Scopes[1:] {
		own, _ := Parse("learned")
		rest, _ := Parse("rules")
		mix, err := Parse("learned@" + string(role))
		if err != nil {
			t.Fatal(err)
		}
		a, b, m, seen := own.Make(1), rest.Make(1), mix.Make(1), map[bool]int{}
		for seed := uint64(1); seed <= 20; seed++ {
			for st := Deal(cfg, seed); st.Phase != game.Done; {
				v := st.View(st.ToAct)
				in := st.Phase != game.Deal && RoleOf(v) == role
				want := b
				if in {
					want = a
				}
				seen[in]++
				act := m.Act(v)
				if act != want.Act(v) {
					t.Fatalf("%s, seed %d: plays the wrong way as %s", role, seed, RoleOf(v))
				}
				st.Do(&act)
			}
		}
		if seen[true] < 200 || seen[false] < 200 {
			t.Errorf("%s: %v", role, seen)
		}
	}
}
