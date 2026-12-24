package convert

import (
	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"os"
	"path/filepath"
	"sort"
)

// buildHomelandsAndClaims: vanilla homelands, plus every culture with at least
// 25% of a state's people; EU5 cores on at least half of a state become claims.
// Also sets incorporation.
func (c *converter) buildHomelandsAndClaims() {
	for _, st := range c.g.StateOrder {
		regs := c.w.Regions[st]
		if len(regs) == 0 {
			continue
		}
		homes := map[string]bool{}
		for _, h := range c.g.VanillaHomes[st] {
			if _, ok := c.g.Cultures[h]; ok {
				homes[h] = true
			}
		}
		byCult := map[string]float64{}
		tot := 0.0
		for _, r := range regs {
			for _, p := range r.Pops {
				byCult[p.Culture] += float64(p.Size)
				tot += float64(p.Size)
			}
		}
		for cu, n := range byCult {
			if tot > 0 && n/tot >= 0.25 {
				homes[cu] = true
			}
		}
		c.moreHomelands(st, homes, byCult, tot)
		c.w.Homelands[st] = sortedKeys(homes)

		// claims: countries with EU5 cores on at least half of the state that don't own it all
		provs := c.g.States[st].Provinces
		coreCount := map[int64]int{}
		for _, p := range provs {
			seen := map[int64]bool{}
			if l := c.locByName(c.mainLoc[p]); l != nil {
				for _, co := range l.Cores {
					if !seen[co] {
						coreCount[co]++
						seen[co] = true
					}
				}
			}
		}
		claims := map[string]bool{}
		for id, n := range coreCount {
			tag := c.eu5ToTag[id]
			if tag == "" || c.w.Countries[tag] == nil || 2*n < len(provs) {
				continue
			}
			if r := regs[tag]; r != nil && len(r.Provinces) == len(provs) {
				continue
			}
			claims[tag] = true
		}
		c.w.Claims[st] = sortedKeys(claims)

		// incorporation
		for o, r := range regs {
			cc := c.w.Countries[o]
			if cc == nil || cc.Capital == "" || cc.Kind != "converted" {
				continue
			}
			if c.continentOf[st] == "" || c.continentOf[cc.Capital] == "" || c.continentOf[st] == c.continentOf[cc.Capital] {
				continue
			}
			own, all := 0.0, 0.0
			for _, p := range r.Pops {
				all += float64(p.Size)
				for _, cu := range cc.Cultures {
					if p.Culture == cu {
						own += float64(p.Size)
					}
				}
			}
			if all == 0 || own/all < 0.10 {
				r.Unincorporated = true
			}
		}
	}
}

// buildDiplomacy turns EU5 subjects (data/official/diplomatic_map.txt) and alliances into Victoria 3 pacts.
func (c *converter) buildDiplomacy() {
	subj := c.loadDiplomaticMap()
	have := func(tag string) bool { return tag != "" && c.w.Countries[tag] != nil }
	nSub, nAll, nSkip := 0, 0, 0
	for _, r := range c.s.Subjects {
		a, b := c.eu5ToTag[r.First], c.eu5ToTag[r.Second]
		if !have(a) || !have(b) || a == b {
			continue
		}
		t := subj[r.Kind]
		if t == "" {
			t = "puppet"
		}
		switch t {
		case "alliance", "defensive_pact", "guarantee_independence", "military_access", "power_bloc", "crown_land":
			c.w.Pacts = append(c.w.Pacts, Pact{First: a, Second: b, Type: "friendship"})
			continue
		case "embargo":
			continue
		}
		t = validSubjectType(t, c.w.Countries[a], c.w.Countries[b])
		if t == "personal_union" && !c.unionHolds(a, b) {
			t = ""
		}
		if t == "" {
			// Victoria 3 has no subject relation between these two (e.g. a decentralized nation)
			c.w.Pacts = append(c.w.Pacts, Pact{First: a, Second: b, Type: "friendship"})
			nSkip++
			continue
		}
		c.w.Pacts = append(c.w.Pacts, Pact{First: a, Second: b, Type: t})
		nSub++
	}
	idle := c.idleSubjects()
	for _, r := range c.s.Alliances {
		a, b := c.eu5ToTag[r.First], c.eu5ToTag[r.Second]
		if !have(a) || !have(b) || a == b {
			continue
		}
		if c.techsOf(c.w.Countries[a])[treatyTech] && c.techsOf(c.w.Countries[b])[treatyTech] && !idle[a] && !idle[b] {
			c.w.Pacts = append(c.w.Pacts, Pact{First: a, Second: b, Type: "alliance"})
		} else {
			c.w.Pacts = append(c.w.Pacts, Pact{First: a, Second: b, Type: "friendship"})
		}
		nAll++
	}
	c.buildTreaties(subj)
	sort.SliceStable(c.w.Pacts, func(i, j int) bool { return c.w.Pacts[i].First < c.w.Pacts[j].First })
	c.logf("Diplomacy: %d subject relations, %d alliances/friendships (alliances become treaties when both sides have International Relations).", nSub, nAll)
	if nSkip > 0 {
		c.logf("Diplomacy: %d EU5 subject relations became friendships because Victoria 3 has no subject type for them (decentralized nations cannot be subjects).", nSkip)
	}
}

