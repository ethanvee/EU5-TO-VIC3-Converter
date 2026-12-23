package convert

import (
	"reflect"
	"strings"
	"testing"

	"eu5tovic3/pdx"
	"eu5tovic3/v3"
)

func historicalWorld(countries ...*Country) *converter {
	w := &World{Countries: map[string]*Country{}, Regions: map[string]map[string]*RegionState{}, Homelands: map[string][]string{}, Formables: &Formables{}}
	for _, cc := range countries {
		w.Countries[cc.Tag] = cc
	}
	return &converter{w: w, opt: Options{FormableCountries: "eu5"}, logf: func(string, ...any) {}, continentOf: map[string]string{},
		g:    &v3.Game{States: map[string]*v3.State{}, CultureNodes: map[string]*pdx.Node{}},
		tech: &v3.TechData{ReligionHeritage: map[string]string{"catholic": "heritage_christian", "protestant": "heritage_christian", "confucian": "heritage_eastern", "sunni": "heritage_islamic"}}}
}

// live puts people in a state; a negative number is slaves.
func (c *converter) live(state, tag, culture, religion string, people int) {
	if c.w.Regions[state] == nil {
		c.w.Regions[state] = map[string]*RegionState{}
	}
	r := c.w.Regions[state][tag]
	if r == nil {
		r = &RegionState{State: state, Owner: tag}
		c.w.Regions[state][tag] = r
	}
	p := PopOut{Culture: culture, Religion: religion, Size: people}
	if people < 0 {
		p.Size, p.Slaves = -people, true
	}
	r.Pops = append(r.Pops, p)
}

func TestUnification(t *testing.T) {
	c := historicalWorld(
		&Country{Tag: "SAX", Name: "Angria", Capital: "G1", Cultures: []string{"eu5_saxon"}},
		&Country{Tag: "POL", Name: "Silesia", Capital: "G2", Cultures: []string{"polish", "north_german"}},
		&Country{Tag: "BAV", Name: "Bavaria", Capital: "G3", Cultures: []string{"north_german"}}, // a subject
		&Country{Tag: "FRA", Name: "France", Capital: "G3", Cultures: []string{"occitan"}},       // no German culture
		&Country{Tag: "AFR", Name: "Africa", Capital: "X1", Cultures: []string{"eu5_saxon"}},     // capital elsewhere
		&Country{Tag: "TRI", Name: "Tribe", Type: "decentralized", Capital: "G3", Cultures: []string{"eu5_saxon"}},
		&Country{Tag: "DEN", Name: "Denmark", Capital: "X1", Cultures: []string{"danish"}})
	c.nations = map[string]*v3.Formation{"GER": {Tag: "GER", Major: true, Fraction: 0.5, Cultures: []string{"north_german"}, States: []string{"G1", "G2", "G3", "G4", "G5", "G6", "G7", "G8"}}}
	for _, tag := range []string{"SAX", "POL", "BAV", "FRA", "AFR", "TRI"} {
		c.live("G3", tag, "eu5_saxon", "catholic", 1000)
	}
	c.live("G2", "POL", "polish", "catholic", 5000)
	c.live("STATE_SCHLESWIG_HOLSTEIN", "SAX", "eu5_saxon", "catholic", 10)
	c.w.Pacts = []Pact{{First: "FRA", Second: "BAV", Type: "puppet"}, {First: "FRA", Second: "SAX", Type: "alliance"}}
	kin := map[string][]string{"north_german": {"eu5_saxon"}}
	u, why := c.unification("GER", "Germany", kin)
	if u == nil || !reflect.DeepEqual(u.Countries, []string{"POL", "SAX"}) || u.DanishSchleswig {
		t.Fatalf("%+v (%s)", u, why)
	}
	c.live("STATE_SCHLESWIG_HOLSTEIN", "DEN", "danish", "protestant", 10)
	if u, _ = c.unification("GER", "Germany", kin); u == nil || !u.DanishSchleswig {
		t.Errorf("Denmark holds Schleswig: %+v", u)
	}
	c.w.Pacts = append(c.w.Pacts, Pact{First: "POL", Second: "SAX", Type: "puppet"})
	if u, why = c.unification("GER", "Germany", kin); u != nil {
		t.Errorf("one country is no unification: %+v (%s)", u, why)
	}
	if u, _ = c.unification("ITA", "Italy", kin); u != nil {
		t.Errorf("a nation the game doesn't have: %+v", u)
	}
	c.w.Countries["GER"] = &Country{Tag: "GER", Name: "Germany"}
	if u, why = c.unification("GER", "Germany", kin); u != nil || !strings.Contains(why, "holds the tag") {
		t.Errorf("Germany exists: %+v (%s)", u, why)
	}
}

