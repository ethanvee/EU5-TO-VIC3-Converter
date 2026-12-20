package convert

import (
	"math"

	"eu5tovic3/eu5"
)

// SocietalValues = weighted: EU5 societal values vote for Victoria 3 laws by
// how strongly a country leans, and the farming law (land reform) follows
// its leaning on serfdom and the strength of its nobles and peasants.
// SocietalValues = off keeps V1.24, which read only whole-number values
// (EU5 writes most with decimals, so most countries' values went unread)
// and gave every lean of 30 or more one vote.

// valueVote: the weight of a societal value's vote for its side. Weighted:
// nothing under 30, a quarter vote at 30, one vote (as much as one
// privilege) at 60, two at 100.
func valueVote(n float64, weighted bool) float64 {
	if n < -100 || n > 100 {
		return 0 // -999: the value does not apply to the country
	}
	a := math.Abs(n)
	if !weighted {
		if n != math.Trunc(n) || a < 30 {
			return 0
		}
		return 1
	}
	if a < 30 {
		return 0
	}
	return (a - 20) / 40
}

// extraValueLaws: value sides that vote for a law besides law_map.txt's,
// with SocietalValues = weighted.
var extraValueLaws = map[string]string{
	"law_censorship":        "absolutism",
	"law_right_of_assembly": "liberalism",
	"law_religious_schools": "spiritualist",
	"law_traditionalism":    "traditionalist",
}

const (
	farmStrongNobles    = 0.25 // nobles' share of the estates' taxable income
	farmStrongPeasants  = 0.40 // peasants' share of it
	farmHeavyPeasantTax = 0.80 // what peasants paid of their taxable income
)

var (
	serfdomPrivileges = map[string]bool{"noble_serfdom_rights": true, "banal_lordship": true, "manorial_courts": true}
	freePeasantPrivs  = map[string]bool{"peasants_autonomous_villages": true, "peasants_yeomanry": true, "land_owning_farmers": true}
)

// farmingChoice: serf, free or tenant, from the serfdom (-) vs free subjects
// (+) value, the privileges, and the estates' shares.
//   - leaning to free subjects at all: never serfdom; from 30, with strong
//     peasants or free-peasant privileges, free (peasant proprietorship or
//     homesteading)
//   - leaning to serfdom by 30 or more: serfdom
//   - leaning to it less: serfdom with serfdom privileges and strong nobles
//     or heavily taxed peasants
//   - everything else: tenant farmers
func farmingChoice(v float64, serfPriv, freePriv bool, nobles, peasants, burden float64) string {
	switch {
	case v >= 30 && (peasants >= farmStrongPeasants || freePriv):
		return "free"
	case v > 0:
		return "tenant"
	case v <= -30:
		return "serf"
	case v < 0 && serfPriv && (nobles >= farmStrongNobles || burden >= farmHeavyPeasantTax):
		return "serf"
	}
	return "tenant"
}

// farmingLaw picks the land reform law with SocietalValues = weighted; ""
// keeps the votes' choice.
func (c *converter) farmingLaw(cc *Country, gr *lawGroupRules, have, techs map[string]bool, oldWorld bool) string {
	ec := cc.EU5
	if ec == nil {
		return ""
	}
	v := ec.Values["serfdom_vs_free_subjects"]
	if v < -100 || v > 100 {
		v = 0
	}
	serfPriv, freePriv := false, false
	for _, p := range ec.Privileges {
		serfPriv = serfPriv || serfdomPrivileges[p]
		freePriv = freePriv || freePeasantPrivs[p]
	}
	total := 0.0
	for _, t := range ec.EstateTaxable {
		total += t
	}
	nobles, peasants, burden := 0.0, 0.0, 0.0
	if total > 0 {
		nobles, peasants = ec.EstateTaxable["nobles_estate"]/total, ec.EstateTaxable["peasants_estate"]/total
	}
	if t := ec.EstateTaxable["peasants_estate"]; t > 0 {
		burden = ec.EstateTaxPaid["peasants_estate"] / t
	}
	var try []string
	switch farmingChoice(v, serfPriv, freePriv, nobles, peasants, burden) {
	case "serf":
		for _, r := range gr.laws {
			if r.law == "law_manorialism" && c.lawVisible(r, cc, oldWorld, false) {
				try = append(try, "law_manorialism")
			}
		}
		try = append(try, "law_serfdom")
	case "free":
		if oldWorld {
			try = append(try, "law_peasant_proprietorship")
		} else {
			try = append(try, "law_homesteading")
		}
	}
	try = append(try, "law_tenant_farmers")
	for _, l := range try {
		if c.lawAllowed(l, have, techs) {
			return l
		}
	}
	return ""
}

