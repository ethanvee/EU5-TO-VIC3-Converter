package convert

import (
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

// marketWorld is a coast of five states: ENG's capital W is a corner cut off by
// WLS, its rich land E1 and E2 touch each other, LAND is landlocked behind E2
// and COL is ENG's colony over the sea.
//
//	W | WLS | E1 - E2 | LAND     ~sea~     COL
func marketWorld() *converter {
	part := func(o string, people int, provs ...string) *RegionState {
		return &RegionState{Owner: o, Provinces: provs, Total: people}
	}
	c := &converter{
		logf: func(string, ...any) {},
		s:    &eu5.Save{},
		g: &v3.Game{ProvinceState: map[string]string{"w": "W", "x": "WLS", "e1": "E1", "e2": "E2", "l": "LAND", "c": "COL"},
			States: map[string]*v3.State{}},
		tech: &v3.TechData{PMs: map[string]*v3.PMDef{}},
		adj:  map[string][]string{"w": {"x"}, "x": {"w", "e1"}, "e1": {"x", "e2"}, "e2": {"e1", "l"}, "l": {"e2"}},
		// all but LAND lie at the sea
		coast: map[string]bool{"w": true, "x": true, "e1": true, "e2": true, "c": true},
		w: &World{
			Countries: map[string]*Country{"ENG": {Capital: "W"}, "WAL": {Capital: "WLS"}, "INL": {Capital: "LAND"}},
			ProvOwner: map[string]string{"w": "ENG", "x": "WAL", "e1": "ENG", "e2": "ENG", "l": "INL", "c": "ENG"},
			Buildings: map[string]map[string][]*buildingOut{},
			Regions: map[string]map[string]*RegionState{
				"W": {"ENG": part("ENG", 100000, "w")}, "WLS": {"WAL": part("WAL", 900000, "x")},
				"E1": {"ENG": part("ENG", 5000000, "e1")}, "E2": {"ENG": part("ENG", 3000000, "e2")},
				"LAND": {"INL": part("INL", 2000000, "l")}, "COL": {"ENG": part("ENG", 1000, "c")},
			},
		},
	}
	for _, st := range []string{"W", "WLS", "E1", "E2", "LAND", "COL"} {
		c.g.States[st] = &v3.State{Node: &pdx.Node{Children: []*pdx.Node{{Key: "port", Value: "none"}}}}
	}
	c.g.States["E2"].Node.Children[0].Value = "e2" // the harbour of E2 is ENG's
	return c
}

func TestJoinMarkets(t *testing.T) {
	c := marketWorld()
	c.joinMarkets()
	if got := c.w.Countries["ENG"].MarketCapital; got != "E1" {
		t.Errorf("ENG's market capital is %q, want E1, the richest state on its main land", got)
	}
	for _, o := range []string{"WAL", "INL"} {
		if got := c.w.Countries[o].MarketCapital; got != "" {
			t.Errorf("%s's market capital moved to %s", o, got)
		}
	}
	for k, want := range map[subKey]bool{{"W", "ENG"}: true, {"E2", "ENG"}: true, {"WLS", "WAL"}: true, {"LAND", "INL"}: false} {
		if got := c.reachesWorld(k); got != want {
			t.Errorf("reachesWorld(%v) = %v", k, got)
		}
	}
	// a capital that holds its own keeps the market
	c = marketWorld()
	c.w.Regions["W"]["ENG"].Total = 2000000
	c.joinMarkets()
	if got := c.w.Countries["ENG"].MarketCapital; got != "" {
		t.Errorf("ENG's market capital moved to %s though its capital is rich", got)
	}
	// a landlocked capital leaves the market where most of the wealth is
	c = marketWorld()
	c.coast["w"] = false
	c.w.Regions["W"]["ENG"].Total = 2000000
	c.joinMarkets()
	if got := c.w.Countries["ENG"].MarketCapital; got != "E1" {
		t.Errorf("ENG's market capital is %q, want E1: nothing reaches the landlocked capital", got)
	}
	// subjects share the market: WAL joins ENG's land together
	c = marketWorld()
	c.w.Pacts = []Pact{{First: "ENG", Second: "WAL", Type: "puppet"}}
	c.joinMarkets()
	if got := c.w.Countries["ENG"].MarketCapital; got != "" || !c.linked(subKey{"WLS", "WAL"}) {
		t.Errorf("market capital %q: ENG's land is joined through its subject", got)
	}
}

func TestConnectPorts(t *testing.T) {
	c := marketWorld()
	c.joinMarkets()
	if n := c.connectPorts(); n != 3 {
		t.Errorf("%d ports, want one for W, WLS and ENG's main land", n)
	}
	for k, want := range map[subKey]int{{"W", "ENG"}: 1, {"WLS", "WAL"}: 1, {"E1", "ENG"}: 0, {"E2", "ENG"}: 1, {"COL", "ENG"}: 0} {
		if got := len(c.w.Buildings[k.st][k.o]); got != want {
			t.Errorf("%v got %d ports, want %d", k, got, want)
		}
	}
	if n := c.connectPorts(); n != 0 {
		t.Errorf("%d ports added again", n)
	}
	if f := c.fleetPorts()["ENG"]; !f["E2"] || f["W"] {
		t.Errorf("fleets berth at %v, want only the harbour of E2", f)
	}
}

func TestTransitRights(t *testing.T) {
	trade := map[string]float64{"INL": 5, "ENG": 9}
	diplomats := func(c *converter, tags ...string) *converter {
		for _, o := range tags {
			c.w.Countries[o].Techs = map[string]bool{"international_relations": true}
		}
		c.joinMarkets()
		return c
	}
	c := diplomats(marketWorld(), "INL", "ENG")
	c.transitRights(trade)
	if c.lands.through["INL"] != "ENG" || !c.reachesWorld(subKey{"LAND", "INL"}) {
		t.Errorf("INL trades through %v", c.lands.through)
	}
	// a neighbour it made peace with only just is better than none
	c = marketWorld()
	c.w.Pacts = []Pact{{First: "ENG", Second: "INL", Type: "truce", Months: 60}}
	if c = diplomats(c, "INL", "ENG"); c.lands != nil {
		c.transitRights(trade)
	}
	if c.lands.through["INL"] != "ENG" {
		t.Errorf("with a truce INL trades through %v", c.lands.through)
	}
	c.keepTransit(map[subKey]int{{"LAND", "INL"}: 2})
	if len(c.w.Transit) != 1 || c.w.Transit[0].First != "ENG" || c.w.Transit[0].Second != "INL" {
		t.Errorf("treaties %v", c.w.Transit)
	}
	c.keepTransit(nil)
	if len(c.lands.through) != 0 {
		t.Error("a market without trade centers keeps its treaty")
	}
	// with two neighbours at the sea it takes the one it is on better terms with
	for _, x := range []struct {
		pacts     []Pact
		relations map[[2]string]int
		want      string
	}{
		{nil, nil, "ENG"},
		{nil, map[[2]string]int{{"ENG", "INL"}: -45}, "ENG"},
		{nil, map[[2]string]int{{"ENG", "INL"}: -60}, "WAL"},
		{nil, map[[2]string]int{{"ENG", "INL"}: -60, {"INL", "WAL"}: -60}, "ENG"},
		{[]Pact{{First: "INL", Second: "ENG", Type: "truce"}}, nil, "WAL"},
		{[]Pact{{First: "INL", Second: "WAL", Type: "defensive_pact"}}, nil, "WAL"},
		{[]Pact{{First: "WAL", Second: "INL", Type: "embargo"}}, map[[2]string]int{{"ENG", "INL"}: -60}, "ENG"},
	} {
		c := marketWorld()
		c.adj["l"], c.adj["x"] = []string{"e2", "x"}, []string{"w", "e1", "l"}
		c.w.Pacts, c.w.Relations = x.pacts, x.relations
		diplomats(c, "INL", "ENG", "WAL").transitRights(trade)
		if got := c.lands.through["INL"]; got != x.want {
			t.Errorf("with %v and %v INL trades through %q, want %s", x.pacts, x.relations, got, x.want)
		}
	}
	for what, c := range map[string]*converter{
		"a neighbour without diplomats": diplomats(marketWorld(), "INL"),
		"a rival": func() *converter {
			c := marketWorld()
			c.w.Pacts = []Pact{{First: "ENG", Second: "INL", Type: "rivalry"}}
			return diplomats(c, "INL", "ENG")
		}(),
		"an embargo": func() *converter {
			c := marketWorld()
			c.w.Pacts = []Pact{{First: "ENG", Second: "INL", Type: "embargo"}}
			return diplomats(c, "INL", "ENG")
		}(),
		"a closed country": func() *converter {
			c := marketWorld()
			c.w.Countries["ENG"].Laws = []string{"law_isolationism"}
			return diplomats(c, "INL", "ENG")
		}(),
		"the setting": func() *converter {
			c := marketWorld()
			c.opt.StartingTrade = "off"
			return diplomats(c, "INL", "ENG")
		}(),
	} {
		if c.transitRights(trade); len(c.lands.through) != 0 {
			t.Errorf("transit rights in spite of %s", what)
		}
	}
	if c := diplomats(marketWorld(), "INL", "ENG"); true {
		if c.transitRights(map[string]float64{"ENG": 9}); len(c.lands.through) != 0 {
			t.Error("transit rights for a country that never traded")
		}
	}
}
