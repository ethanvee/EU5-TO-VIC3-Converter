package convert

// Tribal land between countries (UnownedLand = neighbours). Ported from
// Damiaan's EU5toVic3 converter (version 15).

import "eu5tovic3/eu5"

// tribalTaker returns whether EU5 owner o may take the populated unowned
// province q: o holds land in q's state (before any spreading), is not a
// colonial nation, and has its capital on the same continent as q's state.
func (c *converter) tribalTaker() func(o int64, q string) bool {
	presence := map[string]map[int64]int{}
	for p, o := range c.provOwnerID {
		if o == eu5.Unowned {
			continue
		}
		st := c.g.ProvinceState[p]
		if presence[st] == nil {
			presence[st] = map[int64]int{}
		}
		presence[st][o]++
	}
	colonial := map[int64]bool{}
	for _, r := range c.s.Subjects {
		if r.Kind == "colonial_nation" {
			colonial[r.Second] = true
		}
	}
	capCont := map[int64]string{}
	for id, ec := range c.s.Countries {
		l := c.s.Locations[ec.Capital]
		if l == nil {
			continue
		}
		best, bw := "", -1.0
		for _, pw := range c.locW[l.Name] {
			if pw.W > bw {
				best, bw = pw.Prov, pw.W
			}
		}
		if k := c.continentOf[c.g.ProvinceState[best]]; k != "" {
			capCont[id] = k
		}
	}
	return func(o int64, q string) bool {
		st := c.g.ProvinceState[q]
		if presence[st][o] < 1 || colonial[o] {
			return false
		}
		return capCont[o] != "" && capCont[o] == c.continentOf[st]
	}
}
