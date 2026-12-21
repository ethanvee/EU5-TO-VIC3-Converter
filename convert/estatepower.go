package convert

import (
	"fmt"
	"sort"
	"strings"

	"eu5tovic3/eu5"
)

// Estate power as EU5 calculates it, rebuilt from the save and EU5's game
// files (EU5 does not save it):
//   - an estate's base is the people of its pop types times their
//     power_per_pop (nobles 25, clergy 10, burghers 4, tribesmen 0.25,
//     peasants 0.025, ...)
//   - times (1 + base_<estate>_power_modifier) and (1 + global_<estate>_power
//     + global_estate_power) from the country's policies, privileges,
//     reforms, researched advances and societal values (a value's modifier
//     scales with its leaning)
//   - the crown's base is the people times their location's control times
//     crownPerPop, times crown_power_from_population (100% for everyone, +50%
//     at an average control of 50%+, plus the modifiers) and (1 +
//     global_crown_estate_power)
//
// Left out: local modifiers (buildings, town rights), cabinet and regency
// effects, subjects' weight, the estates' comparative wealth and culture and
// religion penalties. crownPerPop is not in EU5's files (the game's code
// has it); it is set so that the crown's share matches the game.

// crownPerPop is the crown power one person under full control gives.
const crownPerPop = 0.125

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
	mods := map[string]float64{}
	add := func(src string, scale float64) {
		for k, v := range d.EstatePower.Mods[src] {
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
	pw := map[string]float64{}
	for e, b := range f.estateBase {
		m := (1 + mods["base_"+e+"_power_modifier"]) * (1 + mods["global_"+e+"_power"] + mods["global_estate_power"])
		if m > 0 {
			pw[e] = b * m
		}
	}
	fromPop := d.EstatePower.CrownFromPopulation + mods["crown_power_from_population"]
	if f.locations > 0 && f.controlSum/f.locations >= 0.5 {
		fromPop += 0.5 // average_control_50
	}
	if m := fromPop * (1 + mods["global_crown_estate_power"]); m > 0 {
		pw["crown_estate"] = f.crownBase * crownPerPop * m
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
