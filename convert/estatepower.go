package convert

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"

	"eu5tovic3/eu5"
)

// Estate power as EU5 calculates it, rebuilt from the save and EU5's game
// files (EU5 does not save it). Checked against the estate power EU5 itself
// reports for every country of a 1837 save (measured in game with a debug
// console script):
//   - an estate's power is the people of its pop types times their
//     power_per_pop (nobles 25, clergy 10, burghers 4, tribesmen 0.25,
//     peasants 0.025, ... per thousand), times (1 +
//     base_<estate>_power_modifier), (1 + global_<estate>_power +
//     global_estate_power) and (1 + its wealth): the estate's gold against
//     the country's monthly tax income (estateWealthDiv), at most +100%
//   - the modifiers come from the country's policies, privileges, reforms,
//     advances, societal values (scaled by the leaning), religion, religious
//     aspects, parliament type, capital buildings, timed modifiers,
//     legitimacy and the ruler (administrative skill, traits)
//   - the crown has no power of its own in the locations: it gets
//     crownPerBase x the estates' base power (their people x power_per_pop,
//     before modifiers) x crown_power_from_population x (1 +
//     global_crown_estate_power). A test in game (estate power modifiers
//     given to a fifth of the countries each) showed the crown does not
//     follow the estates' modified power, only its own modifiers
//
// Left out: local modifiers (buildings, town rights), cabinet and command
// seats, and the estates' culture and religion penalties.

var (
	// crownPerBase is the crown power per point of the estates' base power.
	crownPerBase = 0.885
	// estateWealthDiv: an estate's wealth bonus is its gold / (this x the
	// country's monthly tax income), at most 1.
	estateWealthDiv = 440.0
	// controlBonus: EU5's average_control_50 gives crown_power_from_population
	// controlBonus x (average control - 0.5): +25% at full control, less
	// below half control.
	controlBonus = 0.5
)

// estateModifiers sums the estate power modifiers a country has.
func (c *converter) estateModifiers(ec *eu5.Country) map[string]float64 {
	d := c.opt.Defs.EstatePower
	mods := map[string]float64{}
	add := func(src string, scale float64) {
		for k, v := range d.Mods[src] {
			mods[k] += v * scale
		}
	}
	for _, p := range ec.Laws {
		add("policy:"+p, 1)
	}
	for _, p := range ec.Privileges {
		add("privilege:"+p, 1)
	}
	for _, r := range ec.Reforms {
		add("reform:"+r, 1)
	}
	for _, a := range ec.AdvanceList {
		add("advance:"+a, 1)
	}
	for v, x := range ec.Values {
		switch {
		case x < -100 || x > 100:
		case x < 0:
			add("value_left:"+v, -x/100)
		case x > 0:
			add("value_right:"+v, x/100)
		}
	}
	if r := c.s.Religions[ec.PrimaryReligion]; r != nil {
		add("religion:"+r.Name, 1)
	}
	for _, a := range ec.ReligiousAspects {
		add("aspect:"+a, 1)
	}
	if ec.ParliamentType != "" {
		add("parliament:"+ec.ParliamentType, 1)
	}
	for _, b := range c.s.Buildings {
		if b.Location == ec.Capital && b.Owner == ec.ID {
			add("building:"+b.Type, 1)
		}
	}
	for m, size := range ec.TimedModifiers {
		add("static:"+m, size)
	}
	if ec.TaxIncome > 0 && ec.TradeValue > 0 {
		add("static:trade_vs_tax", math.Min(1, ec.TradeValue/(5*ec.TaxIncome)))
	}
	if ec.Government == "monarchy" {
		if ec.GovPower > 50 {
			add("auto:high_legitimacy", ec.GovPower/100)
		}
		if ec.Variables["successful_court_and_country_variable"] {
			add("auto:court_and_country_modifier", ec.GovPower/100)
		}
	}
	if r := c.s.Characters[ec.Ruler]; r != nil {
		add("static:ruler_adm", r.Adm)
		for _, t := range r.Traits {
			add("static:"+t, 1)
		}
	}
	return mods
}

