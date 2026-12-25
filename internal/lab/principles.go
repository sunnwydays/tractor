package lab

// NoTells is play that never learns anything from how the others act.
const NoTells = "TellFed=0,TellStarved=0,TellTook=0,TellFedOther=0,TellTookOther=0,TellPassed=0,TellLedTrump=0,TellLedCalled=0,TellLedOther=0"

// Principles are the ideas the playbook measures. An empty change means the
// tuned strategy as it is.
var Principles = []Principle{
	{"declare-early", "Declaring", "Declare early, even with ordinary trumps", "The landlord team is a small favourite, and waiting can give the deal away.", Seat, "DeclareAt=15.75", ""},
	{"bury-void", "Burying", "Empty a short suit when you bury", "Once you are out of a suit you can trump it.", Landlord, "BuryVoid=-6", ""},
	{"bury-points", "Burying", "Keep points out of the kitty", "Buried points count double or more if the peasants take the last trick.", Landlord, "BuryPoint=0", "BuryPoint=5"},
	{"bury-aces", "Burying", "Never bury an off-suit ace", "An ace usually wins a trick, even when burying it would empty a suit.", Landlord, "BuryAce=0", "BuryAce=30"},
	{"call-high", "Calling friends", "Call aces and kings, not lower cards", "The called card then wins the trick that reveals your friend.", Landlord, "CallRank=-4", ""},
	{"call-same", "Calling friends", "Call two different cards", "“1st ace and 1st king” instead of “two aces”.", Landlord, "CallSame=20", "CallSame=-20"},
	{"call-dead", "Calling friends", "Call alive, not dead", "A dead call needs you to hold the other copies, which usually means naming a weaker card.", Landlord, "CallDead=20,CallLen=0", "CallDead=-20,CallLen=0"},
	{"call-short", "Calling friends", "Call in your shortest suit", "Friends cover that suit with its top cards, and you can trump it.", Landlord, "CallLen=3", "CallLen=-3"},
	{"call-first", "Calling friends", "Call at least one 1st copy", "Somebody can show it right away. With only 2nd copies called, your friends stay hidden for long.", Landlord, "CallLate=20", ""},
	{"solo", "Calling friends", "Don't go solo, even with strong trumps", "Winning alone doubles the levels, but it rarely works against a full table.", Landlord, "SoloAt=26", "SoloAt=99"},
	{"reveal", "Playing as a friend", "For the team: don't rush to show yourself", "Play the called card when it does something, such as winning the trick, not only to be seen.", Friend, "Reveal=15", ""},
	{"reveal-self", "Playing as a friend", "For yourself: show the called card early", "Whoever plays it first is the friend. Good for your own levels, not for the landlord's.", Seat, "", "Reveal=8"},
	{"commit", "Playing as a friend", "Once your card is called, play for the landlord", "The landlord needs help early, but the call can still go to another copy.", Seat, "Hedge=1", ""},
	{"draw-landlord", "Leading", "As landlord, lead trumps often", "It takes trumps away from the peasants.", Landlord, "DrawLL=-6", "DrawLL=6"},
	{"draw-peasant", "Leading", "As a peasant, leave trumps alone", "Leading them costs your partners trumps too.", Peasant, "DrawP=6", "DrawP=-6"},
	{"throw", "Leading", "Try throws that might fail", "A failed throw only forces a small lead, so the risk is cheap.", Seat, "Throw=0.999", ""},
	{"pairs", "Card sense", "Keep pairs together", "They are hard to follow and win more points at once.", Seat, "KeepPair=0", ""},
	{"big-trumps", "Card sense", "Save big trumps", "They win late tricks, and the last trick decides the kitty.", Seat, "KeepTop=0", ""},
	{"last-trick", "Card sense", "Save your top trumps for the last trick", "It takes the kitty. Holding them back costs tricks before that, though.", Seat, "KeepLate=0", "KeepLate=3"},
	{"void-play", "Card sense", "Run out of an off suit early", "Discard from short suits so that you can trump later.", Seat, "VoidGain=0", ""},
	{"read-friends", "Card sense", "Guess the friends from how they play", "Watch who feeds the landlord and who takes tricks away.", Peasant, NoTells, ""},
	{"join", "Playing as a friend", "For yourself: join whoever is winning", "Keep the called card until the landlord's side leads by 40 points, or 20 with 9 players. With 8 it only mustn't be behind.", Seat, "", "count"},
	{"cash", "Leading", "As landlord, cash lone aces first", "A single ace of a suit that nobody has led yet takes its trick now. Later somebody is out of the suit and trumps it.", Landlord, "", "Cash=50"},
}
