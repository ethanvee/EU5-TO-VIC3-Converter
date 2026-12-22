package convert

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Bureaucracy = enough (the default): countries start with the bureaucracy
// they use.
//
// A Victoria 3 country uses bureaucracy for every incorporated state, for the
// people in them (less under some laws) and for the levels of its institutions.
// When it uses more than it has, part of its taxes is lost, and from twice its
// supply on all of them (static modifier administrative_overburden). control.go
// sizes the administrations by taxation capacity, not by this. In a test game
// of December 2026 (1837-1856), 13 countries used more than twice their
// supply, the largest empires among them, and not one of them got any tax in
// the first year; four were still without in 1840, Africa until 1844, and its
// debt lasted all 20 years. Paper stayed 55% above its base price: the
// administrations used more than all mills made. In vanilla 1836, 287 of the
// 291 settled countries have enough bureaucracy. So:
//
//   - a settled country (not a tribe or horde) whose administrations fall
//     short gets the centralization technology, which 82% of vanilla's have:
//     its production method gives five times the bureaucracy for the same clerks;
//   - from 2M people on, a country that has it gets at least the
//     administrations it needs; for smaller ones a level costs more than the
//     taxes it saves, and the base every country has covers most of their use;
//   - a country gets the paper mills to supply its own administrations, and the
//     mills what they need (papermills.go).
//
// Bureaucracy = control is the way before: levels from EU5 control only.

const (
	baseBureaucracy        = 100  // every country (00_code_static_modifiers base values)
	stateBureaucracy       = 10   // STATE_BUREAUCRACY_BASE_COST per incorporated state
	personBureaucracy      = 4e-5 // STATE_BUREAUCRACY_POP_BASE_COST (4) per STATE_BUREAUCRACY_POP_MULTIPLE (100 000) people
	institutionBureaucracy = 1e-5 // per person and institution level
	minInstitutionCost     = 10   // MINIMUM_INVESTMENT_COST per institution level
	bureaucracySpare       = 1.05 // administrations are made for this much of the use
	adminTech              = "centralization"
	paperMill              = "building_paper_mill"
)

// bureaucracyStats counts what Bureaucracy = enough did, for the log.
type bureaucracyStats struct {
	techs, countries, levels, millCountries, mills int
	short                                          []string // countries of 2M+ people that still start short
}

// bureaucracyUse is the bureaucracy a country uses at the start.
func (c *converter) bureaucracyUse(cc *Country) float64 {
	states, people := 0.0, 0.0
	for _, st := range sortedKeys(c.w.Regions) {
		if r := c.w.Regions[st][cc.Tag]; r != nil && !r.Unincorporated {
			states++
			people += float64(r.Total)
		}
	}
	popMult, instMult := 1.0, 1.0
	for _, l := range cc.Laws {
		if d := c.tech.Laws[l]; d != nil {
			popMult += d.BureaucracyPop
			instMult += d.BureaucracyInst
		}
	}
	use := states*stateBureaucracy + people*personBureaucracy*math.Max(0, popMult)
	for _, inst := range sortedKeys(cc.Institutions) {
		use += float64(cc.Institutions[inst]) * math.Max(minInstitutionCost, people*institutionBureaucracy*instMult)
	}
	return use
}

// centralize gives a settled country whose administrations (levels, with the
// method its technologies allow) can't cover its use the centralization
// technology. It returns the country's technologies.
func (c *converter) centralize(cc *Country, techs map[string]bool, levels int, use float64) map[string]bool {
	if techs[adminTech] || cc.EU5 == nil || cc.EU5.Government == "tribe" || cc.EU5.Government == "steppe_horde" {
		return techs
	}
	pm, _ := c.adminMethod(techs)
	if baseBureaucracy+float64(levels)*c.tech.PMBureaucracy[pm] >= use*bureaucracySpare {
		return techs
	}
	own := map[string]bool{}
	for t := range techs {
		own[t] = true
	}
	c.grantTech(cc, own, adminTech)
	if own[adminTech] {
		c.burStats.techs++
	}
	return own
}

