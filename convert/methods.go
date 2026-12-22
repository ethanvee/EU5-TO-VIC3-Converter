package convert

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"eu5tovic3/pdx"
)

// ProductionMethods = vanilla (the default): the factories, mines and farms that
// come from EU5 start on production methods the way vanilla 1836's do.
//
// Vanilla writes the methods of every building in its history. Its most advanced
// countries (Britain, France, Prussia, the USA, Belgium) start most buildings on
// the best method they know; others often know a method they don't use yet
// (Austria's textile mills sew by hand although it knows dye workshops). A
// building without methods starts on the simplest of each group, so a converted
// world had no hardwood, luxury clothes, luxury furniture, porcelain or liquor
// at all and half of vanilla's tools, and its owners needed ten years and more
// to modernize what 1836 already had.
//
// For every method the converter counts which part of the vanilla levels whose
// owner has the technology starts on it (or on a better one of its group). The
// same part of the converted levels does: the countries with the most production
// technologies first. What a building makes (luxury clothes, porcelain, liquor,
// wool, fruit, potatoes) follows EU5 instead: the states that made most of it
// come first. Methods that depend on laws, principles, regions or companies are
// left to the game.
//
// ProductionMethods = first is V1.24: every building starts on its simplest methods.

// productMethods: methods that change what a building makes, with the EU5 goods
// that stand for it and the goods they are compared with.
var productMethods = map[string]struct{ made, among []string }{
	"pm_craftsman_sewing":                {[]string{"fine_cloth"}, []string{"cloth", "leather"}},
	"pm_luxury_furniture":                {[]string{"lacquerware", "jewelry"}, []string{"furniture"}},
	"pm_ceramics":                        {[]string{"porcelain", "pottery"}, []string{"glass"}},
	"pm_pot_stills":                      {[]string{"liquor"}, []string{"beer"}},
	"pm_sheep_farms":                     {[]string{"wool"}, []string{"livestock", "horses", "camels"}},
	"pm_potatoes":                        {[]string{"potato"}, eu5Grains},
	"pm_apple_orchards":                  {eu5Fruit, eu5Grains},
	"pm_citrus_orchards":                 {eu5Fruit, eu5Grains},
	"pm_fig_orchards":                    {eu5Fruit, eu5Grains},
	"pm_fig_orchards_building_rice_farm": {eu5Fruit, eu5Grains},
}

var (
	eu5Grains = []string{"wheat", "legumes", "rice", "maize", "millet"}
	eu5Fruit  = []string{"fruit", "olives"}
)

// methodGroup is a production method group of a building type.
type methodGroup struct{ building, group string }

// methodBuilding is a converted building whose methods are still to be chosen.
type methodBuilding struct {
	node      *pdx.Node
	building  string
	at        subKey
	levels    float64
	techs     map[string]bool
	technique float64        // how advanced the owner is
	chosen    map[string]int // group -> method
}

// canStartOn says whether a country with these technologies can start a building
// on a method, as far as technology goes.
func (c *converter) canStartOn(pm string, techs map[string]bool) bool {
	d := c.tech.PMs[pm]
	if d == nil || d.Limited || !c.tech.HasAll(techs, c.tech.PMReq[pm]) {
		return false
	}
	for _, n := range d.Needs {
		if n != pm && c.canStartOn(n, techs) {
			return true
		}
	}
	return len(d.Needs) == 0
}

// methodShares are the vanilla shares, counted once.
func (c *converter) methodShares() map[methodGroup][]float64 {
	if c.pmShares == nil {
		c.pmShares = c.vanillaMethodShares()
	}
	return c.pmShares
}

// vanillaMethodShares is, for every method of every group, the part of the
// vanilla 1836 levels whose owner could use it that start on it or on a better
// method of its group.
func (c *converter) vanillaMethodShares() map[methodGroup][]float64 {
	could, use := map[methodGroup][]float64{}, map[methodGroup][]float64{}
	for _, vb := range c.g.Buildings {
		t, levels := vanillaLevels(vb.Node)
		techs := c.tech.CountryTechs[vb.Owner]
		active := map[string]bool{}
		for _, p := range vb.Node.ListOf("activate_production_methods") {
			active[strings.Trim(p, "\"")] = true
		}
		for _, g := range c.tech.BuildingPMGs[t] {
			pms, k := c.tech.PMGs[g], methodGroup{t, g}
			if could[k] == nil {
				could[k], use[k] = make([]float64, len(pms)), make([]float64, len(pms))
			}
			cur := 0
			for i, p := range pms {
				if active[p] {
					cur = i
				}
			}
			for i, p := range pms {
				if i > 0 && c.canStartOn(p, techs) {
					could[k][i] += float64(levels)
					if cur >= i {
						use[k][i] += float64(levels)
					}
				}
			}
		}
	}
	for k := range could {
		for i := range could[k] {
			if could[k][i] > 0 {
				use[k][i] /= could[k][i]
			}
		}
	}
	return use
}

