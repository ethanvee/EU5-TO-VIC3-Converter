package convert

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"eu5tovic3/eu5"
)

// Law rules for SocietalValues = weighted that look at what EU5 countries
// are, not only at their policies: some EU5 policies are what nearly every
// country has (slavery allowed, open borders, the traditional distribution
// of power), so as votes they made the same Victoria 3 law nearly everywhere.

// weightedSilent are EU5 policies that do not vote with SocietalValues =
// weighted; the rules below or the government type decide instead.
var weightedSilent = map[string]bool{
	"slavery_allowed":                       true, // slaves decide (slaveryLaw)
	"open_borders_law":                      true, // migration controls, unless the country leans outward
	"dop_traditional_distribution_of_power": true, // monarchies autocracy, republics oligarchy
	"blood_tax_of_foreigners":               true, // EU5's foreign culture law: one of two options nearly everyone has;
	"allow_foreign_rituals":                 true, // citizenship follows the government and strong leanings instead
	"all_cultures":                          true, // levies from all cultures, not a citizenship law
}

const (
	slaveTradeShare          = 0.01 // slaves among the people for slave trade
	colonisedShare           = 0.02 // people in recently colonised locations for a colonial law
	regularArmyShare         = 0.50 // regular (not levy) men in the army for a professional army
	migrationLeanings        = 60   // outward (-) or inward (+) leaning that opens or closes the borders
	policeNobles             = 0.45 // nobles' share of the estates' taxable income for local police
	policeNoblesWithLaw      = 0.35 // the same with an EU5 law that empowers the nobles
	policePowerNobles        = 0.35 // nobles' share of the country's power for local police
	policePowerNoblesWithLaw = 0.25 // the same with an EU5 law that empowers the nobles
	bureaucracyNobles        = 0.20 // nobles' share of the country's power that keeps hereditary bureaucrats
	oligarchyCrown           = 0.40 // crown's share of the country's power under which monarchies get oligarchy
)

// votingLaws are the distribution of power laws in which citizens vote.
var votingLaws = []string{"law_landed_voting", "law_wealth_voting", "law_census_voting", "law_universal_suffrage"}

// lawFact is what the law rules need to know about an EU5 country.
type lawFact struct {
	people, slaves, colonised float64            // colonised: people in locations first owned less than colonyYears ago, after the game start
	regular, levy             float64            // thousands of men
	estateBase                map[string]float64 // estate -> people x power_per_pop
	crownBase                 float64            // people x control
	controlSum, locations     float64
}

func (c *converter) lawFactOf(id int64) lawFact {
	if c.lawFacts == nil {
		c.lawFacts = map[int64]*lawFact{}
		get := func(id int64) *lawFact {
			f := c.lawFacts[id]
			if f == nil {
				f = &lawFact{}
				c.lawFacts[id] = f
			}
			return f
		}
		start, now := 0.0, 0.0
		if c.s.Date != "" {
			now = dateYears(c.s.Date)
		}
		for _, l := range c.s.Locations {
			if l.FirstOwned != "" {
				if y := dateYears(l.FirstOwned); start == 0 || y < start {
					start = y
				}
			}
		}
		for _, l := range c.s.Locations {
			if l.Owner < 0 {
				continue
			}
			f := get(l.Owner)
			ctl := l.Control
			if ctl < 0 {
				ctl = 1
			}
			f.controlSum += ctl
			f.locations++
			people, slaves := 0.0, 0.0
			for _, pid := range l.PopIDs {
				if p := c.s.Pops[pid]; p != nil {
					f.crownBase += p.Size * ctl
					if ep := c.opt.Defs; ep != nil && ep.EstatePower != nil {
						if e := ep.EstatePower.PopEstate[p.Type]; e != "" {
							if f.estateBase == nil {
								f.estateBase = map[string]float64{}
							}
							f.estateBase[e] += p.Size * ep.EstatePower.PerPop[p.Type]
						}
					}
					people += p.Size
					if p.Type == "slaves" {
						slaves += p.Size
					}
				}
			}
			f.people += people
			f.slaves += slaves
			if l.FirstOwned != "" && now > 0 {
				if y := dateYears(l.FirstOwned); y > start+0.01 && now-y < colonyYears {
					f.colonised += people
				}
			}
		}
		for _, u := range c.s.Subunits {
			if strings.HasPrefix(c.opt.Defs.UnitCategory[u.Type], "navy_") || u.Strength <= 0 {
				continue
			}
			f := get(u.Owner)
			if u.Levy {
				f.levy += u.Strength
			} else if u.Mercenary {
				f.regular += u.Strength / 2
			} else {
				f.regular += u.Strength
			}
		}
	}
	if f := c.lawFacts[id]; f != nil {
		return *f
	}
	return lawFact{}
}