func TestKeepsNationFree(t *testing.T) {
	c := historicalWorld()
	c.nations = map[string]*v3.Formation{"ITA": {Tag: "ITA", Fraction: 0.5, States: []string{"I1", "I2", "I3", "I4", "I5", "I6", "I7", "I8"}}}
	holds := func(n int) func(string) bool {
		return func(st string) bool { return st <= "I"+string(rune('0'+n)) }
	}
	if !c.keepsNationFree("ITA", holds(1)) {
		t.Error("one state of eight is too little for the tag of Italy")
	}
	if c.keepsNationFree("ITA", holds(2)) {
		t.Error("two states are half of the four Italy needs")
	}
	if c.keepsNationFree("FRA", holds(0)) {
		t.Error("France is no nation to unite")
	}
	c.opt.HistoricalEvents = "vanilla"
	if c.keepsNationFree("ITA", holds(1)) {
		t.Error("the tag was left free with HistoricalEvents = vanilla")
	}
	c.opt.HistoricalEvents, c.opt.FormableCountries = "adapted", "vanilla"
	if c.keepsNationFree("ITA", holds(1)) {
		t.Error("nobody can form Italy with FormableCountries = vanilla")
	}
}

func TestRecognizedTag(t *testing.T) {
	c := historicalWorld()
	c.g.Countries = map[string]*v3.CountryDef{"ITA": {Type: "recognized"}, "SCA": {Type: "recognized"}, "IND": {Type: "unrecognized"}}
	c.leftTag = map[int64]string{1: "ITA", 2: "IND"}
	for _, x := range []struct {
		tag  string
		id   int64
		want bool
	}{
		{"SCA", 9, true},
		{"IND", 9, false},
		{"Z0I", 1, true},  // Italy in Lombardy: its tag is free for the nation
		{"Z0J", 2, false}, // and so is India's
		{"Z0K", 3, false}, // a new country that never had a tag
		{"IND", 1, false}, // the tag it got after all counts
	} {
		if got := c.recognizedTag(x.tag, x.id); got != x.want {
			t.Errorf("%s (country %d): recognized %v, want %v", x.tag, x.id, got, x.want)
		}
	}
}

func TestLegacySlavery(t *testing.T) {
	laws := []string{"law_monarchy", "law_slave_trade", "law_serfdom"}
	c := historicalWorld()
	cc, other := &Country{Tag: "Z03", Laws: laws}, &Country{Tag: "BRZ", Laws: laws}
	c.legacySlavery(cc)
	if want := []string{"law_monarchy", "law_legacy_slavery", "law_serfdom"}; !reflect.DeepEqual(cc.Laws, want) {
		t.Errorf("got %v, want %v", cc.Laws, want)
	}
	if other.Laws[1] != "law_slave_trade" {
		t.Error("the laws of another country changed")
	}
	c.legacySlavery(cc)
	if cc.Laws[1] != "law_legacy_slavery" {
		t.Errorf("Legacy Slavery became %v", cc.Laws)
	}
}

func TestCivilWar(t *testing.T) {
	c := historicalWorld(
		&Country{Tag: "Z03", Name: "New Korea", Capital: "A1", Cultures: []string{"goryeo", "nahua"}, Laws: []string{"law_slave_trade"}},
		&Country{Tag: "BRZ", Name: "Paranaiba", Capital: "B1", Cultures: []string{"tupi"}, Laws: []string{"law_legacy_slavery"}},
		&Country{Tag: "AFR", Name: "Africa", Capital: "C1", Cultures: []string{"mel"}, Laws: []string{"law_legacy_slavery"}})
	for _, st := range []string{"A1", "A2", "A3", "A4", "A5", "A6"} {
		c.continentOf[st] = "north_america"
		c.live(st, "Z03", "goryeo", "mahayana", 1000)
	}
	c.live("A1", "Z03", "nahua", "mahayana", 200)
	c.live("A2", "Z03", "nahua", "mahayana", -40)
	c.live("A2", "Z03", "maya", "mahayana", -60)
	c.live("A3", "Z03", "maya", "mahayana", -500)
	c.live("A4", "Z03", "maya", "mahayana", -900)
	c.w.Regions["A4"]["Z03"].Unincorporated = true
	// every state of Paranaiba has slaves; Africa is not in the Americas
	for _, st := range []string{"B1", "B2", "B3", "B4", "B5", "B6"} {
		c.continentOf[st] = "south_america"
		c.live(st, "BRZ", "tupi", "catholic", 9000)
		c.live(st, "BRZ", "maya", "catholic", -900)
	}
	for i, st := range []string{"C1", "C2", "C3", "C4", "C5", "C6"} {
		c.continentOf[st] = "africa"
		c.live(st, "AFR", "mel", "catholic", 90000)
		if i%2 == 0 {
			c.live(st, "AFR", "maya", "catholic", -9000)
		}
	}
	w, why := c.civilWar()
	if want := (&CivilWar{Country: "Z03", People: "goryeo", Slaves: "maya", Seat: "A1", Capital: "A3"}); !reflect.DeepEqual(w, want) {
		t.Fatalf("got %+v (%s), want %+v", w, why, want)
	}
	c.w.Countries["Z03"].Laws = []string{"law_slavery_banned"}
	if w, why = c.civilWar(); w != nil {
		t.Errorf("slavery is banned: %+v (%s)", w, why)
	}
	c.w.Countries["Z03"].Laws = []string{"law_slave_trade"}
	c.w.Pacts = []Pact{{First: "AFR", Second: "Z03", Type: "dominion"}}
	if w, why = c.civilWar(); w != nil {
		t.Errorf("a dominion has no civil war of its own: %+v (%s)", w, why)
	}
}

