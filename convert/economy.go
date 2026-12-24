package convert

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"eu5tovic3/eu5"
	"eu5tovic3/mapping"
	"eu5tovic3/pdx"
)

// The EU5 economy, state by state.
//
// Every EU5 building and every EU5 RGO (a location's raw material, weighted by
// the people who work it) is mapped to the Victoria 3 building(s) it stands for
// (data/official/buildings_map.txt, ParadoxGameConverters EU5ToVic3). A state
// gets each Victoria 3 building in proportion to its share of the matching EU5
// buildings and RGOs, so the states that were rich in EU5 are rich in Victoria 3.
// The world total of each building type stays at vanilla 1836 times the economy
// size option, which keeps the Victoria 3 economy playable. States never get more
// than their Victoria 3 arable land and resources allow, nothing the owner lacks
// the technology for, and no more jobs than their people can fill; levels that
// don't fit go to the other states that produced the same thing in EU5.

type econLink struct {
	eu5, raw map[string]bool
	vic3     []string
}

type subKey struct{ st, o string }

// makes says whether the link gives Victoria 3 building b.
func (l econLink) makes(b string) bool { return slices.Contains(l.vic3, b) }

// econ is the result: state -> owner -> building -> levels.
type econ map[string]map[string]map[string]int

const (
	workingAdultRatio = 0.25 // Victoria 3 WORKING_ADULT_RATIO_BASE
	maxEmployment     = 0.65 // share of working adults the generated buildings may employ
	defaultJobs       = 5000 // employees per level when the production methods don't say
)

// notGenerated are buildings_map targets that stay vanilla: barracks need the
// armies of the vanilla history to make sense.
var notGenerated = map[string]bool{"building_barrack": true}

func (c *converter) loadEconLinks() []econLink {
	links, err := mapping.LoadLinks(filepath.Join(c.opt.DataDir, "official", "buildings_map.txt"))
	if err != nil {
		return nil
	}
	var out []econLink
	for _, l := range links {
		el := econLink{eu5: map[string]bool{}, raw: map[string]bool{}}
		for _, v := range l.Vals["eu5"] {
			el.eu5[v] = true
		}
		for _, v := range l.Vals["raw"] {
			el.raw[v] = true
		}
		for _, v := range l.Block.ListOf("vic3") {
			if !notGenerated[v] {
				el.vic3 = append(el.vic3, v)
			}
		}
		if len(el.vic3) > 0 && (len(el.eu5) > 0 || len(el.raw) > 0) {
			out = append(out, el)
		}
	}
	return out
}

// stateResources is what a Victoria 3 state region can hold.
type stateResources struct {
	arable    float64
	arableOK  map[string]bool
	capped    map[string]float64
	provinces int
}

func (c *converter) stateRes(st string) stateResources {
	r := stateResources{arableOK: map[string]bool{}, capped: map[string]float64{}}
	s := c.g.States[st]
	if s == nil || s.Node == nil {
		return r
	}
	r.provinces = len(s.Provinces)
	r.arable = s.Node.Float("arable_land", 0)
	if v, ok := c.w.Arable[st]; ok {
		r.arable = float64(v)
	}
	for _, b := range s.Node.ListOf("arable_resources") {
		r.arableOK[strings.Trim(b, "\"")] = true
	}
	for _, kv := range s.Node.Get("capped_resources").Kids() {
		if v, err := strconv.ParseFloat(kv.Value, 64); err == nil {
			r.capped[strings.Trim(kv.Key, "\"")] = v
		}
	}
	return r
}

// vanillaLevels reads the type and levels of a vanilla create_building.
func vanillaLevels(n *pdx.Node) (string, int) {
	t := strings.Trim(n.Str("building", ""), "\"")
	levels := 0
	for _, ch := range n.Children {
		switch ch.Key {
		case "add_ownership":
			for _, own := range ch.Children {
				levels += own.Int("levels", 0)
			}
		case "level":
			levels += atoiSafe(ch.Value)
		}
	}
	if levels <= 0 {
		levels = 1
	}
	return t, levels
}

// rgoWorkers is how many people (thousands) work a location's raw material.
func (c *converter) rgoWorkers(l *eu5.Location) float64 {
	work, all := 0.0, 0.0
	for _, pid := range l.PopIDs {
		p := c.s.Pops[pid]
		if p == nil {
			continue
		}
		all += p.Size
		switch p.Type {
		case "peasants", "laborers", "slaves", "tribesmen":
			work += p.Size
		}
	}
	if work > 0 {
		return work
	}
	return all * 0.5
}