// firstAllowed returns the first law of try the country can have, or "".
func (c *converter) firstAllowed(have, techs map[string]bool, try ...string) string {
	for _, l := range try {
		if c.tech.Laws[l] != nil && c.lawAllowed(l, have, techs) {
			return l
		}
	}
	return ""
}

// weightedLaw applies the rules to the law the votes picked for group g;
// "" keeps it.
func (c *converter) weightedLaw(cc *Country, gr *lawGroupRules, el map[string]bool, pick string, have, techs map[string]bool) string {
	ec := cc.EU5
	if ec == nil {
		return ""
	}
	f := c.lawFactOf(ec.ID)
	switch gr.group {
	case "lawgroup_slavery":
		// banned where EU5 outlawed slavery or, with SlaveryLaw = slaves, nobody
		// is a slave; slave trade where slaves are 1%+ of the people (colonial
		// slavery in colonial nations); otherwise the government's law: legacy
		// slavery, debt slavery for tribes and hordes (values do not vote:
		// EU5's free subjects leaning is about serfs)
		if el["slavery_outlawed"] || (c.opt.SlaveryLaw != "legacy" && f.people > 0 && f.slaves <= 0) {
			return c.firstAllowed(have, techs, "law_slavery_banned")
		}
		if f.people <= 0 || f.slaves/f.people < slaveTradeShare {
			if ec.Government == "tribe" || ec.Government == "steppe_horde" {
				return c.firstAllowed(have, techs, "law_debt_slavery", "law_legacy_slavery")
			}
			return c.firstAllowed(have, techs, "law_legacy_slavery", "law_debt_slavery")
		}
		if cc.Type == "colonial" {
			return c.firstAllowed(have, techs, "law_colonial_slavery", "law_slave_trade")
		}
		return c.firstAllowed(have, techs, "law_slave_trade")
	case "lawgroup_church_and_state":
		// EU5's clergy estate law separate_clergy_from_state takes the clergy
		// out of government; most such countries still lean strongly
		// spiritualist. Total separation with secular education and a humanist
		// leaning (30+), or with that clergy law and no spiritualist leaning
		// (30+); freedom of conscience with that clergy law and a spiritualist
		// leaning under 60.
		if pick == "law_caesaropapism" || pick == "law_millet_system" {
			return ""
		}
		v := ec.Values["spiritualist_vs_humanist"]
		if v < -100 || v > 100 {
			v = 0
		}
		sep := ec.Laws["clergy_rights_laws"] == "separate_clergy_from_state_policy"
		if ec.Laws["education_masses_law"] == "secular_education" && (v >= 30 || (sep && v > -30)) {
			return c.firstAllowed(have, techs, "law_total_separation", "law_freedom_of_conscience")
		}
		if sep && v > -60 && pick != "law_total_separation" {
			return c.firstAllowed(have, techs, "law_freedom_of_conscience")
		}
	case "lawgroup_migration":
		v := ec.Values["outward_vs_inward"]
		switch {
		case v >= migrationLeanings && v <= 100:
			return c.firstAllowed(have, techs, "law_closed_borders")
		case v <= -migrationLeanings && v >= -100:
			return c.firstAllowed(have, techs, "law_no_migration_controls")
		}
	case "lawgroup_distribution_of_power":
		// monarchies, theocracies and hordes: absolute rule gives autocracy;
		// otherwise oligarchy with a liberal leaning (elections.go) or where the
		// crown holds under 40% of the country's power (estatepower.go), else
		// autocracy. EU5's figurehead crown and
		// nobles' electorate hardly weaken the crown in the game (measured:
		// still 50-55% crown power), so they do not decide it on their own.
		// Without EU5's files: the crown estate law (figurehead: oligarchy),
		// then the nobles' (an electorate: oligarchy), otherwise autocracy
		// unless an EU5 policy or reform gives power to the nobles, clergy or
		// burghers. Voting laws the votes picked stay.
		if (pick != "law_oligarchy" && pick != "law_autocracy") || (ec.Government != "monarchy" && ec.Government != "theocracy" && ec.Government != "steppe_horde") {
			return ""
		}
		if ec.Laws["crown_rights_laws"] != "absolute_rule_policy" {
			if c.electionRules() && leansLiberal(ec) {
				return c.firstAllowed(have, techs, "law_oligarchy")
			}
			if p := c.estatePowers(ec); p != nil {
				if p["crown_estate"] < oligarchyCrown {
					return c.firstAllowed(have, techs, "law_oligarchy")
				}
				return c.firstAllowed(have, techs, "law_autocracy")
			}
		}
		switch ec.Laws["crown_rights_laws"] {
		case "absolute_rule_policy":
			return c.firstAllowed(have, techs, "law_autocracy")
		case "figurehead_position_policy":
			return c.firstAllowed(have, techs, "law_oligarchy")
		}
		switch ec.Laws["nobles_rights_laws"] {
		case "nobles_electorate_policy":
			return c.firstAllowed(have, techs, "law_oligarchy")
		}
		if pick != "law_oligarchy" {
			return ""
		}
		for _, r := range gr.laws {
			if r.law != "law_oligarchy" {
				continue
			}
			for e := range el {
				if r.policies[e] || r.reforms[e] || r.privileges[e] {
					return ""
				}
			}
		}
		return c.firstAllowed(have, techs, "law_autocracy")
	case "lawgroup_policing":
		// police from who holds power: a dedicated police for absolute crowns
		// with EU5's secret police; local police (run by local notables) where
		// the nobles hold 35%+ of the country's power (estatepower.go, the crown
		// included), or 25%+ with an EU5 law that empowers them; without EU5's
		// files, 45% / 35% of the estates' taxable income instead. A rule never
		// replaces a better police the vote already gave (policeRank).
		if ec.Laws["crown_rights_laws"] == "absolute_rule_policy" && ec.Laws["intelligence_agency"] == "secret_police_policy" {
			if l := c.firstAllowed(have, techs, "law_dedicated_police"); l != "" {
				return betterPolice(pick, l)
			}
		}
		nobles, strong, withLaw := estateShare(ec, "nobles_estate"), policeNobles, policeNoblesWithLaw
		if p := c.estatePowers(ec); p != nil {
			nobles, strong, withLaw = p["nobles_estate"], policePowerNobles, policePowerNoblesWithLaw
		}
		switch ec.Laws["nobles_rights_laws"] {
		case "nobles_electorate_policy", "strengthen_nobles_rights_policy", "rural_nobles_authority_policy":
			if nobles >= withLaw {
				return betterPolice(pick, c.firstAllowed(have, techs, "law_local_police"))
			}
		}
		if nobles >= strong {
			return betterPolice(pick, c.firstAllowed(have, techs, "law_local_police"))
		}
	case "lawgroup_labour_associations":
		if c.opt.WorkerLaws != "votes" {
			return c.firstAllowed(have, techs, workerLaws(ec, c.opt.WorkerLaws != "unions" && have["law_interventionism"])...)
		}
	case "lawgroup_bureaucracy":
		if c.opt.Bureaucrats != "votes" {
			if l := c.firstAllowed(have, techs, bureaucratLaws(ec, anyIn(votingLaws, have), cc.Tag == "AUS")...); l != "" {
				return l
			}
		}
		// republics with a voting law (decided before this group) elect their
		// officials where the votes chose appointed bureaucrats
		if pick == "law_appointed_bureaucrats" && ec.Government == "republic" && anyIn(votingLaws, have) {
			if l := c.firstAllowed(have, techs, "law_elected_bureaucrats"); l != "" {
				return l
			}
		}
		// monarchies and tribes whose nobles hold 20%+ of the country's power
		// (estatepower.go) keep hereditary bureaucrats where the votes chose
		// appointed ones: the nobles still run the administration
		if pick == "law_appointed_bureaucrats" && (ec.Government == "monarchy" || ec.Government == "tribe") {
			if p := c.estatePowers(ec); p != nil && p["nobles_estate"] >= bureaucracyNobles {
				if cc.Tag == "AUS" {
					return c.firstAllowed(have, techs, "law_crownland_diets", "law_hereditary_bureaucrats")
				}
				return c.firstAllowed(have, techs, "law_hereditary_bureaucrats")
			}
		}
	case "lawgroup_army_model":
		// a professional army where most men serve in regular regiments
		if t := f.regular + f.levy; t > 0 && f.regular/t >= regularArmyShare {
			return c.firstAllowed(have, techs, "law_professional_army")
		}
	case "lawgroup_colonization":
		// colonial institutions only for countries that colonise: colonial
		// nations and countries with recently colonised land
		if (pick == "law_colonial_exploitation" || pick == "law_colonial_resettlement") &&
			cc.Type != "colonial" && (f.people <= 0 || f.colonised/f.people < colonisedShare) {
			return c.firstAllowed(have, techs, "law_no_colonial_affairs")
		}
	}
	return ""
}

