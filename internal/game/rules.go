package game

// Group is one structure inside a play: W copies (1 single, 2 pair, 3 triple)
// of L consecutive orders ending at Top. L >= 2 is a tractor.
type Group struct{ W, L, Top uint8 }

func (g Group) Size() int { return int(g.W) * int(g.L) }

// Lead is the shape every follower has to match. Groups are biggest first.
type Lead struct {
	Suit, N, NG uint8
	G           [24]Group
}

func (l *Lead) IsThrow() bool { return l.NG > 1 }

// levelTypes fills out[o] with the smallest card type of suit g held at least w
// times at order o, or -1. Without split, exactly three copies are a triple and
// don't count as a pair.
func levelTypes(cnt *Hand, x *Ctx, g uint8, w uint8, split bool, out *[MaxLevels]int8) int {
	n := x.NLev[g]
	for o := 0; o < n; o++ {
		out[o] = -1
		for _, c := range x.Lev[g][o] {
			if k := cnt[c]; k >= w && (w != 2 || split || k != 3) {
				out[o] = int8(c)
				break
			}
		}
	}
	return n
}

// piece is a group together with its card type per level.
type piece struct {
	Group
	types [MaxLevels]Card
}

func (p *piece) play() Play {
	var out Play
	for i := 0; i < int(p.L); i++ {
		out.Add(p.types[i], int(p.W))
	}
	return out
}

// decompose splits same-suit cards greedily, taking the biggest structure each
// time (ties: wider, then higher).
func decompose(cnt Hand, left int, x *Ctx, g uint8, emit func(p *piece)) {
	var lv [MaxLevels]int8
	for left > 0 {
		var best piece
		bestKey := -1
		for w := uint8(3); w >= 1; w-- {
			n := levelTypes(&cnt, x, g, w, true, &lv)
			for i := 0; i < n; i++ {
				if lv[i] < 0 {
					continue
				}
				j := i
				if w > 1 {
					for j+1 < n && lv[j+1] >= 0 {
						j++
					}
				}
				size := int(w) * (j - i + 1)
				if key := size<<16 | int(w)<<8 | j; key > bestKey {
					bestKey = key
					best.Group = Group{w, uint8(j - i + 1), uint8(j)}
					for k := i; k <= j; k++ {
						best.types[k-i] = Card(lv[k])
					}
				}
				i = j
			}
		}
		emit(&best)
		for i := 0; i < int(best.L); i++ {
			cnt[best.types[i]] -= best.W
		}
		left -= best.Size()
	}
}

// PlaySuit is the common effective suit of the cards, or -1.
func PlaySuit(p *Play, x *Ctx) int {
	if p.N == 0 {
		return -1
	}
	s := x.Group[p.C[0]]
	for _, c := range p.C[1:p.N] {
		if x.Group[c] != s {
			return -1
		}
	}
	return int(s)
}

// MakeLead describes the shape of a one-suit play.
func MakeLead(p *Play, x *Ctx) Lead {
	l := Lead{Suit: x.Group[p.C[0]], N: p.N}
	if p.N == 1 || (p.N == 2 && p.C[0] == p.C[1]) {
		l.NG = 1
		l.G[0] = Group{p.N, 1, x.Order[p.C[0]]}
		return l
	}
	decompose(HandOf(p.Cards()...), int(p.N), x, l.Suit, func(q *piece) {
		l.G[l.NG] = q.Group
		l.NG++
	})
	return l
}

// CanBeat reports whether the counts hold a structure of g's shape in suit s
// with a higher top.
func CanBeat(cnt *Hand, x *Ctx, s uint8, g Group) bool {
	run := 0
	for o := 0; o < x.NLev[s]; o++ {
		ok := false
		for _, c := range x.Lev[s][o] {
			if cnt[c] >= g.W {
				ok = true
				break
			}
		}
		if !ok {
			run = 0
			continue
		}
		run++
		if run >= int(g.L) && o > int(g.Top) {
			return true
		}
	}
	return false
}

// SplitGroups returns the greedy decomposition of a one-suit play, one Play per group.
func SplitGroups(p *Play, x *Ctx) (groups []Group, plays []Play) {
	decompose(HandOf(p.Cards()...), int(p.N), x, x.Group[p.C[0]], func(q *piece) {
		groups = append(groups, q.Group)
		plays = append(plays, q.play())
	})
	return
}

// throwResult is what actually gets played when p is led: a throw with a
// beatable group shrinks to the smallest beatable group.
func (s *State) throwResult(p *Play) (Play, bool) {
	if p.N == 1 {
		return *p, false
	}
	x := s.Ctx
	suit := x.Group[p.C[0]]
	var ps [24]piece
	n := 0
	decompose(HandOf(p.Cards()...), int(p.N), x, suit, func(q *piece) { ps[n] = *q; n++ })
	if n == 1 {
		return *p, false
	}
	best, bestKey := -1, 1<<30
	for i := 0; i < n; i++ {
		key := ps[i].Size()<<8 | int(ps[i].Top)
		if key >= bestKey {
			continue
		}
		for seat := 0; seat < s.Cfg.Players; seat++ {
			if seat != int(s.ToAct) && CanBeat(&s.Hands[seat], x, suit, ps[i].Group) {
				best, bestKey = i, key
				break
			}
		}
	}
	if best < 0 {
		return *p, false
	}
	return ps[best].play(), true
}

type profile struct{ tractors, triples, pairs int }