func (c *converter) jobsPerLevel(b string) float64 {
	if j := c.tech.BuildingJobs[b]; j > 0 {
		return j
	}
	return defaultJobs
}

// eu5Economy distributes the Victoria 3 buildings that have an EU5 counterpart.
// It returns nil when the save has no EU5 economy to go by.
func (c *converter) eu5Economy() (econ, map[string]bool) {
	links := c.loadEconLinks()
	if len(links) == 0 || (len(c.s.Buildings) == 0 && !c.anyRawMaterial()) {
		return nil, nil
	}
	tiers := c.opt.IndustryWeight != "level"
	var it *industryTiers
	if tiers {
		if c.opt.Defs == nil || len(c.opt.Defs.Buildings) == 0 {
			c.logf("Industry: no EU5 building definitions found, so EU5 buildings count by their level (as IndustryWeight = level).")
			tiers = false
		} else {
			it = &industryTiers{defs: c.opt.Defs.Buildings, memo: map[string]int{}}
			n := c.extendIndustryLinks(links, it)
			byTier, m := c.grantManufacturies(it)
			c.logf("Industry: EU5 production buildings count by their step (per level: guild 0.1, workshop 1, manufactory 2, mill or factory 4) for %.0f%% of each industry; EU5 has %.0f guild, %.0f workshop, %.0f manufactory and %.0f mill levels. %d EU5 production buildings the official table lacks were added through the building they replace or the good they make; %d countries with EU5 manufactories and mills get the manufacturies technology (report: industry lines).", 100*industryProdShare, byTier[1], byTier[2], byTier[3], byTier[4], n, m)
		}
	}
	targets := map[string]bool{}
	for _, l := range links {
		for _, t := range l.vic3 {
			targets[t] = true
		}
	}
	// which building types are limited by arable land or by a capped resource
	arableType, cappedType := map[string]bool{}, map[string]bool{}
	res := map[string]stateResources{}
	for st := range c.g.States {
		r := c.stateRes(st)
		res[st] = r
		for b := range r.arableOK {
			arableType[b] = true
		}
		for b := range r.capped {
			cappedType[b] = true
		}
	}
	allowedIn := func(b, st, o string) bool {
		r := res[st]
		if c.tech.BuildingCoastal[b] && !c.touchesSea(st, o) {
			return false
		}
		if arableType[b] {
			return r.arableOK[b]
		}
		if cappedType[b] {
			return r.capped[b] > 0
		}
		return true
	}
	// world totals of vanilla 1836
	vanTotal := map[string]int{}
	for _, vb := range c.g.Buildings {
		if t, lv := vanillaLevels(vb.Node); targets[t] {
			vanTotal[t] += lv
		}
	}

	// EU5 scores per state part (state, owner)
	bScore := map[string]map[subKey]float64{}
	rScore := map[string]map[subKey]float64{}
	add := func(score map[string]map[subKey]float64, vic3 []string, l *eu5.Location, w float64) {
		for _, pw := range c.locW[l.Name] {
			st := c.g.ProvinceState[pw.Prov]
			o := c.w.ProvOwner[pw.Prov]
			if st == "" || o == "" {
				continue
			}
			var ok []string
			for _, t := range vic3 {
				if allowedIn(t, st, o) {
					ok = append(ok, t)
				}
			}
			for _, t := range ok {
				if score[t] == nil {
					score[t] = map[subKey]float64{}
				}
				score[t][subKey{st, o}] += w * pw.W / float64(len(ok))
			}
		}
	}
	nBuild, nRaw := 0, 0
	unisByCountry := c.opt.Universities != "states"
	for _, b := range c.s.Buildings {
		l := c.s.Locations[b.Location]
		if l == nil || b.Level <= 0 {
			continue
		}
		w := float64(b.Level)
		if tiers && isProduction(it.defs[b.Type]) {
			w = tierWeight(w, it.tier(b.Type))
		}
		for _, ln := range links {
			if ln.eu5[b.Type] {
				if !unisByCountry || !ln.makes(vicUniversity) {
					add(bScore, ln.vic3, l, w)
				}
				nBuild++
			}
		}
	}
	if unisByCountry {
		// universities and schools together, place by place (universities.go)
		for _, ln := range links {
			if !ln.makes(vicUniversity) {
				continue
			}
			places := learningPlaces(c.s.Buildings, ln.eu5)
			for _, id := range sortedInts(places) {
				if l := c.s.Locations[id]; l != nil {
					add(bScore, ln.vic3, l, places[id])
				}
			}
		}
	}
	for _, l := range c.s.Locations {
		if l.RawMaterial == "" {
			continue
		}
		w := c.rgoWorkers(l)
		if w <= 0 {
			continue
		}
		for _, ln := range links {
			if ln.raw[l.RawMaterial] {
				add(rScore, ln.vic3, l, w)
				nRaw++
			}
		}
	}

	// EU5 wealth of every state part: the urban economy (industry, shipyards,
	// construction, universities) also follows where the wealth was (wealth.go)
	taxScore, wealthLog := c.wealthScores()
	c.logf("%s", wealthLog)
	urban := func(t string) bool {
		switch c.tech.BuildingGroup[t] {
		case "bg_light_industry", "bg_heavy_industry", "bg_ship_construction", "bg_military_industry", "bg_construction", "bg_technology":
			return true
		}
		return false
	}

	// capacities of every state part
	type capacity struct {
		arable float64
		capped map[string]float64
		jobs   float64
		techs  map[string]bool
		ok     bool
	}
	caps := map[subKey]*capacity{}
	capOf := func(k subKey) *capacity {
		if cp := caps[k]; cp != nil {
			return cp
		}
		cp := &capacity{capped: map[string]float64{}}
		caps[k] = cp
		cc := c.w.Countries[k.o]
		reg := c.w.Regions[k.st][k.o]
		if cc == nil || cc.Type == "decentralized" || reg == nil {
			return cp
		}
		r := res[k.st]
		frac := 1.0
		if r.provinces > 0 {
			frac = float64(len(reg.Provinces)) / float64(r.provinces)
		}
		cp.arable = math.Floor(r.arable * frac)
		for b, v := range r.capped {
			cp.capped[b] = math.Floor(v * frac)
		}
		cp.jobs = float64(reg.Total) * workingAdultRatio * maxEmployment
		cp.techs = c.techsOf(cc)
		cp.ok = true
		return cp
	}
	scale := c.economyScale()
	centers := c.tradeCenters(scale, taxScore)
	for _, k := range sortedSubKeys(centers) {
		capOf(k).jobs -= float64(centers[k]) * c.jobsPerLevel(vicTradeCenter)
	}
	// jobs and arable land taken by the vanilla buildings that stay
	for _, vb := range c.g.Buildings {
		t, lv := vanillaLevels(vb.Node)
		if targets[t] || strings.HasPrefix(t, "building_subsistence") || (centers != nil && t == vicTradeCenter) || (t == navalAdministration && c.fleetsBringSailors()) {
			continue
		}
		o := c.ownerOfBuilding(vb.State, t)
		if o == "" {
			continue
		}
		cp := capOf(subKey{vb.State, o})
		cp.jobs -= float64(lv) * c.tech.BuildingJobs[t]
		if arableType[t] {
			cp.arable -= float64(lv)
		}
	}
	fits := func(k subKey, t string) bool {
		cp := capOf(k)
		if !cp.ok {
			return false
		}
		if req := c.tech.BuildingReq[t]; len(req) > 0 && !anyTech(cp.techs, req) {
			return false
		}
		if arableType[t] && cp.arable < 1 {
			return false
		}
		if cappedType[t] && cp.capped[t] < 1 {
			return false
		}
		return cp.jobs >= c.jobsPerLevel(t)
	}
	take := func(k subKey, t string) {
		cp := capOf(k)
		if arableType[t] {
			cp.arable--
		}
		if cappedType[t] {
			cp.capped[t]--
		}
		cp.jobs -= c.jobsPerLevel(t)
	}

	// food and raw materials first, then the industries that use them
	order := make([]string, 0, len(targets))
	for t := range targets {
		order = append(order, t)
	}
	sort.Strings(order)
	rank := func(t string) int {
		switch c.tech.BuildingGroup[t] {
		case "bg_staple_crops", "bg_agriculture", "bg_ranching":
			return 0
		case "bg_plantations", "bg_fishing", "bg_logging", "bg_mining":
			return 1
		case "bg_light_industry", "bg_ship_construction", "bg_military_industry":
			return 2
		}
		return 3
	}
	sort.SliceStable(order, func(i, j int) bool {
		if rank(order[i]) != rank(order[j]) {
			return rank(order[i]) < rank(order[j])
		}
		return vanTotal[order[i]] > vanTotal[order[j]]
	})

	out := econ{}
	var mines []string // mines added because fewer owners know the engine pump
	placedTotal, wanted := 0, 0
	for _, t := range order {
		n := int(math.Round(scale * float64(vanTotal[t])))
		if n <= 0 {
			continue
		}
		var tax map[subKey]float64
		if urban(t) {
			tax = map[subKey]float64{}
			for k, v := range taxScore {
				if allowedIn(t, k.st, k.o) {
					tax[k] = v
				}
			}
		}
		var share map[subKey]float64
		if tiers && isIndustry(c.tech.BuildingGroup[t]) {
			share = industryShares(bScore[t], rScore[t], tax)
		} else {
			share = shares(bScore[t], rScore[t], tax)
		}
		if len(share) == 0 {
			continue
		}
		if c.tech.BuildingGroup[t] == "bg_mining" && c.opt.ProductionMethods != "first" {
			able := map[subKey]float64{}
			for k, s := range share {
				if fits(k, t) {
					able[k] = s
				}
			}
			if f := c.minesFactor(t, able); f > 1 {
				more := int(math.Round(f*scale*float64(vanTotal[t]))) - n
				mines = append(mines, fmt.Sprintf("%s +%d", strings.ReplaceAll(strings.TrimPrefix(t, "building_"), "_", " "), more))
				n += more
			}
		}
		wanted += n
		placed := map[subKey]int{}
		left := n
		if t == vicUniversity && unisByCountry {
			placed = byCountry(n, share, bScore[t], func(k subKey) bool { return fits(k, t) }, func(k subKey) { take(k, t) })
			left = 0
			c.logUniversities(n, placed)
		}
		// up to a few rounds: what doesn't fit in one state goes to the others
		for round := 0; round < 6 && left > 0; round++ {
			tot := 0.0
			for k, s := range share {
				if fits(k, t) {
					tot += s
				}
			}
			if tot <= 0 {
				break
			}
			type frac struct {
				k subKey
				f float64
			}
			var rest []frac
			give := left
			for _, k := range sortedSubKeys(share) {
				if !fits(k, t) {
					continue
				}
				ideal := float64(give) * share[k] / tot
				whole := int(ideal)
				for i := 0; i < whole && fits(k, t); i++ {
					take(k, t)
					placed[k]++
					left--
				}
				rest = append(rest, frac{k, ideal - float64(whole)})
			}
			sort.SliceStable(rest, func(i, j int) bool { return rest[i].f > rest[j].f })
			for _, r := range rest {
				if left <= 0 {
					break
				}
				if r.f > 0 && fits(r.k, t) {
					take(r.k, t)
					placed[r.k]++
					left--
				}
			}
		}
		for k, lv := range placed {
			if out[k.st] == nil {
				out[k.st] = map[string]map[string]int{}
			}
			if out[k.st][k.o] == nil {
				out[k.st][k.o] = map[string]int{}
			}
			out[k.st][k.o][t] += lv
			placedTotal += lv
		}
	}
	if centers != nil {
		targets[vicTradeCenter] = true
		for k, lv := range centers {
			if out[k.st] == nil {
				out[k.st] = map[string]map[string]int{}
			}
			if out[k.st][k.o] == nil {
				out[k.st][k.o] = map[string]int{}
			}
			out[k.st][k.o][vicTradeCenter] = lv
		}
	}
	for _, st := range sortedKeys(out) {
		for _, o := range sortedKeys(out[st]) {
			var parts []string
			for _, t := range sortedKeys(out[st][o]) {
				parts = append(parts, strings.TrimPrefix(t, "building_")+" "+itoa(out[st][o][t]))
			}
			c.report("economy  %-28s %-4s %s", st, o, strings.Join(parts, ", "))
		}
	}
	c.logf("Economy: %d EU5 buildings and %d RGOs place %d of %d Victoria 3 building levels (vanilla 1836 world total x%.2f) state by state; the rest did not fit (arable land, resources, technology or workers).",
		nBuild, nRaw, placedTotal, wanted, scale)
	if len(mines) > 0 {
		c.logf("Mines: fewer of their owners than in vanilla 1836 know the engine pump, so there are more mines to make as much (x%.2f): %s.", scale, strings.Join(mines, ", "))
	}
	return out, targets
}