// workerLaws (WorkerLaws = eu5) are the laws on workers' associations a
// country may start with, best first: combination acts where EU5's Restricted
// Worker Unions reform outlaws them, otherwise the guild system, vanilla's
// usual law (laissez-faire rules it out, which leaves combination acts).
//
// With interventionism the guilds are gone as well, unless EU5's laws protect
// them: in vanilla 71 of the 81 interventionist countries have no guilds, and
// with guilds everywhere 95% of the converted world's industry had them
// (vanilla 42%).
func workerLaws(ec *eu5.Country, interventionism bool) []string {
	guilds := ec.Laws["burghers_rights_laws"] == "strong_guilds_policy" || slices.Contains(ec.Privileges, "formal_guilds")
	if slices.Contains(ec.Reforms, "the_combination_act") || (interventionism && !guilds) {
		return []string{"law_combination_acts", "law_guild_system"}
	}
	return []string{"law_guild_system", "law_combination_acts"}
}

// bureaucratLaws (Bureaucrats = eu5) are the bureaucracy laws, best first, for
// an EU5 country whose laws say how it picks its officials; nil when they do
// not (clergy as administrators, no cabinet law), which leaves it to the votes
// and the nobles' power:
//   - imperial examinations, Meritocratic Recruitment ("for their talents, and
//     not for their parentage") and the Sinicized Cabinet: appointed, or
//     elected in a republic with a voting law, however strong the nobles are;
//   - Dynastic Administration ("only the relatives of the ruler") and Nobles
//     of the Robe: hereditary, for Austria its crownland diets.
func bureaucratLaws(ec *eu5.Country, votes, austria bool) []string {
	cabinet := ec.Laws["cabinet_laws"]
	switch {
	case ec.Laws["imperial_examination_law"] == "continue_the_imperial_examination",
		cabinet == "meritocratic_recruitment_policy", cabinet == "sinicized_cabinet_policy":
		if ec.Government == "republic" && votes {
			return []string{"law_elected_bureaucrats", "law_appointed_bureaucrats"}
		}
		return []string{"law_appointed_bureaucrats"}
	case cabinet == "dynastic_administration_policy", cabinet == "nobles_of_the_robe_policy":
		if austria {
			return []string{"law_crownland_diets", "law_hereditary_bureaucrats"}
		}
		return []string{"law_hereditary_bureaucrats"}
	}
	return nil
}

