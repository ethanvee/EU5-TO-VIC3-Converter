package convert

import (
	"fmt"
	"math"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

const testMill, testMine, testCamp = "building_textile_mill", "building_iron_mine", "building_logging_camp"

// methodTech is a small set of buildings and methods.
func methodTech() *v3.TechData {
	out := func(good string, v float64) *v3.PMDef { return &v3.PMDef{Out: map[string]float64{good: v}} }
	return &v3.TechData{
		BuildingPMGs: map[string][]string{testMill: {"base", "luxury"}, testMine: {"engine"}, testCamp: {"saw", "hard"},
			"building_railway": {"rail"}, "building_motor_industry": {"motor"}},
		PMGs: map[string][]string{"base": {"hand", "dye", "law_method"}, "luxury": {"plain", "pm_craftsman_sewing"}, "engine": {"picks", "pump"},
			"saw": {"axes", "mills"}, "hard": {"soft", "hardwood", "more_hardwood"}, "rail": {"trains"}, "motor": {"engines"}},
		PMReq: map[string][]string{"dye": {"lathe"}, "law_method": {"lathe"}, "pump": {"steam"}, "mills": {"steel"}},
		PMs: map[string]*v3.PMDef{"hand": out("clothes", 45), "dye": out("clothes", 60), "law_method": {Limited: true}, "plain": {}, "pm_craftsman_sewing": out("luxury_clothes", 30),
			"picks": out("iron", 20), "pump": out("iron", 40), "axes": out("wood", 30), "mills": out("wood", 60), "soft": {}, "hardwood": out("hardwood", 10),
			"more_hardwood": {Needs: []string{"mills"}}, "trains": {In: map[string]float64{"engines": 5}}, "engines": out("engines", 40)},
		BuildingReq: map[string][]string{"building_motor_industry": {"steam"}}, BuildingGroup: map[string]string{testMill: "bg_light_industry", "building_motor_industry": "bg_heavy_industry"},
		CountryTechs: map[string]map[string]bool{"GBR": {"lathe": true, "steam": true, "steel": true}, "AUS": {"lathe": true}, "CHI": {}},
	}
}

func testBuilding(t string, levels int, methods ...string) *pdx.Node {
	n := &pdx.Node{IsBlock: true, Children: []*pdx.Node{{Key: "building", Value: t}, {Key: "level", Value: itoa(levels)}}}
	if len(methods) > 0 {
		a := &pdx.Node{Key: "activate_production_methods", IsBlock: true}
		for _, m := range methods {
			a.Children = append(a.Children, &pdx.Node{Value: m})
		}
		n.Children = append(n.Children, a)
	}
	return n
}

func methodConverter(vanilla ...v3.Building) *converter {
	return &converter{logf: func(string, ...any) {}, tech: methodTech(), g: &v3.Game{Buildings: vanilla, ProvinceState: map[string]string{}},
		s:    &eu5.Save{Locations: map[int]*eu5.Location{}},
		locW: map[string][]provWeight{},
		w: &World{Countries: map[string]*Country{}, Buildings: map[string]map[string][]*buildingOut{}, ProvOwner: map[string]string{},
			Regions: map[string]map[string]*RegionState{}}}
}

func TestVanillaMethodShares(t *testing.T) {
	c := methodConverter(
		v3.Building{Owner: "GBR", Node: testBuilding(testMill, 6, "dye", "plain")},
		v3.Building{Owner: "AUS", Node: testBuilding(testMill, 2, "hand", "pm_craftsman_sewing")},
		v3.Building{Owner: "CHI", Node: testBuilding(testMill, 8, "hand", "pm_craftsman_sewing")},
	)
	sh := c.methodShares()
	// China can't use dye workshops, so it doesn't count
	if got := sh[methodGroup{testMill, "base"}][1]; got != 0.75 {
		t.Errorf("dye workshops: %.2f, want 0.75 (6 of the 8 levels that could)", got)
	}
	if got := sh[methodGroup{testMill, "luxury"}][1]; got != 10.0/16 {
		t.Errorf("luxury clothes: %.3f, want 0.625", got)
	}
	if got := sh[methodGroup{testMill, "base"}][2]; got != 0 {
		t.Errorf("a method that needs a law: %.2f, want 0", got)
	}
}

func TestStartMethods(t *testing.T) {
	c := methodConverter(
		v3.Building{Owner: "GBR", Node: testBuilding(testMill, 1, "dye", "plain")},
		v3.Building{Owner: "AUS", Node: testBuilding(testMill, 1, "hand", "pm_craftsman_sewing")},
		v3.Building{Owner: "GBR", Node: testBuilding(testCamp, 1, "mills", "more_hardwood")},
	)
	c.opt.Defs = &eu5.Defs{Buildings: map[string]*eu5.BuildingDef{"cloth": {Produces: []string{"cloth"}}, "fine": {Produces: []string{"fine_cloth"}}}}
	// AAA knows most, BBB a little less, DDD can't dye at all but makes fine cloth
	c.w.Countries = map[string]*Country{
		"AAA": {Techs: map[string]bool{"lathe": true, "steam": true, "steel": true}},
		"BBB": {Techs: map[string]bool{"lathe": true}},
		"DDD": {Techs: map[string]bool{}},
	}
	i := 0
	build := func(o string, levels int, eu5Building string) *pdx.Node {
		i++
		st, prov, loc := "S"+o, "x"+o, "l"+o
		n := testBuilding(testMill, levels)
		c.w.Buildings[st] = map[string][]*buildingOut{o: {{n}}}
		c.g.ProvinceState[prov], c.w.ProvOwner[prov] = st, o
		c.locW[loc] = []provWeight{{prov, 1}}
		c.s.Locations[i] = &eu5.Location{Name: loc}
		c.s.Buildings = append(c.s.Buildings, eu5.Building{Type: eu5Building, Location: i, Level: 5})
		return n
	}
	a, b, d := build("AAA", 5, "cloth"), build("BBB", 5, "cloth"), build("DDD", 10, "fine")
	kept := testBuilding(testMill, 3, "hand")
	c.w.Buildings["SAAA"]["AAA"] = append(c.w.Buildings["SAAA"]["AAA"], &buildingOut{kept}, &buildingOut{testBuilding(testCamp, 4)})
	c.startMethods()
	check := func(name string, n *pdx.Node, want ...string) {
		t.Helper()
		if got := n.ListOf("activate_production_methods"); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s starts on %v, want %v", name, got, want)
		}
	}
	// half of the levels that can dye do: the country that knows most
	check("the most advanced country", a, "dye")
	check("the next one", b)
	// half of all levels make luxury clothes: where EU5 made fine cloth
	check("the fine cloth makers", d, "pm_craftsman_sewing")
	check("a building with methods of its own", kept, "hand")
	check("the logging camp", c.w.Buildings["SAAA"]["AAA"][2].Node, "mills", "more_hardwood")

	c.opt.ProductionMethods = "first"
	n := testBuilding(testMill, 5)
	c.w.Buildings = map[string]map[string][]*buildingOut{"SAAA": {"AAA": {{n}}}}
	c.startMethods()
	check("ProductionMethods = first", n)
}

