package lab

import (
	"math"
	"testing"

	"ffl/internal/bot"
	"ffl/internal/game"
)

func TestStudies(t *testing.T) {
	cfg := game.MustConfig(7)
	t.Run("showing", func(t *testing.T) {
		t.Parallel()
		s := StudyShowing(cfg, 1, 3000)
		hide, wait, rush, join := s[0], s[1], s[2], s[3]
		if wait.Own.Mean != 0 || !(hide.Friend < wait.Friend && wait.Friend < rush.Friend) || rush.Team.Mean > 0 || join.Own.Mean < join.Own.CI {
			t.Errorf("%+v", s)
		}
		if x := wait.Friend*wait.AsFriend + (1-wait.Friend)*wait.AsPeasant; x < 0.4 || x > 0.6 {
			t.Errorf("holders win %.0f%% of their rounds", 100*x)
		}
	})
	t.Run("joining", func(t *testing.T) {
		t.Parallel()
		s, err := StudyJoining(cfg, []string{"count50"}, 1, 1500)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range s[0].Show { // 40 takes in up to 45, and 60 starts at 50
			if x.Lead <= 40 && x.Mean != 0 || x.Lead >= 60 && x.N > 0 && x.Mean != 1 {
				t.Errorf("%+v", x)
			}
		}
		if s[0].Show[0].Chance >= s[0].Show[len(s[0].Show)-1].Chance {
			t.Error("a lead doesn't help the landlord")
		}
	})
	t.Run("timing", func(t *testing.T) {
		t.Parallel()
		for _, players := range []int{7, 8} {
			for _, x := range StudyTiming(game.MustConfig(players), 1, 3000).Worth {
				if off := x.Lead - bot.Mark(players); off >= 60 && x.Mean < 0 || off <= -60 && x.Mean > 0 {
					t.Errorf("%d players: %+v", players, x)
				}
			}
		}
	})
	t.Run("cashing", func(t *testing.T) {
		t.Parallel()
		s := StudyCashing(cfg, 1, 3000)
		if fresh, late, pair := s[0], s[3], s[4]; fresh.Mean < fresh.CI || late.Mean > late.CI || pair.Mean > -pair.CI || late.N == 0 {
			t.Errorf("%+v", s)
		}
	})
	t.Run("overrules", func(t *testing.T) {
		t.Parallel()
		const n = 400
		parts, whole := 0.0, 0.0
		for _, x := range StudyOverrules(cfg, 1, n) {
			parts += x.Gain.Mean
		}
		rules, net := bot.NewRules(bot.Default()), bot.NewLearned(bot.Trained())
		for seed := uint64(1); seed <= n; seed++ {
			st, me := Deal(cfg, seed), int8(seed%7)
			whole += (finish(st, me, net, rules) - finish(st, me, rules, rules)) / n
		}
		if math.Abs(parts-whole) > 1e-9 || whole == 0 {
			t.Errorf("the parts add up to %f, not %f", parts, whole)
		}
	})
	t.Run("solo", func(t *testing.T) {
		t.Parallel()
		s, all := StudySolo(cfg, 1, 4000), 0.0
		for i, x := range s {
			all += x.Share
			if i > 0 && x.Trumps != s[i-1].Trumps+1 {
				t.Errorf("no row between %d and %d trumps", s[i-1].Trumps, x.Trumps)
			}
		}
		if len(s) < 4 || all < 0.999 || all > 1.001 || s[len(s)-1].Alone < s[0].Alone {
			t.Errorf("%+v", s)
		}
	})
	t.Run("champions", func(t *testing.T) {
		t.Parallel()
		c, err := Champions(cfg, Characters[:7], 1, 40)
		if err != nil {
			t.Fatal(err)
		}
		all := 0.0
		for _, x := range c {
			all += x.Win.Mean
		}
		if len(c) != 7 || all < 0.95 || all > 1.001 {
			t.Errorf("%+v", c)
		}
	})
	t.Run("thinking", func(t *testing.T) {
		t.Parallel()
		d, err := StudyDepth(cfg, 3, 1, 60)
		if err != nil || d.Rules.N != 60 || d.Rules.CI == 0 || d.Network.N != 150 || d.Network.CI == 0 {
			t.Errorf("%+v %v", d, err)
		}
	})
	t.Run("fields", func(t *testing.T) {
		t.Parallel()
		mei, _ := FindCharacter("Mei")
		kai, _ := FindCharacter("Kai")
		f, err := StudyFields(cfg, []Character{mei, kai}, 1, 600)
		if err != nil || f.Gain[0][0].Mean != 0 || f.Gain[0][1].Mean >= 0 || f.Gain[1][0].Mean <= 0 {
			t.Errorf("%+v %v", f, err)
		}
	})
}

// The league gives every strategy every hand once, so it can't tell the same
// player under three names apart, and the scores of all add up to nothing.
func TestLeague(t *testing.T) {
	same, err := League(game.MustConfig(7), []string{"rules", "rules", "rules"}, 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range same {
		if math.Abs(x.Mean) > 1e-9 || math.Abs(x.Win-same[0].Win) > 1e-9 || x.N != 90 {
			t.Errorf("%+v", x)
		}
	}
	two, err := League(game.MustConfig(8), []string{"rules", "greedy"}, 1, 500)
	if err != nil {
		t.Fatal(err)
	}
	if two[0].Mean <= 0 || math.Abs(two[0].Mean+two[1].Mean) > 1e-9 {
		t.Errorf("%+v", two)
	}
}
