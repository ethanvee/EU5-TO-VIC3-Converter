package convert

import (
	"eu5tovic3/mapping"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func (c *converter) loadStatePositions() {
	c.statePos = map[string][2]float64{}
	kv, err := mapping.LoadKV(filepath.Join(c.opt.DataDir, "state_positions.txt"))
	if err != nil {
		return
	}
	for k, v := range kv {
		f := strings.Fields(v)
		if len(f) == 2 {
			x, _ := strconv.ParseFloat(f[0], 64)
			y, _ := strconv.ParseFloat(f[1], 64)
			c.statePos[k] = [2]float64{x, y}
		}
	}
}

// continents used for incorporation: a state is unincorporated when it lies on
// another continent than its owner's capital (and the owner's cultures are rare there).
var continents = []string{"europe", "north_america", "south_america", "africa", "asia", "oceania", "australasia", "middle_east", "india", "east_asia"}

func (c *converter) prepareContinents() {
	c.continentOf = map[string]string{}
	for _, st := range c.g.StateOrder {
		for _, k := range continents {
			if c.g.InRegion(st, k) {
				c.continentOf[st] = k
				break
			}
		}
	}
	// middle_east / india / east_asia are parts of asia; treat them as asia
	for st, k := range c.continentOf {
		if k == "middle_east" || k == "india" || k == "east_asia" {
			c.continentOf[st] = "asia"
		}
		if k == "australasia" {
			c.continentOf[st] = "oceania"
		}
	}
}

// buildPops creates the population of every region state: the culture and
// religion mix comes from the EU5 pops living there; the size follows PopulationMode.
func (c *converter) buildPops() {
	eu5World, vanWorld := 0.0, 0.0
	for _, m := range c.provPops {
		for _, v := range m {
			eu5World += v
		}
	}
	for _, v := range c.vanillaStateTotal {
		vanWorld += v
	}
	scale := 1.0
	if eu5World > 0 {
		scale = vanWorld / eu5World
	}
	mode := c.opt.PopulationMode
	if mode != "vanilla" && mode != "blend" {
		mode = "eu5" // the default
	}
	if mode == "eu5" {
		scale = 1 // the EU5 numbers as they are
		c.logf("Population: EU5 numbers one to one (EU5 world %.1fM; vanilla Victoria 3 has %.0fM), mode %q.", eu5World/1e6, vanWorld/1e6, mode)
	} else {
		c.logf("Population: vanilla Victoria 3 world %.0fM, EU5 world %.0fM (x%.2f to match), mode %q.", vanWorld/1e6, eu5World/1e6, scale, mode)
	}
	stateArea := map[string]float64{}
	for _, st := range c.g.StateOrder {
		for _, p := range c.g.States[st].Provinces {
			stateArea[st] += math.Max(c.pm.Area[p], 1)
		}
	}
	total := 0.0
	slaves := c.provinceSlaves()
	countryLit := map[string][2]float64{}
	for _, st := range sortedKeys(c.w.Regions) {
		for _, o := range sortedKeys(c.w.Regions[st]) {
			r := c.w.Regions[st][o]
			area := 0.0
			mix := map[[2]string]float64{}
			slaveMix := map[[2]string]float64{} // the slaves among mix
			eu5People := 0.0
			for _, p := range r.Provinces {
				area += math.Max(c.pm.Area[p], 1)
				for k, v := range c.provPops[p] {
					cu := c.cultureAt(k[0], k[1], st, o)
					rel := c.religion(k[1])
					if cu == "" {
						continue
					}
					mix[[2]string{cu, rel}] += v
					slaveMix[[2]string{cu, rel}] += slaves[p][k]
					eu5People += v
				}
			}
			vanTotal := c.vanillaStateTotal[st] * area / math.Max(stateArea[st], 1)
			var size float64
			switch mode {
			case "vanilla":
				size = vanTotal
			case "eu5":
				size = eu5People * scale
			default:
				if vanTotal > 0 && eu5People > 0 {
					size = math.Sqrt(vanTotal * eu5People * scale)
				} else {
					size = math.Max(vanTotal, eu5People*scale)
				}
			}
			if len(mix) == 0 {
				// nobody in EU5 here: vanilla's mix for the state
				for k, v := range c.vanillaStateCR[st] {
					mix[k] = v
				}
				if len(mix) == 0 && len(c.w.Countries[o].Cultures) > 0 {
					mix[[2]string{c.w.Countries[o].Cultures[0], ""}] = 1
				}
			}
			mixTot := 0.0
			for _, v := range mix {
				mixTot += v
			}
			keys := make([][2]string, 0, len(mix))
			for k := range mix {
				keys = append(keys, k)
			}
			sort.Slice(keys, func(i, j int) bool {
				if mix[keys[i]] != mix[keys[j]] {
					return mix[keys[i]] > mix[keys[j]]
				}
				return keys[i][0]+keys[i][1] < keys[j][0]+keys[j][1]
			})
			for _, k := range keys {
				n := int(math.Round(size * mix[k] / mixTot))
				if n < 100 && len(r.Pops) > 0 {
					continue // too small to be worth a pop
				}
				if n < 100 {
					n = 100
				}
				rel := k[1]
				if rel == "" || rel == c.g.Cultures[k[0]] {
					rel = "" // the culture's default religion
				}
				free, enslaved := n, 0
				if s := slaveMix[k]; s > 0 {
					free, enslaved = splitSlaves(n, s/mix[k])
				}
				if free > 0 {
					r.Pops = append(r.Pops, PopOut{Culture: k[0], Religion: rel, Size: free})
				}
				if enslaved > 0 {
					r.Pops = append(r.Pops, PopOut{Culture: k[0], Religion: rel, Size: enslaved, Slaves: true})
				}
				r.Total += n
			}
			total += float64(r.Total)
			// literacy from the EU5 pops of this region
			lit := countryLit[o]
			var rl [2]float64
			for _, p := range r.Provinces {
				if l := c.provLiteracy(p); l[1] > 0 {
					rl[0] += l[0]
					rl[1] += l[1]
				}
			}
			r.Literacy = -1
			if rl[1] > 0 {
				r.Literacy = c.litScaleValue() * rl[0] / rl[1]
			}
			lit[0] += rl[0]
			lit[1] += rl[1]
			countryLit[o] = lit
		}
	}
	if mode == "eu5" {
		total = c.exactCountryPopulation(total)
	}
	for _, cc := range c.w.Countries {
		cc.Wealth = c.wealthOf(cc)
	}
	_ = countryLit
	c.logf("Created pops for %.1fM people.", total/1e6)
}

// exactCountryPopulation gives every converted country exactly the population
// it has in EU5. Victoria 3 provinces don't follow EU5 borders, so without this
// border people count for whoever holds most of a province, and people in
// locations off the Victoria 3 land (or of cultures without a match) would be
// lost. The country's states keep their relative sizes and culture mix.
func (c *converter) exactCountryPopulation(total float64) float64 {
	changed, eu5Sum, v3Sum := 0, 0.0, 0.0
	for _, tag := range c.w.Order {
		cc := c.w.Countries[tag]
		if cc == nil || cc.Kind != "converted" || cc.EU5 == nil {
			continue
		}
		target := 0.0
		for _, id := range cc.EU5.Owned {
			if l := c.s.Locations[id]; l != nil {
				for _, pid := range l.PopIDs {
					if p := c.s.Pops[pid]; p != nil && p.Size > 0 {
						target += p.Size * 1000
					}
				}
			}
		}
		var regs []*RegionState
		cur := 0.0
		for _, st := range sortedKeys(c.w.Regions) {
			if r := c.w.Regions[st][tag]; r != nil {
				regs = append(regs, r)
				cur += float64(r.Total)
			}
		}
		if target <= 0 || cur <= 0 {
			continue
		}
		f := target / cur
		after := 0.0
		for _, r := range regs {
			r.Total = 0
			for i := range r.Pops {
				n := int(math.Round(float64(r.Pops[i].Size) * f))
				if n < 1 {
					n = 1
				}
				r.Pops[i].Size = n
				r.Total += n
			}
			after += float64(r.Total)
		}
		total += after - cur
		eu5Sum += target
		v3Sum += after
		if math.Abs(f-1) > 0.001 {
			changed++
		}
		c.report("population  %-4s EU5 %12.0f  Victoria 3 %12.0f  (x%.3f from the map)", tag, target, after, f)
	}
	// Native and kept decentralized nations hold the EU5 people of unowned land.
	// Border people of converted countries that fell into their provinces were
	// counted twice (the countries above already have them), so they are scaled
	// back to the unowned EU5 people.
	unowned := 0.0
	for _, l := range c.s.Locations {
		if _, ok := c.s.Countries[l.Owner]; ok || len(c.locW[l.Name]) == 0 {
			continue
		}
		for _, pid := range l.PopIDs {
			if p := c.s.Pops[pid]; p != nil && p.Size > 0 {
				unowned += p.Size * 1000
			}
		}
	}
	var others []*RegionState
	cur := 0.0
	for _, st := range sortedKeys(c.w.Regions) {
		for _, o := range sortedKeys(c.w.Regions[st]) {
			if cc := c.w.Countries[o]; cc != nil && cc.Kind != "converted" {
				r := c.w.Regions[st][o]
				others = append(others, r)
				cur += float64(r.Total)
			}
		}
	}
	if unowned > 0 && cur > unowned {
		f := unowned / cur
		after := 0.0
		for _, r := range others {
			r.Total = 0
			for i := range r.Pops {
				n := int(math.Round(float64(r.Pops[i].Size) * f))
				if n < 100 {
					n = 100 // a state keeps a pop
				}
				r.Pops[i].Size = n
				r.Total += n
			}
			after += float64(r.Total)
		}
		total += after - cur
		cur = after
	}
	c.logf("Population: every converted country has its EU5 population (%.1fM in EU5, %.1fM in Victoria 3; %d countries corrected for border provinces and people off the Victoria 3 map). Unowned land: %.1fM in EU5, %.1fM in Victoria 3.", eu5Sum/1e6, v3Sum/1e6, changed, unowned/1e6, cur/1e6)
	return total
}

// provLiteracy returns (sum of literacy*people, people) of the EU5 pops mapped onto a province.
func (c *converter) provLiteracy(prov string) [2]float64 {
	if c.provLit == nil {
		c.provLit = map[string][2]float64{}
		for _, l := range c.s.Locations {
			ws := c.locW[l.Name]
			if len(ws) == 0 {
				continue
			}
			sum, n := 0.0, 0.0
			for _, pid := range l.PopIDs {
				if p := c.s.Pops[pid]; p != nil && p.Size > 0 {
					sum += p.Literacy * p.Size
					n += p.Size
				}
			}
			for _, pw := range ws {
				v := c.provLit[pw.Prov]
				v[0] += sum * pw.W
				v[1] += n * pw.W
				c.provLit[pw.Prov] = v
			}
		}
	}
	return c.provLit[prov]
}

// wealthOf: average EU5 development of the country's locations, with the
// thresholds of data/official/population_setup.txt.
func (c *converter) wealthOf(cc *Country) string {
	if cc.EU5 == nil {
		return "low"
	}
	sum, n := 0.0, 0.0
	for _, id := range cc.EU5.Owned {
		if l := c.s.Locations[id]; l != nil {
			sum += l.Development
			n++
		}
	}
	avg := 0.0
	if n > 0 {
		avg = sum / n
	}
	for _, t := range c.wealthSteps() {
		if avg >= t.min {
			return t.name
		}
	}
	return "low"
}

type step struct {
	name string
	min  float64
}

func (c *converter) wealthSteps() []step {
	if c.wealth != nil {
		return c.wealth
	}
	links, _ := mapping.LoadLinks(filepath.Join(c.opt.DataDir, "official", "population_setup.txt"))
	for _, l := range links {
		e := l.Get("effect")
		if v := l.Get("averagedev"); v != "" && strings.HasPrefix(e, "effect_starting_pop_wealth_") {
			f, _ := strconv.ParseFloat(v, 64)
			c.wealth = append(c.wealth, step{strings.TrimPrefix(e, "effect_starting_pop_wealth_"), f})
		}
	}
	if len(c.wealth) == 0 {
		c.wealth = []step{{"very_high", 25}, {"high", 19}, {"medium", 13}, {"low", 0}}
	}
	sort.Slice(c.wealth, func(i, j int) bool { return c.wealth[i].min > c.wealth[j].min })
	return c.wealth
}

// peoplePerArable is how many people one point of arable land feeds at least.
// Vanilla 1836 has a median of 14,000 and 33,000 at the 90th percentile; Lower
// Egypt (2.7M people on 80) works at 33,000. States vanilla already fills more
// densely keep their vanilla density.
const peoplePerArable = 25000

// raiseArableLand gives states whose EU5 population is denser than Victoria 3
// can carry more arable land. In Victoria 3 the peasants of a state work its
// subsistence farms, whose size is the arable land left over; people without a
// job there or in another building have no income and starve. EU5 puts far more
// people than vanilla on some states (Lower Egypt 4.6M on 80 arable land, the
// Hedjaz 4.8M on 20), which then starved from the first day.
func (c *converter) raiseArableLand() {
	c.w.Arable = map[string]int{}
	raised, extra := 0, 0
	for _, st := range sortedKeys(c.w.Regions) {
		s := c.g.States[st]
		if s == nil || s.Node == nil {
			continue
		}
		pop := 0
		for _, r := range c.w.Regions[st] {
			pop += r.Total
		}
		have := s.Node.Int("arable_land", 0)
		// never more crowded than vanilla had this state (or 25,000 per point
		// where vanilla was emptier)
		density := float64(peoplePerArable)
		if have > 0 {
			density = math.Max(density, c.vanillaStateTotal[st]/float64(have))
		}
		need := int(math.Ceil(float64(pop) / density))
		if need > have {
			c.w.Arable[st] = need
			raised++
			extra += need - have
			c.report("arable   %-28s %9d people: arable land %d -> %d", st, pop, have, need)
		}
	}
	if raised > 0 {
		c.logf("Arable land: %d states with more EU5 people than their land can feed get more arable land (+%d in total; no state more crowded than in vanilla, and at most %d people per point where vanilla was emptier), so their peasants have subsistence farms to work.", raised, extra, peoplePerArable)
	}
}
