package convert

import (
	"fmt"
	"strings"
)

// Homelands = eu5 (the default): a culture is at home where it lived in EU5.
//
// Victoria 3's malaria (state_trait_malaria, state_trait_severe_malaria) only
// hits pops outside their culture's homeland: +15% and +25% mortality. Vanilla
// 1836 gives every people of Africa and Indonesia a homeland where it lives;
// only 2-3% of the people in malaria states live outside one. With the rule of
// V1.24 (vanilla homelands, plus a culture with 25% of a state) the converted
// 1837 world had 36% outside a homeland in malaria states and 59% in severe
// malaria states, 44 million people dying faster: the new eu5_ cultures don't
// have the homelands of the Victoria 3 culture they are made from, and EU5's
// many small cultures rarely reach 25% of a state. Peoples who had lived there
// for centuries, like the Dutch of the country "Africa", counted as colonists.
//
// A culture that lives in a state now also gets it as homeland when
//   - the Victoria 3 culture it is made from has the state as vanilla homeland,
//   - it is the culture of EU5 locations with at least homeLocShare of the
//     state's people (EU5 gives every location the culture of its people),
//   - it has at least homeShare of the state's people (was 25%), or
//   - the state has malaria and the culture is a main culture of an owner whose
//     capital is on the same continent: a country of Africa is at home in
//     Africa, a colonial empire ruled from Europe is not.
//
// Homelands = share is V1.24.

const (
	homeShare    = 0.10 // part of a state's people that makes it a homeland
	homeLocShare = 0.05 // part of a state's people in EU5 locations of the culture
)

// homelandData is what moreHomelands needs, worked out once.
type homelandData struct {
	base    map[string]string             // new culture -> the Victoria 3 culture it is made from
	locCult map[string]map[string]float64 // state -> culture of EU5 locations -> their people
	locTot  map[string]float64            // state -> people in EU5 locations
	added   [4]int                        // homelands added by base culture, EU5 location, share, owner
}

func (c *converter) homelandInfo() *homelandData {
	if c.homes != nil {
		return c.homes
	}
	h := &homelandData{base: map[string]string{}, locCult: map[string]map[string]float64{}, locTot: map[string]float64{}}
	for _, nc := range c.w.NewCultures {
		h.base[nc.Key] = nc.Base
	}
	for _, l := range c.s.Locations {
		if l.Culture < 0 {
			continue
		}
		people := 0.0
		for _, pid := range l.PopIDs {
			if p := c.s.Pops[pid]; p != nil {
				people += p.Size
			}
		}
		if people <= 0 {
			continue
		}
		for _, pw := range c.locW[l.Name] {
			st := c.g.ProvinceState[pw.Prov]
			o := c.w.ProvOwner[pw.Prov]
			if st == "" || o == "" {
				continue
			}
			cu := c.cultureAt(l.Culture, l.Religion, st, o)
			if cu == "" {
				continue
			}
			if h.locCult[st] == nil {
				h.locCult[st] = map[string]float64{}
			}
			h.locCult[st][cu] += people * pw.W
			h.locTot[st] += people * pw.W
		}
	}
	c.homes = h
	return h
}

// hasMalaria says whether a state region has one of Victoria 3's malaria traits.
func (c *converter) hasMalaria(st string) bool {
	s := c.g.States[st]
	if s == nil || s.Node == nil {
		return false
	}
	for _, t := range s.Node.ListOf("traits") {
		if strings.Contains(t, "malaria") {
			return true
		}
	}
	return false
}

// moreHomelands adds the homelands of Homelands = eu5 to homes, the homelands
// of state st so far; byCult is the state's people by culture.
func (c *converter) moreHomelands(st string, homes map[string]bool, byCult map[string]float64, tot float64) {
	if c.opt.Homelands == "share" || tot <= 0 {
		return
	}
	h := c.homelandInfo()
	vanilla := map[string]bool{}
	for _, v := range c.g.VanillaHomes[st] {
		vanilla[v] = true
	}
	// main cultures of owners at home on this continent (malaria states only)
	native := map[string]string{}
	if c.hasMalaria(st) && c.continentOf[st] != "" {
		for _, o := range sortedKeys(c.w.Regions[st]) {
			cc := c.w.Countries[o]
			if cc == nil || cc.Capital == "" || c.continentOf[cc.Capital] != c.continentOf[st] {
				continue
			}
			for _, cu := range cc.Cultures {
				if native[cu] == "" {
					native[cu] = o
				}
			}
		}
	}
	for _, cu := range sortedKeys(byCult) {
		if homes[cu] || byCult[cu] <= 0 {
			continue
		}
		why, kind := "", 0
		switch {
		case h.base[cu] != "" && vanilla[h.base[cu]]:
			why, kind = "vanilla homeland of "+h.base[cu], 0
		case h.locTot[st] > 0 && h.locCult[st][cu]/h.locTot[st] >= homeLocShare:
			why, kind = fmt.Sprintf("culture of EU5 locations with %.0f%% of the people", 100*h.locCult[st][cu]/h.locTot[st]), 1
		case byCult[cu]/tot >= homeShare:
			why, kind = fmt.Sprintf("%.0f%% of the people", 100*byCult[cu]/tot), 2
		case native[cu] != "":
			why, kind = "main culture of "+native[cu]+", whose capital is on this continent (malaria)", 3
		default:
			continue
		}
		homes[cu] = true
		h.added[kind]++
		c.report("homeland %-28s %-28s %s", st, cu, why)
	}
}

// logHomelands says how many homelands Homelands = eu5 added.
func (c *converter) logHomelands() {
	if c.opt.Homelands == "share" {
		c.logf("Homelands: vanilla homelands plus every culture with 25%% of a state (Homelands = share).")
		return
	}
	a := c.homelandInfo().added
	c.logf("Homelands: besides the vanilla ones and 25%% of a state, %d where the Victoria 3 culture a culture is made from has its vanilla homeland, %d where EU5 locations of the culture hold %.0f%% of the state's people, %d for %.0f%% of the state's people, %d for a main culture of an owner from the same continent in malaria states (Homelands = eu5; report: homeland lines).",
		a[0], a[1], 100*homeLocShare, a[2], 100*homeShare, a[3])
}
