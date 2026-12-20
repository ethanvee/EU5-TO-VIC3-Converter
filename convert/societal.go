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
	for _, cc := range c.w.Countries {
		if cc.EU5 == nil {
			continue
		}
		for _, l := range cc.Laws {
			if g := c.tech.LawGroup[l]; g == "lawgroup_land_reform" || g == "lawgroup_trade_policy" {
				n[l]++
			}
		}
	}
	c.logf("SocietalValues = weighted: farming laws: %d serfdom, %d manorialism, %d tenant farmers, %d peasant proprietorship, %d homesteading; trade: %d free trade, %d protectionism, %d mercantilism, %d isolationism.",
		n["law_serfdom"], n["law_manorialism"], n["law_tenant_farmers"], n["law_peasant_proprietorship"], n["law_homesteading"],
		n["law_free_trade"], n["law_protectionism"], n["law_mercantilism"], n["law_isolationism"])
}

// tradeLaw picks the trade policy with SocietalValues = weighted from the
// mercantilism (-) vs free trade (+) value: free trade from 80 or with EU5's
// free trade policy, protectionism from 50 (it needs the stock exchange
// technology, else mercantilism). Under 50 "" keeps the votes' choice.
func (c *converter) tradeLaw(ec *eu5.Country, el, have, techs map[string]bool) string {
	if ec == nil {
		return ""
	}
	v := ec.Values["mercantilism_vs_free_trade"]
	if v < -100 || v > 100 {
		v = 0
	}
	var try []string
	switch {
	case v >= 80 || el["free_trade_policy"]:
		try = []string{"law_free_trade", "law_protectionism", "law_mercantilism"}
	case v >= 50:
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
