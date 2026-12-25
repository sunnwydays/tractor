package tutor

import (
	"fmt"

	"ffl/internal/game"
)

// rules are all the rules, under the headings of the list on the Learn page. The
// steps of a lesson name them by their id.
func rules(c *game.Config) []Rule {
	n, f, goal := c.Players, c.Friends, c.Rows[3]
	level := game.RankName(c.StartLevel)
	copies := map[int]string{2: "two", 3: "three"}[c.Decks]
	var out []Rule
	for _, part := range []struct {
		name  string
		rules []Rule
	}{
		{"What it's about", []Rule{
			{ID: "sides", Name: "Two sides", Term: "找朋友", Text: fmt.Sprintf("The landlord (庄家) and %s friends play against the other %s, the peasants. At first nobody knows who the friends are, not even the landlord.", number(f), number(n-1-f))},
			{ID: "points", Name: "Points", Term: "分", Text: fmt.Sprintf("A 5 is worth 5 points, a 10 and a king are worth 10 each, and all other cards nothing. That makes %d points in the whole deck. The peasants need %d of them to win the round.", 100*c.Decks, goal)},
			{ID: "players", Name: "Eight or nine players", Text: others(c)},
		}},
		{"Before the first trick", []Rule{
			{ID: "deal", Name: "The deal", Text: fmt.Sprintf("%s decks with jokers are shuffled together, %d cards. Everybody gets %d, and the last %s stay face down in the middle.", capital(number(c.Decks)), c.Decks*game.NumTypes, c.HandSize(), number(c.Kitty))},
			{ID: "redeal", Name: "Dealing again", Text: "Anybody who is dealt no jack, queen or king at all may ask for a new deal. Aces and jokers don't count as pictures."},
			{ID: "declare", Name: "Bidding", Term: "亮主", Text: fmt.Sprintf("In the first round, anybody who gets a %s may show it. That is a bid to be the landlord, and its suit would be trump. A pair of %[1]ss in another suit beats a single one, and three beat a pair. Two equal jokers beat them all and mean: no trump suit.", level)},
			{ID: "hold", Name: "Holding a bid", Term: "加固", Text: "Whoever has the highest bid and gets the same card again may show it too. Two are harder to beat than one, and three harder than two."},
			{ID: "notrump", Name: "No trump suit", Term: "无主", Text: fmt.Sprintf("Two small jokers beat every bid with %ss, and two big ones beat those. Then no suit is trump. Only the jokers, the %[1]ss and the 2s are.", level)},
			{ID: "trumps", Name: "Trumps", Term: "主", Text: fmt.Sprintf("Trumps beat all other cards. From the top: big joker, small joker, all %ss, all 2s, and then the trump suit from the ace down. Together they are one suit, whatever is printed on them. Among the %[1]ss and the 2s, the one of the trump suit is the highest.", level)},
			{ID: "rank", Name: "The special number", Term: "级牌", Text: fmt.Sprintf("The %ss are trumps because the landlord is at level %[1]s. With a landlord at level 7, all 7s take their place, and the %[1]ss are ordinary cards. The jokers and the 2s are trumps in every round.", level)},
			{ID: "kitty", Name: "The kitty", Term: "底牌", Text: fmt.Sprintf("The landlord takes the last %s cards and then buries any %[1]s, face down. Points may be buried as well, but that is a risk: the last trick decides about them.", number(c.Kitty))},
		}},
		{"The friends", []Rule{
			{ID: "call", Name: "Calling friends", Term: "找朋友", Text: fmt.Sprintf("The landlord names %s cards of one suit, such as the first A♠ and the first K♠. Whoever plays them is a friend. Trumps can't be called.", number(f))},
			{ID: "hidden", Name: "Secret friends", Text: "If you hold a called card, you may turn out to be a friend. You don't have to tell anybody. Only playing the card counts, and somebody else may be faster."},
			{ID: "friend", Name: "A friend comes out", Text: "Whoever plays a called card is on the landlord's side once the trick is over, and everybody knows it. The points they have won so far come along."},
			{ID: "dead", Name: "Dead and alive", Term: "死 / 活", Text: "A call is dead if the landlord has all the other copies of the card. Then everybody else with a copy is a friend for sure. It is alive if there may be more copies than friends. Then only the first ones to be played count."},
			{ID: "fewer", Name: "Fewer friends", Text: "If one player plays both called cards, the landlord has only one friend. If the landlord plays a copy, it doesn't count, and the next one does."},
			{ID: "alone", Name: "Going alone", Text: "The landlord may call the kitty instead of friends, and then plays against everybody. A win counts double. A loss counts as usual."},
		}},
		{"Tricks", []Rule{
			{ID: "trick", Name: "A trick", Text: "One player leads, and the others answer in turn with as many cards. The best play wins the trick and the points in it, and its player leads next. The landlord leads the first one."},
			{ID: "follow", Name: "Following suit", Term: "跟牌", Text: "If you have cards of the suit that was led, you have to play them. Which one is up to you. An ace is the highest, a 4 the lowest."},
			{ID: "high", Name: "What wins", Text: "The highest card of the suit that was led wins, unless somebody trumps it. Cards of any other suit can't win, no matter how high they are."},
			{ID: "same", Name: "Equal cards", Text: fmt.Sprintf("With %s decks, every card exists %s times. If equal cards meet in a trick, the one that was played first counts.", number(c.Decks), copies)},
			{ID: "feed", Name: "Giving points", Text: "Whoever wins the trick gets all points in it, no matter who played them. So players give points to their own side and keep them away from the other one."},
			{ID: "ruff", Name: "Trumping", Term: "毙牌", Text: "If you have no card of the suit that was led, you may play a trump, and it beats all cards of that suit. Only a higher trump beats it. A pair has to be trumped with a pair, and so on."},
			{ID: "discard", Name: "Throwing away", Term: "垫牌", Text: "If you have too few cards of the suit that was led, play all you have of it and fill up with whatever you like. Such a play can't win."},
			{ID: "leadtrump", Name: "Leading trumps", Text: "Trumps can be led like any suit. Everybody then has to play trumps, as long as they have some."},
		}},
		{"Several cards at once", []Rule{
			{ID: "pair", Name: "Pairs", Term: "对子", Text: "Two identical cards can be led together, such as two K♣. Everybody then plays two cards: a pair of that suit if they have one, or else any two of the suit. Nobody has to split up three of a kind for that. Only a higher pair beats a pair."},
			{ID: "triple", Name: "Three of a kind", Term: "三张", Text: "Three identical cards can be led together. Everybody then plays three cards of the suit, with three of a kind if they have them, or else a pair if they have one. Only a higher three of a kind wins."},
			{ID: "tractor", Name: "Tractors", Term: "拖拉机", Text: "Pairs in a row, such as two 6♣ and two 7♣, can be led together. Everybody then plays as many cards of the suit, in pairs as far as possible. Only a higher tractor of the same length beats it."},
			{ID: "chain", Name: "Tractors with a gap", Text: "The 2s and the special number are trumps, so they leave no gap in the other suits: with a landlord at level 7, two 6♣ and two 8♣ are a tractor. Trumps have a row of their own, from the 4 up to the jokers. Two small and two big jokers are a tractor as well."},
			{ID: "throw", Name: "Throwing", Term: "甩牌", Text: "Several strong cards of one suit can be led at once, but only if nobody can beat any part of them. If somebody can, only the part that was beaten gets played."},
		}},
		{"The score", []Rule{
			{ID: "last", Name: "The last trick", Term: "抠底", Text: "It also decides about the buried cards. If the peasants win it, the points among them count twice, and four times if a pair won it. If the landlord's side wins it, they don't count at all."},
			{ID: "score", Name: "Who wins", Text: fmt.Sprintf("Only the peasants count their points. With %d or more they win the round. With less, the landlord's side does.", goal)},
			{ID: "levels", Name: "Levels", Term: "升级", Text: fmt.Sprintf("Everybody has a level, starting at %s. The landlord's side goes up by one if the peasants stay below %d points, by two below %d, and by three if they get none. The peasants only go up from %d on. The winners bid for the next round, with a card of their own level. Whoever wins as the landlord at level A wins the game.", level, goal, c.Rows[2], c.Rows[4])},
			{ID: "later", Name: "The next round", Term: "上台", Text: "Only the side that has won may bid, each player with cards of their own level. If the landlord's side has won, it stays on. If the peasants have won, they take over."},
			{ID: "defend", Name: "Levels to defend", Text: "Nobody can jump over 10, J or A. Whoever gets there stops, and only goes on by winning a round on the landlord's side."},
			{ID: "jack", Name: "Losing at J", Text: fmt.Sprintf("If the landlord is at level J and loses, the landlord falls back to level %s. The friends fall back to half their level, but not below %[1]s.", level)},
			{ID: "win", Name: "Winning the game", Text: "Whoever wins a round as the landlord at level A has won the whole game. For a friend at level A, the game goes on."},
		}},
	} {
		part.rules[0].Part = part.name
		out = append(out, part.rules...)
	}
	return out
}

// others says what changes with other numbers of players.
func others(c *game.Config) string {
	var out string
	for n := 8; n <= 9; n++ {
		o := game.MustConfig(n)
		out += fmt.Sprintf("With %s players there are %s friends, everybody gets %d cards, and %s are in the kitty. ", number(n), number(o.Friends), o.HandSize(), number(o.Kitty))
	}
	return out + "Everything else stays the same."
}