func (c *converter) anyRawMaterial() bool {
	for _, l := range c.s.Locations {
		if l.RawMaterial != "" {
			return true
		}
	}
	return false
}

// shares turns scores into one share per state part: the average of its share
// of each kind of score that exists (EU5 buildings, RGOs, tax base).
func shares(scores ...map[subKey]float64) map[subKey]float64 {
	out := map[subKey]float64{}
	parts := 0.0
	for _, m := range scores {
		t := 0.0
		for _, v := range m {
			t += v
		}
		if t > 0 {
			parts++
		}
	}
	if parts == 0 {
		return out
	}
	for _, m := range scores {
		t := 0.0
		for _, v := range m {
			t += v
		}
		if t <= 0 {
			continue
		}
		for k, v := range m {
			out[k] += v / t / parts
		}
	}
	return out
}

// economyScale is how big the converted economy is: the EU5 world tax base
// against the reference in data/economy.txt (the tax base of an EU5 world that
// should get the vanilla 1836 economy), times the EconomySize option.
func (c *converter) economyScale() float64 {
	extra := c.opt.EconomySize
	if extra <= 0 {
		extra = 1
	}
	if c.opt.WealthBase != "tax" {
		if s, ok := c.economicScale(extra); ok {
			return s
		}
	}
	world := 0.0
	for _, l := range c.s.Locations {
		if _, owned := c.s.Countries[l.Owner]; owned && l.TaxBase > 0 {
			world += l.TaxBase
		}
	}
	if world <= 0 {
		c.logf("Economy size: no tax base found in the EU5 save (location fields: %s); using vanilla 1836 x%.2f.", strings.Join(c.s.LocationKeys, " "), extra)
		return extra
	}
	ref := 0.0
	if kv, err := mapping.LoadKV(filepath.Join(c.opt.DataDir, "economy.txt")); err == nil {
		ref, _ = strconv.ParseFloat(strings.TrimSpace(kv["reference_world_tax_base"]), 64)
	}
	if ref <= 0 {
		c.logf("Economy size: EU5 world tax base %.1f (from %q); no reference set in data/economy.txt yet, so vanilla 1836 x%.2f.", world, c.s.TaxKey, extra)
		return extra
	}
	s := math.Max(0.2, math.Min(4, world/ref))
	c.logf("Economy size: EU5 world tax base %.1f against the reference %.1f = x%.2f%s.", world, ref, s, map[bool]string{true: "", false: fmt.Sprintf(" (x%.2f extra from EconomySize)", extra)}[extra == 1])
	return s * extra
}