func (a profile) ge(b profile) bool {
	return a.tractors >= b.tractors && a.triples >= b.triples && a.pairs >= b.pairs
}

// matchProfile is how much of the lead's structure the counts can match.
func matchProfile(cnt Hand, l *Lead, x *Ctx, split bool) (r profile) {
	var lv [MaxLevels]int8
	for i := 0; i < int(l.NG); i++ {
		w, units := l.G[i].W, int(l.G[i].L)
		if w == 1 {
			continue
		}
		if units > 1 {
			n := levelTypes(&cnt, x, l.Suit, w, split, &lv)
			run, end := 0, -1
			for o := 0; o < n; o++ {
				if lv[o] < 0 {
					run = 0
				} else if run++; run == units {
					end = o
					break
				}
			}
			if end >= 0 {
				for o := end - units + 1; o <= end; o++ {
					cnt[lv[o]] -= w
				}
				r.tractors++
				r.pairs += units
				if w == 3 {
					r.triples += units
				}
				continue
			}
		}
		for u := 0; u < units; u++ {
			if w == 3 {
				found := false
				for _, c := range x.Cards[l.Suit] {
					if cnt[c] >= 3 {
						cnt[c] -= 3
						found = true
						break
					}
				}
				if found {
					r.triples++
					r.pairs++
					continue
				}
			}
			best := -1
			for _, c := range x.Cards[l.Suit] {
				if k := cnt[c]; k >= 2 && (split || k != 3) && (best < 0 || k < cnt[best]) {
					best = int(c)
				}
			}
			if best >= 0 {
				cnt[best] -= 2
				r.pairs++
			}
		}
	}
	return
}

func suitCount(h *Hand, x *Ctx, g uint8) int {
	n := 0
	for _, c := range x.Cards[g] {
		n += int(h[c])
	}
	return n
}

// LegalLead: non-empty, held, one effective suit.
func LegalLead(p *Play, h *Hand, x *Ctx) bool {
	return PlaySuit(p, x) >= 0 && holds(h, p)
}

func holds(h *Hand, p *Play) bool {
	var used Hand
	for _, c := range p.Cards() {
		if c >= NumTypes {
			return false
		}
		if used[c]++; used[c] > h[c] {
			return false
		}
	}
	return true
}

// LegalFollow: same size, follow suit, and match the lead's structure as well
// as the hand allows.
func LegalFollow(p *Play, h *Hand, l *Lead, x *Ctx, splitTriples bool) bool {
	if p.N != l.N || !holds(h, p) {
		return false
	}
	held := suitCount(h, x, l.Suit)
	in := 0
	for _, c := range p.Cards() {
		if x.Group[c] == l.Suit {
			in++
		}
	}
	if held <= int(l.N) {
		return in == held
	}
	if in != int(l.N) {
		return false
	}
	if l.G[0].W == 1 {
		return true
	}
	// The cards may show the structure with triples split into pairs or, as the
	// requirement counts them, kept whole.
	played, need := HandOf(p.Cards()...), matchProfile(*h, l, x, splitTriples)
	return matchProfile(played, l, x, true).ge(need) ||
		!splitTriples && matchProfile(played, l, x, false).ge(need)
}

// PlayKey is the strength of a play against the lead: -1 if it can't win, else
// the matched top order, plus 100 when it trumps a non-trump lead.
func PlayKey(p *Play, l *Lead, x *Ctx) int {
	s := x.Group[p.C[0]]
	if s != l.Suit && s != Trump {
		return -1
	}
	for _, c := range p.C[1:p.N] {
		if x.Group[c] != s {
			return -1
		}
	}
	flag := 0
	if s == Trump && l.Suit != Trump {
		flag = 100
	}
	if l.NG == 1 && l.G[0].L == 1 {
		for _, c := range p.C[1:p.N] {
			if c != p.C[0] {
				return -1
			}
		}
		return flag + int(x.Order[p.C[0]])
	}
	cnt := HandOf(p.Cards()...)
	_, top, ok := MatchHighest(&cnt, l, x, s)
	if !ok {
		return -1
	}
	return flag + top
}

// MatchHighest matches every lead group from suit s of the counts with the
// highest structure available. It returns the cards used and the order of the
// biggest group's top.
func MatchHighest(from *Hand, l *Lead, x *Ctx, s uint8) (Play, int, bool) {
	cnt := *from
	var out Play
	var lv [MaxLevels]int8
	top := 0
	for i := 0; i < int(l.NG); i++ {
		g := l.G[i]
		if g.L == 1 {
			best := -1
			cs := x.Cards[s]
			for j := len(cs) - 1; j >= 0; j-- {
				if cnt[cs[j]] >= g.W {
					best = int(cs[j])
					break
				}
			}
			if best < 0 {
				return out, 0, false
			}
			cnt[best] -= g.W
			out.Add(Card(best), int(g.W))
			if i == 0 {
				top = int(x.Order[best])
			}
			continue
		}
		n := levelTypes(&cnt, x, s, g.W, true, &lv)
		run, end := 0, -1
		for o := n - 1; o >= 0; o-- {
			if lv[o] < 0 {
				run = 0
			} else if run++; run == int(g.L) {
				end = o
				break
			}
		}
		if end < 0 {
			return out, 0, false
		}
		for o := end; o < end+int(g.L); o++ {
			cnt[lv[o]] -= g.W
			out.Add(Card(lv[o]), int(g.W))
		}
		if i == 0 {
			top = end + int(g.L) - 1
		}
	}
	return out, top, true
}
