package convert

import (
	"reflect"
	"slices"
	"testing"

	"eu5tovic3/eu5"
	"eu5tovic3/v3"
)

// unionWorld: KING (1) shares its king with JUN (2), VAS (3, somebody's vassal)
// and REP (4); country 0 leads another union; league and guarantees around them.
func unionWorld() *converter {
	c := &converter{opt: Options{DataDir: "../data"}, logf: func(string, ...any) {}, tech: &v3.TechData{}, g: &v3.Game{StrategicOf: map[string]string{"STATE_A": "region_a"}}, s: &eu5.Save{
		Date:      "1837.2.15",
		Countries: map[int64]*eu5.Country{},
		Subjects:  []eu5.Relation{{First: 5, Second: 3, Kind: "vassal"}, {First: 9, Second: 8, Kind: "vassal"}},
		Alliances: []eu5.Relation{{First: 1, Second: 5, Kind: "alliance"}},
		OneWay: []eu5.Relation{{First: 1, Second: 6, Kind: "guarantee"}, {First: 6, Second: 5, Kind: "guarantee"},
			{First: 6, Second: 1, Kind: "military_access"}, {First: 6, Second: 5, Kind: "embargo_nation"}, {First: 5, Second: 7, Kind: "guarantee"}},
		Organizations: []eu5.Organization{
			{Type: "union", Leader: -1, Senior: 1, Members: []int64{2, 1, 3, 4, 77}},
			{Type: "union", Leader: 0, Senior: -1, Members: []int64{0, 10}},
			{Type: "union", Leader: -1, Senior: 8, Members: []int64{8, 9}}, // the junior partner is the overlord
			{Type: "union", Leader: -1, Senior: 77, Members: []int64{77, 6}},
			{Type: "defensive_league", Leader: -1, Senior: -1, Members: []int64{5, 6, 2}},
			{Type: "marriage_union", Leader: -1, Senior: -1, Members: []int64{1, 5}},
		}}}
	c.eu5ToTag = map[int64]string{0: "NIL", 1: "KNG", 2: "JUN", 3: "VAS", 4: "REP", 5: "BIG", 6: "SML", 7: "NAT", 8: "UND", 9: "OVR", 10: "TEN"}
	c.w = &World{Countries: map[string]*Country{}, Regions: map[string]map[string]*RegionState{"STATE_A": {}}}
	for id, tag := range c.eu5ToTag {
		c.s.Countries[id] = &eu5.Country{ID: id}
		c.w.Countries[tag] = &Country{Tag: tag, Type: "recognized", Kind: "converted", Laws: []string{"law_monarchy"}, EU5: c.s.Countries[id],
			Techs: map[string]bool{"international_relations": true, "international_trade": true}}
	}
	c.w.Countries["REP"].Laws = []string{"law_parliamentary_republic"}
	c.w.Countries["NAT"].Type = "decentralized"
	for tag, n := range map[string]int{"KNG": 3000, "BIG": 9000, "SML": 100, "NAT": 5, "JUN": 5000, "VAS": 1, "TEN": 1} {
		c.w.Regions["STATE_A"][tag] = &RegionState{Total: n, Pops: []PopOut{{Size: n}}}
	}
	return c
}

func pactsOf(c *converter, types ...string) []Pact {
	var out []Pact
	for _, p := range c.w.Pacts {
		if slices.Contains(types, p.Type) {
			out = append(out, p)
		}
	}
	return out
}

func TestUnions(t *testing.T) {
	c := unionWorld()
	c.readUnions()
	want := []eu5.Relation{{First: 5, Second: 3, Kind: "vassal"}, {First: 9, Second: 8, Kind: "vassal"},
		{First: 1, Second: 2, Kind: "personal_union"}, {First: 1, Second: 4, Kind: "personal_union"}, {First: 0, Second: 10, Kind: "personal_union"}}
	if !reflect.DeepEqual(c.s.Subjects, want) {
		t.Errorf("subjects %v, want %v", c.s.Subjects, want)
	}
	for id, king := range map[int64]bool{0: true, 1: true, 2: true, 3: false, 4: true, 5: false, 8: false, 10: true} {
		if c.sharedCrown[id] != king {
			t.Errorf("country %d shares a crown: %v, want %v", id, c.sharedCrown[id], king)
		}
	}
	c.buildDiplomacy()
	if got := pactsOf(c, "personal_union"); !reflect.DeepEqual(got, []Pact{{First: "KNG", Second: "JUN", Type: "personal_union"}, {First: "NIL", Second: "TEN", Type: "personal_union"}}) {
		t.Errorf("personal unions %v", got)
	}
	if got := pactsOf(c, "friendship"); !reflect.DeepEqual(got, []Pact{{First: "KNG", Second: "REP", Type: "friendship"}}) {
		t.Errorf("a republic in a personal union: friendships %v", got)
	}
	// the king rules the senior partner, though he comes from the junior one, which is bigger
	c.s.Characters = map[int64]*eu5.Character{1: {ID: 1, FirstName: "name_ann", Country: 2, Culture: -1, Religion: -1, Birth: "1790.1.1"}}
	c.w.Order = []string{"JUN", "KNG"}
	c.w.Countries["KNG"].EU5.Ruler, c.w.Countries["JUN"].EU5.Ruler = 1, 1
	c.buildCharacters()
	if len(c.w.Characters["KNG"]) != 1 || len(c.w.Characters["JUN"]) != 0 {
		t.Errorf("rulers: %v", c.w.Characters)
	}

	c = unionWorld()
	c.opt.Unions = "off"
	c.readUnions()
	c.buildDiplomacy()
	if len(c.s.Subjects) != 2 || len(c.sharedCrown) != 0 || len(pactsOf(c, "personal_union", "defensive_pact", "guarantee_independence", "military_access", "embargo")) != 0 {
		t.Errorf("Unions = off gives %v and %v", c.s.Subjects, c.w.Pacts)
	}
}

