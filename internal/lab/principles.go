package lab

// Principles are the ideas the playbook measures. An empty change means the
// tuned strategy as it is.
var Principles = []Principle{
	{"declare-picky", "Declaring", "Declare only with strong trumps", "A weak landlord hands the peasants the round. Waiting costs little, since someone else usually declares.", Seat, "DeclareAt=10.5", ""},
	{"bury-void", "Burying", "Empty a short suit when you bury", "Once you are out of a suit you can trump it.", Landlord, "BuryVoid=-6", ""},
	{"bury-points", "Burying", "Keep points out of the kitty", "Buried points count double or more if the peasants take the last trick.", Landlord, "BuryPoint=0", "BuryPoint=5"},
	{"bury-aces", "Burying", "Never bury off-suit aces to empty a suit", "An ace wins a trick by itself.", Landlord, "BuryAce=0", "BuryAce=30"},
	{"call-short", "Calling friends", "Call friends in your shortest suit", "Your friends hold the top cards there and you can trump or discard, so the suit is covered twice.", Landlord, "CallLen=3", "CallLen=-3"},
	{"call-dead", "Calling friends", "Call dead instead of alive", "A dead call makes every other holder a friend, so nobody races for it.", Landlord, "CallDead=-20,CallLen=0", "CallDead=20,CallLen=0"},
	{"call-high", "Calling friends", "Call aces, not lower cards", "A called ace wins the trick that reveals your friend.", Landlord, "CallRank=-4", ""},
	{"call-same", "Calling friends", "Call the same card twice", "Two copies of one card can bring two friends with a single suit led.", Landlord, "CallSame=-20", "CallSame=20"},
	{"solo", "Calling friends", "Go solo with very strong trumps", "Winning alone doubles the levels, but it is one against everyone.", Landlord, "SoloAt=99", "SoloAt=26"},
	{"reveal", "Playing as a friend", "Show yourself as a friend early", "Your side can only feed you points once it knows you.", Friend, "Reveal=-15,RevealRace=0", "Reveal=15"},
	{"draw-landlord", "Leading", "As landlord, lead trumps often", "It strips the peasants of trumps, but spends your own too.", Landlord, "DrawLL=-6", "DrawLL=6"},
	{"draw-peasant", "Leading", "As a peasant, lead trumps often", "It weakens the landlord's best suit, but also your partners'.", Peasant, "DrawP=-6", "DrawP=6"},
	{"throw", "Leading", "Try throws that might fail", "A failed throw only forces a small lead, so the risk is cheap.", Seat, "Throw=0.999", ""},
	{"pairs", "Card sense", "Keep pairs together", "Pairs beat singles only while they are whole, and they are hard to follow.", Seat, "KeepPair=0", ""},
	{"big-trumps", "Card sense", "Save big trumps", "They win late tricks, and the last trick decides the kitty.", Seat, "KeepTop=0", ""},
	{"void-play", "Card sense", "Run out of an off suit early", "Discard from short suits so that you can trump later.", Seat, "VoidGain=0", ""},
	{"read-friends", "Card sense", "Work out who the friends are", "Watch who feeds the landlord and who takes tricks away.", Peasant, "Doubt=0,Pass=0", ""},
}
