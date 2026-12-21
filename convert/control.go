package convert

import (
	"fmt"
	"math"
	"sort"
)

// EU5 control -> Victoria 3 taxation capacity.
//
// Victoria 3 taxes 10 000 people efficiently per point of a state's taxation
// capacity (INDIVIDUALS_TAXED_PER_TAX_CAPACITY); every state has 100 points,
// technologies add more, and Government Administration buildings add the rest.
// EU5 control is the share of a location's wealth the crown can tax. So a state
// should be able to tax (EU5 control x its population): its Government
// Administration levels cover what the base and the owner's technologies don't.
//
// The levels are real buildings with bureaucrats and upkeep. A country gets the
// vanilla 1836 density of administration (0.75 levels per million people)
// scaled by its average EU5 control (x0.25 to x1.5), and none at all when that
// rounds to nothing. Checked with the Vic3 AI project's economy simulator: the
// V1.17 rule (twice the density, at least one level for every country) put 371
// of 479 countries deep in debt within a year and left 32M people below
// standard of living 5; this one halves the people below 5.

const (
	peoplePerTaxCapacity = 10000 // INDIVIDUALS_TAXED_PER_TAX_CAPACITY
	baseTaxCapacity      = 100   // every state (00_code_static_modifiers base values)
	capitalTaxCapMult    = 0.25  // capital_state static modifier
	vanillaAdminPerM     = 0.75  // vanilla 1836: 769 levels for 1022M people
	referenceControl     = 0.5   // EU5 control that gets the vanilla density
)

func (c *converter) controlScale() float64 {
	mx := 0.0
	for _, l := range c.s.Locations {
		if l.Control > mx {
			mx = l.Control
		}
	}
	if mx > 1.0001 {
		return 0.01 // saves that store control in percent
	}
	return 1
}

