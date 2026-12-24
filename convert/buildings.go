package convert

import (
	"eu5tovic3/pdx"
	"math"
	"slices"
	"strings"
)

type buildingOut struct {
	Node *pdx.Node
}

// buildBuildings hands every vanilla 1836 building to the main owner of its
// state, when that owner has a technology that unlocks it; production methods
// the owner can't use are removed (the game then picks the default). Company and
// building ownership becomes plain country ownership. Every converted country
// gets a government administration in its capital.
func (c *converter) buildBuildings() {
	// the EU5 economy decides the buildings it has a counterpart for
	var gen econ
	var generated map[string]bool
	if !strings.EqualFold(c.opt.Economy, "vanilla") {
		gen, generated = c.eu5Economy()
	}
	// EU5 control decides the Government Administrations (taxation capacity)
	admin := c.adminFromControl()
	if admin != nil && c.opt.Bureaucracy == "enough" {
		c.supplyPaper(gen, admin)
		c.logBureaucracy()
	}
	reused, noOwner, noTech, droppedMil, droppedNaval, oldSailors := 0, 0, 0, 0, 0, 0
	hasAdmin := map[string]bool{}
	people := map[string]int{}
	for _, owners := range c.w.Regions {
		for o, r := range owners {
			people[o] += r.Total
		}
	}
	for _, vb := range c.g.Buildings {
		btype := strings.Trim(vb.Node.Str("building", ""), "\"")
		o := c.ownerOfBuilding(vb.State, btype)
		cc := c.w.Countries[o]
		if gen != nil && generated[btype] {
			continue
		}
		if admin != nil && btype == "building_government_administration" {
			continue
		}
		// the armies come from EU5 (military.go) and bring their own barracks;
		// the 1836 ones would stand empty in somebody else's country
		if len(c.s.Subunits) > 0 && militaryBuilding[btype] {
			droppedMil++
			continue
		}
		if cc == nil || (cc.Type == "decentralized" && !strings.HasPrefix(btype, "building_subsistence")) {
			noOwner++
			continue
		}
		// so do the fleets, with the naval administrations for their crews (sailors.go)
		if btype == navalAdministration && c.fleetsBringSailors() {
			oldSailors++
			continue
		}
		// 1836 naval administrations and coastal forts are state-paid; a small country that
		// inherits Spain's or Britain's (Valencia: 10 levels for 600,000 people) goes bankrupt
		if (btype == navalAdministration || btype == "building_naval_fortification") && people[o] < smallCountry {
			droppedNaval++
			continue
		}
		techs := c.techsOf(cc)
		if req := c.tech.BuildingReq[btype]; len(req) > 0 && !anyTech(techs, req) {
			noTech++
			continue
		}
		n := vb.Node.Clone()
		levels := 0
		var kept []*pdx.Node
		for _, ch := range n.Children {
			switch ch.Key {
			case "add_ownership":
				for _, own := range ch.Children {
					levels += own.Int("levels", 0)
				}
				continue
			case "level":
				levels += atoiSafe(ch.Value)
			case "activate_production_methods":
				var pms []*pdx.Node
				for _, pm := range ch.Children {
					if req := c.tech.PMReq[strings.Trim(pm.Value, "\"")]; len(req) == 0 || c.tech.HasAll(techs, req) {
						pms = append(pms, pm)
					}
				}
				ch.Children = pms
				if len(pms) == 0 {
					continue
				}
			}
			kept = append(kept, ch)
		}
		if levels <= 0 {
			levels = n.Int("level", 1)
		}
		n.Children = kept
		if n.Get("level") == nil {
			n.Children = append(n.Children, &pdx.Node{Key: "add_ownership", Op: "=", IsBlock: true, Children: []*pdx.Node{
				{Key: "country", Op: "=", IsBlock: true, Children: []*pdx.Node{
					{Key: "country", Op: "=", Value: "c:" + o},
					{Key: "levels", Op: "=", Value: itoa(levels)},
				}},
			}})
		}
		if c.w.Buildings[vb.State] == nil {
			c.w.Buildings[vb.State] = map[string][]*buildingOut{}
		}
		c.w.Buildings[vb.State][o] = append(c.w.Buildings[vb.State][o], &buildingOut{n})
		if btype == "building_government_administration" {
			hasAdmin[o] = true
		}
		reused++
	}
	if gen != nil {
		for _, st := range sortedKeys(gen) {
			for _, o := range sortedKeys(gen[st]) {
				for _, t := range sortedKeys(gen[st][o]) {
					if c.w.Buildings[st] == nil {
						c.w.Buildings[st] = map[string][]*buildingOut{}
					}
					c.w.Buildings[st][o] = append(c.w.Buildings[st][o], &buildingOut{c.econBuilding(t, st, o, gen[st][o][t])})
				}
			}
		}
	}
	if admin != nil {
		for _, st := range sortedKeys(admin) {
			for _, o := range sortedKeys(admin[st]) {
				if c.w.Buildings[st] == nil {
					c.w.Buildings[st] = map[string][]*buildingOut{}
				}
				c.w.Buildings[st][o] = append(c.w.Buildings[st][o], &buildingOut{c.econBuilding("building_government_administration", st, o, admin[st][o])})
				hasAdmin[o] = true
			}
		}
	}
	ports := c.ensurePorts() + c.connectPorts()
	c.supplyShips(gen)
	c.buildRoads()
	c.buildForces()
	c.digCanals()
	added := 0
	adminReq := c.tech.BuildingReq["building_government_administration"]
	for _, tag := range c.w.Order {
		cc := c.w.Countries[tag]
		// with EU5 control the administrations are already decided (control.go: none for small
		// countries, which can't pay for them); this fallback is only for saves without control
		if admin != nil || cc == nil || cc.Kind != "converted" || hasAdmin[tag] || cc.Capital == "" || c.w.Regions[cc.Capital][tag] == nil {
			continue
		}
		if len(adminReq) > 0 && !anyTech(c.techsOf(cc), adminReq) {
			continue
		}
		people := 0
		for _, owners := range c.w.Regions {
			if r := owners[tag]; r != nil {
				people += r.Total
			}
		}
		lv := int(math.Round(vanillaAdminPerM * float64(people) / 1e6))
		if lv < 1 {
			continue
		}
		if c.w.Buildings[cc.Capital] == nil {
			c.w.Buildings[cc.Capital] = map[string][]*buildingOut{}
		}
		c.w.Buildings[cc.Capital][tag] = append(c.w.Buildings[cc.Capital][tag], &buildingOut{c.econBuilding("building_government_administration", cc.Capital, tag, lv)})
		added++
	}
	if n := c.mergeBuildings(); n > 0 {
		c.logf("Buildings: %d vanilla buildings joined another of their type in the same state (several 1836 owners became one country; the game would only keep the last).", n)
	}
	c.opiumFields(gen != nil)
	c.startMethods()
	if gen != nil && admin != nil && c.opt.Bureaucracy == "enough" {
		c.supplyMills()
	}
	c.startingTrade()
	c.opiumTrade()
	small := "naval administrations and coastal forts"
	if oldSailors > 0 {
		small = "coastal forts"
	}
	c.logf("Buildings: re-used %d vanilla buildings, dropped %d (no suitable owner), %d (owner lacks the technology), %d 1836 barracks and %d 1836 naval administrations (the armies and fleets come from EU5) and %d %s of countries under 2M people (they can't pay for them), added %d government administrations and %d ports.", reused, noOwner, noTech, droppedMil, oldSailors, droppedNaval, small, added, ports)
}

