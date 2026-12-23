package convert

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

func TestOpiumUnits(t *testing.T) {
	for _, x := range []struct {
		people        int
		buyer, seller float64
		room, units   int
		part          float64
	}{
		{366400000, 420, 4000, 500, 100, 500.0 / 920}, // as in vanilla 1836
		{100000000, 420, 4000, 500, 100, 500.0 / 920},
		{100000000, 420, 600, 500, 60, 300.0 / 720}, // half of what the seller makes
		{100000000, 420, 4000, 20, 20, 100.0 / 520}, // as much as the trade centers can take
		{36640000, 0, 4000, 500, 10, 1},             // a buyer without fields of its own
		{36640000, 420, 4000, 0, 0, 0},
		{36640000, 420, 0, 500, 0, 0},
	} {
		if n, part := opiumUnits(x.people, x.buyer, x.seller, 5, x.room); n != x.units || math.Abs(part-x.part) > 1e-9 {
			t.Errorf("%+v: %d units, %.3f of the market", x, n, part)
		}
	}
}

// opiumWorld has China, whose people are obsessed with opium, with 30 of the 40
// opium fields of the world. Vanilla has 5 of 40 in its two states, 30 in
// Bengal's Bihar and Awadh and 5 in the Raj's Malwa.
func opiumWorld(t *testing.T) *converter {
	c := tradeWorld(t)
	c.g.CultureNodes = map[string]*pdx.Node{"han": pdx.ParseString("han = { obsessions = { opium } }")[0]}
	farms := `"building_rice_farm" "building_wheat_farm" "building_opium_plantation"`
	c.g.States = map[string]*v3.State{}
	c.w.Regions = map[string]map[string]*RegionState{}
	for st, x := range map[string]struct{ owner, crops string }{
		"SICHUAN": {"CHI", farms}, "FUJIAN": {"CHI", farms + ` "building_silk_plantation"`}, "BIHAR": {"BGL", farms}, "AWADH": {"BGL", farms}, "MALWA": {"RAJ", farms},
	} {
		c.g.States[st] = &v3.State{Name: st, Provinces: []string{"x" + st}, Node: pdx.ParseString(st + " = { arable_land = 100 arable_resources = { " + x.crops + " } }")[0]}
		c.w.Regions[st] = map[string]*RegionState{x.owner: {State: st, Owner: x.owner, Provinces: []string{"x" + st}, Total: 20000000, Pops: []PopOut{{Culture: "other", Size: 20000000}}}}
	}
	for st, n := range map[string]string{"SICHUAN": "4", "FUJIAN": "1", "BIHAR": "10", "AWADH": "20", "MALWA": "5"} {
		c.g.Buildings = append(c.g.Buildings, v3.Building{State: st, Node: pdx.ParseString("create_building = { building = building_opium_plantation level = " + n + " }")[0]})
	}
	great := func(culture string) *Country {
		return &Country{Type: "recognized", Cultures: []string{culture}, EU5: &eu5.Country{GreatPower: true}, Techs: map[string]bool{}}
	}
	c.w.Countries = map[string]*Country{"CHI": great("han"), "BGL": great("other"), "RAJ": great("other"), "SIA": great("other")}
	c.w.Countries["SIA"].EU5.GreatPower = false
	c.lands = nil
	c.tech.BuildingPMGs[opiumField], c.tech.PMGs["opium"] = []string{"opium"}, []string{"pm_opium"}
	c.tech.PMs["pm_opium"] = &v3.PMDef{Out: map[string]float64{opium: 20}}
	c.tech.BuildingJobs = map[string]float64{opiumField: 5000, silkFarm: 5000, "building_rice_farm": 10000, "building_wheat_farm": 5000, vicTradeCenter: 1000}
	c.tech.BuildingGroup = map[string]string{opiumField: "bg_plantations", silkFarm: "bg_plantations", "building_rice_farm": "bg_staple_crops", "building_wheat_farm": "bg_staple_crops"}
	c.testBuilding("SICHUAN", "CHI", opiumField, 20)
	c.testBuilding("SICHUAN", "CHI", "building_rice_farm", 3)
	c.testBuilding("SICHUAN", "CHI", vicTradeCenter, 10)
	c.testBuilding("FUJIAN", "CHI", opiumField, 10)
	c.testBuilding("BIHAR", "BGL", opiumField, 2)
	c.testBuilding("BIHAR", "BGL", vicTradeCenter, 4)
	c.testBuilding("AWADH", "BGL", vicTradeCenter, 1)
	c.testBuilding("MALWA", "RAJ", opiumField, 8)
	c.testBuilding("MALWA", "RAJ", vicTradeCenter, 10)
	return c
}