// logSocietalValues says what SocietalValues = weighted gave.
func (c *converter) logSocietalValues() {
	if c.opt.SocietalValues != "weighted" {
		return
	}
	n := map[string]int{}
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
			if g := c.tech.LawGroup[l]; g == "lawgroup_land_reform" || g == "lawgroup_trade_policy" || g == "lawgroup_economic_system" {
				n[l]++
			}
		}
	}
	c.logf("SocietalValues = weighted: farming laws: %d serfdom, %d manorialism, %d tenant farmers, %d peasant proprietorship, %d homesteading; trade: %d free trade, %d protectionism, %d mercantilism, %d isolationism; economy: %d laissez-faire, %d interventionism, %d traditionalism, %d agrarianism; %d countries got international trade.",
		n["law_serfdom"], n["law_manorialism"], n["law_tenant_farmers"], n["law_peasant_proprietorship"], n["law_homesteading"],
		n["law_free_trade"], n["law_protectionism"], n["law_mercantilism"], n["law_isolationism"],
		n["law_laissez_faire"], n["law_interventionism"], n["law_traditionalism"], n["law_agrarianism"], granted)
}

// tradeIntent: what the mercantilism (-) vs free trade (+) value asks of the
// trade policy with SocietalValues = weighted: "free" from 80 or with EU5's
// free trade policy, "protect" from 40, "" otherwise (the votes decide).
func tradeIntent(ec *eu5.Country, el map[string]bool) string {
	if ec == nil {
		return ""
	}
	v := ec.Values["mercantilism_vs_free_trade"]
	if v < -100 || v > 100 {
		v = 0
	}
	switch {
	case v >= 80 || el["free_trade_policy"]:
		return "free"
	case v >= 40:
		return "protect"
	}
	return ""
}

// tradeLaw: free trade, else protectionism (it needs the stock exchange
// technology), else mercantilism; "" keeps the votes' choice.
func (c *converter) tradeLaw(intent string, have, techs map[string]bool) string {
	var try []string
	switch intent {
	case "free":
		try = []string{"law_free_trade", "law_protectionism", "law_mercantilism"}
	case "protect":
		try = []string{"law_protectionism", "law_mercantilism"}
	default:
		return ""
	}
	for _, l := range try {
		if c.lawAllowed(l, have, techs) {
			return l
		}
	}
	return ""
}

// tradeTech gives settled countries the international trade technology that
// mercantilism and free trade need, as vanilla's tiers 1-5 have it (the
// technology table leaves the bottom 30% in EU5 society advances without it,
// and those countries could only be isolationist). Tribes and hordes, EU5's
// closed borders and a strong inward leaning (60+) keep isolationism.
// Returns the technologies with it.
func (c *converter) tradeTech(cc *Country, el map[string]bool, techs map[string]bool) map[string]bool {
	ec := cc.EU5
	if ec == nil || techs["international_trade"] || ec.Government == "tribe" || ec.Government == "steppe_horde" || el["closed_borders_law"] {
		return techs
	}
	if v := ec.Values["outward_vs_inward"]; v >= 60 && v <= 100 {
		return techs
	}
	cc.ExtraTechs = append(cc.ExtraTechs, "international_trade")
	out := map[string]bool{"international_trade": true}
	for t := range techs {
		out[t] = true
	}
	return out
}

const (
	econCapitalistBurghers = 0.40 // burghers' share of the estates' taxable income: laissez-faire with free trade, else interventionism
	econTraditionalLean    = 60   // traditional economy leaning that keeps traditionalism
)

// econLaw picks the economic system with SocietalValues = weighted, tied to
// the trade policy:
//   - laissez-faire only for free trade countries whose burghers earn at
//     least 40% of the estates' taxable income
//   - interventionism where the burghers earn at least 40% (a commercial
//     economy; Victoria 3's traditionalism would also forbid the per-capita
//     taxation such countries get with Taxation = eu5), and for the other
//     free trade and protectionist countries and EU5's state-led policies
//     (war economy, royal charters, cameralism) or a mercantilist leaning
//     (30+), unless they lean 60+ to a traditional economy
//   - otherwise the votes, but never laissez-faire: traditionalism instead
//
// "" keeps the votes' choice.
func (c *converter) econLaw(ec *eu5.Country, el map[string]bool, intent, voted string, have, techs map[string]bool) string {
	if ec == nil {
		return ""
	}
	total, burghers := 0.0, 0.0
	for k, t := range ec.EstateTaxable {
		total += t
		if k == "burghers_estate" {
			burghers += t
		}
	}
	if total > 0 {
		burghers /= total
	}
	trad := ec.Values["capital_economy_vs_traditional_economy"]
	if trad < -100 || trad > 100 {
		trad = 0
	}
	merc := ec.Values["mercantilism_vs_free_trade"]
	stateLed := el["war_economy_policy"] || el["royal_charter_policy"] || el["cameralism_policy"] || (merc <= -30 && merc >= -100)
	var try []string
	if intent == "free" && burghers >= econCapitalistBurghers {
		try = append(try, "law_laissez_faire")
	}
	if burghers >= econCapitalistBurghers || ((intent != "" || stateLed) && trad < econTraditionalLean) {
		try = append(try, "law_interventionism")
	}
	if voted == "law_laissez_faire" || len(try) > 0 {
		try = append(try, "law_traditionalism")
	}
	for _, l := range try {
		if c.lawAllowed(l, have, techs) {
			return l
		}
	}
	return ""
}
