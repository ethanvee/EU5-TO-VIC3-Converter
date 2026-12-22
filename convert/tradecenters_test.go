package convert

import (
	"math"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

func TestShareTradeCenters(t *testing.T) {
	trade := map[string]float64{"BIG": 60, "MID": 30, "SML": 9.5, "OWN": 0.3, "SUB": 0.2, "ISO": 20, "NON": 0}
	wealth := map[string]float64{"BIG": 100, "MID": 20, "SML": 10, "OWN": 1, "SUB": 1, "ISO": 50, "NON": 500}
	room := map[string]int{"BIG": 12, "MID": 40, "SML": 40, "OWN": 3, "SUB": 3, "NON": 40}
	n, first := shareTradeCenters(120, trade, wealth, room, func(o string) bool { return o != "SUB" })
	if n["BIG"] != 12 || first["MID"] != 30 || n["ISO"] != 0 || n["NON"] != 0 {
		t.Errorf("shareTradeCenters = %v (by trade %v)", n, first)
	}
	if first["OWN"] != 0 || n["OWN"] < 1 {
		t.Errorf("a trader with its own market got %d", n["OWN"])
	}
	sum := 0
	for o, lv := range n {
		sum += lv
		if lv > room[o] {
			t.Errorf("%s has %d levels and room for %d", o, lv, room[o])
		}
	}
	if sum != 12+40+40+3+3 { // everything is full
		t.Errorf("%d levels placed", sum)
	}
	if n, _ := shareTradeCenters(5, nil, nil, nil, func(string) bool { return true }); len(n) != 0 {
		t.Errorf("without trade: %v", n)
	}
}

func TestForeignTrade(t *testing.T) {
	c := &converter{
		s: &eu5.Save{
			Locations: map[int]*eu5.Location{1: {Owner: 1}, 2: {Owner: 2}, 3: {Owner: 3}},
			Subjects:  []eu5.Relation{{First: 1, Second: 2}, {First: 1, Second: 9}},
			Trades: []eu5.Trade{
				{Owner: 1, From: 1, To: 2, Size: 100}, // to its own subject
				{Owner: 1, From: 1, To: 3, Size: 5},
				{Owner: 9, From: 3, To: 1, Size: 2}, // a trading company without land
				{Owner: 3, From: 1, To: 2, Size: 4}, // carrying between others
			},
		},
		eu5ToTag: map[int64]string{1: "AAA", 2: "BBB", 3: "CCC"},
	}
	trade, traffic := c.foreignTrade()
	if trade["AAA"] != 7 || trade["BBB"] != 0 || trade["CCC"] != 4 {
		t.Errorf("trade = %v", trade)
	}
	if traffic[1] != 11 || traffic[2] != 4 || traffic[3] != 7 {
		t.Errorf("traffic = %v", traffic)
	}
}

func TestAddParts(t *testing.T) {
	out := map[subKey]float64{}
	addParts(out, map[subKey]float64{{"S", "AAA"}: 3, {"T", "AAA"}: 1, {"S", "BBB"}: 9}, func(o string) bool { return o == "AAA" })
	if math.Abs(out[subKey{"S", "AAA"}]-0.75) > 1e-9 || math.Abs(out[subKey{"T", "AAA"}]-0.25) > 1e-9 || len(out) != 2 {
		t.Errorf("addParts = %v", out)
	}
}

func TestCanTrade(t *testing.T) {
	c := &converter{w: &World{Countries: map[string]*Country{
		"FRE": {Laws: []string{"law_mercantilism"}}, "ISO": {Laws: []string{"law_isolationism"}},
		"CAN": {Laws: []string{"law_canton_system"}}, "SAK": {Laws: []string{"law_sakoku"}}, "NAT": {Type: "decentralized"},
	}}}
	for k, want := range map[subKey]bool{
		{"STATE_X", "FRE"}: true, {"STATE_X", "ISO"}: false, {"STATE_X", "NAT"}: false, {"STATE_X", "NON"}: false,
		{"STATE_X", "CAN"}: false, {"STATE_GUANGDONG", "CAN"}: true, {"STATE_X", "SAK"}: false, {"STATE_KYUSHU", "SAK"}: true,
	} {
		if got := c.canTrade(k); got != want {
			t.Errorf("canTrade(%v) = %v", k, got)
		}
	}
}

func TestSupplyShips(t *testing.T) {
	state := func(port string) *v3.State {
		return &v3.State{Node: &pdx.Node{Children: []*pdx.Node{{Key: "port", Value: port}}}}
	}
	c := &converter{
		logf: func(string, ...any) {},
		g:    &v3.Game{States: map[string]*v3.State{"A": state("xA"), "B": state("xB")}},
		tech: &v3.TechData{PMs: map[string]*v3.PMDef{
			"pm_trade_center_trade_quantity_normal": {In: map[string]float64{merchantMarine: 4}},
			"pm_basic_port":                         {Out: map[string]float64{merchantMarine: 9}},
		}},
		coast: map[string]bool{"xA": true, "xB": true},
		w: &World{Countries: map[string]*Country{"AAA": {}, "BBB": {}}, Buildings: map[string]map[string][]*buildingOut{},
			Regions: map[string]map[string]*RegionState{"A": {"AAA": {Provinces: []string{"xA"}, Total: 100}}, "B": {"BBB": {Provinces: []string{"xC"}, Total: 100}}}},
	}
	c.supplyShips(econ{"A": {"AAA": {vicTradeCenter: 7}}, "B": {"BBB": {vicTradeCenter: 7}}})
	if bs := c.w.Buildings["A"]["AAA"]; len(bs) != 1 {
		t.Fatalf("AAA got %d ports", len(bs))
	} else if typ, lv := buildingLevels(bs[0]); typ != "building_port" || lv != 4 {
		t.Errorf("AAA got %s %d, want 4 port levels for 7 trade centers", typ, lv)
	}
	if len(c.w.Buildings["B"]) != 0 {
		t.Error("BBB got a port in a state whose port it does not hold")
	}
	c.supplyShips(econ{"A": {"AAA": {vicTradeCenter: 7}}})
	if n := len(c.w.Buildings["A"]["AAA"]); n != 1 {
		t.Errorf("ports added again: %d", n)
	}
}