// weightedLogGroups are the law groups logSocietalValues counts.
var weightedLogGroups = []string{
	"lawgroup_land_reform", "lawgroup_trade_policy", "lawgroup_economic_system", "lawgroup_slavery",
	"lawgroup_migration", "lawgroup_distribution_of_power", "lawgroup_bureaucracy", "lawgroup_army_model", "lawgroup_colonization", "lawgroup_church_and_state", "lawgroup_policing", "lawgroup_citizenship", "lawgroup_education_system", "lawgroup_labour_associations", "lawgroup_caste_hegemony", "lawgroup_edo_social_system",
}

func (c *converter) logSocietalValues() {
	if c.opt.SocietalValues != "weighted" {
		return
	}
	n := map[string]map[string]int{}
	granted := 0
	for _, cc := range c.w.Countries {
		if cc.EU5 == nil {
			continue
		}
		for _, t := range cc.ExtraTechs {
			if t == "international_trade" {
				granted++
			}
		}
		for _, l := range cc.Laws {
			g := c.tech.LawGroup[l]
			if n[g] == nil {
				n[g] = map[string]int{}
			}
			n[g][l]++
		}
	}
	var parts []string
	for _, g := range weightedLogGroups {
		var ls []string
		for l := range n[g] {
			ls = append(ls, l)
		}
		sort.Slice(ls, func(i, j int) bool {
			if n[g][ls[i]] != n[g][ls[j]] {
				return n[g][ls[i]] > n[g][ls[j]]
			}
			return ls[i] < ls[j]
		})
		var s []string
		for _, l := range ls {
			s = append(s, fmt.Sprintf("%d %s", n[g][l], strings.TrimPrefix(l, "law_")))
		}
		parts = append(parts, strings.TrimPrefix(g, "lawgroup_")+": "+strings.Join(s, ", "))
	}
	c.logf("SocietalValues = weighted: %s; %d countries got international trade.", strings.Join(parts, "; "), granted)
}

