package tutor

import (
	"fmt"

	"ffl/internal/game"
)

// rules are the rules that a step can name, in the order in which they come up.
func rules(c *game.Config) []Rule {
	n, f, goal := c.Players, c.Friends, c.Rows[3]
	return []Rule{
		{"sides", "Two sides", "找朋友", fmt.Sprintf("The landlord (庄家) and %s friends play against the other %s, the peasants. At first nobody knows who the friends are, not even the landlord.", number(f), number(n-1-f))},
		{"points", "Points", "", fmt.Sprintf("A 5 is worth 5 points, a 10 and a king are worth 10 each, and all other cards nothing. That makes %d points in the whole deck. The peasants need %d of them to win the round.", 100*c.Decks, goal)},
		{"deal", "The deal", "", fmt.Sprintf("%s decks with jokers are shuffled together, %d cards. Everybody gets %d, and the last %s stay face down in the middle.", capital(number(c.Decks)), c.Decks*game.NumTypes, c.HandSize(), number(c.Kitty))},
		{"declare", "Bidding", "", fmt.Sprintf("In the first round, anybody who gets a %s may show it. That is a bid to be the landlord, and its suit would be trump. A pair of %[1]ss in another suit beats a single one, and three beat a pair. Two equal jokers beat them all and mean: no trump suit.", game.RankName(c.StartLevel))},
		{"trumps", "Trumps", "", fmt.Sprintf("Trumps beat all other cards. From the top: big joker, small joker, all %ss, all 2s, and then the trump suit from the ace down. Together they are one suit, whatever is printed on them. Among the %[1]ss and the 2s, the one of the trump suit is the highest.", game.RankName(c.StartLevel))},
		{"kitty", "The kitty", "底牌", fmt.Sprintf("The landlord takes the last %s cards and then buries any %[1]s, face down. Points may be buried as well, but that is a risk: the last trick decides about them.", number(c.Kitty))},
		{"call", "Calling friends", "", fmt.Sprintf("The landlord names %s cards of one suit, such as the first A♠ and the first K♠. Whoever plays them is a friend. Trumps can't be called.", number(f))},
		{"hidden", "Secret friends", "", "If you hold a called card, you may turn out to be a friend. You don't have to tell anybody. Only playing the card counts, and somebody else may be faster."},
		{"trick", "A trick", "", "One player leads, and the others answer in turn with as many cards. The best play wins the trick and the points in it, and its player leads next. The landlord leads the first one."},
		{"follow", "Following suit", "", "If you have cards of the suit that was led, you have to play them. Which one is up to you. An ace is the highest, a 4 the lowest."},
		{"high", "What wins", "", "The highest card of the suit that was led wins, unless somebody trumps it. Cards of any other suit can't win, no matter how high they are."},
		{"feed", "Giving points", "", "Whoever wins the trick gets all points in it, no matter who played them. So players give points to their own side and keep them away from the other one."},
		{"same", "Equal cards", "", fmt.Sprintf("With %s decks, every card exists %s times. If equal cards meet in a trick, the one that was played first counts.", number(c.Decks), map[int]string{2: "two", 3: "three"}[c.Decks])},
		{"pair", "Pairs", "", "Two identical cards can be led together, such as two K♣. Everybody then plays two cards: a pair of that suit if they have one, or else any two of the suit. Nobody has to split up three of a kind for that. Only a higher pair beats a pair."},
		{"triple", "Three of a kind", "", "Three identical cards can be led together. Everybody then plays three cards of the suit, with three of a kind if they have them, or else a pair if they have one. Only a higher three of a kind wins."},
		{"tractor", "Tractors", "拖拉机", "Pairs in a row, such as two 6♣ and two 7♣, can be led together. Everybody then plays as many cards of the suit, in pairs as far as possible. Only a higher tractor of the same length beats it."},
		{"throw", "Throwing", "甩牌", "Several strong cards of one suit can be led at once, but only if nobody can beat any part of them. If somebody can, only the part that was beaten gets played."},
		{"ruff", "Trumping", "", "If you have no card of the suit that was led, you may play a trump, and it beats all cards of that suit. Only a higher trump beats it. A pair has to be trumped with a pair, and so on."},
		{"discard", "Throwing away", "", "If you have too few cards of the suit that was led, play all you have of it and fill up with whatever you like. Such a play can't win."},
		{"friend", "A friend comes out", "", "Whoever plays a called card is on the landlord's side once the trick is over, and everybody knows it. The points they have won so far come along."},
		{"leadtrump", "Leading trumps", "", "Trumps can be led like any suit. Everybody then has to play trumps, as long as they have some."},
		{"last", "The last trick", "", "It also decides about the buried cards. If the peasants win it, the points among them count twice, and four times if a pair won it. If the landlord's side wins it, they don't count at all."},
		{"score", "Who wins", "", fmt.Sprintf("Only the peasants count their points. With %d or more they win the round. With less, the landlord's side does.", goal)},
		{"levels", "Levels", "", fmt.Sprintf("Everybody has a level, starting at %s. The landlord's side goes up by one if the peasants stay below %d points, by two below %d, and by three if they get none. The peasants only go up from %d on. The winners bid for the next round, with a card of their own level. Whoever wins as the landlord at level A wins the game.", game.RankName(c.StartLevel), goal, c.Rows[2], c.Rows[4])},
	}
}