// fieldsOf lists the levels of every farm.
func fieldsOf(c *converter) map[string]int {
	out := map[string]int{}
	for st, owners := range c.w.Buildings {
		for o := range owners {
			for t := range c.tech.BuildingGroup {
				if n := c.levelsOf(subKey{st, o}, t); n > 0 {
					out[st+" "+strings.TrimPrefix(t, "building_")] = n
				}
			}
		}
	}
	return out
}

func TestOpiumFields(t *testing.T) {
	c := opiumWorld(t)
	before := fieldsOf(c)
	c.opiumFields(true)
	if c.opium == nil || c.opium.buyer != "CHI" || c.opium.seller != "BGL" {
		t.Fatalf("Bengal has vanilla's opium land and should sell to China: %+v", c.opium)
	}
	want := map[string]int{
		// 5 of the 30 fields stay, two parts in Sichuan and one in Fujian
		"SICHUAN opium_plantation": 3, "SICHUAN rice_farm": 20,
		"FUJIAN opium_plantation": 2, "FUJIAN silk_plantation": 8,
		// the 25 others: Awadh lacks 20 fields of vanilla's, Bihar 8
		"AWADH opium_plantation": 18, "BIHAR opium_plantation": 9,
		"MALWA opium_plantation": 8,
	}
	if got := fieldsOf(c); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}

	// half of Bengal's trade centers is free, Sichuan's have room enough
	c.w.Trade = []TradeLine{{State: "BIHAR", Country: "BGL", Good: "iron", Units: -20}, {State: "SICHUAN", Country: "CHI", Good: "iron", Units: 20}}
	c.opiumTrade()
	if got, want := tradeOf(c), (map[TradeLine]int{
		{State: "BIHAR", Country: "BGL", Good: "iron"}: -20, {State: "SICHUAN", Country: "CHI", Good: "iron"}: 20,
		{State: "BIHAR", Country: "BGL", Good: opium}: -16, {State: "AWADH", Country: "BGL", Good: opium}: -8,
		{State: "SICHUAN", Country: "CHI", Good: opium}: 24,
	}); !reflect.DeepEqual(got, want) { // 24 units are 120 a week, next to the 100 of China's own
		t.Errorf("got %v\nwant %v", got, want)
	}
	if o, why := c.opiumWars(); o == nil || o.Seller != "BGL" || !strings.Contains(why, "buying 55% of it") {
		t.Errorf("Opium Wars: %+v (%s)", o, why)
	}

	// the buildings of vanilla stay as they are
	c = opiumWorld(t)
	c.opiumFields(false)
	if got := fieldsOf(c); c.opium != nil || !reflect.DeepEqual(got, before) {
		t.Errorf("30 of China's fields are too many to need much from abroad: %+v, %v", c.opium, got)
	}

	// friends don't go to war: the Raj sells it, but its land had 5 fields
	c = opiumWorld(t)
	c.w.Pacts = []Pact{{First: "BGL", Second: "CHI", Type: "alliance"}, {First: "CHI", Second: "RAJ", Type: "rivalry"}}
	c.opiumFields(true)
	if got := fieldsOf(c); c.opium == nil || c.opium.seller != "RAJ" || got["MALWA opium_plantation"] != 8 || got["SICHUAN opium_plantation"] != 3 {
		t.Errorf("the Raj should sell the opium of its own fields: %+v, %v", c.opium, got)
	}

	// without a seller nothing changes
	for name, change := range map[string]func(){
		"friends": func() {
			c.w.Pacts = []Pact{{First: "BGL", Second: "CHI", Type: "alliance"}, {First: "CHI", Second: "RAJ", Type: "friendship"}}
		},
		"no great powers":  func() { c.w.Countries["BGL"].EU5.GreatPower, c.w.Countries["RAJ"].Type = false, "unrecognized" },
		"no trade centers": func() { delete(c.w.Buildings["SICHUAN"], "CHI"); c.testBuilding("SICHUAN", "CHI", opiumField, 20) },
		"no obsession":     func() { c.w.Countries["CHI"].Cultures = []string{"other"} },
		"vanilla events":   func() { c.opt.HistoricalEvents = "vanilla" },
	} {
		c = opiumWorld(t)
		change()
		was := fieldsOf(c)
		c.opiumFields(true)
		c.opiumTrade()
		if got := fieldsOf(c); c.opium != nil || len(c.w.Trade) != 0 || !reflect.DeepEqual(got, was) {
			t.Errorf("%s: %+v, %v, %v", name, c.opium, c.w.Trade, got)
		}
	}
}

