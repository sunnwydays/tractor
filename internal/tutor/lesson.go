// Package tutor writes rounds down for people who have never played: what happens,
// why somebody did it, and which rule applies.
package tutor

import (
	"bytes"
	"encoding/json"
)

// Book holds the lessons about a game, its rules and its words. The Learn page
// knows no game at all: what it shows and says is in here.
type Book struct {
	Title   string   `json:"title"`
	About   string   `json:"about"`
	Rules   []Rule   `json:"rules"`
	Words   []Word   `json:"words"`
	Ideas   []Idea   `json:"ideas"`
	Lessons []Lesson `json:"lessons"`
}

// Rule is one rule in a few sentences.
type Rule struct {
	Part string `json:"part,omitempty"` // the heading that begins with it
	ID   string `json:"id"`
	Name string `json:"name"`
	Term string `json:"term,omitempty"` // what Chinese players call it
	Text string `json:"text"`
}

// Word is an entry of the glossary.
type Word struct {
	Name string `json:"name"`
	Term string `json:"term,omitempty"` // in Chinese
	Say  string `json:"say,omitempty"`  // how to pronounce that
	Text string `json:"text"`
}

// Idea is something from probability or game theory, for the asides.
type Idea struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
}

// Lesson is a list of steps to click or run through.
type Lesson struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Line  string   `json:"line"`  // for the list of lessons
	Cover []int    `json:"cover"` // cards to go with it, -1 = face down
	About string   `json:"about"`
	More  []Link   `json:"more,omitempty"` // where to go from the last step
	Names []string `json:"names"`          // by seat
	Steps []Step   `json:"steps"`
}

// Link leads somewhere else in the app.
type Link struct {
	Text string `json:"text"`
	To   string `json:"to"`
}

// Step is one thing that happens, and what the table looks like after it.
type Step struct {
	Part string `json:"part,omitempty"` // what begins here, such as "Trick 3"
	Say  string `json:"say"`
	Rule string `json:"rule"`           // the one that applies
	New  bool   `json:"new,omitempty"`  // that rule hasn't come up before
	Seat int    `json:"seat"`           // whose move it was, -1 = nobody's
	Used []int  `json:"used,omitempty"` // the cards of the move
	May  []int  `json:"may,omitempty"`  // card types the seat could choose from
	Why  *Why   `json:"why,omitempty"`
	Ask  *Ask   `json:"ask,omitempty"`  // Say is a question then
	Open []int  `json:"open,omitempty"` // seats whose cards are turned up for this
	Odds *Odds  `json:"odds,omitempty"` // an aside, for those who want them
	Table
}

// Ask are the answers to a question about what lies on the table.
type Ask struct {
	Picks []string `json:"picks"`
	Right int      `json:"right"`
	Say   string   `json:"say"` // why
}

// Odds is an aside about chances or strategy: a question to guess at, and how to
// work out the answer from what lies on the table.
type Odds struct {
	Idea  string   `json:"idea"`
	Ask   string   `json:"ask"`
	Picks []string `json:"picks"`
	Right int      `json:"right"`
	Work  []string `json:"work"`
	Chart *Chart   `json:"chart,omitempty"`
}

// Chart shows how often something happens, with this round marked.
type Chart struct {
	Name string  `json:"name"`
	Cols []Col   `json:"cols"`
	At   float64 `json:"at"` // the mark, in columns from the left
	Mark string  `json:"mark"`
}

// Col is one column of a chart.
type Col struct {
	Name  string  `json:"name"`
	Label string  `json:"label"` // in full
	Share float64 `json:"share"`
}

// Why is the answer to "why did they do that?".
type Why struct {
	Because []string `json:"because"`
	Knew    []string `json:"knew,omitempty"` // what the player could and couldn't know
	Instead *Instead `json:"instead,omitempty"`

	claims []claim // what the sentences rest on, for the test
}

// Instead is the main alternative to a move.
type Instead struct {
	Cards []int  `json:"cards,omitempty"`
	Say   string `json:"say"`
}

// Table is all there is to see. Cards are numbers from 0 to 53.
type Table struct {
	Hands  map[int][][]int `json:"hands"` // by seat, sorted into groups
	Trick  []Laid          `json:"trick"` // in the order they were played
	Best   int             `json:"best"`  // the seat that is winning the trick, or -1
	Pile   Pile            `json:"pile"`
	Badges map[int]Badge   `json:"badges"` // by seat
	Notes  []string        `json:"notes"`  // by seat
	Middle Middle          `json:"middle"`
	Marked []int           `json:"marked"` // card types with a gold edge
}

// Laid is what lies on the table in front of a seat.
type Laid struct {
	Seat  int    `json:"seat"`
	Cards []int  `json:"cards"`
	Tag   string `json:"tag,omitempty"`
}

// Pile is a stack in the middle, face down unless Cards are given.
type Pile struct {
	N     int    `json:"n"`
	Name  string `json:"name,omitempty"`
	Cards []int  `json:"cards,omitempty"`
	Faint []int  `json:"faint,omitempty"` // those of them that don't matter
}

// Badge marks the role of a seat.
type Badge struct {
	Mark  string `json:"mark"`
	Name  string `json:"name"`
	Color string `json:"color"` // gold or red
}

// Middle is the text in the middle of the table. With rows it is all there is, and
// nobody sits around it.
type Middle struct {
	Rows  []Row    `json:"rows,omitempty"`
	Big   string   `json:"big,omitempty"`
	Lines []string `json:"lines,omitempty"`
	Meter *Meter   `json:"meter,omitempty"`
}

// Row is a line of cards to explain something with.
type Row struct {
	Name  string `json:"name"`
	Cards []int  `json:"cards,omitempty"`
	Text  string `json:"text,omitempty"`
	Mark  bool   `json:"mark,omitempty"` // it is the one that matters
}

// Meter is a count on its way to a goal.
type Meter struct {
	Name string `json:"name"`
	At   int    `json:"at"`
	Of   int    `json:"of"`
}

// MarshalJSON writes of each table only what has changed since the step before.
func (l Lesson) MarshalJSON() ([]byte, error) {
	type plain Lesson
	out := struct {
		plain
		Steps []map[string]json.RawMessage `json:"steps"`
	}{plain: plain(l)}
	last := map[string]json.RawMessage{}
	for _, s := range l.Steps {
		now, err := fields(s)
		if err != nil {
			return nil, err
		}
		table, err := fields(s.Table)
		if err != nil {
			return nil, err
		}
		for k, v := range table {
			if k == "hands" {
				now[k], err = changed(last[k], v)
				if err != nil {
					return nil, err
				}
				v = table[k]
			}
			if bytes.Equal(last[k], v) {
				delete(now, k)
			}
			last[k] = v
		}
		out.Steps = append(out.Steps, now)
	}
	return json.Marshal(out)
}

func fields(v any) (out map[string]json.RawMessage, err error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return out, json.Unmarshal(b, &out)
}

// changed keeps the entries of an object that aren't in the older one.
func changed(old, now json.RawMessage) (json.RawMessage, error) {
	var a, b map[string]json.RawMessage
	if old != nil {
		if err := json.Unmarshal(old, &a); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(now, &b); err != nil {
		return nil, err
	}
	for k, v := range b {
		if bytes.Equal(a[k], v) {
			delete(b, k)
		}
	}
	return json.Marshal(b)
}
