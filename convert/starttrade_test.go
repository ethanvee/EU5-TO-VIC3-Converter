package convert

import (
	"os"
	"path/filepath"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

// tradeWorld has an industrial country IND, a mining country ORE and a
// landlocked country LAN that trades through ORE.
func tradeWorld(t *testing.T) *converter {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"goods/00_goods.txt": `iron = { cost = 40 traded_quantity = 5 }
			coal = { cost = 30 traded_quantity = 7 }
			merchant_marine = { cost = 50 traded_quantity = 4 }
			small_arms = { cost = 60 traded_quantity = 4 }
			services = { cost = 30 local = yes }
			gold = { cost = 100 tradeable = no }
			opium = { cost = 50 traded_quantity = 5 }
			odd = { cost = 1 }`,
		"pop_needs/00_pop_needs.txt": `popneed_heating = { default = coal entry = { goods = coal weight = 1 } }
			popneed_leisure = { default = services entry = { goods = small_arms weight = 1 } }`,
	} {
		f := filepath.Join(dir, "common", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := &converter{
		logf: func(string, ...any) {},
		s:    &eu5.Save{},
		g:    &v3.Game{Dir: dir},
		tech: &v3.TechData{
			BuildingPMGs: map[string][]string{"building_works": {"works"}, "building_mine": {"mine"}, "building_pit": {"pit"}, vicTradeCenter: {"tc"}, port: {"port"}},
			PMGs:         map[string][]string{"works": {"pm_works"}, "mine": {"pm_mine"}, "pit": {"pm_pit"}, "tc": {"pm_tc"}, "port": {anchorage, basicPort}},
			BuildingJobs: map[string]float64{"building_works": 5000, vicTradeCenter: 1000},
			PMs: map[string]*v3.PMDef{
				"pm_works": {In: map[string]float64{"iron": 20, "coal": 10}},
				"pm_mine":  {Out: map[string]float64{"iron": 20}},
				"pm_pit":   {Out: map[string]float64{"coal": 40}},
				"pm_tc":    {In: map[string]float64{merchantMarine: 4}},
				basicPort:  {Out: map[string]float64{merchantMarine: 9}},
			},
		},
		w: &World{Countries: map[string]*Country{"IND": {}, "ORE": {}, "LAN": {}}, Buildings: map[string]map[string][]*buildingOut{}},
	}
	c.lands = &marketLand{market: map[string]string{"IND": "IND", "ORE": "ORE", "LAN": "LAN"}, through: map[string]string{"LAN": "ORE"},
		piece:  map[subKey]subKey{{"A", "IND"}: {"A", "IND"}, {"B", "ORE"}: {"B", "ORE"}, {"C", "LAN"}: {"C", "LAN"}},
		center: map[string]subKey{"IND": {"A", "IND"}, "ORE": {"B", "ORE"}, "LAN": {"C", "LAN"}},
		coast:  map[subKey]bool{{"A", "IND"}: true, {"B", "ORE"}: true}}
	return c
}

func (c *converter) testBuilding(st, o, t string, levels int) {
	if c.w.Buildings[st] == nil {
		c.w.Buildings[st] = map[string][]*buildingOut{}
	}
	c.w.Buildings[st][o] = append(c.w.Buildings[st][o], &buildingOut{&pdx.Node{Key: "create_building", IsBlock: true, Children: []*pdx.Node{
		{Key: "building", Value: t}, {Key: "level", Value: itoa(levels)}}}})
}

func tradeOf(c *converter) map[TradeLine]int {
	out := map[TradeLine]int{}
	for _, l := range c.w.Trade {
		n := l.Units
		l.Units = 0
		out[l] = n
	}
	return out
}

func TestStartingTrade(t *testing.T) {
	c := tradeWorld(t)
	c.testBuilding("A", "IND", "building_works", 10) // uses 200 iron and 100 coal
	c.testBuilding("A", "IND", vicTradeCenter, 10)
	c.testBuilding("A", "IND", port, 5) // anchorages: no ships
	c.testBuilding("B", "ORE", "building_mine", 40)
	c.testBuilding("B", "ORE", "building_pit", 2) // makes 80 coal, people heat with it
	c.testBuilding("B", "ORE", vicTradeCenter, 20)
	c.testBuilding("C", "LAN", vicTradeCenter, 1)
	c.startingTrade()
	got := tradeOf(c)
	line := func(st, o, good string) int { return got[TradeLine{State: st, Country: o, Good: good}] }
	if n := line("A", "IND", "iron"); n != 24 { // 60% of 200 at 5 a unit
		t.Errorf("IND imports %d iron, want 24", n)
	}
	if n := line("B", "ORE", "iron"); n != -24 {
		t.Errorf("ORE trades %d iron, want 24 exported", n)
	}
	if n := line("A", "IND", "coal"); n != 2 { // a quarter of 80 at 7 a unit
		t.Errorf("IND imports %d coal, want 2: ORE's people need the rest", n)
	}
	for l, n := range got {
		if l.Good == merchantMarine {
			t.Errorf("%v trades %d merchant ships, but nobody makes any", l, n)
		}
	}

	// the ports of ORE make ships: the landlocked country gets them
	c = tradeWorld(t)
	c.testBuilding("B", "ORE", port, 2)
	setMethod(c.w.Buildings["B"]["ORE"][0].Node, basicPort)
	c.testBuilding("B", "ORE", vicTradeCenter, 1)
	c.testBuilding("C", "LAN", vicTradeCenter, 1)
	c.startingTrade()
	if got := tradeOf(c); len(got) != 2 || got[TradeLine{State: "C", Country: "LAN", Good: merchantMarine}] != 1 {
		t.Errorf("LAN needs one unit of merchant ships from ORE, got %v", got)
	}

	// no more than half of a trade center
	c = tradeWorld(t)
	c.testBuilding("A", "IND", "building_works", 100)
	c.testBuilding("A", "IND", vicTradeCenter, 3)
	c.testBuilding("B", "ORE", "building_mine", 400)
	c.testBuilding("B", "ORE", vicTradeCenter, 20)
	c.startingTrade()
	if n := tradeOf(c)[TradeLine{State: "A", Country: "IND", Good: "iron"}]; n != 15 {
		t.Errorf("IND imports %d iron through 3 trade centers, want 15", n)
	}

	c = tradeWorld(t)
	c.opt.StartingTrade = "off"
	c.testBuilding("A", "IND", "building_works", 10)
	c.testBuilding("A", "IND", vicTradeCenter, 10)
	c.testBuilding("B", "ORE", "building_mine", 40)
	c.testBuilding("B", "ORE", vicTradeCenter, 20)
	if c.startingTrade(); len(c.w.Trade) != 0 {
		t.Error("starting trade in spite of the setting")
	}
}

// When the world can't spare enough, everybody gets the same part, and nobody
// is left without any.
func TestStartingTradeScarce(t *testing.T) {
	c := tradeWorld(t)
	c.testBuilding("A", "IND", "building_works", 100) // lacks 240 units of iron
	c.testBuilding("A", "IND", vicTradeCenter, 40)
	c.testBuilding("B", "ORE", "building_mine", 10) // can spare 30
	c.testBuilding("B", "ORE", vicTradeCenter, 40)
	c.testBuilding("C", "LAN", "building_works", 25) // lacks 60
	c.testBuilding("C", "LAN", vicTradeCenter, 40)
	c.startingTrade()
	got := tradeOf(c)
	a, b := got[TradeLine{State: "A", Country: "IND", Good: "iron"}], got[TradeLine{State: "C", Country: "LAN", Good: "iron"}]
	if a+b != 30 || a < 22 || b < 5 {
		t.Errorf("IND gets %d and LAN %d of the 30 units of iron, want about 24 and 6", a, b)
	}
}

func TestLoadGoods(t *testing.T) {
	g := tradeWorld(t).g.LoadGoods()
	if g["services"] != nil || g["gold"] != nil {
		t.Error("goods that can't be traded")
	}
	if g["iron"] == nil || g["iron"].Quantity != 5 || g["iron"].People || g["odd"].Quantity != 10 {
		t.Errorf("iron = %+v, odd = %+v", g["iron"], g["odd"])
	}
	if !g["coal"].People || g["small_arms"].People {
		t.Error("people need coal every day, but small arms are a pastime")
	}
}

func TestSupplyShipsAnchorages(t *testing.T) {
	c := marketWorld()
	c.tech.PMs["pm_trade_center_trade_quantity_normal"] = &v3.PMDef{In: map[string]float64{merchantMarine: 4}}
	c.tech.PMs[basicPort] = &v3.PMDef{Out: map[string]float64{merchantMarine: 9}}
	c.tech.BuildingPMGs, c.tech.PMGs = map[string][]string{port: {"port"}}, map[string][]string{"port": {anchorage, basicPort}}
	c.tech.BuildingInfra = map[string]float64{"building_mine": 2}
	c.joinMarkets()
	c.addPort(subKey{"E2", "ENG"}, 2, anchorage)
	c.testBuilding("W", "ENG", "building_mine", 50) // 100 infrastructure over the sea: 10 ships
	c.supplyShips(econ{"E1": {"ENG": {vicTradeCenter: 5}}})
	// 20 ships for the trade centers and 10 for the lane: 4 levels, 2 of them the old anchorage
	made := 0.0
	for st, owners := range c.w.Buildings {
		for o, bs := range owners {
			for _, b := range bs {
				if typ, lv := buildingLevels(b); typ == port {
					ships, _ := c.perLevel(b.Node, merchantMarine)
					made += ships * float64(lv)
					if ships == 0 {
						t.Errorf("%s %s still has an anchorage", st, o)
					}
				}
			}
		}
	}
	if made != 36 {
		t.Errorf("%.0f merchant ships, want 36", made)
	}
}
