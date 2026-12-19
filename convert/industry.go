package convert

import (
	"strings"

	"eu5tovic3/eu5"
)

// IndustryWeight = tier (the default): Victoria 3 industry follows how far EU5
// production had come, not only how much of it there was.
//
// The official building table (data/official/buildings_map.txt) names mostly the
// first step of each EU5 production chain, the guild: of EU5 1.4's 17 workshops,
// 21 manufactories and 18 mills and factories it names 1, 4 and 4, so a cloth
// manufactory or a textile mill counted for nothing. Every EU5 production
// building the table lacks now joins the link of the building it replaces, down
// its chain (textile_mill -> cloth_manufactory -> cloth_workshop -> cloth_guild =
// building_textile_mill), or else the link of a building that makes the same
// good. Each EU5 production building then counts by its step: a guild or rural
// craft 0.1 per level (a full level from its 11th level on), a workshop 1, a
// manufactory 2, a mill or factory 4. Three quarters of each Victoria 3 industry
// (light, heavy and military industry) follow those weights; the last quarter
// follows the raw materials and the tax base as before, so wealthy towns
// without manufactories keep some industry.
//
// IndustryWeight = level is V1.24: every EU5 building counts by its level, and
// industry follows the buildings, the raw materials and the tax base in equal
// parts.

// industryProdShare is the part of each industry that follows the EU5 production buildings.
const industryProdShare = 0.75

// tier1FullFrom: guild levels above this count like workshop levels, so a guild
// town only gets a factory when its guild is unusually large.
const tier1FullFrom = 10.0

// isProduction says whether an EU5 building makes goods in a production chain.
func isProduction(d *eu5.BuildingDef) bool {
	if d == nil {
		return false
	}
	switch d.Category {
	case "consumer_goods_category", "basic_industry_category", "weapons_industry_category":
		return true
	}
	return false
}

// isIndustry says whether a Victoria 3 building group is industry.
func isIndustry(group string) bool {
	switch group {
	case "bg_light_industry", "bg_heavy_industry", "bg_military_industry":
		return true
	}
	return false
}

// industryTiers ranks EU5 production buildings: 1 guild or rural craft,
// 2 workshop, 3 manufactory, 4 mill or factory.
type industryTiers struct {
	defs map[string]*eu5.BuildingDef
	memo map[string]int
}

func (it *industryTiers) tier(name string) int {
	if t, ok := it.memo[name]; ok {
		return t
	}
	it.memo[name] = 1 // cycle guard
	t := 0
	d := it.defs[name]
	switch {
	case d == nil:
		t = tierByName(name)
	case d.IsMill:
		t = 4
	case d.Obsolete == "" && strings.Contains(name, "guild"):
		t = 1 // chain roots named guild (hand_cannon_guild has manufactory-sized staffing)
	case d.Employment == "guild_employment":
		t = 1
	case d.Employment == "workshop_employment":
		t = 2
	case d.Employment == "manufactory_employment":
		t = 3
	case d.Employment == "mills_employment":
		t = 4
	case d.Obsolete != "":
		t = min(4, it.tier(d.Obsolete)+1)
	default:
		t = 1 // rural crafts: rural_clothmaker, mason, tar_kiln, scriptorium, ...
	}
	it.memo[name] = t
	return t
}

func tierByName(n string) int {
	switch {
	case strings.HasSuffix(n, "_mill") || strings.Contains(n, "factory"):
		return 4
	case strings.Contains(n, "manufactory") || strings.Contains(n, "foundry") || strings.HasSuffix(n, "works"):
		return 3
	case strings.Contains(n, "workshop"):
		return 2
	}
	return 1
}

// tierWeight is the industrial weight of an EU5 production building.
func tierWeight(level float64, tier int) float64 {
	switch tier {
	case 1:
		return 0.1*min(level, tier1FullFrom) + max(0, level-tier1FullFrom)
	case 2:
		return level
	case 3:
		return 2 * level
	}
	return 4 * level
}