func TestMinesFactor(t *testing.T) {
	c := methodConverter(
		v3.Building{Owner: "GBR", Node: testBuilding(testMine, 3, "pump")},
		v3.Building{Owner: "GBR", Node: testBuilding(testMine, 1, "picks")},
	)
	c.w.Countries = map[string]*Country{"AAA": {Techs: map[string]bool{"steam": true}}, "BBB": {Techs: map[string]bool{}}}
	at := func(share map[string]float64) float64 {
		m := map[subKey]float64{}
		for o, v := range share {
			m[subKey{"S", o}] = v
		}
		return c.minesFactor(testMine, m)
	}
	// vanilla makes 35 a level; without the pump a level makes 20
	if got := at(map[string]float64{"BBB": 1}); math.Abs(got-1.75) > 1e-9 {
		t.Errorf("nobody knows the pump: %.3f times the mines, want 1.75", got)
	}
	if got := at(map[string]float64{"AAA": 0.2}); math.Abs(got-1) > 1e-9 {
		t.Errorf("everybody knows the pump: %.3f, want 1", got)
	}
}

func TestSupplyEngines(t *testing.T) {
	c := methodConverter()
	c.w.Countries = map[string]*Country{"AAA": {Techs: map[string]bool{"steam": true}}}
	c.w.Regions = map[string]map[string]*RegionState{"S1": {"AAA": {Total: 9e6}}, "S2": {"AAA": {Total: 1e6}}}
	c.w.Buildings = map[string]map[string][]*buildingOut{"S1": {"AAA": {{testBuilding("building_railway", 10)}}}, "S2": {"AAA": {{testBuilding("building_motor_industry", 1)}}}}
	// 10 railways use 50 engines, the factory makes 40: one level more
	if n := c.supplyEngines("AAA"); n != 1 {
		t.Errorf("%d engine factory levels added, want 1", n)
	}
	if n := c.supplyEngines("AAA"); n != 0 {
		t.Errorf("%d more levels added the second time, want 0", n)
	}
}
