package convert

import (
	"math"
	"strconv"

	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

// EU5 roads -> Victoria 3 infrastructure.
//
// Every state part gets a permanent "EU5 Roads" modifier with
// state_infrastructure_add = 5 x the average road level of its EU5 land
// (gravel road 1, paved 2, modern 3, railroad 4; land without roads 0). A state
// paved all over gets +10, about what a navigable river gives in Victoria 3.
// Where EU5 had railroads and the owner has Victoria 3's railways technology,
// they become railway buildings (+20 infrastructure a level) instead: one level
// per state, and engine factories to supply them. EU5 worlds of the 1830s are
// laid with railroads all over; as many levels as the land would give (up to 3 a
// state, V1.24) made 150 railways for the engines of 16, while all of vanilla
// 1836 has 18.

const (
	infraPerRoadLevel = 5
	maxRoadInfra      = 20
	maxRailLevels     = 3 // with ProductionMethods = first: a state laid with railroads all over
)

func (c *converter) buildRoads() {
	if len(c.s.Roads) == 0 {
		return
	}
	level := map[int]int{}
	for _, r := range c.s.Roads {
		for _, l := range []int{r.A, r.B} {
			if r.Level > level[l] {
				level[l] = r.Level
			}
		}
	}
	type acc struct{ w, lv, rail float64 }
	subs := map[subKey]*acc{}
	for id, l := range c.s.Locations {
		for _, pw := range c.locW[l.Name] {
			st, o := c.g.ProvinceState[pw.Prov], c.w.ProvOwner[pw.Prov]
			if st == "" || o == "" {
				continue
			}
			k := subKey{st, o}
			a := subs[k]
			if a == nil {
				a = &acc{}
				subs[k] = a
			}
			a.w += pw.W
			a.lv += float64(level[id]) * pw.W
			if level[id] == 4 {
				a.rail += pw.W
			}
		}
	}
	railReq := c.tech.BuildingReq["building_railway"]
	c.w.RoadInfra = map[string]map[string]int{}
	parts, railLevels := 0, 0
	railsOf := map[string]bool{}
	for k, a := range subs {
		cc := c.w.Countries[k.o]
		if cc == nil || a.w <= 0 || c.w.Regions[k.st][k.o] == nil {
			continue
		}
		lv, rails := a.lv, 0
		if a.rail/a.w >= 0.05 && cc.Kind == "converted" && (len(railReq) == 0 || anyTech(c.techsOf(cc), railReq)) {
			n := 1
			if c.opt.ProductionMethods == "first" {
				n = int(math.Max(1, math.Round(a.rail/a.w*maxRailLevels)))
			}
			rails = c.addRailway(k.st, k.o, n)
			railLevels += rails
			railsOf[k.o] = true
			lv -= a.rail // land along railroads counts as modern road (level 3) here; the railway buildings come on top
		}
		bonus := int(math.Round(math.Min(maxRoadInfra, lv/a.w*infraPerRoadLevel)))
		if bonus > 0 || rails > 0 {
			c.report("roads    %-30s %-4s EU5 average road level %.2f (railroads on %.0f%% of the land): +%d infrastructure, %d railway levels added",
				k.st, k.o, a.lv/a.w, 100*a.rail/a.w, bonus, rails)
		}
		if bonus <= 0 {
			continue
		}
		if c.w.RoadInfra[k.st] == nil {
			c.w.RoadInfra[k.st] = map[string]int{}
		}
		c.w.RoadInfra[k.st][k.o] = bonus
		parts++
	}
	engines := 0
	if c.opt.ProductionMethods != "first" {
		for _, o := range sortedKeys(railsOf) {
			engines += c.supplyEngines(o)
		}
	}
	c.logf("Infrastructure: %d EU5 roads give %d state parts an EU5 Roads modifier (+%d infrastructure per average road level), and EU5 railroads become %d railway levels, with %d engine factory levels more to supply them.", len(c.s.Roads), parts, infraPerRoadLevel, railLevels, engines)
}

// supplyEngines gives a country with railways enough engine factories for them,
// in the state with most of its heavy industry, and returns the levels added.
func (c *converter) supplyEngines(o string) int {
	const factory, railway = "building_motor_industry", "building_railway"
	perLevel := func(t string, goods func(*v3.PMDef) map[string]float64) float64 {
		for _, g := range c.tech.BuildingPMGs[t] {
			if pms := c.tech.PMGs[g]; len(pms) > 0 && c.tech.PMs[pms[0]] != nil && goods(c.tech.PMs[pms[0]])["engines"] > 0 {
				return goods(c.tech.PMs[pms[0]])["engines"]
			}
		}
		return 0
	}
	uses := perLevel(railway, func(d *v3.PMDef) map[string]float64 { return d.In })
	makes := perLevel(factory, func(d *v3.PMDef) map[string]float64 { return d.Out })
	if uses <= 0 || makes <= 0 || !anyTech(c.techsOf(c.w.Countries[o]), c.tech.BuildingReq[factory]) {
		return 0
	}
	best, bestScore, need := "", -1.0, 0.0
	for _, st := range sortedKeys(c.w.Regions) {
		r := c.w.Regions[st][o]
		if r == nil {
			continue
		}
		score := float64(r.Total) / 1e9 // the most people, when it has no heavy industry
		for _, b := range c.w.Buildings[st][o] {
			t, lv := vanillaLevels(b.Node)
			switch {
			case t == railway:
				need += uses * float64(lv)
			case t == factory:
				need -= makes * float64(lv)
			}
			if c.tech.BuildingGroup[t] == "bg_heavy_industry" {
				score += float64(lv)
			}
		}
		if score > bestScore {
			best, bestScore = st, score
		}
	}
	n := int(math.Ceil(need / makes))
	if best == "" || n <= 0 {
		return 0
	}
	for _, b := range c.w.Buildings[best][o] {
		if own := b.Node.Get("add_ownership"); b.Node.Str("building", "") == factory && own != nil {
			own.Children = append(own.Children, c.econBuilding(factory, best, o, n).Get("add_ownership").Children...)
			return n
		}
	}
	if c.w.Buildings[best] == nil {
		c.w.Buildings[best] = map[string][]*buildingOut{}
	}
	c.w.Buildings[best][o] = append(c.w.Buildings[best][o], &buildingOut{c.econBuilding(factory, best, o, n)})
	return n
}

// addRailway makes sure the owner has n railway levels in the state (it may
// already have some from the 1836 history) and returns the levels added.
func (c *converter) addRailway(st, o string, n int) int {
	if c.w.Buildings[st] == nil {
		c.w.Buildings[st] = map[string][]*buildingOut{}
	}
	for _, b := range c.w.Buildings[st][o] {
		if b.Node.Str("building", "") != "building_railway" {
			continue
		}
		own := b.Node.Get("add_ownership")
		have := 0
		var mine *pdx.Node
		for _, e := range own.Kids() {
			have += e.Int("levels", 0)
			if e.Key == "country" && e.Str("country", "") == "c:"+o {
				mine = e
			}
		}
		if have >= n || own == nil {
			return 0
		}
		if mine == nil {
			own.Children = append(own.Children, &pdx.Node{Key: "country", Op: "=", IsBlock: true, Children: []*pdx.Node{
				{Key: "country", Op: "=", Value: "c:" + o},
				{Key: "levels", Op: "=", Value: "0"},
			}})
			mine = own.Children[len(own.Children)-1]
		}
		if lv := mine.Get("levels"); lv != nil {
			lv.Value = strconv.Itoa(mine.Int("levels", 0) + n - have)
		} else {
			mine.Children = append(mine.Children, &pdx.Node{Key: "levels", Op: "=", Value: strconv.Itoa(n - have)})
		}
		return n - have
	}
	c.w.Buildings[st][o] = append(c.w.Buildings[st][o], &buildingOut{c.econBuilding("building_railway", st, o, n)})
	return n
}