// Subjects are in the market of their overlord: as with the East India Company,
// Britain sells the opium of Bengal. The Raj, here China's subject, gives up
// fields as well.
func TestOpiumSubjects(t *testing.T) {
	c := opiumWorld(t)
	c.w.Countries["GBR"] = &Country{Type: "recognized", Cultures: []string{"other"}, EU5: &eu5.Country{GreatPower: true}, Techs: map[string]bool{}}
	c.w.Countries["BGL"].EU5.GreatPower = false
	c.w.Pacts = []Pact{{First: "GBR", Second: "BGL", Type: "dominion"}, {First: "CHI", Second: "RAJ", Type: "tributary"}}
	c.opiumFields(true)
	if c.opium == nil || c.opium.buyer != "CHI" || c.opium.seller != "GBR" {
		t.Fatalf("Britain should sell the opium of Bengal: %+v", c.opium)
	}
	want := map[string]int{
		// 10 of the 38 fields in China's market stay
		"SICHUAN opium_plantation": 5, "SICHUAN rice_farm": 18,
		"FUJIAN opium_plantation": 3, "FUJIAN silk_plantation": 7,
		"MALWA opium_plantation": 2, "MALWA rice_farm": 6,
		// the 28 others go to the subject that has the land
		"AWADH opium_plantation": 20, "BIHAR opium_plantation": 10,
	}
	if got := fieldsOf(c); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	c.opiumTrade()
	if got, want := tradeOf(c), (map[TradeLine]int{
		{State: "BIHAR", Country: "BGL", Good: opium}: -38, {State: "AWADH", Country: "BGL", Good: opium}: -10,
		{State: "SICHUAN", Country: "CHI", Good: opium}: 24, {State: "MALWA", Country: "RAJ", Good: opium}: 24,
	}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	if o, _ := c.opiumWars(); o == nil || o.Country != "CHI" || o.Seller != "GBR" {
		t.Errorf("Opium Wars: %+v", o)
	}
}

// Where there are too few workers or no other crops, the land stays free, and
// production methods stay with the building.
func TestOpiumLand(t *testing.T) {
	c := opiumWorld(t)
	k := subKey{"SICHUAN", "CHI"}
	if n := c.roomFor(k, opiumField); n != 77 { // 100 land, 23 used
		t.Errorf("room for %d fields, want 77", n)
	}
	c.tech.BuildingReq = map[string][]string{silkFarm: {"silk_tech"}}
	f := subKey{"FUJIAN", "CHI"}
	if n := c.roomFor(f, silkFarm); n != 0 {
		t.Errorf("room for %d silk plantations without the technology", n)
	}
	c.w.Countries["CHI"].Techs["silk_tech"] = true
	if n := c.roomFor(f, silkFarm); n != 90 {
		t.Errorf("room for %d silk plantations, want 90", n)
	}
	c.w.Regions["SICHUAN"]["CHI"].Total = 1000000 // 162,500 workers, 140,000 of them at work
	if n := c.roomFor(k, "building_rice_farm"); n != 2 {
		t.Errorf("workers for %d rice farms, want 2", n)
	}
	setMethod(c.w.Buildings["SICHUAN"]["CHI"][0].Node, "pm_opium")
	c.lessOpium("CHI", 5, opiumLand{map[subKey]float64{k: 20}, c.markets()})
	if got := fieldsOf(c); got["SICHUAN opium_plantation"] != 5 || got["SICHUAN rice_farm"] != 3+9 {
		t.Errorf("the 97,500 workers left can't work more than 9 rice farms: %v", got)
	}
	for _, b := range c.w.Buildings["SICHUAN"]["CHI"] {
		if bt, _ := vanillaLevels(b.Node); bt == opiumField && len(b.Node.ListOf("activate_production_methods")) != 1 {
			t.Error("the production method is gone")
		}
	}
	c.g.States["SICHUAN"].Node = pdx.ParseString("S = { arable_land = 100 arable_resources = { building_opium_plantation } }")[0]
	if got := c.lessOpium("CHI", 0, opiumLand{map[subKey]float64{k: 5}, c.markets()}); len(got) != 0 || c.levelsOf(k, opiumField) != 0 {
		t.Errorf("nothing else grows here: %v", got)
	}
}