// adminsNeeded is how many levels a country needs to cover its use; 0 for
// small countries and for those without centralization.
func (c *converter) adminsNeeded(techs map[string]bool, use, people float64) int {
	pm, _ := c.adminMethod(techs)
	per := c.tech.PMBureaucracy[pm]
	if people < smallCountry || !techs[adminTech] || per <= 0 {
		return 0
	}
	return int(math.Max(0, math.Ceil((use*bureaucracySpare-baseBureaucracy)/per)))
}

// spread divides n over the keys by weight (largest remainders first).
func spread(n int, weight map[string]float64) map[string]int {
	out := map[string]int{}
	total := 0.0
	ks := sortedKeys(weight)
	for _, k := range ks {
		total += weight[k]
	}
	if n <= 0 || total <= 0 {
		return out
	}
	rest := map[string]float64{}
	left := n
	for _, k := range ks {
		ideal := float64(n) * weight[k] / total
		out[k] = int(ideal)
		rest[k] = ideal - float64(out[k])
		left -= out[k]
	}
	sort.SliceStable(ks, func(i, j int) bool { return rest[ks[i]] > rest[ks[j]] })
	for i := 0; i < left; i++ {
		out[ks[i%len(ks)]]++
	}
	return out
}

// supplyPaper adds the paper mills a country lacks to supply its own
// administrations (admin: state -> owner -> levels): in the states where it
// makes paper already, else where its people are. Less than half a mill is left
// to trade.
func (c *converter) supplyPaper(gen econ, admin map[string]map[string]int) {
	perMill := 0.0
	for _, g := range c.tech.BuildingPMGs[paperMill] {
		if pms := c.tech.PMGs[g]; len(pms) > 0 {
			perMill += c.tech.PMPaperOut[pms[0]] // new buildings start on the first method
		}
	}
	if gen == nil || perMill <= 0 {
		return
	}
	levels := map[string]int{}
	for _, owners := range admin {
		for o, lv := range owners {
			levels[o] += lv
		}
	}
	for _, o := range sortedKeys(levels) {
		cc := c.w.Countries[o]
		techs := c.techsOf(cc)
		if req := c.tech.BuildingReq[paperMill]; len(req) > 0 && !anyTech(techs, req) {
			continue
		}
		pm, _ := c.adminMethod(techs)
		mills, people, have := map[string]float64{}, map[string]float64{}, 0
		for st, regs := range c.w.Regions {
			if r := regs[o]; r != nil {
				people[st] = float64(r.Total)
				if n := gen[st][o][paperMill]; n > 0 {
					mills[st] = float64(n)
					have += n
				}
			}
		}
		extra := int(math.Round(float64(levels[o])*c.tech.PMPaperIn[pm]/perMill)) - have
		if extra <= 0 {
			continue
		}
		where := mills
		if have == 0 {
			where = people
		}
		for st, n := range spread(extra, where) {
			if n == 0 {
				continue
			}
			if gen[st] == nil {
				gen[st] = map[string]map[string]int{}
			}
			if gen[st][o] == nil {
				gen[st][o] = map[string]int{}
			}
			gen[st][o][paperMill] += n
		}
		c.burStats.millCountries++
		c.burStats.mills += extra
		c.report("paper     %-4s %d paper mills more (it had %d) for the paper of %d administrations", o, extra, have, levels[o])
	}
}

// logBureaucracy says what Bureaucracy = enough did.
func (c *converter) logBureaucracy() {
	s := c.burStats
	sort.Strings(s.short)
	list := "none"
	if n := len(s.short); n > 12 {
		list = strings.Join(s.short[:12], ", ") + fmt.Sprintf(" and %d more", n-12)
	} else if n > 0 {
		list = strings.Join(s.short, ", ")
	}
	c.logf("Bureaucracy = enough: %d countries get the centralization technology, %d countries %d more administrations to cover the bureaucracy they use, and %d countries %d more paper mills for their administrations. Countries of 2M+ people that still start short: %s.",
		s.techs, s.countries, s.levels, s.millCountries, s.mills, list)
}
