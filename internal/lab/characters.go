package lab

// Character is a player with a style of their own.
type Character struct {
	Name  string `json:"name"`
	Style string `json:"style"`
	About string `json:"about"`
	Spec  string `json:"spec"` // what Parse reads
}

// Characters sit around the table when the opponents aren't all alike. The app
// seats them in this order after the human.
var Characters = []Character{
	{"Mei", "the Regular", "Plays the tuned rules. Solid, no surprises.", "rules"},
	{"Bo", "the Gambler", "Declares with anything, throws on a hope and goes alone when the trumps look good.", "rules:DeclareAt=0,Throw=0.02,SoloAt=25"},
	{"Lin", "the Miser", "Hates to part with points or break a pair.", "rules:KeepPoint=2,KeepPair=10,BuryPoint=5"},
	{"Jun", "the Show-off", "Plays the called card at the first chance, whether that helps the landlord or not.", "rules:Reveal=15"},
	{"Ana", "the Professor", "A neural network that taught itself by playing.", "learned"},
	{"Kai", "the Beginner", "Grabs points when they are there and plans nothing.", "greedy"},
	{"Ivy", "the Ghost", "Hides being a friend for as long as the rules allow.", "rules:Reveal=-25,RevealRace=0"},
	{"Raj", "the Hammer", "Leads trumps, then leads more trumps.", "rules:DrawLL=12,DrawP=12"},
	{"Sun", "the Sceptic", "Knows that a called card makes a friend only one time in three, and helps the landlord accordingly.", "rules:Hedge=1,Reveal=3"},
}

// FindCharacter looks one up by name.
func FindCharacter(name string) (Character, bool) {
	for _, c := range Characters {
		if c.Name == name {
			return c, true
		}
	}
	return Character{}, false
}