// eu5Goods is how much of each EU5 good every state part makes: levels of the
// buildings that make it, and the people (thousands) who work it as a raw material.
func (c *converter) eu5Goods() map[string]map[subKey]float64 {
	out := map[string]map[subKey]float64{}
	add := func(good, loc string, v float64) {
		for _, pw := range c.locW[loc] {
			k := subKey{c.g.ProvinceState[pw.Prov], c.w.ProvOwner[pw.Prov]}
			if k.st == "" || k.o == "" {
				continue
			}
			if out[good] == nil {
				out[good] = map[subKey]float64{}
			}
			out[good][k] += v * pw.W
		}
	}
	if c.opt.Defs != nil {
		for _, b := range c.s.Buildings {
			d, l := c.opt.Defs.Buildings[b.Type], c.s.Locations[b.Location]
			if d == nil || l == nil || b.Level <= 0 {
				continue
			}
			for _, g := range d.Produces {
				add(g, l.Name, float64(b.Level))
			}
		}
	}
	for _, l := range c.s.Locations {
		if l.RawMaterial != "" {
			add(l.RawMaterial, l.Name, c.rgoWorkers(l))
		}
	}
	return out
}

// startMethods chooses the production methods of the buildings that have none.
func (c *converter) startMethods() {
	if c.opt.ProductionMethods == "first" {
		return
	}
	byType := map[string][]*methodBuilding{}
	for _, st := range sortedKeys(c.w.Buildings) {
		for _, o := range sortedKeys(c.w.Buildings[st]) {
			cc := c.w.Countries[o]
			if cc == nil {
				continue
			}
			techs := c.techsOf(cc)
			// the production technologies count first, then the others
			technique := float64(len(techs)) / 1000
			for t := range techs {
				if c.tech.TechCategory[t] == "production" {
					technique++
				}
			}
			for _, b := range c.w.Buildings[st][o] {
				if b.Node.Get("activate_production_methods") != nil {
					continue
				}
				t, levels := vanillaLevels(b.Node)
				byType[t] = append(byType[t], &methodBuilding{node: b.Node, building: t, at: subKey{st, o}, levels: float64(levels),
					techs: techs, technique: technique, chosen: map[string]int{}})
			}
		}
	}
	shares, goods := c.methodShares(), c.eu5Goods()
	for _, t := range sortedKeys(byType) {
		for _, g := range c.tech.BuildingPMGs[t] {
			for i, p := range shares[methodGroup{t, g}] {
				if p > 0 {
					c.spreadMethod(byType[t], g, i, p, goods)
				}
			}
		}
	}
	levels := map[string]float64{} // method -> levels that start on it
	total := map[string]float64{}  // building type -> levels
	for _, t := range sortedKeys(byType) {
		for _, b := range byType[t] {
			total[t] += b.levels
			pms := c.checkedMethods(b)
			if len(pms) == 0 {
				continue
			}
			n := &pdx.Node{Key: "activate_production_methods", Op: "=", IsBlock: true}
			for _, pm := range pms {
				n.Children = append(n.Children, &pdx.Node{Value: pm})
				levels[t+" "+pm] += b.levels
			}
			b.node.Children = append(b.node.Children, n)
		}
	}
	for _, k := range sortedKeys(levels) {
		t, pm, _ := strings.Cut(k, " ")
		c.report("methods  %-32s %-48s %4.0f of %4.0f levels", strings.TrimPrefix(t, "building_"), pm, levels[k], total[t])
	}
	var s []string
	for _, x := range [][2]string{{"building_textile_mill", "pm_dye_workshops"}, {"building_textile_mill", "pm_craftsman_sewing"}, {"building_furniture_manufactory", "pm_lathe"},
		{"building_tooling_workshop", "pm_pig_iron"}, {"building_tooling_workshop", "pm_steel"}, {"building_logging_camp", "pm_saw_mills"},
		{"building_coal_mine", "pm_atmospheric_engine_pump_building_coal_mine"}, {"building_iron_mine", "pm_atmospheric_engine_pump_building_iron_mine"}, {"building_construction_sector", "pm_iron_frame_buildings"}} {
		if total[x[0]] > 0 {
			name := strings.ReplaceAll(strings.TrimPrefix(strings.TrimSuffix(x[1], "_"+x[0]), "pm_"), "_", " ")
			s = append(s, fmt.Sprintf("%s %.0f of %.0f %s levels", name, levels[x[0]+" "+x[1]], total[x[0]], strings.ReplaceAll(strings.TrimPrefix(x[0], "building_"), "_", " ")))
		}
	}
	c.logf("ProductionMethods = vanilla: the buildings from EU5 start on better production methods as often as vanilla 1836's (most advanced countries first; what they make follows EU5's goods): %s.", strings.Join(s, ", "))
}

