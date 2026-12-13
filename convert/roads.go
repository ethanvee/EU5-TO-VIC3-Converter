package convert

import (
	"math"
	"strconv"

	"eu5tovic3/pdx"
)

// EU5 roads -> Victoria 3 infrastructure.
//
// Every state part gets a permanent "EU5 Roads" modifier with
// state_infrastructure_add = 5 x the average road level of its EU5 land
// (gravel road 1, paved 2, modern 3, railroad 4; land without roads 0). A state
// paved all over gets +10, about what a navigable river gives in Victoria 3.
// Where EU5 had railroads and the owner has Victoria 3's railways technology,
// they become railway buildings (+20 infrastructure a level, up to 3 levels by
// the share of the state's land along EU5 railroads) instead.

const (
	infraPerRoadLevel = 5
	maxRoadInfra      = 20
	maxRailLevels     = 3 // a state laid with railroads all over; vanilla 1836 Britain has 1-2 per state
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
	for k, a := range subs {
		cc := c.w.Countries[k.o]
		if cc == nil || a.w <= 0 || c.w.Regions[k.st][k.o] == nil {
			continue
		}
		lv, rails := a.lv, 0
		if a.rail/a.w >= 0.05 && cc.Kind == "converted" && (len(railReq) == 0 || anyTech(c.techsOf(cc), railReq)) {
			rails = c.addRailway(k.st, k.o, int(math.Max(1, math.Round(a.rail/a.w*maxRailLevels))))
			railLevels += rails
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
	c.logf("Infrastructure: %d EU5 roads give %d state parts an EU5 Roads modifier (+%d infrastructure per average road level), and EU5 railroads become %d railway levels.", len(c.s.Roads), parts, infraPerRoadLevel, railLevels)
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