func sortedSubKeys[T any](m map[subKey]T) []subKey {
	ks := make([]subKey, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool {
		if ks[i].st != ks[j].st {
			return ks[i].st < ks[j].st
		}
		return ks[i].o < ks[j].o
	})
	return ks
}

// mainOwnerOf is the owner of most of a state's provinces.
func (c *converter) mainOwnerOf(st string) string {
	best, bn := "", -1
	for _, o := range sortedKeys(c.w.Regions[st]) {
		if n := len(c.w.Regions[st][o].Provinces); n > bn {
			best, bn = o, n
		}
	}
	return best
}

// econBuilding writes one generated building with the usual 1836 owners:
// aristocrats' manor houses own farms, plantations and ranches; the state runs
// universities, construction and arms; everything else is owned by its workers.
func (c *converter) econBuilding(t, st, o string, levels int) *pdx.Node {
	own := func(kind string) *pdx.Node {
		switch kind {
		case "country":
			return &pdx.Node{Key: "country", Op: "=", IsBlock: true, Children: []*pdx.Node{
				{Key: "country", Op: "=", Value: "c:" + o},
				{Key: "levels", Op: "=", Value: itoa(levels)},
			}}
		default:
			return &pdx.Node{Key: "building", Op: "=", IsBlock: true, Children: []*pdx.Node{
				{Key: "type", Op: "=", Value: kind},
				{Key: "country", Op: "=", Value: "c:" + o},
				{Key: "levels", Op: "=", Value: itoa(levels)},
				{Key: "region", Op: "=", Value: st},
			}}
		}
	}
	kind := t
	switch c.tech.BuildingGroup[t] {
	case "bg_staple_crops", "bg_agriculture", "bg_ranching", "bg_plantations":
		kind = "building_manor_house"
	case "bg_canals":
		kind = "country"
	}
	switch t {
	case "building_university", "building_construction_sector", "building_arms_industry", "building_government_administration", "building_port", "building_railway", vicTradeCenter, navalAdministration:
		kind = "country"
	}
	n := &pdx.Node{Key: "create_building", Op: "=", IsBlock: true, Children: []*pdx.Node{
		{Key: "building", Op: "=", Value: t},
		{Key: "add_ownership", Op: "=", IsBlock: true, Children: []*pdx.Node{own(kind)}},
		{Key: "reserves", Op: "=", Value: "1"},
	}}
	if cc := c.w.Countries[o]; cc != nil && t == "building_government_administration" {
		if pm, _ := c.adminMethod(c.techsOf(cc)); pm != "" {
			n.Children = append(n.Children, &pdx.Node{Key: "activate_production_methods", Op: "=", IsBlock: true, Children: []*pdx.Node{{Value: pm}}})
		}
	}
	return n
}