// minesFactor is how many more levels of a mine the world needs to make as much
// as vanilla's, given who owns the land it is spread over (share): an engine
// pump doubles the output of a mine, and few owners may know it.
func (c *converter) minesFactor(t string, share map[subKey]float64) float64 {
	groups := c.tech.BuildingPMGs[t]
	if len(groups) == 0 {
		return 1
	}
	pms := c.tech.PMGs[groups[0]]
	output := func(i int) float64 {
		v := 0.0
		for _, x := range c.tech.PMs[pms[i]].Out {
			v += x
		}
		return v
	}
	for _, pm := range pms {
		if c.tech.PMs[pm] == nil {
			return 1
		}
	}
	vanilla, levels := 0.0, 0.0
	for _, vb := range c.g.Buildings {
		vt, lv := vanillaLevels(vb.Node)
		if vt != t {
			continue
		}
		cur := 0
		for _, p := range vb.Node.ListOf("activate_production_methods") {
			for i, pm := range pms {
				if strings.Trim(p, "\"") == pm {
					cur = i
				}
			}
		}
		vanilla += float64(lv) * output(cur)
		levels += float64(lv)
	}
	use := c.methodShares()[methodGroup{t, groups[0]}]
	ours, total := 0.0, 0.0
	for k, s := range share {
		techs := c.techsOf(c.w.Countries[k.o])
		out := output(0)
		for i := 1; i < len(pms) && i < len(use); i++ {
			if c.canStartOn(pms[i], techs) {
				out += use[i] * (output(i) - output(i-1))
			}
		}
		ours += s * out
		total += s
	}
	if levels == 0 || ours <= 0 {
		return 1
	}
	return (vanilla / levels) / (ours / total)
}

// spreadMethod puts the part p of the levels whose owner can use method i of a
// group on that method.
func (c *converter) spreadMethod(bs []*methodBuilding, group string, i int, p float64, goods map[string]map[subKey]float64) {
	pm := c.tech.PMGs[group][i]
	src, product := productMethods[pm]
	type cand struct {
		b    *methodBuilding
		from float64 // how much of what the method makes the state made in EU5
	}
	var cs []cand
	total := 0.0
	for _, b := range bs {
		if !c.canStartOn(pm, b.techs) {
			continue
		}
		x := cand{b: b}
		if product {
			made, other := 0.0, 0.0
			for _, g := range src.made {
				made += goods[g][b.at]
			}
			for _, g := range src.among {
				other += goods[g][b.at]
			}
			if made > 0 {
				x.from = made / (made + other)
			}
		}
		cs = append(cs, x)
		total += b.levels
	}
	sort.SliceStable(cs, func(a, b int) bool {
		if cs[a].from != cs[b].from {
			return cs[a].from > cs[b].from
		}
		return cs[a].b.technique > cs[b].b.technique
	})
	done := 0.0
	for _, x := range cs {
		if done+x.b.levels/2 > math.Round(p*total) {
			break
		}
		done += x.b.levels
		x.b.chosen[group] = i
	}
}

// checkedMethods lists the methods chosen for a building, without the simplest
// ones. A method that needs another one falls back when that isn't chosen
// (increased hardwood needs saw mills).
func (c *converter) checkedMethods(b *methodBuilding) []string {
	has := map[string]bool{}
	for g, i := range b.chosen {
		has[c.tech.PMGs[g][i]] = true
	}
	var out []string
	for _, g := range c.tech.BuildingPMGs[b.building] {
		for i := b.chosen[g]; i > 0; i-- {
			pm := c.tech.PMGs[g][i]
			d := c.tech.PMs[pm]
			if i < b.chosen[g] && !c.canStartOn(pm, b.techs) {
				continue
			}
			if len(d.Needs) == 0 || anyTech(has, d.Needs) {
				out = append(out, pm)
				break
			}
		}
	}
	return out
}
