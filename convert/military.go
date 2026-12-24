package convert

import (
	"math"
	"path/filepath"
	"sort"
	"strings"

	"eu5tovic3/mapping"
)

// EU5 armies and fleets -> Victoria 3 military formations.
//
// Learned from the ParadoxGameConverters EU5ToVic3 MilitaryManager: every EU5
// regiment and ship (subunit_manager) counts, scaled so the world has as many
// battalions and ships as vanilla 1836. A regiment serves in the state of the
// location it was raised in (or the capital if that land is lost); a levy
// becomes a conscript. Unit types follow data/official/unit_map.txt: the best
// Victoria 3 type the owner has the technology for. The army law caps
// barracks and conscription centers per state, and what doesn't fit moves to
// the nearest other state. Armies get one formation per strategic region,
// fleets berth at the owner's nearest port.

// CombatUnit is one combat_unit line of a formation.
type CombatUnit struct {
	Type, State string
	Conscript   bool
	Count       int
}

// Formation is a Victoria 3 army or fleet.
type Formation struct {
	Fleet  bool
	Region string // strategic region of its headquarters
	Units  []CombatUnit
	Ships  map[string]int
}

type unitKey struct {
	State, Category string
	Levy            bool
}

type unitLink struct{ vic3 []string }

func (c *converter) loadUnitMap() map[string]unitLink {
	out := map[string]unitLink{}
	links, err := mapping.LoadLinks(filepath.Join(c.opt.DataDir, "official", "unit_map.txt"))
	if err != nil {
		return out
	}
	for _, l := range links {
		for _, e := range l.Vals["eu5"] {
			out[e] = unitLink{vic3: l.Vals["vic3"]}
		}
	}
	return out
}

// scaleCounts multiplies counts by ratio, rounding so they add up to the
// rounded scaled total (largest remainders get the leftovers).
func scaleCounts[K comparable](counts map[K]int, order []K, ratio float64) map[K]int {
	total := 0
	for _, v := range counts {
		total += v
	}
	target := int(math.Round(float64(total) * ratio))
	out := map[K]int{}
	type rem struct {
		r float64
		k K
	}
	var rems []rem
	for _, k := range order {
		exact := float64(counts[k]) * ratio
		whole := int(math.Floor(exact))
		if whole > 0 {
			out[k] = whole
		}
		target -= whole
		rems = append(rems, rem{exact - float64(whole), k})
	}
	sort.SliceStable(rems, func(i, j int) bool { return rems[i].r > rems[j].r })
	for _, r := range rems {
		if target <= 0 {
			break
		}
		out[r.k]++
		target--
	}
	return out
}

// homeState is the Victoria 3 state of an EU5 location (its biggest share).
func (c *converter) homeState(loc int) string {
	l := c.s.Locations[loc]
	if l == nil {
		return ""
	}
	best, bw := "", 0.0
	for _, pw := range c.locW[l.Name] {
		if st := c.g.ProvinceState[pw.Prov]; st != "" && pw.W > bw {
			best, bw = st, pw.W
		}
	}
	return best
}