// mergeBuildings joins the buildings of one type in a state part, because the
// game only keeps the last create_building of a type. It happens where several
// 1836 owners of a state became one country: China, Britain and Portugal in
// Guangdong, whose 32 trade center levels were lost to Hong Kong's 6. It returns
// how many buildings were joined to another.
func (c *converter) mergeBuildings() int {
	merged := 0
	for _, owners := range c.w.Buildings {
		for o, bs := range owners {
			first := map[string]*buildingOut{}
			var kept []*buildingOut
			for _, b := range bs {
				t := strings.Trim(b.Node.Str("building", ""), "\"")
				if f := first[t]; f != nil {
					joinBuilding(f.Node, b.Node)
					merged++
					continue
				}
				first[t] = b
				kept = append(kept, b)
			}
			owners[o] = kept
		}
	}
	return merged
}

// joinBuilding adds the levels of building b to a. The production methods are
// those of the larger one.
func joinBuilding(a, b *pdx.Node) {
	_, la := vanillaLevels(a)
	_, lb := vanillaLevels(b)
	const methods = "activate_production_methods"
	if m := b.Get(methods); m != nil && (lb > la || a.Get(methods) == nil) {
		var rest []*pdx.Node
		for _, ch := range a.Children {
			if ch.Key != methods {
				rest = append(rest, ch)
			}
		}
		a.Children = append(rest, m)
	}
	addLevels := func(n *pdx.Node, key string, v int) {
		if l := n.Get(key); l != nil {
			l.Value = itoa(atoiSafe(l.Value) + v)
		}
	}
	own := a.Get("add_ownership")
	switch from := b.Get("add_ownership"); {
	case own == nil:
		addLevels(a, "level", lb)
	case from == nil:
		if len(own.Children) > 0 {
			addLevels(own.Children[0], "levels", lb)
		}
	default:
	entries:
		for _, e := range from.Children {
			for _, x := range own.Children {
				if x.Key == e.Key && x.Str("country", "") == e.Str("country", "") && x.Str("type", "") == e.Str("type", "") && x.Str("region", "") == e.Str("region", "") {
					addLevels(x, "levels", e.Int("levels", 0))
					continue entries
				}
			}
			own.Children = append(own.Children, e)
		}
	}
}