func TestChinaEvents(t *testing.T) {
	han := pdx.Parse([]byte("han = { obsessions = { tea opium } }"))[0]
	c := historicalWorld(
		&Country{Tag: "CHI", Name: "Ou", Type: "recognized", Capital: "S0", Religion: "eu5_quranist", Cultures: []string{"eu5_wu", "japanese"}},
		&Country{Tag: "BGL", Name: "Pala", Type: "recognized", Capital: "S0", Religion: "sunni", Cultures: []string{"bengali"}},
		&Country{Tag: "FRA", Name: "France", Type: "recognized", Capital: "S0", Religion: "catholic"},
		&Country{Tag: "SWE", Name: "Sweden", Type: "recognized", Capital: "S0", Religion: "protestant"},
		&Country{Tag: "ABY", Name: "Abyssinia", Type: "unrecognized", Capital: "S0", Religion: "eu5_adamite"})
	c.g.CultureNodes["han"] = han
	c.w.NewCultures = []*NewCulture{{Key: "eu5_wu", Base: "han"}, {Key: "eu5_other", Base: "han", Obsessions: []string{"coffee"}}}
	c.w.NewReligions = []*NewReligion{{Key: "eu5_quranist", Heritage: "heritage_islamic"}, {Key: "eu5_adamite", Heritage: "heritage_christian"}}
	kin := map[string][]string{"han": {"eu5_wu"}}
	for _, st := range []string{"S0", "S1", "S2", "S3", "S4"} {
		c.w.Homelands[st] = []string{"eu5_wu", "han"}
		c.live(st, "CHI", "eu5_wu", "eu5_quranist", 900000)
		c.live(st, "CHI", "eu5_wu", "catholic", 1000000)
	}
	c.live("S9", "BGL", "bengali", "sunni", 90000000)
	c.live("S9", "FRA", "occitan", "catholic", 3000)
	c.live("S9", "SWE", "swedish", "protestant", 2000)
	c.live("S9", "ABY", "amhara", "eu5_adamite", 9000)
	if !c.obsessed("eu5_wu", "opium") || c.obsessed("eu5_other", "opium") || c.obsessed("unknown", "opium") {
		t.Error("obsessions come from the culture's own list, else from the vanilla culture it is made from")
	}
	if o, why := c.opiumWars(); o == nil || *o != (OpiumWars{Country: "CHI", Recognized: true}) {
		t.Errorf("Opium Wars: %+v (%s)", o, why)
	}
	if h, why := c.heavenlyKingdom(kin); h != nil {
		t.Errorf("China needs more than four states besides its capital: %+v (%s)", h, why)
	}
	c.w.Homelands["S5"] = []string{"hakka"}
	c.live("S5", "CHI", "eu5_wu", "eu5_quranist", 1000)
	h, why := c.heavenlyKingdom(kin)
	if want := (&HeavenlyKingdom{Country: "CHI", Court: "eu5_wu", Faith: "eu5_quranist", Mission: "catholic"}); !reflect.DeepEqual(h, want) {
		t.Errorf("got %+v (%s), want %+v", h, why, want)
	}
	c.w.Countries["CHI"].Religion = "catholic"
	if h, why = c.heavenlyKingdom(kin); h != nil {
		t.Errorf("a Christian China needs no missionaries: %+v (%s)", h, why)
	}
}