// validSubjectType adapts a subject type to what Victoria 3 allows for the two
// countries' types (common/subject_types/00_subject_types.txt): puppets and
// protectorates need a recognized overlord, vassals and tributaries an
// unrecognized one, colonies and dominions a colonial subject, and decentralized
// nations can be neither overlord nor subject. Returns "" when nothing fits.
func validSubjectType(t string, over, sub *Country) string {
	if over == nil || sub == nil || over.Type == "decentralized" || sub.Type == "decentralized" {
		return ""
	}
	overRec := over.Type == "recognized" || over.Type == "colonial" || over.Type == "company"
	subColonial := sub.Type == "colonial" || sub.Type == "company"
	if t == "personal_union" {
		return t // any overlord and subject type
	}
	switch t {
	case "colony":
		if !subColonial {
			t = "puppet"
		}
	case "dominion":
		if sub.Type != "colonial" {
			t = "protectorate"
		}
	case "chartered_company":
		if !subColonial {
			t = "protectorate"
		}
	case "puppet":
		if subColonial {
			t = "colony"
		}
	case "protectorate":
		if sub.Type == "colonial" {
			t = "dominion"
		} else if sub.Type == "company" {
			t = "chartered_company"
		}
	}
	if overRec {
		switch t {
		case "vassal":
			t = "puppet"
		case "tributary":
			t = "protectorate"
		}
		if subColonial {
			switch t {
			case "puppet":
				t = "colony"
			case "protectorate":
				t = "dominion"
			}
		}
	} else {
		switch t {
		case "puppet", "colony", "crown_land":
			t = "vassal"
		case "protectorate", "dominion", "chartered_company":
			t = "tributary"
		}
	}
	return t
}

// loadDiplomaticMap reads "v3type = { eu5type eu5type }" lines; only the first
// type that lists an EU5 agreement counts. Numeric keys ("10 = { ... }") are
// relation boosts, not types, and are skipped.
func (c *converter) loadDiplomaticMap() map[string]string {
	out := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(c.opt.DataDir, "official", "diplomatic_map.txt")); err == nil {
		for _, n := range pdx.Parse(b) {
			if n.Key == "" || (n.Key[0] >= '0' && n.Key[0] <= '9') || n.Key[0] == '-' {
				continue
			}
			for _, v := range n.Values() {
				if _, seen := out[v]; !seen {
					out[v] = n.Key
				}
			}
		}
	}
	for k, v := range map[string]string{"colonial_nation": "colony", "vassal": "vassal", "tributary": "tributary", "personal_union": "personal_union"} {
		if _, ok := out[k]; !ok {
			out[k] = v
		}
	}
	return out
}

var _ = eu5.Unowned
