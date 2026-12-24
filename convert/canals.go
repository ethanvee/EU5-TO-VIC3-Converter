package convert

import (
	"fmt"
	"strings"
)

// Canals. EU5 1.4 lets a country dig a canal through Suez or Panama, for
// 200,000 gold and with an advance of the Age of Absolutism; Victoria 3 has the
// same two as buildings that take a survey and years of construction. With
// Canals = eu5 (the default) a canal that is open in EU5 stands from the start,
// in the part of the state that holds its banks, and the decisions to survey
// that isthmus are over. Where nobody dug one nothing changes. Canals = vanilla
// never puts one there.

// canalSite is a canal of Victoria 3: common/buildings/10_canals.txt, the land
// provinces of common/strait_definitions, and the global variable its journal
// entry sets when it is done.
type canalSite struct {
	building, state string
	banks           [2]string
	done            string
}

// canalSites by the EU5 location the canal goes through.
var canalSites = map[string]canalSite{
	"suez":   {"building_suez_canal", "STATE_SINAI", [2]string{"xC01060", "x8ED45E"}, "suez_canal_complete"},
	"panama": {"building_panama_canal", "STATE_PANAMA", [2]string{"xD0EF40", "x910E14"}, "panama_canal_complete"},
}

func (c *converter) digCanals() {
	if c.opt.Canals == "vanilla" || len(c.s.Canals) == 0 {
		return
	}
	var dug, places []string
	for _, cn := range c.s.Canals {
		l := c.s.Locations[cn.Location]
		if l == nil {
			continue
		}
		site, known := canalSites[l.Name]
		if !cn.Open {
			places = append(places, l.Name)
			if len(cn.Fields) > 0 {
				c.logf("Canals: the save says %q about the canal at %s; it is taken as not dug.", strings.Join(cn.Fields, " "), l.Name)
			}
			continue
		}
		if !known {
			c.logf("Canals: Victoria 3 has no canal at %s; the EU5 one is left out.", l.Name)
			continue
		}
		o := c.canalOwner(site, c.eu5ToTag[l.Owner])
		cc := c.w.Countries[o]
		if cc == nil || cc.Type == "decentralized" {
			c.logf("Canals: no country holds the banks of the canal at %s; it is left out.", l.Name)
			continue
		}
		// the owner needs no technology for a canal that stands, only to dig one
		n := c.econBuilding(site.building, site.state, o, 1)
		if c.w.Buildings[site.state] == nil {
			c.w.Buildings[site.state] = map[string][]*buildingOut{}
		}
		c.w.Buildings[site.state][o] = append(c.w.Buildings[site.state][o], &buildingOut{n})
		c.w.Canals = append(c.w.Canals, site.done)
		dug = append(dug, fmt.Sprintf("%s (%s)", l.Name, cc.Name))
		c.report("canal    %-30s %-4s the canal %s dug in EU5", site.state, o, cc.Name)
	}
	if len(dug) > 0 {
		c.logf("Canals: open from the start, as in EU5: %s.", strings.Join(dug, ", "))
	}
	if len(places) > 0 {
		c.logf("Canals: not dug in EU5: %s.", strings.Join(places, ", "))
	}
}

// canalOwner is who gets the canal: the holder of its banks. When two countries
// have one each it is the canal's EU5 owner, or else the one with more people
// there.
func (c *converter) canalOwner(site canalSite, eu5Owner string) string {
	a, b := c.w.ProvOwner[site.banks[0]], c.w.ProvOwner[site.banks[1]]
	people := func(o string) int {
		if r := c.w.Regions[site.state][o]; r != nil {
			return r.Total
		}
		return -1
	}
	switch {
	case a == b || b == "" || a != "" && a == eu5Owner:
		return a
	case a == "" || b == eu5Owner || people(b) > people(a):
		return b
	}
	return a
}
