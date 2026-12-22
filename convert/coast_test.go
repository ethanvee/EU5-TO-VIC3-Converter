package convert

import (
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

func portNode(t string) *buildingOut {
	return &buildingOut{&pdx.Node{Key: "create_building", IsBlock: true, Children: []*pdx.Node{{Key: "building", Value: t}, {Key: "level", Value: "2"}}}}
}

// A state at the sea, split in an inland part, a small coastal part and the
// rest of the coast.
func coastWorld() *converter {
	return &converter{
		logf:  func(string, ...any) {},
		opt:   Options{DataDir: "../data"},
		coast: map[string]bool{"x4": true, "x5": true, "x6": true},
		tech:  &v3.TechData{BuildingCoastal: map[string]bool{"building_port": true}, CharacterTraits: map[string]bool{}},
		s:     &eu5.Save{Date: "1837.1.1", Characters: map[int64]*eu5.Character{}, Dynasties: map[int64]string{}},
		g: &v3.Game{
			States:      map[string]*v3.State{"STATE_A": {Name: "STATE_A", Node: &pdx.Node{IsBlock: true, Children: []*pdx.Node{{Key: "naval_exit_id", Value: "3000"}}}}},
			StrategicOf: map[string]string{"STATE_A": "region_a", "STATE_B": "region_b"},
		},
		w: &World{
			Order: []string{"INL", "SEA", "SML"},
			Countries: map[string]*Country{
				"INL": {Tag: "INL", Kind: "converted", EU5: &eu5.Country{ID: 1}, Capital: "STATE_B"},
				"SEA": {Tag: "SEA", Kind: "converted", EU5: &eu5.Country{ID: 2}, Capital: "STATE_A"},
				"SML": {Tag: "SML", Kind: "converted", EU5: &eu5.Country{ID: 3}, Capital: "STATE_A"},
			},
			Regions: map[string]map[string]*RegionState{"STATE_A": {
				"INL": {Provinces: []string{"x1", "x2", "x3"}},
				"SEA": {Provinces: []string{"x4", "x5"}},
				"SML": {Provinces: []string{"x6"}},
			}, "STATE_B": {"INL": {Provinces: []string{"x7", "x8"}}}},
			Buildings: map[string]map[string][]*buildingOut{"STATE_A": {
				"INL": {portNode("building_port")},
				"SEA": {portNode("building_port")},
				"SML": {portNode("building_shipyard")},
			}},
		},
	}
}

func TestCoastOfSplitStates(t *testing.T) {
	c := coastWorld()
	for o, want := range map[string]bool{"INL": false, "SEA": true, "SML": true, "ZZZ": false} {
		if got := c.touchesSea("STATE_A", o); got != want {
			t.Errorf("%s's part touches the sea: %v, want %v", o, got, want)
		}
	}
	if o := c.ownerOfBuilding("STATE_A", "building_port"); o != "SEA" {
		t.Errorf("the port goes to %s, want SEA (most provinces at the sea)", o)
	}
	if o := c.ownerOfBuilding("STATE_A", "building_university"); o != "INL" {
		t.Errorf("the university goes to %s, want INL (most provinces)", o)
	}
	if o := c.ownerOfBuilding("STATE_B", "building_port"); o != "INL" {
		t.Errorf("a vanilla port where nobody has a coast goes to %s, want INL", o)
	}
	if p := c.fleetPorts(); len(p) != 1 || !p["SEA"]["STATE_A"] {
		t.Errorf("fleets can berth at %v, want only SEA in STATE_A", p)
	}
	// without the data file the state region decides
	c.coast = nil
	if !c.touchesSea("STATE_A", "INL") {
		t.Error("without coastal_provinces.txt a part of a state at the sea is no coast")
	}
}

func TestCoastalProvincesFile(t *testing.T) {
	c := &converter{opt: Options{DataDir: "../data"}, logf: func(string, ...any) {}}
	c.loadCoast()
	// New York's port, and upstate New York that only has Lake Ontario
	if n := len(c.coast); n < 4000 || !c.coast["x1BAD55"] {
		t.Errorf("%d coastal provinces, x1BAD55 %v", n, c.coast["x1BAD55"])
	}
}

func TestCharacters(t *testing.T) {
	c := coastWorld()
	c.s.Dynasties = map[int64]string{1: noDynasty, 2: "dyn_capet"}
	c.s.Characters = map[int64]*eu5.Character{
		1: {ID: 1, FirstName: "name_ann", Dynasty: 1, Country: 1, Culture: -1, Religion: -1, Birth: "1790.1.1"},
		2: {ID: 2, FirstName: "name_hugh", Dynasty: 2, Country: 2, Culture: -1, Religion: -1, Birth: "1790.1.1"},
		3: {ID: 3, FirstName: "name_max", Country: 1, Culture: -1, Religion: -1, Role: "admiral"},
		4: {ID: 4, FirstName: "name_tim", Country: 2, Culture: -1, Religion: -1, Role: "admiral"},
	}
	c.w.Countries["INL"].EU5.Ruler, c.w.Countries["SEA"].EU5.Ruler = 1, 2
	c.buildCharacters()
	inl, sea := c.w.Characters["INL"], c.w.Characters["SEA"]
	if len(inl) != 2 || len(sea) != 2 {
		t.Fatalf("%d and %d characters, want 2 and 2", len(inl), len(sea))
	}
	if inl[0].LastName != "" || sea[0].LastName != "eu5_dyn_capet" {
		t.Errorf("surnames %q and %q, want none (no dynasty) and eu5_dyn_capet", inl[0].LastName, sea[0].LastName)
	}
	if inl[1].Admiral || !inl[1].General || !sea[1].Admiral || sea[1].HQ != "region_a" {
		t.Errorf("admirals: %+v and %+v, want a general for the country with an inland port", inl[1], sea[1])
	}

	// elected presidents and heads of government lead the strongest ruling
	// group; dictators and monarchs lead none
	c.w.Countries["INL"].Laws = []string{"law_presidential_republic", "law_oligarchy"}
	c.w.Countries["INL"].RulingGroups = []string{"ig_petty_bourgeoisie", "ig_devout"}
	c.w.Countries["SEA"].Laws = []string{"law_monarchy", "law_wealth_voting"}
	c.w.Countries["SEA"].RulingGroups = []string{"ig_landowners"}
	c.electedRulers()
	if inl[0].LeadsIG != "" {
		t.Errorf("the dictator leads %q", inl[0].LeadsIG)
	}
	c.w.Countries["INL"].Laws = []string{"law_presidential_republic", "law_wealth_voting"}
	c.electedRulers()
	if inl[0].LeadsIG != "ig_petty_bourgeoisie" || inl[1].LeadsIG != "" || sea[0].LeadsIG != "" {
		t.Errorf("leaders: president %q, general %q, king %q", inl[0].LeadsIG, inl[1].LeadsIG, sea[0].LeadsIG)
	}
}
