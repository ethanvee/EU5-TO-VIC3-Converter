package eu5

import (
	"strings"

	"eu5tovic3/pdx"
)

// Canal is a place where EU5 allows a canal between two seas (canal_manager).
// Every save since EU5 1.4 lists the two there are, the isthmuses of Suez and
// Panama, from the first day: only one that says it is open has been dug.
type Canal struct {
	Location int
	Open     bool
	// Fields are what the save says about it besides its place.
	Fields []string
}

func (s *Save) readCanals(b []byte, idx map[string]pdx.Span) {
	sp, ok := idx["canal_manager"]
	if !ok {
		return
	}
	for _, n := range pdx.ParseSpan(b, sp).Get("canals").Kids() {
		if !n.IsBlock || n.Get("through") == nil {
			continue
		}
		c := Canal{Location: n.Int("through", 0)}
		for _, f := range n.Children {
			if f.Key == "through" {
				continue
			}
			c.Fields = append(c.Fields, f.Key+"="+f.Value)
			// no save with a dug canal was at hand: EU5's own commands call it
			// open (is_canal_open, set_canal_open), and saves leave out what is
			// not so
			if strings.Contains(strings.ToLower(f.Key), "open") && f.Value != "no" {
				c.Open = true
			}
		}
		s.Canals = append(s.Canals, c)
	}
}