// extendIndustryLinks adds the EU5 production buildings the official table
// lacks to the links of the buildings they replace (or that make the same good)
// and returns how many it added.
func (c *converter) extendIndustryLinks(links []econLink, it *industryTiers) int {
	in := map[string][]int{}
	for i, l := range links {
		for t := range l.eu5 {
			in[t] = append(in[t], i)
		}
	}
	// good -> links of the table's own production buildings that make it
	byGood := map[string][]int{}
	for _, t := range sortedKeys(in) {
		if d := it.defs[t]; isProduction(d) {
			for _, g := range d.Produces {
				for _, i := range in[t] {
					if !containsInt(byGood[g], i) {
						byGood[g] = append(byGood[g], i)
					}
				}
			}
		}
	}
	added := 0
	for _, t := range sortedKeys(it.defs) {
		d := it.defs[t]
		if !isProduction(d) || len(in[t]) > 0 {
			continue
		}
		var to []int
		via := ""
		cur := d.Obsolete
		for i := 0; cur != "" && i < 20; i++ {
			if len(in[cur]) > 0 {
				to, via = in[cur], "replaces "+cur
				break
			}
			if it.defs[cur] == nil {
				break
			}
			cur = it.defs[cur].Obsolete
		}
		if len(to) == 0 {
			for _, g := range d.Produces {
				if len(byGood[g]) > 0 {
					to, via = byGood[g], "makes "+g
					break
				}
			}
		}
		if len(to) == 0 {
			c.report("industry %-28s step %d: no Victoria 3 building (makes %s)", t, it.tier(t), strings.Join(d.Produces, ", "))
			continue
		}
		var names []string
		for _, i := range to {
			links[i].eu5[t] = true
			names = append(names, links[i].vic3...)
		}
		added++
		c.report("industry %-28s step %d -> %s (%s)", t, it.tier(t), strings.Join(names, " "), via)
	}
	return added
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// industryShares: industryProdShare of each industry by the (weighted) EU5
// production buildings, the rest by the other scores (raw materials, tax base)
// in equal parts. A kind without any score drops out.
func industryShares(prod map[subKey]float64, rest ...map[subKey]float64) map[subKey]float64 {
	p := shares(prod)
	r := shares(rest...)
	if len(p) == 0 {
		return r
	}
	if len(r) == 0 {
		return p
	}
	out := map[subKey]float64{}
	for k, v := range p {
		out[k] += industryProdShare * v
	}
	for k, v := range r {
		out[k] += (1 - industryProdShare) * v
	}
	return out
}

// manufacturiesFrom: a country whose EU5 land had at least this many levels of
// manufactories and mills gets Victoria 3's manufacturies technology, which all
// light industry needs (food, textiles, furniture, glass, paper, tools). Without
// it, a country like an EU5 Indian empire with dozens of manufactories got none
// of the light industry its EU5 production earned.
const manufacturiesFrom = 5.0

// grantManufacturies gives converted countries with EU5 manufactories and mills
// the manufacturies technology. It returns the EU5 production levels by step
// (1 guild ... 4 mill) and how many countries got the technology.
func (c *converter) grantManufacturies(it *industryTiers) ([5]float64, int) {
	var byTier [5]float64
	high := map[string]float64{}
	for _, b := range c.s.Buildings {
		if b.Level <= 0 || !isProduction(it.defs[b.Type]) {
			continue
		}
		t := it.tier(b.Type)
		byTier[t] += float64(b.Level)
		l := c.s.Locations[b.Location]
		if t < 3 || l == nil {
			continue
		}
		for _, pw := range c.locW[l.Name] {
			if o := c.w.ProvOwner[pw.Prov]; o != "" {
				high[o] += float64(b.Level) * pw.W
			}
		}
	}
	n := 0
	for _, tag := range sortedKeys(high) {
		cc := c.w.Countries[tag]
		if cc == nil || cc.Kind != "converted" || high[tag] < manufacturiesFrom || c.techsOf(cc)["manufacturies"] {
			continue
		}
		cc.ExtraTechs = append(cc.ExtraTechs, "manufacturies")
		n++
		c.report("industry %-4s gets the manufacturies technology: %.0f levels of EU5 manufactories and mills", tag, high[tag])
	}
	return byTier, n
}