// An overlord and its fiefdoms have one ruler in EU5, who goes to the country
// he belongs to; nobody else can tell, so then to the biggest.
func TestSharedRuler(t *testing.T) {
	for _, x := range []struct {
		country int64
		want    string
	}{{1, "KNG"}, {6, "SML"}, {5, "BIG"}, {77, "BIG"}, {4, "BIG"}} {
		c := unionWorld()
		c.s.Characters = map[int64]*eu5.Character{1: {ID: 1, FirstName: "name_ann", Country: x.country, Culture: -1, Religion: -1, Birth: "1790.1.1"}}
		for _, tag := range []string{"KNG", "BIG", "SML"} {
			c.w.Countries[tag].EU5.Ruler = 1
		}
		for _, order := range [][]string{{"SML", "BIG", "KNG"}, {"KNG", "SML", "BIG"}, {"BIG", "KNG", "SML"}} {
			c.w.Order = order
			c.buildCharacters()
			for tag, l := range c.w.Characters {
				if tag != x.want || len(l) != 1 {
					t.Errorf("a ruler of country %d in the order %v rules %s, want %s", x.country, order, tag, x.want)
				}
			}
			if len(c.w.Characters) != 1 {
				t.Errorf("%d countries have a ruler of country %d, want 1", len(c.w.Characters), x.country)
			}
		}
	}
}

func TestUnionHolds(t *testing.T) {
	c := unionWorld()
	c.w.Pacts = []Pact{{First: "OVR", Second: "UND", Type: "puppet"}, {First: "OVR", Second: "TEN", Type: "tributary"}}
	c.w.Countries["BIG"].EU5.GreatPower = true
	c.w.Countries["SML"].Laws = []string{"law_monarchy", "law_bakufu"}
	for _, x := range []struct {
		senior, junior string
		want           bool
	}{{"KNG", "JUN", true}, {"BIG", "JUN", true}, {"KNG", "BIG", false}, {"KNG", "REP", false}, {"REP", "KNG", false},
		{"SML", "JUN", false}, {"UND", "JUN", false}, {"TEN", "JUN", true}} {
		if got := c.unionHolds(x.senior, x.junior); got != x.want {
			t.Errorf("%s over %s holds: %v, want %v", x.senior, x.junior, got, x.want)
		}
	}
}

func TestTreaties(t *testing.T) {
	c := unionWorld()
	c.readUnions()
	c.buildDiplomacy()
	// JUN has a king abroad, NAT is a native nation, SML is smaller than BIG,
	// and KNG and BIG are allies already
	want := []Pact{
		{First: "BIG", Second: "SML", Type: "defensive_pact"},
		{First: "KNG", Second: "SML", Type: "guarantee_independence"},
		{First: "SML", Second: "KNG", Type: "military_access"},
	}
	if got := pactsOf(c, "defensive_pact", "guarantee_independence", "military_access", "embargo"); !reflect.DeepEqual(got, want) {
		t.Errorf("treaties %v, want %v", got, want)
	}
	// without a league between them there is an embargo; without the technology nothing
	c = unionWorld()
	c.s.Organizations = nil
	c.buildDiplomacy()
	if got := pactsOf(c, "embargo", "defensive_pact"); !reflect.DeepEqual(got, []Pact{{First: "SML", Second: "BIG", Type: "embargo"}}) {
		t.Errorf("embargoes %v", got)
	}
	c = unionWorld()
	c.w.Countries["SML"].Techs = map[string]bool{}
	c.readUnions()
	c.buildDiplomacy()
	if got := pactsOf(c, "defensive_pact", "guarantee_independence", "military_access", "embargo"); len(got) != 0 {
		t.Errorf("treaties without International Relations: %v", got)
	}
}

// A puppet can't be anybody's ally, so its alliance is only friendship.
func TestAlliancesOfSubjects(t *testing.T) {
	c := unionWorld()
	c.s.Alliances = []eu5.Relation{{First: 1, Second: 5}, {First: 3, Second: 1}, {First: 5, Second: 8}}
	c.w.Countries["UND"].Type, c.w.Countries["OVR"].Type = "unrecognized", "unrecognized"
	c.s.Subjects[1].Kind = "tributary" // decides about its own alliances
	c.buildDiplomacy()
	if got := pactsOf(c, "alliance"); !reflect.DeepEqual(got, []Pact{{First: "BIG", Second: "UND", Type: "alliance"}, {First: "KNG", Second: "BIG", Type: "alliance"}}) {
		t.Errorf("alliances %v", got)
	}
	if got := pactsOf(c, "friendship"); !reflect.DeepEqual(got, []Pact{{First: "VAS", Second: "KNG", Type: "friendship"}}) {
		t.Errorf("friendships %v", got)
	}
}

func TestRivalsOfSubjects(t *testing.T) {
	c := unionWorld()
	c.w.Pacts = []Pact{{First: "KNG", Second: "JUN", Type: "personal_union"}, {First: "OVR", Second: "VAS", Type: "puppet"}, {First: "OVR", Second: "TEN", Type: "tributary"}}
	c.s.Rivals = [][2]int64{{2, 5}, {5, 3}, {10, 5}, {5, 1}}
	c.buildRivals()
	want := []Pact{{First: "TEN", Second: "BIG", Type: "rivalry"}, {First: "BIG", Second: "KNG", Type: "rivalry"}}
	if got := pactsOf(c, "rivalry"); !reflect.DeepEqual(got, want) {
		t.Errorf("rivalries %v, want %v: a puppet or junior partner can't have one", got, want)
	}
}
