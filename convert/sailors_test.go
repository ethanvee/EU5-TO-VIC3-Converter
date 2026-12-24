package convert

import (
	"strings"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

// sailorWorld is a country with two harbours, a third coast and an inland
// state; Naval Administrations take 1,000 workers and give 1,000 sailors.
func sailorWorld() *converter {
	c := coastWorld()
	c.coast = nil // every state at the sea counts as coast
	c.opt.Defs = &eu5.Defs{UnitCategory: map[string]string{"galleon": "navy_heavy_ship", "sloop": "navy_light_ship"}}
	c.tech = &v3.TechData{
		BuildingCoastal: map[string]bool{"building_port": true},
		BuildingJobs:    map[string]float64{navalAdministration: 1000},
		BuildingReq:     map[string][]string{navalAdministration: {admiralty}},
		PMSailors:       map[string]float64{sailorMethod: 1000},
		UnitCrew:        map[string]float64{"ship_type_ship_of_the_line": 800, "ship_type_frigate": 500},
		UnitReq:         map[string][]string{},
		Techs:           map[string]bool{admiralty: true, "navigation": true},
		TechReq:         map[string][]string{admiralty: {"navigation"}},
		TierTechs:       map[int]map[string]bool{},
	}
	sea := &pdx.Node{IsBlock: true, Children: []*pdx.Node{{Key: "naval_exit_id", Value: "3000"}}}
	c.g.States = map[string]*v3.State{"STATE_A": {Node: sea}, "STATE_B": {Node: sea}, "STATE_C": {Node: sea}, "STATE_D": {Node: &pdx.Node{IsBlock: true}}}
	c.w.Countries = map[string]*Country{"SEA": {Tag: "SEA", Name: "Sea", Kind: "converted", Capital: "STATE_A", Techs: map[string]bool{}}}
	c.w.Regions = map[string]map[string]*RegionState{
		"STATE_A": {"SEA": {Provinces: []string{"x1"}, Total: 1000000}}, // room for 25 levels
		"STATE_B": {"SEA": {Provinces: []string{"x2"}, Total: 200000}},  // 5
		"STATE_C": {"SEA": {Provinces: []string{"x3"}, Total: 400000}},  // 10
		"STATE_D": {"SEA": {Provinces: []string{"x4"}, Total: 4000000}}, // 100, inland
	}
	c.w.Buildings = map[string]map[string][]*buildingOut{}
	return c
}

func navalLevels(c *converter) map[string]int {
	out := map[string]int{}
	for st, owners := range c.w.Buildings {
		for o, bs := range owners {
			for _, b := range bs {
				if t, lv := vanillaLevels(b.Node); t == navalAdministration {
					out[st+" "+o] += lv
				}
			}
		}
	}
	return out
}

func TestCrewFleet(t *testing.T) {
	for _, x := range []struct {
		name  string
		crew  map[string]float64
		want  map[string]int
		short int
	}{
		{"a quarter more than the crews", map[string]float64{"STATE_A": 8000}, map[string]int{"STATE_A": 10}, 0},
		{"rounded up", map[string]float64{"STATE_A": 500}, map[string]int{"STATE_A": 1}, 0},
		{"by crew at each harbour", map[string]float64{"STATE_A": 6000, "STATE_B": 2000}, map[string]int{"STATE_A": 8, "STATE_B": 2}, 0},
		{"a full harbour town: the rest goes to the other harbour", map[string]float64{"STATE_A": 8000, "STATE_B": 8000}, map[string]int{"STATE_A": 15, "STATE_B": 5}, 0},
		{"then to the other coasts", map[string]float64{"STATE_B": 8000}, map[string]int{"STATE_A": 4, "STATE_B": 5, "STATE_C": 1}, 0},
		{"and then inland", map[string]float64{"STATE_A": 40000}, map[string]int{"STATE_A": 25, "STATE_B": 5, "STATE_C": 10, "STATE_D": 10}, 0},
	} {
		c := sailorWorld()
		placed, short := c.crewFleet("SEA", x.crew)
		if short != x.short || len(placed) != len(x.want) {
			t.Errorf("%s: %v, %d short; want %v, %d", x.name, placed, short, x.want, x.short)
			continue
		}
		written := navalLevels(c)
		for st, n := range x.want {
			if placed[st] != n || written[st+" SEA"] != n {
				t.Errorf("%s: %s has %d levels (%d written), want %d", x.name, st, placed[st], written[st+" SEA"], n)
			}
		}
	}
	// a tiny country: up to 40% of its workers, and it says what is missing
	c := sailorWorld()
	c.w.Regions = map[string]map[string]*RegionState{"STATE_A": {"SEA": {Provinces: []string{"x1"}, Total: 20000}}} // 5,000 workers
	if placed, short := c.crewFleet("SEA", map[string]float64{"STATE_A": 4000}); placed["STATE_A"] != 2 || short != 3 {
		t.Errorf("5,000 workers and 4,000 sailors: %v, %d short; want 2 levels, 3 short", placed, short)
	}
	// no ships, no levels
	if placed, short := c.crewFleet("SEA", nil); len(placed) != 0 || short != 0 {
		t.Errorf("without ships: %v, %d short", placed, short)
	}
}

func TestCrewFleetWritesABuilding(t *testing.T) {
	c := sailorWorld()
	c.crewFleet("SEA", map[string]float64{"STATE_A": 800})
	n := c.w.Buildings["STATE_A"]["SEA"][0].Node
	own := n.Get("add_ownership").Get("country")
	if own.Str("country", "") != "c:SEA" || own.Int("levels", 0) != 1 {
		t.Errorf("the state must own its one level: %v", n)
	}
	if pms := n.ListOf("activate_production_methods"); len(pms) != 1 || pms[0] != sailorMethod {
		t.Errorf("production methods %v", pms)
	}
	// the building needs a technology, and that one another
	got := strings.Join(c.w.Countries["SEA"].ExtraTechs, " ")
	if got != "navigation admiralty" {
		t.Errorf("technologies given: %q, want navigation and admiralty", got)
	}
}

func TestFleetsBringSailors(t *testing.T) {
	c := sailorWorld()
	c.s.Subunits = []eu5.Subunit{{Owner: 2, Type: "galleon"}}
	if !c.fleetsBringSailors() {
		t.Error("the default takes the sailors from the fleets")
	}
	c.opt.Sailors = "vanilla"
	if c.fleetsBringSailors() {
		t.Error("Sailors = vanilla keeps the naval administrations of 1836")
	}
	c.opt.Sailors = "fleets"
	c.s.Subunits = nil
	if c.fleetsBringSailors() {
		t.Error("a save without ships keeps the naval administrations of 1836")
	}
}