// estatePowers returns each estate's share of the country's power, the crown
// (crown_estate) included, or nil.
func (c *converter) estatePowers(ec *eu5.Country) map[string]float64 {
	d := c.opt.Defs
	if ec == nil || d == nil || d.EstatePower == nil {
		return nil
	}
	f := c.lawFactOf(ec.ID)
	if len(f.estateBase) == 0 {
		return nil
	}
	mods := c.estateModifiers(ec)
	pw := map[string]float64{}
	estates, base := 0.0, 0.0
	for e, b := range f.estateBase {
		base += b
		m := (1 + mods["base_"+e+"_power_modifier"]) * (1 + mods["global_"+e+"_power"] + mods["global_estate_power"])
		if ec.TaxIncome > 0 {
			m *= 1 + math.Min(1, ec.EstateGold[e]/(estateWealthDiv*ec.TaxIncome))
		}
		if m > 0 {
			pw[e] = b * m
			estates += pw[e]
		}
	}
	fromPop := d.EstatePower.CrownFromPopulation + mods["crown_power_from_population"]
	if f.locations > 0 {
		fromPop += controlBonus * (f.controlSum/f.locations - 0.5)
	}
	if m := 1 + mods["global_crown_estate_power"]; m > 0 && fromPop > 0 {
		pw["crown_estate"] = base * crownPerBase * fromPop * m
	}
	if os.Getenv("EU5TOVIC3_ESTATEDUMP") != "" {
		fmt.Fprintf(os.Stderr, "ESTDUMP,%s,%.2f,%.2f,%.4f,%.4f,%.4f,%.2f", ec.Tag, f.people, f.crownBase, f.controlSum/math.Max(1, f.locations), d.EstatePower.CrownFromPopulation+mods["crown_power_from_population"], mods["global_crown_estate_power"], estates)
		for _, e := range []string{"nobles_estate", "clergy_estate", "burghers_estate", "peasants_estate", "tribes_estate", "cossacks_estate", "dhimmi_estate"} {
			fmt.Fprintf(os.Stderr, ",%.2f", pw[e])
		}
		for _, k := range []string{"global_nobles_estate_power", "global_clergy_estate_power", "global_burghers_estate_power"} {
			fmt.Fprintf(os.Stderr, ",%.4f", mods[k])
		}
		fmt.Fprintln(os.Stderr)
	}
	total := 0.0
	for _, v := range pw {
		total += v
	}
	if total <= 0 {
		return nil
	}
	for e := range pw {
		pw[e] /= total
	}
	return pw
}

// logEstatePower logs the estate power of the most populous countries.
func (c *converter) logEstatePower() {
	if c.opt.SocietalValues != "weighted" {
		return
	}
	var ccs []*Country
	for _, cc := range c.w.Countries {
		if cc.EU5 != nil {
			ccs = append(ccs, cc)
		}
	}
	sort.Slice(ccs, func(i, j int) bool { return ccs[i].EU5.Population > ccs[j].EU5.Population })
	var s []string
	for i, cc := range ccs {
		if i >= 12 {
			break
		}
		p := c.estatePowers(cc.EU5)
		if p == nil {
			continue
		}
		var parts []string
		for _, e := range sortedKeys(p) {
			if p[e] >= 0.005 {
				parts = append(parts, fmt.Sprintf("%s %.0f%%", strings.TrimSuffix(e, "_estate"), 100*p[e]))
			}
		}
		s = append(s, cc.Tag+" ("+cc.EU5.Tag+"): "+strings.Join(parts, ", "))
	}
	var nb [5]int // nobles' share: <10%, 10-20, 20-30, 30-40, 40%+
	crownMost := 0
	for _, cc := range ccs {
		p := c.estatePowers(cc.EU5)
		if p == nil {
			continue
		}
		i := int(p["nobles_estate"] * 10)
		if i > 4 {
			i = 4
		}
		nb[i]++
		if p["crown_estate"] >= 0.5 {
			crownMost++
		}
	}
	c.logf("Estate power (rebuilt from EU5's rules, largest countries): %s.", strings.Join(s, "; "))
	c.logf("Estate power, all countries: nobles under 10%% %d, 10-20%% %d, 20-30%% %d, 30-40%% %d, 40%%+ %d; crown 50%%+ %d.", nb[0], nb[1], nb[2], nb[3], nb[4], crownMost)
}