// adminFromControl returns state -> owner -> Government Administration levels,
// or nil when the save has no control values.
func (c *converter) adminFromControl() map[string]map[string]int {
	has := false
	for _, l := range c.s.Locations {
		if l.Control >= 0 {
			has = true
			break
		}
	}
	if !has {
		return nil
	}
	cs := c.controlScale()
	// people-weighted EU5 control of every state part
	ctl := map[subKey][2]float64{}
	for _, l := range c.s.Locations {
		if l.Control < 0 {
			continue
		}
		people := 0.0
		for _, pid := range l.PopIDs {
			if p := c.s.Pops[pid]; p != nil {
				people += p.Size * 1000
			}
		}
		if people <= 0 {
			continue
		}
		for _, pw := range c.locW[l.Name] {
			st, o := c.g.ProvinceState[pw.Prov], c.w.ProvOwner[pw.Prov]
			if st == "" || o == "" {
				continue
			}
			v := ctl[subKey{st, o}]
			v[0] += l.Control * cs * people * pw.W
			v[1] += people * pw.W
			ctl[subKey{st, o}] = v
		}
	}
	adminReq := c.tech.BuildingReq["building_government_administration"]
	out := map[string]map[string]int{}
	total, countries := 0, 0
	enough := c.opt.Bureaucracy == "enough"
	for _, tag := range c.w.Order {
		cc := c.w.Countries[tag]
		if cc == nil || cc.Kind != "converted" || cc.Capital == "" {
			continue
		}
		techs := c.techsOf(cc)
		if len(adminReq) > 0 && !anyTech(techs, adminReq) {
			continue
		}
		type part struct {
			st            string
			need, deficit float64
		}
		var parts []part
		pop, wctl := 0.0, 0.0
		people := map[string]float64{} // of the incorporated states
		for _, st := range sortedKeys(c.w.Regions) {
			r := c.w.Regions[st][tag]
			if r == nil {
				continue
			}
			v := ctl[subKey{st, tag}]
			control := 0.0
			if v[1] > 0 {
				control = v[0] / v[1]
			}
			pop += float64(r.Total)
			wctl += control * float64(r.Total)
			parts = append(parts, part{st: st, need: control * float64(r.Total) / peoplePerTaxCapacity})
			if !r.Unincorporated {
				people[st] = float64(r.Total)
			}
		}
		if pop <= 0 {
			continue
		}
		avg := wctl / pop
		budget := int(math.Round(vanillaAdminPerM * pop / 1e6 * math.Max(0.25, math.Min(1.5, avg/referenceControl))))
		// Bureaucracy = enough: at least what the bureaucracy the country uses asks for
		use, least := 0.0, 0
		if enough {
			use = c.bureaucracyUse(cc)
			techs = c.centralize(cc, techs, budget, use)
			least = c.adminsNeeded(techs, use, pop)
		}
		if budget < 1 && least < 1 {
			// a small country taxes its people with the 100 points every state has;
			// an administration it can't pay for would only put it in debt
			continue
		}
		// taxation capacity per level and from technologies
		method, perLevel := c.adminMethod(techs)
		if perLevel <= 0 {
			perLevel = 2
		}
		techCap := 0.0
		for t, v := range c.tech.TaxCapacityTechs {
			if techs[t] {
				techCap += v
			}
		}
		for i, p := range parts {
			capacity := baseTaxCapacity + techCap
			if p.st == cc.Capital {
				capacity *= 1 + capitalTaxCapMult
			}
			parts[i].deficit = math.Max(0, p.need-capacity)
		}
		// levels each state would need, cut down to the budget
		need := 0.0
		for i := range parts {
			parts[i].deficit = math.Ceil(parts[i].deficit / perLevel)
			need += parts[i].deficit
		}
		levels := map[string]int{}
		if need <= 0 {
			levels[cc.Capital] = budget
		} else {
			give := math.Min(float64(budget), need)
			f := give / need
			left := int(give)
			type rest struct {
				st string
				r  float64
			}
			var rests []rest
			for _, p := range parts {
				ideal := p.deficit * f
				w := int(ideal)
				if w > 0 {
					levels[p.st] = w
					left -= w
				}
				rests = append(rests, rest{p.st, ideal - float64(w)})
			}
			sort.SliceStable(rests, func(i, j int) bool { return rests[i].r > rests[j].r })
			for _, r := range rests {
				if left <= 0 {
					break
				}
				levels[r.st]++
				left--
			}
		}
		if n := sumLevels(levels); enough {
			if n < least {
				for st, lv := range spread(least-n, people) {
					levels[st] += lv
				}
				c.burStats.countries++
				c.burStats.levels += least - n
				n = least
			}
			has := baseBureaucracy + float64(n)*c.tech.PMBureaucracy[method]
			c.report("bureaucracy %-4s uses %.0f, has %.0f", tag, use, has)
			if has < use && pop >= smallCountry {
				c.burStats.short = append(c.burStats.short, fmt.Sprintf("%s (%.1fx)", tag, use/has))
			}
		}
		for st, lv := range levels {
			if lv <= 0 {
				continue
			}
			if out[st] == nil {
				out[st] = map[string]int{}
			}
			out[st][tag] = lv
			total += lv
		}
		countries++
		c.report("control   %-4s EU5 control %3.0f%%  administration %d levels (%s)", tag, avg*100, sumLevels(levels), adminList(levels))
	}
	c.logf("Taxation capacity: %d countries get %d Government Administration levels where EU5 control x population needs them (the vanilla density of 0.75 levels per million people, scaled by control; small countries need none).", countries, total)
	return out
}

// adminMethod is the best production method of a Government Administration that a
// country with the technologies can use, and its taxation capacity per level.
// The administrations start on it (econBuilding), as most of vanilla's do.
// Without a method in the history files they would start on the most basic one
// (pm_simple_organization), with a fifth of the capacity and bureaucracy of the
// next.
func (c *converter) adminMethod(techs map[string]bool) (string, float64) {
	best, capacity := "", 0.0
	for _, g := range c.tech.BuildingPMGs["building_government_administration"] {
		for _, pm := range c.tech.PMGs[g] {
			if v := c.tech.PMTaxCapacity[pm]; v > capacity {
				if req := c.tech.PMReq[pm]; len(req) == 0 || c.tech.HasAll(techs, req) {
					best, capacity = pm, v
				}
			}
		}
	}
	return best, capacity
}

func sumLevels(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

func adminList(m map[string]int) string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool { return m[ks[i]] > m[ks[j]] || (m[ks[i]] == m[ks[j]] && ks[i] < ks[j]) })
	s := ""
	for i, k := range ks {
		if i == 6 {
			s += ", ..."
			break
		}
		if i > 0 {
			s += ", "
		}
		s += k + " " + itoa(m[k])
	}
	return s
}