func (c *converter) buildForces() {
	c.w.Formations = map[string][]Formation{}
	if len(c.s.Subunits) == 0 || c.opt.Defs == nil {
		c.logf("Armies: the save has no regiments or ships (or the EU5 unit types could not be read); Victoria 3 starts everyone without armies.")
		return
	}
	umap := c.loadUnitMap()
	vanBat, vanShips := c.g.VanillaForces()
	regiments := map[string]map[unitKey]int{}
	ships := map[string]map[unitKey]int{}
	eu5Reg, eu5Ships, skipped := 0, 0, 0
	homes := map[int]string{}
	for _, u := range c.s.Subunits {
		cat := c.opt.Defs.UnitCategory[u.Type]
		if _, ok := umap[cat]; !ok {
			skipped++ // wagon trains and such
			continue
		}
		tag := c.eu5ToTag[u.Owner]
		cc := c.w.Countries[tag]
		if cc == nil || cc.Type == "decentralized" {
			skipped++
			continue
		}
		st, ok := homes[u.Home]
		if !ok {
			st = c.homeState(u.Home)
			homes[u.Home] = st
		}
		if strings.HasPrefix(cat, "navy_") {
			if ships[tag] == nil {
				ships[tag] = map[unitKey]int{}
			}
			ships[tag][unitKey{st, cat, false}]++
			eu5Ships++
		} else {
			if regiments[tag] == nil {
				regiments[tag] = map[unitKey]int{}
			}
			regiments[tag][unitKey{st, cat, u.Levy}]++
			eu5Reg++
		}
	}
	eu5Counts := regiments
	armyRatio, navyRatio := 0.0, 0.0
	if eu5Reg > 0 {
		armyRatio = float64(vanBat) / float64(eu5Reg)
	}
	if c.opt.ArmySize == "eu5" {
		regiments, armyRatio = c.sizeArmies(umap, vanBat), 1
	}
	if eu5Ships > 0 {
		navyRatio = float64(vanShips) / float64(eu5Ships)
	}
	// ports: where each country can berth a fleet
	ports := c.fleetPorts()
	dist := func(a, b string) float64 {
		pa, oka := c.statePos[a]
		pb, okb := c.statePos[b]
		if !oka || !okb {
			return 1e12
		}
		return math.Hypot(pa[0]-pb[0], pa[1]-pb[1])
	}
	battalions, shipCount, moved, conscripted, dropped, landlocked := 0, 0, 0, 0, 0, 0
	crewLevels, crewShort := map[string]int{}, map[string]int{} // Naval Administrations for the fleets, and those there were too few people for
	sailors := 0.0
	for _, tag := range sortedKeys(c.w.Countries) {
		if regiments[tag] == nil && ships[tag] == nil {
			continue
		}
		cc := c.w.Countries[tag]
		var owned []string
		for st, owners := range c.w.Regions {
			if owners[tag] != nil {
				owned = append(owned, st)
			}
		}
		sort.Strings(owned)
		if len(owned) == 0 {
			continue
		}
		ownedSet := map[string]bool{}
		for _, st := range owned {
			ownedSet[st] = true
		}
		capital := cc.Capital
		if !ownedSet[capital] {
			capital = owned[0]
		}
		stationed := func(st string) string {
			if ownedSet[st] {
				return st
			}
			return capital
		}
		// nearest states: same strategic region first, then by distance
		nearest := func(origin string) []string {
			out := append([]string{}, owned...)
			sort.SliceStable(out, func(i, j int) bool {
				a, b := out[i], out[j]
				if (a == origin) != (b == origin) {
					return a == origin
				}
				sa, sb := c.g.StrategicOf[a] == c.g.StrategicOf[origin], c.g.StrategicOf[b] == c.g.StrategicOf[origin]
				if sa != sb {
					return sa
				}
				return dist(a, origin) < dist(b, origin)
			})
			return out
		}
		techs := c.techsOf(cc)
		unitType := func(cat string) string {
			l := umap[cat].vic3
			for _, t := range l {
				if c.tech.HasAll(techs, c.tech.UnitReq[t]) {
					return t
				}
			}
			if len(l) > 0 {
				return l[len(l)-1]
			}
			return ""
		}
		regularOK := c.tech.HasAll(techs, c.tech.BuildingReq["building_barrack"])
		barrackCap, conscriptCap := 0, 0
		for _, law := range cc.Laws {
			if ld := c.tech.Laws[law]; ld != nil {
				barrackCap += ld.BarrackCap
				conscriptCap += ld.ConscriptCap
			}
		}
		used := map[[2]string]int{}
		var placed []CombatUnit
		place := func(u CombatUnit) int {
			cp := barrackCap
			kind := "barrack"
			if u.Conscript {
				cp, kind = conscriptCap, "conscript"
			}
			fits := u.Count
			if cp > 0 {
				fits = int(math.Min(float64(u.Count), math.Max(0, float64(cp-used[[2]string{u.State, kind}]))))
			}
			if fits > 0 {
				placed = append(placed, CombatUnit{u.Type, u.State, u.Conscript, fits})
				used[[2]string{u.State, kind}] += fits
			}
			return u.Count - fits
		}
		var overflow []CombatUnit
		if r := regiments[tag]; r != nil {
			order := make([]unitKey, 0, len(r))
			for k := range r {
				order = append(order, k)
			}
			sort.Slice(order, func(i, j int) bool {
				a, b := order[i], order[j]
				if a.State != b.State {
					return a.State < b.State
				}
				if a.Category != b.Category {
					return a.Category < b.Category
				}
				return !a.Levy && b.Levy
			})
			scaled := scaleCounts(r, order, armyRatio)
			for _, k := range order {
				n := scaled[k]
				t := unitType(k.Category)
				if n <= 0 || t == "" {
					continue
				}
				// without barracks (standing_army) a country can only raise conscripts
				u := CombatUnit{t, stationed(k.State), k.Levy || !regularOK, n}
				if left := place(u); left > 0 {
					u.Count = left
					overflow = append(overflow, u)
				}
			}
		}
		for _, u := range overflow {
			origin, regular := u.State, !u.Conscript
			if !regularOK {
				regular = false
			}
			for _, asConscript := range []bool{false, true} {
				if asConscript && !regular {
					break // a levy has nowhere else to go
				}
				u.Conscript = !regular || asConscript
				for _, st := range nearest(origin) {
					if u.Count == 0 {
						break
					}
					u.State = st
					before := u.Count
					u.Count = place(u)
					if asConscript {
						conscripted += before - u.Count
					} else if st != origin {
						moved += before - u.Count
					}
				}
				if u.Count == 0 {
					break
				}
			}
			dropped += u.Count
		}
		armies := map[string]*Formation{}
		var regionOrder []string
		for _, u := range placed {
			reg := c.g.StrategicOf[u.State]
			if reg == "" {
				continue
			}
			f := armies[reg]
			if f == nil {
				f = &Formation{Region: reg}
				armies[reg] = f
				regionOrder = append(regionOrder, reg)
			}
			merged := false
			for i := range f.Units {
				if f.Units[i].Type == u.Type && f.Units[i].State == u.State && f.Units[i].Conscript == u.Conscript {
					f.Units[i].Count += u.Count
					merged = true
					break
				}
			}
			if !merged {
				f.Units = append(f.Units, u)
			}
			battalions += u.Count
		}
		sort.Strings(regionOrder)
		for _, reg := range regionOrder {
			c.w.Formations[tag] = append(c.w.Formations[tag], *armies[reg])
		}
		// fleets: berth at the nearest state with one of the owner's ports
		if s := ships[tag]; s != nil {
			order := make([]unitKey, 0, len(s))
			for k := range s {
				order = append(order, k)
			}
			sort.Slice(order, func(i, j int) bool {
				if order[i].State != order[j].State {
					return order[i].State < order[j].State
				}
				return order[i].Category < order[j].Category
			})
			fleet := Formation{Fleet: true, Ships: map[string]int{}}
			byState, crew := map[string]int{}, map[string]float64{}
			scaled := scaleCounts(s, order, navyRatio)
			for _, k := range order {
				n := scaled[k]
				t := unitType(k.Category)
				if n <= 0 || t == "" {
					continue
				}
				berth := ""
				for _, st := range nearest(stationed(k.State)) {
					if ports[tag][st] {
						berth = st
						break
					}
				}
				if berth == "" {
					landlocked += n
					continue
				}
				fleet.Ships[t] += n
				byState[berth] += n
				crew[berth] += float64(n) * c.tech.UnitCrew[t]
				sailors += float64(n) * c.tech.UnitCrew[t]
				shipCount += n
			}
			best, bn := "", 0
			for _, st := range sortedKeys(byState) {
				if byState[st] > bn {
					best, bn = st, byState[st]
				}
			}
			if best != "" && len(fleet.Ships) > 0 {
				fleet.Region = c.g.StrategicOf[best]
				c.w.Formations[tag] = append(c.w.Formations[tag], fleet)
			}
			if c.fleetsBringSailors() {
				placed, short := c.crewFleet(tag, crew)
				if n := sumOf(placed); n+short > 0 {
					crewLevels[tag], crewShort[tag] = n, short
				}
			}
		}
		nb, ns := 0, 0
		for _, f := range c.w.Formations[tag] {
			for _, u := range f.Units {
				nb += u.Count
			}
			for _, n := range f.Ships {
				ns += n
			}
		}
		if nb+ns > 0 {
			c.report("military %-4s %d battalions, %d ships (EU5: %d regiments, %d ships)", tag, nb, ns, sumCounts(eu5Counts[tag]), sumCounts(ships[tag]))
		}
	}
	c.logf("Armies: EU5 has %d regiments and %d ships (%d other units skipped); vanilla 1836 has %d battalions and %d ships, so %.2f battalions per regiment and %.2f ships per ship.",
		eu5Reg, eu5Ships, skipped, vanBat, vanShips, armyRatio, navyRatio)
	c.logf("Armies: raised %d battalions and %d ships for %d countries. Barracks were full for %d battalions: %d moved to other states, %d made conscripts, %d fit nowhere; %d ships had no port to berth at.",
		battalions, shipCount, len(c.w.Formations), moved+conscripted+dropped, moved, conscripted, dropped, landlocked)
	if c.fleetsBringSailors() {
		c.logSailors(sailors, crewLevels, crewShort)
	}
}

func sumCounts(m map[unitKey]int) int {
	t := 0
	for _, v := range m {
		t += v
	}
	return t
}
