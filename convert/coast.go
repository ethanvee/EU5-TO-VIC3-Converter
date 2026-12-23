package convert

import (
	"os"
	"path/filepath"
	"strings"
)

// Coasts of split states. Whether a state region lies at the sea says little
// about the part a country has in it: the converter's borders split many
// states, and some parts are inland or touch only a lake (the Haudenosaunee's
// part of New York in a test game). Victoria 3 gives no naval headquarters for
// a port there and refuses the fleets and admirals.

// loadCoast reads the provinces that border a sea zone.
func (c *converter) loadCoast() {
	c.coast = map[string]bool{}
	b, err := os.ReadFile(filepath.Join(c.opt.DataDir, "coastal_provinces.txt"))
	if err != nil {
		c.logf("No coastal_provinces.txt; every part of a state at the sea counts as coast.")
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		for _, p := range strings.Fields(line) {
			c.coast[p] = true
		}
	}
}

// touchesSea reports whether an owner's part of a state borders the sea.
func (c *converter) touchesSea(st, owner string) bool {
	r := c.w.Regions[st][owner]
	if r == nil {
		return false
	}
	if len(c.coast) == 0 { // no data file: go by the state region
		s := c.g.States[st]
		return s != nil && s.Node.Str("naval_exit_id", "") != ""
	}
	for _, p := range r.Provinces {
		if c.coast[p] {
			return true
		}
	}
	return false
}

// ownerOfBuilding is who gets a vanilla building of type t in a state: the
// owner of most provinces; for ports, shipyards and coastal forts the one with
// most provinces among those whose part borders the sea.
func (c *converter) ownerOfBuilding(st, t string) string {
	if c.tech.BuildingCoastal[t] {
		best, bn := "", 0
		for _, o := range sortedKeys(c.w.Regions[st]) {
			if n := len(c.w.Regions[st][o].Provinces); n > bn && c.touchesSea(st, o) {
				best, bn = o, n
			}
		}
		if best != "" {
			return best
		}
	}
	return c.mainOwnerOf(st)
}

// fleetPorts is where each country can base a fleet: owner -> states where it
// has a port on the sea. The ports that only connect a coast to its market
// (markets.go) don't count when the state's harbour belongs to someone else:
// ships find no way in.
func (c *converter) fleetPorts() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for st, owners := range c.w.Buildings {
		for o, bs := range owners {
			for _, b := range bs {
				if t, _ := buildingLevels(b); t == "building_port" && c.touchesSea(st, o) && (c.lands == nil || !c.lands.noHarbour[subKey{st, o}]) {
					if out[o] == nil {
						out[o] = map[string]bool{}
					}
					out[o][st] = true
				}
			}
		}
	}
	return out
}