// anyTech: buildings are unlocked by any one of their technologies.
func anyTech(set map[string]bool, req []string) bool {
	for _, r := range req {
		if set[r] {
			return true
		}
	}
	return false
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// ensurePorts gives every country a port in each strategic region where it
// holds a state's port province. Victoria 3 positions a country's naval
// headquarters at a port; without one it logs "no coastal state ... has a port
// travel position" and its fleets have nowhere to go.
func (c *converter) ensurePorts() int {
	has := map[[2]string]bool{}
	for st, owners := range c.w.Buildings {
		for o, bs := range owners {
			for _, b := range bs {
				if strings.Trim(b.Node.Str("building", ""), "\"") == "building_port" {
					has[[2]string{o, c.g.StrategicOf[st]}] = true
				}
			}
		}
	}
	req := c.tech.BuildingReq["building_port"]
	added := 0
	for _, st := range sortedKeys(c.w.Regions) {
		s := c.g.States[st]
		if s == nil || s.Node == nil {
			continue
		}
		if s.Node.Str("port", "") == "" {
			continue
		}
		for _, o := range sortedKeys(c.w.Regions[st]) {
			cc := c.w.Countries[o]
			if cc == nil || cc.Type == "decentralized" {
				continue
			}
			key := [2]string{o, c.g.StrategicOf[st]}
			if has[key] {
				continue
			}
			if !c.holdsPort(st, o) || (len(req) > 0 && !anyTech(c.techsOf(cc), req)) {
				continue
			}
			if c.w.Buildings[st] == nil {
				c.w.Buildings[st] = map[string][]*buildingOut{}
			}
			c.w.Buildings[st][o] = append(c.w.Buildings[st][o], &buildingOut{c.econBuilding("building_port", st, o, 1)})
			has[key] = true
			added++
		}
	}
	return added
}

// holdsPort says whether the country owns the state's port province.
func (c *converter) holdsPort(st, o string) bool {
	s := c.g.States[st]
	if s == nil || s.Node == nil || c.w.Regions[st][o] == nil {
		return false
	}
	port := strings.Trim(s.Node.Str("port", ""), "\"")
	return port != "" && slices.ContainsFunc(c.w.Regions[st][o].Provinces, func(p string) bool { return strings.EqualFold(p, port) })
}

// smallCountry: below this many people a country can't pay for 1836 naval administrations.
const smallCountry = 2000000

// militaryBuilding are the buildings armies and fleets live in.
var militaryBuilding = map[string]bool{"building_barrack": true, "building_conscription_center": true, "building_naval_base": true}
