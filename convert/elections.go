package convert

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"eu5tovic3/eu5"
)

// Elections = eu5: a country that holds elections in EU5 holds them in
// Victoria 3. EU5 elects only rulers (the government's heir_selection), and
// the voting laws in law_map.txt list which successions count: republics with
// terms of office and kingdoms that elect their king. Such a country gets a
// voting law before any other law on who holds power, and the technology for
// it. A republic that elects a ruler for life from the ruling minority is what
// Victoria 3 calls an oligarchy.
//
// Without elections a kingdom stays a kingdom, and societal values alone don't
// let its people vote; EU5 laws that give power to the commoners or to a
// parliament still do. A liberal leaning makes it an oligarchy instead of an
// autocracy, unless the crown rules absolutely, with right of assembly
// (extraValueLaws).
//
// Elections = votes is V1.24: a liberal leaning alone made a kingdom a
// parliamentary republic, and with it or a plutocratic one its people voted.

// electionRules tells whether Elections = eu5 applies.
func (c *converter) electionRules() bool {
	return c.opt.SocietalValues == "weighted" && c.opt.Elections != "votes"
}

// holdsElections tells whether the country elects its ruler in EU5.
func (c *converter) holdsElections(ec *eu5.Country, lm map[string]*lawGroupRules) bool {
	gr := lm["lawgroup_distribution_of_power"]
	return gr != nil && c.electionRules() && ec.HeirSelection != "" &&
		slices.ContainsFunc(gr.laws, func(r *lawRule) bool { return r.elections[ec.HeirSelection] })
}

func isVotingLaw(law string) bool { return slices.Contains(votingLaws, law) }

// Votes tells whether citizens vote under these laws.
func Votes(laws []string) bool { return slices.ContainsFunc(laws, isVotingLaw) }

// leansLiberal: 30 or more to liberalism.
func leansLiberal(ec *eu5.Country) bool {
	v := ec.Values["absolutism_vs_liberalism"]
	return v > 0 && valueVote(v, true) > 0
}

// logElections tells who votes and why, the countries with most people first.
func (c *converter) logElections(lm map[string]*lawGroupRules) {
	if !c.electionRules() || lm == nil {
		return
	}
	var elect, cannot, kings, byLaw []*Country
	for _, cc := range c.w.Countries {
		if cc.EU5 == nil {
			continue
		}
		votes := slices.ContainsFunc(cc.Laws, isVotingLaw)
		switch {
		case c.holdsElections(cc.EU5, lm):
			if votes {
				elect = append(elect, cc)
			} else {
				cannot = append(cannot, cc)
			}
		case cc.EU5.Government == "republic":
		case votes:
			byLaw = append(byLaw, cc)
		case leansLiberal(cc.EU5) && slices.Contains(cc.Laws, "law_oligarchy"):
			kings = append(kings, cc)
		}
	}
	names := func(ccs []*Country) string {
		sort.Slice(ccs, func(i, j int) bool {
			if ccs[i].EU5.Population != ccs[j].EU5.Population {
				return ccs[i].EU5.Population > ccs[j].EU5.Population
			}
			return ccs[i].Tag < ccs[j].Tag
		})
		var s []string
		for i, cc := range ccs {
			if i == 12 {
				s = append(s, "...")
				break
			}
			s = append(s, c.countryName(cc.EU5)+" ("+cc.Tag+")")
		}
		if len(s) == 0 {
			return "0"
		}
		return fmt.Sprintf("%d (%s)", len(ccs), strings.Join(s, ", "))
	}
	c.logf("Elections = eu5: countries that elect their ruler in EU5 and vote: %s; that Victoria 3 doesn't let vote: %s; that vote because of an EU5 law: %s; without elections but liberal, so an oligarchy: %s.",
		names(elect), names(cannot), names(byLaw), names(kings))
}