// grantTech gives the country technology t and the ones it needs (Victoria 3
// requires all of a technology's unlocking_technologies) that it lacks;
// techs is updated.
func (c *converter) grantTech(cc *Country, techs map[string]bool, t string) {
	if techs[t] || !c.tech.Techs[t] {
		return
	}
	techs[t] = true
	for _, r := range c.tech.TechReq[t] {
		c.grantTech(cc, techs, r)
	}
	cc.ExtraTechs = append(cc.ExtraTechs, t)
}

// estateShare is an estate's part of the estates' taxable income.
func estateShare(ec *eu5.Country, estate string) float64 {
	total := 0.0
	for _, t := range ec.EstateTaxable {
		total += t
	}
	if total <= 0 {
		return 0
	}
	return ec.EstateTaxable[estate] / total
}

// southAsianHeritage are the heritages of Victoria 3's heritage_group_south_asian
// (common/discrimination_traits/00_cultural_heritages.txt).
var southAsianHeritage = map[string]bool{
	"heritage_assamese": true, "heritage_carnatic": true, "heritage_central": true, "heritage_deccani": true,
	"heritage_gangetic": true, "heritage_gujarati": true, "heritage_himalayan": true, "heritage_indusine": true,
	"heritage_insular": true, "heritage_kashmiri": true, "heritage_rajasthani": true,
}

// hierarchyLaw sets the country's social hierarchy from its people, as
// Victoria 3 defines them (common/social_hierarchies): the Edo system for
// a Japanese or Ryukyuan primary culture, the caste system for a Hindu
// state with a South Asian primary culture, otherwise the default (a
// re-used vanilla tag's own one is replaced). It returns the law of the
// hierarchy's law group that vanilla starts such countries with, or "".
func (c *converter) hierarchyLaw(cc *Country) string {
	if cc.Type == "decentralized" {
		return ""
	}
	cc.SocialHierarchy = "default_social_hierarchy"
	if len(cc.Cultures) == 0 {
		return ""
	}
	prim := cc.Cultures[0]
	law := ""
	switch {
	case prim == "japanese" || prim == "ryukyuan": // the Edo system covers only these exact cultures
		cc.SocialHierarchy, law = "edo_system", "law_intermediate_edo_system"
	case cc.Religion == "hindu" && southAsianHeritage[c.g.CultureHeritage[prim]]:
		cc.SocialHierarchy, law = "british_indian_caste_system", "law_hindu_caste_not_enforced"
	}
	if law == "" || c.tech.Laws[law] == nil {
		return ""
	}
	return law
}

// policeRank orders the policing laws from none to the strongest police.
var policeRank = map[string]int{"law_no_police": 0, "law_local_police": 1, "law_dedicated_police": 2, "law_militarized_police": 3}

// betterPolice returns the vote's pick when it is a stronger police than
// the rule's law l, so that a rule never lowers the police a country gets.
func betterPolice(pick, l string) string {
	if l == "" {
		return ""
	}
	if r, ok := policeRank[pick]; ok && r > policeRank[l] {
		return pick
	}
	return l
}
