package convert

import "fmt"

// finalChecks fills gaps that would make Victoria 3 reject the setup.
func (c *converter) finalChecks() {
	for _, tag := range c.w.Order {
		cc := c.w.Countries[tag]
		if cc == nil {
			continue
		}
		if cc.Capital == "" || c.w.Regions[cc.Capital][tag] == nil {
			for _, st := range c.g.StateOrder {
				if c.w.Regions[st][tag] != nil {
					cc.Capital = st
					break
				}
			}
		}
		if cc.Wealth == "" {
			cc.Wealth = "low"
		}
		if cc.Tier == "" {
			cc.Tier = tierFor(c, tag)
		}
	}
}

// tierFor picks the country rank from its size.
func tierFor(c *converter, tag string) string {
	n := 0
	for _, regs := range c.w.Regions {
		if r := regs[tag]; r != nil {
			n += len(r.Provinces)
		}
	}
	switch {
	case n >= 400:
		return "empire"
	case n >= 120:
		return "kingdom"
	case n >= 40:
		return "grand_principality"
	case n >= 8:
		return "principality"
	default:
		return "city_state"
	}
}

// Validate checks the converted world for problems Victoria 3 would choke on.
func Validate(w *World) []string {
	var probs []string
	g := w.Game
	for p := range g.ProvinceState {
		o := w.ProvOwner[p]
		if o == "" {
			probs = append(probs, fmt.Sprintf("province %s (%s) has no owner", p, g.ProvinceState[p]))
		} else if w.Countries[o] == nil {
			probs = append(probs, fmt.Sprintf("province %s owned by unknown country %s", p, o))
		}
	}
	newRel := map[string]bool{}
	for _, r := range w.NewReligions {
		newRel[r.Key] = true
	}
	for _, st := range g.StateOrder {
		for o, r := range w.Regions[st] {
			if w.Countries[o] == nil {
				probs = append(probs, fmt.Sprintf("state %s: unknown owner %s", st, o))
			}
			if r.Total <= 0 {
				probs = append(probs, fmt.Sprintf("state %s: %s has no pops", st, o))
			}
			for _, p := range r.Pops {
				if _, ok := g.Cultures[p.Culture]; !ok {
					probs = append(probs, fmt.Sprintf("state %s: unknown culture %q", st, p.Culture))
				}
				if p.Religion != "" && g.Religions[p.Religion] == nil && !newRel[p.Religion] {
					probs = append(probs, fmt.Sprintf("state %s: unknown religion %q", st, p.Religion))
				}
			}
		}
		for _, h := range w.Homelands[st] {
			if _, ok := g.Cultures[h]; !ok {
				probs = append(probs, fmt.Sprintf("state %s: homeland of unknown culture %q", st, h))
			}
		}
	}
	for _, tag := range w.Order {
		cc := w.Countries[tag]
		if cc.Capital == "" || w.Regions[cc.Capital][tag] == nil {
			probs = append(probs, fmt.Sprintf("country %s: capital %q is not owned", tag, cc.Capital))
		}
		for _, cu := range cc.Cultures {
			if _, ok := g.Cultures[cu]; !ok {
				probs = append(probs, fmt.Sprintf("country %s: unknown culture %q", tag, cu))
			}
		}
		if cc.Religion != "" && g.Religions[cc.Religion] == nil && !newRel[cc.Religion] {
			probs = append(probs, fmt.Sprintf("country %s: unknown religion %q", tag, cc.Religion))
		}
	}
	for _, p := range w.Pacts {
		if w.Countries[p.First] == nil || w.Countries[p.Second] == nil {
			probs = append(probs, fmt.Sprintf("pact %s between unknown countries %s/%s", p.Type, p.First, p.Second))
		}
	}
	return probs
}
