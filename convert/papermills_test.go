package convert

import (
	"fmt"
	"strings"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

const testShipyard, testSulfur = "building_shipyard", "building_sulfur_mine"

// millWorld has England with a colony in its market, and France with its own.
func millWorld() *converter {
	goods := func(kv ...any) map[string]float64 {
		m := map[string]float64{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = float64(kv[i+1].(int))
		}
		return m
	}
	c := methodConverter(
		// vanilla's buildings make three quarters of the wood they use
		v3.Building{Owner: "GBR", Node: testBuilding(testShipyard, 1)},
		v3.Building{Owner: "GBR", Node: testBuilding(loggingCamp, 1)},
	)
	c.tech = &v3.TechData{
		BuildingPMGs: map[string][]string{paperMill: {"pulp", "automation"}, loggingCamp: {"saw", "hard"}, testShipyard: {"ship"}, testSulfur: {"dig"}},
		PMGs: map[string][]string{"pulp": {"pressing", "sulfite"}, "automation": {"none", "boiler"}, "saw": {"axes", "saws"}, "hard": {"soft", "hardwood"},
			"ship": {"hull"}, "dig": {"shovel"}},
		PMs: map[string]*v3.PMDef{"pressing": {In: goods("wood", 30), Out: goods("paper", 40)}, "sulfite": {In: goods("wood", 30, "sulfur", 10), Out: goods("paper", 70)},
			"none": {}, "boiler": {}, "axes": {Out: goods("wood", 30)}, "saws": {In: goods("tools", 5), Out: goods("wood", 60)}, "soft": {}, "hardwood": {Out: goods("wood", -25, "hardwood", 10)},
			"hull": {In: goods("wood", 40)}, "shovel": {Out: goods("sulfur", 20)}},
		BuildingJobs: map[string]float64{paperMill: 5000, loggingCamp: 5000, testShipyard: 5000},
	}
	c.w.Countries = map[string]*Country{"ENG": {Tag: "ENG", EU5: &eu5.Country{}}, "COL": {Tag: "COL", EU5: &eu5.Country{}}, "FRA": {Tag: "FRA", EU5: &eu5.Country{}}}
	c.w.Pacts = []Pact{{First: "ENG", Second: "COL", Type: "colony"}, {First: "ENG", Second: "FRA", Type: "rivalry"}}
	c.g.States = map[string]*v3.State{}
	return c
}

// land gives a country a state of n provinces with room for camps, and people.
func (c *converter) land(st, o string, camps, people int) {
	n := pdx.ParseString(fmt.Sprintf("x = { capped_resources = { building_logging_camp = %d } }", camps))[0]
	c.g.States[st] = &v3.State{Name: st, Provinces: []string{st + "1", st + "2"}, Node: n}
	c.w.Regions[st] = map[string]*RegionState{o: {State: st, Owner: o, Provinces: []string{st + "1", st + "2"}, Total: people}}
	c.w.Buildings[st] = map[string][]*buildingOut{}
}

func (c *converter) build(st, o string, n *pdx.Node) *pdx.Node {
	c.w.Buildings[st][o] = append(c.w.Buildings[st][o], &buildingOut{n})
	return n
}

func camps(c *converter, st, o string) int {
	n := 0
	for _, b := range c.w.Buildings[st][o] {
		if t, lv := vanillaLevels(b.Node); t == loggingCamp {
			n += lv
		}
	}
	return n
}

func TestPlainPaper(t *testing.T) {
	c := millWorld()
	for _, st := range []string{"A", "B"} {
		c.land(st, "ENG", 0, 1e6)
	}
	c.land("C", "COL", 0, 1e6)
	c.land("F", "FRA", 0, 1e6)
	a, b := c.build("A", "ENG", testBuilding(paperMill, 3, "sulfite")), c.build("B", "ENG", testBuilding(paperMill, 4, "sulfite", "boiler"))
	// the mine of the colony is in the same market
	c.build("C", "COL", testBuilding(testSulfur, 1))
	f := c.build("F", "FRA", testBuilding(paperMill, 1, "sulfite"))
	c.build("F", "FRA", testBuilding(testSulfur, 1))
	var log []string
	c.logf = func(s string, v ...any) { log = append(log, fmt.Sprintf(s, v...)) }
	c.supplyMills()
	// 70 sulfur for 20 made is short; 40 for 20 is not
	if m := a.Get("activate_production_methods"); m != nil {
		t.Errorf("mills short of sulfur start on %v, want the first method", m.Children[0].Value)
	}
	if got := strings.Join(b.ListOf("activate_production_methods"), " "); got != "sulfite boiler" {
		t.Errorf("mills with enough sulfur start on %q", got)
	}
	if got := strings.Join(f.ListOf("activate_production_methods"), " "); got != "sulfite" {
		t.Errorf("the mills of another market start on %q", got)
	}
	if len(log) != 1 || !strings.Contains(log[0], "3 of them start on pulp pressing") || !strings.Contains(log[0], "ENG 3") {
		t.Errorf("log: %q", log)
	}

	// without the colony's mine none is left, and the other method stays
	c.w.Buildings["C"] = nil
	c.supplyMills()
	if got := strings.Join(b.ListOf("activate_production_methods"), " "); got != "boiler" {
		t.Errorf("mills without any sulfur start on %q, want only the boiler", got)
	}
}

func TestMillWood(t *testing.T) {
	c := millWorld()
	c.land("A", "ENG", 10, 1e6)
	c.land("B", "ENG", 4, 1e6)
	c.land("F", "FRA", 10, 1e6)
	c.build("A", "ENG", testBuilding(paperMill, 6))
	c.build("F", "FRA", testBuilding(paperMill, 1))
	c.build("F", "FRA", testBuilding(testShipyard, 10))
	c.supplyMills()
	// England's mills use 180 wood; three quarters are 135, which 4 camps come closest to
	if a, b := camps(c, "A", "ENG"), camps(c, "B", "ENG"); a != 3 || b != 1 {
		t.Errorf("camps in the larger and the smaller forest: %d and %d, want 3 and 1", a, b)
	}
	// France lacks far more, but not for its mill
	if n := camps(c, "F", "FRA"); n != 1 {
		t.Errorf("%d camps for one paper mill, want 1", n)
	}
	// a second time England has enough
	c.supplyMills()
	if n := camps(c, "A", "ENG") + camps(c, "B", "ENG"); n != 4 {
		t.Errorf("%d camps after a second round, want 4", n)
	}
	if n := len(c.w.Buildings["A"]["ENG"]); n != 2 {
		t.Errorf("%d buildings in A, want the mills and one of camps", n)
	}
}

func TestCampRoom(t *testing.T) {
	c := millWorld()
	c.land("A", "ENG", 10, 1e6)
	check := func(name string, room int, wood float64) {
		t.Helper()
		if n, w := c.campRoom(subKey{"A", "ENG"}); n != room || w != wood {
			t.Errorf("%s: room for %d camps of %.0f wood, want %d of %.0f", name, n, w, room, wood)
		}
	}
	check("an empty state", 10, 30)
	c.w.Regions["A"]["ENG"].Provinces = []string{"A1"}
	check("half a state", 5, 30)
	// 100,000 people are 16,250 workers, 3 camps
	c.w.Regions["A"]["ENG"].Total = 1e5
	check("few people", 3, 30)
	c.build("A", "ENG", testBuilding(testShipyard, 1))
	check("few people with other work", 2, 30)
	c.w.Regions["A"]["ENG"].Total = 1e6
	n := c.build("A", "ENG", testBuilding(loggingCamp, 1, "saws"))
	check("camps with saw mills", 4, 60)
	n.Get("activate_production_methods").Children[0].Value = "hardwood"
	check("camps that make hardwood", 0, 0)
	c.w.Countries["ENG"].Type = "decentralized"
	check("a decentralized country", 0, 0)
	if n, _ := c.campRoom(subKey{"A", "FRA"}); n != 0 {
		t.Errorf("room for %d camps in a state it has no part of", n)
	}
}
