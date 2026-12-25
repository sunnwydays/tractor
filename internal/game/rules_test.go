package game

import "testing"

func cards(t *testing.T, names ...string) (p Play) {
	t.Helper()
	for _, n := range names {
		c, err := ParseCard(n)
		if err != nil {
			t.Fatal(err)
		}
		p.Add(c, 1)
	}
	return
}

// The triple is owed to the led triple, so it must not count as broken into a pair.
func TestTripleAnswersThrowOfTractorAndTriple(t *testing.T) {
	x := GetCtx(3, 0)
	thrown := cards(t, "9C", "9C", "10C", "10C", "AC", "AC", "AC")
	held := cards(t, "4C", "5C", "6C", "7C", "7C", "7C", "8C", "JC", "QC")
	lead, hand := MakeLead(&thrown, x), HandOf(held.Cards()...)
	keep := cards(t, "4C", "5C", "6C", "7C", "7C", "7C", "8C")
	if !LegalFollow(&keep, &hand, &lead, x, false) {
		t.Error("playing the triple must be legal")
	}
	split := cards(t, "4C", "5C", "6C", "7C", "7C", "8C", "JC")
	if LegalFollow(&split, &hand, &lead, x, false) {
		t.Error("hiding the triple must be illegal")
	}
}
